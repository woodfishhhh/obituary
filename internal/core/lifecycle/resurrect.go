package lifecycle

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Resurrect moves verified burials back through pinned handles, using a
// "(resurrected)" name on collision; nothing is overwritten.
// Lock/read errors, audit-capacity failures, pre-write cancellation and returned
// recovery/commit errors abort the batch. Reference, grave, preparation (including
// recorded-manifest confirmation) and move failures only populate that ref's
// Error; cleanup warnings and committed audit errors do not stop later refs.
func (s *Service) Resurrect(refs []string) (results []GraveResult, finalErr error) {
	s, notify := s.trackChanges()
	defer notify()
	s, flushAudit := s.auditBatch(false)
	defer func() { finalErr = errors.Join(finalErr, flushAudit()) }()
	results = make([]GraveResult, len(refs))
	for i, ref := range refs {
		results[i] = GraveResult{Ref: ref, Action: ActionNotExecuted, Error: "not executed: an earlier operation failed"}
	}
	order := s.resurrectExecutionOrder(refs)
	var auditErr error
	for _, origIdx := range order {
		var err error
		results[origIdx], err = s.resurrectRef(refs[origIdx])
		if commitFailed(err) {
			results[origIdx].Error = err.Error()
			return results, err
		}
		auditErr = errors.Join(auditErr, err)
	}
	return results, auditErr
}

type resurrectOrderItem struct {
	origIdx int
	depth   int
	isDir   bool
	id      int64
}

// resurrectExecutionOrder sorts multi-record file resurrections topologically
// (path depth asc -> directories before files -> burial ID asc) so restored
// parent directories regain their original inode before descendant files, while
// non-file or pending-confirmation refs stay in place and callers still receive
// results in their original ref slots without pre-scanning graveyard roots.
func (s *Service) resurrectExecutionOrder(refs []string) []int {
	order := make([]int, len(refs))
	for i := range refs {
		order[i] = i
	}
	if len(refs) <= 1 {
		return order
	}
	state, err := s.Store.ReadSnapshot()
	if err != nil {
		return order
	}
	var slots []int
	var items []resurrectOrderItem
	for i, ref := range refs {
		idx, lookupErr := s.findBurial(&state, ref)
		if lookupErr != nil || idx < 0 {
			continue
		}
		b := &state.Burials[idx]
		if !b.IsFile() {
			continue
		}
		slots = append(slots, i)
		items = append(items, resurrectOrderItem{
			origIdx: i,
			depth:   restorePathDepth(b.Path),
			isDir:   b.IsDir,
			id:      b.ID,
		})
	}
	slices.SortStableFunc(items, compareResurrectOrder)
	for pos, slot := range slots {
		order[slot] = items[pos].origIdx
	}
	return order
}

func compareResurrectOrder(a, b resurrectOrderItem) int {
	if c := cmp.Compare(a.depth, b.depth); c != 0 {
		return c
	}
	if a.isDir != b.isDir {
		if a.isDir {
			return -1
		}
		return 1
	}
	return cmp.Compare(a.id, b.id)
}

func restorePathDepth(path string) int {
	clean := filepath.ToSlash(filepath.Clean(path))
	trimmed := strings.Trim(clean, "/")
	if trimmed == "" {
		return 0
	}
	return strings.Count(trimmed, "/") + 1
}

// resurrectRef owns one graveyard lock. A returned error is batch-level (except
// committed audit warnings); a refusal carried in GraveResult.Error is per-ref.
func (s *Service) resurrectRef(ref string) (result GraveResult, err error) {
	result = GraveResult{Ref: ref}
	err = s.withGraveyardLock(func() error {
		var opErr error
		result, opErr = s.resurrectLocked(ref)
		return opErr
	})
	if runtime.GOOS != "windows" && err == nil && result.Err != nil {
		s.diagnoseRestoreParent(&result)
	}
	return result, err
}

func (s *Service) resurrectLocked(ref string) (GraveResult, error) {
	result := GraveResult{Ref: ref}
	state, err := s.Store.Read()
	if err != nil {
		return result, err
	}
	b, pending, lookupErr := s.findResurrection(state, ref)
	result.Burial = b
	if lookupErr != nil {
		result.Error, result.Err = lookupErr.Error(), lookupErr
		return result, nil
	}
	if pending != nil && pending.Status == "pending" {
		return s.restorePendingDirectory(result, *pending, state)
	}
	if pending != nil {
		r, err := s.recoverRestoreIntent(*pending)
		if r.Committed {
			result.Action, result.Burial, result.Path = ActionResurrected, pending.Burial, r.Path
		}
		result.Warning = errorText(r.Warning)
		return result, err
	}
	idx := state.BurialIndex(b.ID)
	err = s.resurrectBurial(&result, state.Burials[idx], state)
	return result, err
}

// Existing intents are reconciled before a new move. Recovery transaction errors
// abort; verification, manifest preparation and filesystem refusals stay here.
func (s *Service) resurrectBurial(result *GraveResult, b Burial, state State) error {
	if b.Kind == KindDockerVolume {
		return s.resurrectDockerVolume(result, b)
	}
	if b.Kind == KindContainer {
		return s.resurrectContainer(result, b)
	}
	if b.IsExternal() {
		return s.resurrectExternal(result, b)
	}
	if b.PurgeIntent != nil {
		result.Error = fmt.Sprintf("#%d: purge is in progress; retry obit purge %d", b.ID, b.ID)
		return nil
	}
	done, err := s.recoverRecordedResurrection(result, b, state)
	if done || err != nil {
		return err
	}
	if _, err := s.verifyGrave(b); err != nil {
		if errors.Is(err, ErrNotFound) {
			err = fmt.Errorf("#%d: its grave %s is empty (removed outside Obituary)", b.ID, b.Grave)
		}
		result.Error = err.Error()
		return nil
	}
	if err := requireAuditSpace(&state); err != nil {
		return err
	}
	if err := s.Store.Context().Err(); err != nil {
		return err
	}
	return s.restoreBurial(result, b, state)
}

// done also covers a blocked ready intent: its warning must not trigger a new
// move. Only a recovery transaction error escapes to the batch controller.
func (s *Service) recoverRecordedResurrection(result *GraveResult, b Burial, state State) (done bool, err error) {
	manifest := filepath.Dir(b.Grave) + ".json"
	if _, statErr := os.Lstat(manifest); statErr != nil {
		return false, nil
	}
	p := s.inspectManifest(s.graveyardRoot(b.Path), manifest, state)
	if p.restore == nil {
		return false, nil
	}
	if p.Status == "unverifiable" {
		result.Error = p.Error
		return true, nil
	}
	tx := s.WithContext(context.WithoutCancel(s.Store.Context()))
	if p.Status == "resurrected" {
		result.Action, result.Burial, result.Path = ActionResurrected, &b, p.Path
	}
	r, err := tx.recoverRestoreIntent(p)
	result.Warning = errorText(r.Warning)
	if err != nil {
		return true, err
	}
	if !r.Committed && r.Warning != nil {
		result.Action, result.Burial, result.Error = ActionBlocked, &b, r.Warning.Error()
	}
	return r.Committed || r.Warning != nil, nil
}

// The move was never committed. Returning it to its original name leaves every lifespan intact.
func (s *Service) restorePendingDirectory(result GraveResult, p PendingGrave, state State) (GraveResult, error) {
	b := *p.Burial
	fail := func(err error) (GraveResult, error) {
		result.Error = fmt.Sprintf("directory retained at %s; cannot restore to %s: %v. Resolve the conflict at the original path and retry obit resurrect %d", b.Grave, b.Path, err, b.ID)
		return result, nil
	}
	if i := state.Index(b.ID); i >= 0 && (state.Items[i].Identity == nil || *state.Items[i].Identity != *b.Identity) {
		return fail(ErrUnsafe)
	}
	if _, err := s.verifyGrave(*p.Burial); err != nil {
		return fail(err)
	}
	chain, err := s.prepareRestoreParent(b, b.Path)
	if err != nil {
		return fail(err)
	}
	defer chain.Close()
	if err = s.checkResurrectionTarget(b.Path, chain.RestoreParent); err == nil {
		result.Path, err = s.FS.MovePinnedInto(b.Grave, *b.Identity, chain.RestoreParent, filepath.Base(b.Path))
	}
	if err != nil {
		result.Warning = errorText(chain.Rollback())
		refused, _ := fail(err)
		return refused, s.retainRestoreMismatch(b, err)
	}
	if result.Path == "" {
		result.Path = b.Path
	}
	result.Action = ActionResurrected
	result.Warning = errorText(s.discardEmptyGrave(p.Manifest, b))
	return result, nil
}
