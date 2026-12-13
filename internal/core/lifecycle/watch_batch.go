package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

const (
	WatchBatchCommitSize = 64
	WatchBatchLockBudget = 40 * time.Millisecond
)

// watchBatchLockBudget lets tests exercise the same cutoff without a real delay.
var watchBatchLockBudget = WatchBatchLockBudget

type WatchBatchOpKind uint8

const (
	WatchOpAdd WatchBatchOpKind = iota + 1
	WatchOpRefresh
	WatchOpWithdraw
)

type WatchBatchOp struct {
	Kind           WatchBatchOpKind
	Path           string
	RealPath       string
	RelPath        string
	Identity       Identity
	IsDir          bool
	EmptyDir       bool
	EmptySince     time.Time
	Snapshot       WatchSnapshot
	OwnerRoot      string
	WithdrawReason string
}

type WatchBatchError struct {
	Path string
	Op   WatchBatchOpKind
	Err  error
}

type WatchBatchResult struct {
	Added          int
	Refreshed      int
	Withdrawn      int
	Skipped        int
	ActiveCount    int
	HasActiveCount bool
	CapTruncated   int
	Stale          bool
	Errors         []WatchBatchError
}

type WatchPrepareResult struct {
	Ops          []WatchBatchOp
	Skipped      int
	CapTruncated int
	Stale        bool
	Errors       []WatchBatchError

	existing          map[Identity]Item
	exempts           map[watchBatchExemptKey]bool
	autoExempts       []AutoExemption
	baseline          State
	root              string
	activePolicyCount int
	nestedPolicies    []resolvedNestedPolicy
}

// PrepareWatchBatch observes children outside store.lock. Unchanged existing
// entries produce no operation, so their steady-state scan never takes the lock.
func (s *Service) PrepareWatchBatch(ctx context.Context, policy WatchPolicy, targets []string, onProgress func(done int)) (WatchPrepareResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return WatchPrepareResult{}, err
	}
	runSvc := s.WithContext(ctx)
	baseline, err := runSvc.Store.ReadCommittedHot()
	if err != nil {
		return WatchPrepareResult{}, err
	}
	res, err := prepareWatchBaseline(runSvc, policy, baseline)
	if err != nil || res.Stale {
		return res, err
	}
	return prepareWatchTargets(runSvc, policy, targets, res, onProgress)
}

func prepareWatchBaseline(s *Service, policy WatchPolicy, baseline State) (WatchPrepareResult, error) {
	if !watchBatchPolicyApproved(policy, baseline.Watches) {
		return WatchPrepareResult{Stale: true}, nil
	}
	watchRoot, err := s.WatchPath(policy)
	if err != nil {
		return WatchPrepareResult{}, err
	}
	nested, err := s.resolveNestedWatchPolicies(baseline.Watches, policy, watchRoot)
	if err != nil {
		return WatchPrepareResult{}, err
	}
	res := WatchPrepareResult{
		Ops:               make([]WatchBatchOp, 0, len(baseline.Items)),
		existing:          watchBatchItems(baseline.Items),
		exempts:           watchBatchExempts(baseline, policy.ID),
		autoExempts:       baseline.AutoExemptions,
		baseline:          baseline,
		root:              watchRoot,
		activePolicyCount: countActivePolicyItems(baseline.Items, policy.ID),
		nestedPolicies:    nested,
	}
	return res, nil
}

func prepareWatchTargets(s *Service, policy WatchPolicy, targets []string, res WatchPrepareResult, onProgress func(done int)) (WatchPrepareResult, error) {
	pending := make([]watchBatchAdd, 0)
	for i, target := range targets {
		if err := s.Store.Context().Err(); err != nil {
			return res, err
		}
		if add, ok, err := prepareWatchTarget(s, policy, target, &res); err != nil {
			return res, err
		} else if add != nil {
			pending = append(pending, *add)
		} else if ok {
			res.Skipped++
		}
		if onProgress != nil {
			onProgress(i + 1)
		}
	}
	res.Errors = append(res.Errors, prepareWatchOwners(s, s.Store.Context(), policy, pending)...)
	appendWatchOwnerOps(policy, pending, &res)
	return res, nil
}

type watchBatchAdd struct {
	op    WatchBatchOp
	c     candidate
	valid bool
}

func countBatchWithdraws(ops []WatchBatchOp) int {
	count := 0
	for _, op := range ops {
		if op.Kind == WatchOpWithdraw {
			count++
		}
	}
	return count
}

func prepareWatchTarget(s *Service, p WatchPolicy, target string, res *WatchPrepareResult) (*watchBatchAdd, bool, error) {
	if skip, err := prepareWatchName(s, p, target, res); skip || err != nil {
		return nil, skip, err
	}
	c, err := s.inspectContext(s.Store.Context(), target, false)
	if err == nil {
		err = c.identity.RequirePersistent()
	}
	if watchBatchContextError(s.Store.Context(), err) {
		return nil, false, errors.Join(err, s.Store.Context().Err())
	}
	if err != nil {
		res.addError(target, 0, err)
		return nil, false, nil
	}
	if p.IsRecursive() && c.isDir && !p.EffectiveCleanEmptyDirs() {
		res.addError(target, 0, &RefusedError{Path: target, Reason: WatchRecursiveFilesOnlyReason})
		return nil, true, nil
	}
	real, rel, err := prepareWatchPath(s, p, res.root, c, res.nestedPolicies)
	if err != nil {
		res.addError(target, 0, err)
		return nil, false, nil
	}
	op := WatchBatchOp{Kind: WatchOpAdd, Path: c.path, RealPath: real, RelPath: rel, Identity: c.identity, IsDir: c.isDir}
	if p.EffectiveCleanEmptyDirs() && c.isDir {
		if s.prepareWatchEmptyDir(p, &op, res) {
			return nil, false, nil
		}
	}
	if s.prepareWatchFilter(p, op, res) {
		return nil, false, nil
	}
	if res.exempts[watchBatchExemptKey{c.identity.Serial, c.identity.FileID}] {
		return nil, true, nil
	}
	if it, ok := res.existing[op.Identity.Normalized()]; ok {
		if it.Source != "watch" || it.WatchID != p.ID {
			return nil, true, nil
		}
		return prepareWatchRefresh(s, p, it, *c, op, res)
	}
	add, err := prepareWatchNew(s, p, c, op, res)
	if err != nil || add == nil {
		return add, false, err
	}
	return add, false, nil
}

func prepareWatchName(s *Service, p WatchPolicy, target string, res *WatchPrepareResult) (bool, error) {
	base := filepath.Base(target)
	var reason string
	switch {
	case pathutil.IsExplorerMetadata(base):
		reason = "Explorer label infrastructure is never registered automatically"
	case guard.IsSystemMetadata(base):
		reason = "system metadata is never registered automatically"
	case s.isDesktopWatch(p) && guard.IsDesktopShortcut(base):
		reason = "desktop shortcut is protected by default"
	}
	if reason != "" {
		res.addError(target, 0, &RefusedError{Path: target, Reason: reason})
		return true, nil
	}
	if watchDownload(target) {
		return true, nil
	}
	if insideGitMetadata(target) {
		res.addError(target, 0, &RefusedError{Path: target, Reason: "Git metadata is never registered automatically"})
		return true, nil
	}
	return false, nil
}

func prepareWatchPath(s *Service, p WatchPolicy, root string, c *candidate, nested []resolvedNestedPolicy) (string, string, error) {
	real, err := s.FS.RealPath(c.path)
	if err != nil {
		return "", "", err
	}
	const notChild = "not a top-level child of the watched folder"
	rel, ancestors, err := s.walkWatchAncestors(p, root, c.path, real, notChild)
	if err != nil {
		return "", "", err
	}
	if err := s.checkWatchAncestors(p, real, ancestors, notChild); err != nil {
		return "", "", err
	}
	if err := s.checkWatchExclusions(p, c.path, c.identity); err != nil {
		return "", "", err
	}
	if err := matchNestedWatchPolicy(nested, real); err != nil {
		return "", "", err
	}
	return real, rel, nil
}

func (s *Service) prepareWatchEmptyDir(p WatchPolicy, op *WatchBatchOp, res *WatchPrepareResult) bool {
	if _, err := s.checkCleanableEmptyDir(&res.baseline, p, res.root, op.RealPath, op.RelPath, op.Identity, res.nestedPolicies); err != nil {
		var refused *RefusedError
		if errors.As(err, &refused) {
			if it, ok := res.existing[op.Identity.Normalized()]; ok && it.Source == "watch" && it.WatchID == p.ID {
				res.Ops = append(res.Ops, WatchBatchOp{Kind: WatchOpWithdraw, Path: op.Path, Identity: op.Identity, WithdrawReason: refused.Reason})
				return true
			}
		}
		res.addError(op.Path, 0, err)
		return true
	}
	op.EmptyDir = true
	op.EmptySince = s.now()
	return false
}

func (s *Service) prepareWatchFilter(p WatchPolicy, op WatchBatchOp, res *WatchPrepareResult) bool {
	err := s.checkWatchFilter(p, op.RealPath, op.RelPath, op.Identity, op.IsDir)
	if err == nil {
		return false
	}
	var refused *RefusedError
	if errors.As(err, &refused) {
		if it, ok := res.existing[op.Identity.Normalized()]; ok && it.Source == "watch" && it.WatchID == p.ID {
			res.Ops = append(res.Ops, WatchBatchOp{Kind: WatchOpWithdraw, Path: op.Path, Identity: op.Identity, WithdrawReason: refused.Reason})
			return true
		}
	}
	res.addError(op.Path, 0, err)
	return true
}

func prepareWatchNew(s *Service, p WatchPolicy, c *candidate, op WatchBatchOp, res *WatchPrepareResult) (*watchBatchAdd, error) {
	if !c.isDir && len(res.autoExempts) > 0 {
		exempt, err := s.AutomaticExempt(&State{AutoExemptions: res.autoExempts}, op.Path, op.Identity)
		if err != nil {
			res.addError(op.Path, WatchOpAdd, err)
			return nil, nil
		}
		if exempt {
			res.addError(op.Path, WatchOpAdd, &RefusedError{Path: op.Path, Reason: "kept by resurrect or spare until its next write"})
			return nil, nil
		}
	}
	var snap WatchSnapshot
	var err error
	if op.EmptyDir {
		snap, err = observeEmptyDirChild(s, c)
	} else {
		snap, err = observeWatchChild(s, c, p.Age)
	}
	if err != nil {
		res.addError(op.Path, WatchOpAdd, err)
		return nil, nil
	}
	if reason := watchFilterSkipReason(p, op.RelPath, snap.Size, c.isDir); reason != "" {
		res.addError(op.Path, WatchOpAdd, &RefusedError{Path: op.RealPath, Reason: reason})
		return nil, nil
	}
	op.Snapshot = snap
	return &watchBatchAdd{op: op, c: *c, valid: true}, nil
}

func appendWatchOwnerOps(p WatchPolicy, pending []watchBatchAdd, res *WatchPrepareResult) {
	added := 0
	for i := range pending {
		if !pending[i].valid {
			continue
		}
		if prepareWatchRecursiveCap(p, res, added) {
			continue
		}
		res.Ops = append(res.Ops, pending[i].op)
		added++
	}
}

func prepareWatchRecursiveCap(p WatchPolicy, res *WatchPrepareResult, pendingAdds int) bool {
	projected := max(0, res.activePolicyCount-countBatchWithdraws(res.Ops)) + pendingAdds
	if !p.IsRecursive() || projected < p.EffectiveMaxItems() {
		return false
	}
	res.CapTruncated++
	res.Skipped++
	return true
}

func prepareWatchRefresh(s *Service, p WatchPolicy, it Item, c candidate, op WatchBatchOp, res *WatchPrepareResult) (*watchBatchAdd, bool, error) {
	age := p.Age
	if it.Watch != nil {
		age = it.Watch.Age
	}
	var snap WatchSnapshot
	var err error
	if op.EmptyDir || isEmptyDirWatchItem(it) {
		snap, err = observeEmptyDirChild(s, &c)
	} else {
		snap, err = observeWatchChild(s, &c, age)
	}
	if err != nil {
		res.addError(op.Path, WatchOpRefresh, err)
		return nil, false, nil
	}
	sim := it
	if err := updateWatchTiming(&sim, p, snap, s.now()); err != nil {
		res.addError(op.Path, WatchOpRefresh, err)
		return nil, false, nil
	}
	resetPOSIXWatchRetry(&sim)
	if sim.Rev == it.Rev {
		return nil, true, nil
	}
	op.Kind, op.Snapshot = WatchOpRefresh, snap
	res.Ops = append(res.Ops, op)
	return nil, false, nil
}

func observeWatchChild(s *Service, c *candidate, age string) (WatchSnapshot, error) {
	snap, release, err := s.observeWatchChild(c.path, c.identity, c.isDir, age)
	if release != nil {
		release()
	}
	return snap, err
}

func observeEmptyDirChild(s *Service, c *candidate) (WatchSnapshot, error) {
	snap, release, err := s.observeEmptyDirWatch(c.path, c.identity)
	if release != nil {
		release()
	}
	return snap, err
}

func watchBatchContextError(ctx context.Context, err error) bool {
	return ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

func prepareWatchOwners(s *Service, ctx context.Context, p WatchPolicy, pending []watchBatchAdd) []WatchBatchError {
	if len(pending) == 0 {
		return nil
	}
	paths := make([]string, len(pending))
	for i := range pending {
		paths[i] = pending[i].c.path
	}
	ownerSvc := s
	if s.OwnerBatch == nil && s.PrepareOwners != nil {
		copied := *s
		copied.OwnerBatch = s.PrepareOwners(ctx, paths, nil)
		ownerSvc = &copied
	}
	owners := queryWatchOwners(ownerSvc, ctx, paths)
	var errs []WatchBatchError
	for i := range pending {
		errs = appendWatchOwner(errs, ownerSvc, p, &pending[i], owners[i])
	}
	return errs
}

func queryWatchOwners(s *Service, ctx context.Context, paths []string) []Ownership {
	if s.OwnerBatch == nil && s.Owner == nil {
		return make([]Ownership, len(paths))
	}
	owners := make([]Ownership, len(paths))
	if s.OwnerBatch != nil {
		got := s.OwnerBatch(ctx, paths)
		copied := copy(owners, got)
		for i := copied; i < len(owners); i++ {
			owners[i].Err = fmt.Errorf("owner batch returned %d answers for %d paths", len(got), len(paths))
		}
		return owners
	}
	for i, path := range paths {
		owners[i].Root, owners[i].Tracked, owners[i].Err = s.Owner(path)
	}
	return owners
}

func appendWatchOwner(errs []WatchBatchError, s *Service, p WatchPolicy, add *watchBatchAdd, owner Ownership) []WatchBatchError {
	if err := checkWatchOwner(s, p, add, owner); err != nil {
		add.valid = false
		return append(errs, watchBatchError(add.op, err))
	}
	add.op.OwnerRoot = owner.Root
	return errs
}

func checkWatchOwner(s *Service, p WatchPolicy, add *watchBatchAdd, owner Ownership) error {
	if s.OwnerBatch == nil && s.Owner == nil {
		return fmt.Errorf("folder policies require Git ownership checks")
	}
	switch {
	case owner.Err != nil:
		return owner.Err
	case owner.Tracked:
		return &RefusedError{Path: add.op.Path, Reason: "Git tracks it or something inside it"}
	case !samePath(owner.Root, p.Project):
		return &RefusedError{Path: add.op.Path, Reason: "the folder's Git ownership changed; set its policy again"}
	case owner.Root != "" && s.Recheck != nil:
		return s.Recheck(owner.Root, add.c.path, add.c.isDir)
	default:
		return nil
	}
}

// SelectWatchOwnerEligible returns up to limit candidate paths in input order
// that are not deterministically rejected by Git ownership checks, and reports
// whether at least one additional eligible candidate was truncated.
func (s *Service) SelectWatchOwnerEligible(ctx context.Context, p WatchPolicy, paths []string, limit int) ([]string, bool) {
	if len(paths) <= limit {
		return paths, false
	}
	if s.OwnerBatch == nil && s.PrepareOwners == nil && s.Owner == nil {
		return paths[:limit], true
	}
	if s.OwnerBatch != nil || s.PrepareOwners != nil {
		return selectWatchOwnerEligibleBatch(s, ctx, p, paths, limit)
	}
	return selectWatchOwnerEligibleSingle(s, ctx, p, paths, limit)
}

func selectWatchOwnerEligibleBatch(s *Service, ctx context.Context, p WatchPolicy, paths []string, limit int) ([]string, bool) {
	ownerSvc := s
	if s.OwnerBatch == nil && s.PrepareOwners != nil {
		copied := *s
		copied.OwnerBatch = s.PrepareOwners(ctx, paths, nil)
		ownerSvc = &copied
	}
	owners := queryWatchOwners(ownerSvc, ctx, paths)
	selected := make([]string, 0, min(limit, len(paths)))
	for i, path := range paths {
		if watchOwnerRejected(ownerSvc, p, path, owners[i]) {
			continue
		}
		if len(selected) < limit {
			selected = append(selected, path)
			continue
		}
		return selected, true
	}
	return selected, false
}

func selectWatchOwnerEligibleSingle(s *Service, ctx context.Context, p WatchPolicy, paths []string, limit int) ([]string, bool) {
	selected := make([]string, 0, min(limit, len(paths)))
	for _, path := range paths {
		if ctx != nil && ctx.Err() != nil {
			return selected, false
		}
		root, tracked, err := s.Owner(path)
		if watchOwnerRejected(s, p, path, Ownership{Root: root, Tracked: tracked, Err: err}) {
			continue
		}
		if len(selected) < limit {
			selected = append(selected, path)
			continue
		}
		return selected, true
	}
	return selected, false
}

func watchOwnerRejected(s *Service, p WatchPolicy, path string, owner Ownership) bool {
	if owner.Err != nil {
		return false
	}
	if owner.Tracked || !samePath(owner.Root, p.Project) {
		return true
	}
	if owner.Root != "" && s.Recheck != nil {
		isDir := false
		if info, err := os.Lstat(path); err == nil {
			isDir = info.IsDir()
		}
		var refused *RefusedError
		if errors.As(s.Recheck(owner.Root, path, isDir), &refused) {
			return true
		}
	}
	return false
}

func countActivePolicyItems(items []Item, policyID int64) int {
	count := 0
	for _, it := range items {
		if it.Source == ledger.SourceWatch && it.WatchID == policyID {
			count++
		}
	}
	return count
}

func (r *WatchPrepareResult) addError(path string, kind WatchBatchOpKind, err error) {
	r.Errors = append(r.Errors, watchBatchError(WatchBatchOp{Path: path, Kind: kind}, err))
}

func watchBatchError(op WatchBatchOp, err error) WatchBatchError {
	return WatchBatchError{Path: op.Path, Op: op.Kind, Err: err}
}

func watchBatchPolicyApproved(want WatchPolicy, policies []WatchPolicy) bool {
	idx := slices.IndexFunc(policies, func(p WatchPolicy) bool { return p.ID == want.ID && p.Rev == want.Rev })
	return idx >= 0 && policies[idx].Consent == ConsentApproved
}

func watchBatchItems(items []Item) map[Identity]Item {
	out := make(map[Identity]Item, len(items))
	for _, it := range items {
		if !it.IsExternal() && it.Identity != nil {
			out[it.Identity.Normalized()] = it
		}
	}
	return out
}

type watchBatchExemptKey struct {
	serial uint64
	fileID string
}

func watchBatchExempts(st State, policyID int64) map[watchBatchExemptKey]bool {
	out := make(map[watchBatchExemptKey]bool)
	for _, e := range st.WatchExemptions {
		if e.WatchID == policyID {
			out[watchBatchExemptKey{e.Identity.Serial, e.Identity.FileID}] = true
		}
	}
	return out
}

// PrepareWithdrawOp resolves an ignored directory without taking store.lock.
func (s *Service) PrepareWithdrawOp(policy WatchPolicy, path, reason string) (WatchBatchOp, bool, error) {
	id, err := s.FS.Identify(path)
	if errors.Is(err, ErrNotFound) {
		return WatchBatchOp{}, false, nil
	}
	if err != nil {
		return WatchBatchOp{}, false, err
	}
	return WatchBatchOp{Kind: WatchOpWithdraw, Path: path, Identity: id, WithdrawReason: reason}, true, nil
}

// RegisterWatchBatch commits prepared observations in short atomic chunks.
// Audit events are recorded only after each store.lock has been released.
func (s *Service) RegisterWatchBatch(policy WatchPolicy, ops []WatchBatchOp, onChunk func(done int)) (WatchBatchResult, error) {
	var res WatchBatchResult
	done := 0
	for len(ops) > 0 && !res.Stale {
		if err := s.Store.Context().Err(); err != nil {
			return res, err
		}
		n, events, err := s.registerWatchChunk(policy, ops, &res)
		if err != nil && !errors.Is(err, errWatchUnchanged) {
			return res, err
		}
		if err := s.Store.RecordCommitted(events...); err != nil {
			return res, err
		}
		if res.Stale {
			break
		}
		ops = ops[n:]
		done += n
		if onChunk != nil && n > 0 {
			onChunk(done)
		}
		if len(ops) > 0 {
			runtime.Gosched()
		}
	}
	if res.Added+res.Refreshed+res.Withdrawn > 0 {
		st, err := s.Store.ReadHot()
		if err != nil {
			return res, err
		}
		res.ActiveCount = countActivePolicyItems(st.Items, policy.ID)
		res.HasActiveCount = true
	}
	return res, nil
}

func (s *Service) registerWatchChunk(policy WatchPolicy, ops []WatchBatchOp, res *WatchBatchResult) (int, []Event, error) {
	n := min(len(ops), WatchBatchCommitSize)
	var processed int
	var events []Event
	var mutated bool
	var chunkActive int
	var chunk WatchBatchResult
	err := s.Store.UpdateHot(func(st *State) error {
		chunk = WatchBatchResult{}
		idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == policy.ID && p.Rev == policy.Rev })
		if idx < 0 || st.Watches[idx].Consent != ConsentApproved {
			chunk.Stale = true
			return errWatchUnchanged
		}
		p := st.Watches[idx]
		watchRoot, err := s.WatchPath(p)
		if err != nil {
			return err
		}
		batch := newWatchBatchState(s, st, p, watchRoot)
		processed, events, mutated = batch.runChunk(s, ops[:n], &chunk)
		if !mutated {
			return errWatchUnchanged
		}
		batch.compact()
		chunkActive = batch.activePolicyCount
		return nil
	})
	if err == nil {
		mergeWatchBatchChunk(res, chunk)
		res.ActiveCount = chunkActive
		res.HasActiveCount = true
	} else if errors.Is(err, errWatchUnchanged) {
		mergeWatchBatchChunk(res, chunk)
	}
	return processed, events, err
}

func mergeWatchBatchChunk(dst *WatchBatchResult, chunk WatchBatchResult) {
	dst.Added += chunk.Added
	dst.Refreshed += chunk.Refreshed
	dst.Withdrawn += chunk.Withdrawn
	dst.Skipped += chunk.Skipped
	dst.CapTruncated += chunk.CapTruncated
	dst.Stale = dst.Stale || chunk.Stale
	dst.Errors = append(dst.Errors, chunk.Errors...)
}

type watchBatchState struct {
	policy             WatchPolicy
	st                 *State
	s                  *Service
	root               string
	started            time.Time
	activePolicyCount  int
	byID               map[Identity]int
	byPath             map[string][]int
	exempts            map[watchBatchExemptKey]bool
	potentialConflicts []int
	deleted            map[int64]bool
	roots              []resolvedGraveyardRoot
	rootsLoaded        bool
	nested             []resolvedNestedPolicy
	nestedLoaded       bool
	nestedErr          error
	mutated            []Event
	changed            bool
}

func (b *watchBatchState) runChunk(s *Service, ops []WatchBatchOp, res *WatchBatchResult) (int, []Event, bool) {
	var events []Event
	for processed, op := range ops {
		if processed > 0 && processed%8 == 0 && time.Since(b.started) >= watchBatchLockBudget {
			return processed, events, b.changed
		}
		if err := b.apply(s, op, res); err != nil {
			res.Errors = append(res.Errors, watchBatchError(op, err))
		}
		events = append(events, b.mutated...)
		b.mutated = nil
	}
	return len(ops), events, b.changed
}

func newWatchBatchState(s *Service, st *State, p WatchPolicy, root string) *watchBatchState {
	b := &watchBatchState{
		s: s, st: st, policy: p, root: root, started: time.Now(),
		activePolicyCount: countActivePolicyItems(st.Items, p.ID),
		byID:              make(map[Identity]int, len(st.Items)), byPath: make(map[string][]int, len(st.Items)),
		exempts: watchBatchExempts(*st, p.ID), deleted: make(map[int64]bool),
	}
	for i, it := range st.Items {
		if it.IsExternal() {
			continue
		}
		if it.Identity != nil {
			b.byID[it.Identity.Normalized()] = i
		}
		key := strings.ToLower(filepath.Clean(it.Path))
		b.byPath[key] = append(b.byPath[key], i)
		if it.IsDir || it.Source != "watch" || it.WatchID != p.ID || !completeRegistrationIdentity(it.Identity) || strings.Contains(it.Path, "~") {
			b.potentialConflicts = append(b.potentialConflicts, i)
		}
	}
	return b
}

func (b *watchBatchState) apply(s *Service, op WatchBatchOp, res *WatchBatchResult) error {
	switch op.Kind {
	case WatchOpWithdraw:
		return b.withdraw(s, op, res)
	case WatchOpRefresh:
		if b.exempts[watchBatchExemptKey{op.Identity.Serial, op.Identity.FileID}] {
			res.Skipped++
			return nil
		}
		return b.refresh(s, op, res)
	case WatchOpAdd:
		if b.exempts[watchBatchExemptKey{op.Identity.Serial, op.Identity.FileID}] {
			res.Skipped++
			return nil
		}
		return b.add(s, op, res)
	default:
		return fmt.Errorf("unknown watch batch operation %d", op.Kind)
	}
}

func (b *watchBatchState) withdraw(s *Service, op WatchBatchOp, res *WatchBatchResult) error {
	idx, ok := b.lookup(op.Identity)
	if !ok || b.deleted[b.st.Items[idx].ID] {
		res.Skipped++
		return nil
	}
	it := b.st.Items[idx]
	if it.Source != "watch" || it.WatchID != b.policy.ID {
		res.Skipped++
		return nil
	}
	dropWatchBurial(b.st, it.ID)
	dropQuotaProposal(b.st, it.ID, it.Identity)
	b.deleted[it.ID] = true
	b.activePolicyCount--
	b.changed = true
	detail := op.WithdrawReason
	if detail != WatchEmptyDirRepopulatedReason && !strings.HasPrefix(detail, "folder policy filter: ") {
		detail = "folder policy filter: " + detail
	}
	b.mutated = append(b.mutated, Event{Time: s.now(), Action: ActionCanceled, ID: it.ID, Path: op.Path, Detail: detail})
	res.Withdrawn++
	return nil
}

func (b *watchBatchState) refresh(s *Service, op WatchBatchOp, res *WatchBatchResult) error {
	idx, ok := b.lookup(op.Identity)
	if !ok || b.deleted[b.st.Items[idx].ID] {
		res.Skipped++
		return nil
	}
	it := &b.st.Items[idx]
	if it.Source != "watch" || it.WatchID != b.policy.ID {
		res.Skipped++
		return nil
	}
	rev := it.Rev
	if err := updateWatchTiming(it, b.policy, op.Snapshot, s.now()); err != nil {
		return err
	}
	resetPOSIXWatchRetry(it)
	if it.Rev == rev {
		res.Skipped++
		return nil
	}
	dropWatchBurial(b.st, it.ID)
	b.changed = true
	res.Refreshed++
	return nil
}

func (b *watchBatchState) add(s *Service, op WatchBatchOp, res *WatchBatchResult) error {
	idx, exists := b.lookup(op.Identity)
	if exists && !b.deleted[b.st.Items[idx].ID] {
		op.Kind = WatchOpRefresh
		return b.refresh(s, op, res)
	}
	if b.policy.IsRecursive() {
		if op.IsDir && (!b.policy.EffectiveCleanEmptyDirs() || !op.EmptyDir) {
			return &RefusedError{Path: op.Path, Reason: WatchRecursiveFilesOnlyReason}
		}
		if b.activePolicyCount >= b.policy.EffectiveMaxItems() {
			res.CapTruncated++
			return nil
		}
	}
	got, err := s.FS.Identify(op.Path)
	if err != nil {
		return err
	}
	if got != op.Identity {
		return ErrUnsafe
	}
	c := &candidate{path: op.Path, identity: op.Identity, isDir: op.IsDir}
	real, err := s.FS.RealPath(op.Path)
	if err != nil {
		return err
	}
	if err := b.checkNestedPolicy(real); err != nil {
		return err
	}
	if b.policy.EffectiveCleanEmptyDirs() && op.IsDir {
		if _, err := s.checkCleanableEmptyDir(b.activeState(), b.policy, b.root, real, op.RelPath, op.Identity, b.nested); err != nil {
			return err
		}
	}
	if err := b.checkAdd(s, op, c); err != nil {
		return err
	}
	id := op.Identity
	item := Item{ID: b.st.NextID, Path: op.Path, IsDir: op.IsDir, Identity: &id,
		CreatedAt: s.now(), Source: "watch", WatchID: b.policy.ID, Project: op.OwnerRoot}
	now := s.now()
	if op.EmptyDir {
		since := op.EmptySince
		if since.IsZero() || since.After(now) {
			since = now
		}
		item.Watch = &WatchTiming{Age: b.policy.Age, Lifespan: b.policy.Lifespan, StableSince: now, Snapshot: op.Snapshot, EmptyDir: true, EmptySince: since}
	}
	if err := updateWatchTiming(&item, b.policy, op.Snapshot, now); err != nil {
		return err
	}
	b.st.NextID++
	b.st.Items = append(b.st.Items, item)
	b.activePolicyCount++
	b.index(item)
	b.changed = true
	detail := "folder policy " + b.policy.Lifespan + " from " + b.policy.Age
	if op.EmptyDir {
		detail = "folder policy empty dir " + b.policy.Lifespan + " from empty-since"
	}
	b.mutated = append(b.mutated, Event{Time: now, Action: ActionAdded, ID: item.ID, Path: item.Path, Detail: detail})
	res.Added++
	return nil
}

func (b *watchBatchState) checkAdd(s *Service, op WatchBatchOp, c *candidate) error {
	st := b.st
	if op.IsDir {
		if err := s.checkWatchedFolders(st, op.Path, op.Identity, true); err != nil {
			return err
		}
		return s.checkWatchNew(b.activeState(), c, b.batchRoots())
	}
	exempt, err := s.AutomaticExempt(st, op.Path, op.Identity)
	if err != nil {
		return err
	}
	if exempt {
		return &RefusedError{Path: op.Path, Reason: "kept by resurrect or spare until its next write"}
	}
	if err := s.checkBuried(st, op.Path, &op.Identity, b.batchRoots()); err != nil {
		return err
	}
	return b.checkFileConflicts(s, c)
}

func (b *watchBatchState) activeState() *State {
	if len(b.deleted) == 0 {
		return b.st
	}
	view := *b.st
	view.Items = make([]Item, 0, len(b.st.Items)-len(b.deleted))
	for _, it := range b.st.Items {
		if !b.deleted[it.ID] {
			view.Items = append(view.Items, it)
		}
	}
	return &view
}

func (b *watchBatchState) batchRoots() []resolvedGraveyardRoot {
	if !b.rootsLoaded {
		b.roots = b.s.resolveGraveyardRoots(*b.st, b.root)
		b.rootsLoaded = true
	}
	return b.roots
}

func (b *watchBatchState) checkNestedPolicy(real string) error {
	if !b.policy.IsRecursive() {
		return nil
	}
	if !b.nestedLoaded {
		b.nested, b.nestedErr = b.s.resolveNestedWatchPolicies(b.st.Watches, b.policy, b.root)
		b.nestedLoaded = true
	}
	if b.nestedErr != nil {
		return b.nestedErr
	}
	return matchNestedWatchPolicy(b.nested, real)
}

func (b *watchBatchState) checkFileConflicts(s *Service, c *candidate) error {
	st := b.st
	scope := s.RegistrationScope(c.path, c.identity)
	defer scope.Close()
	key := strings.ToLower(filepath.Clean(c.path))
	for _, idx := range b.conflictIndices(st, key) {
		if err := checkBatchFileConflict(s, c, scope, st.Items[idx]); err != nil {
			return err
		}
	}
	return nil
}

func checkBatchFileConflict(s *Service, c *candidate, scope *RegistrationScope, it Item) error {
	if !scope.Related(it) {
		return nil
	}
	if err := scope.CheckIdentity(it); err != nil {
		return err
	}
	if it.Identity != nil && *it.Identity == c.identity {
		return lifespanConflict(c.path, it.ID)
	}
	path, skip, err := batchConflictPath(s, c, it)
	if err != nil || skip {
		return err
	}
	if overlapsPath(path, c.path) {
		return lifespanConflict(c.path, it.ID)
	}
	return nil
}

func batchConflictPath(s *Service, c *candidate, it Item) (string, bool, error) {
	if it.Identity == nil {
		return it.Path, false, nil
	}
	current, err := s.LocateKnown(it.Path, *it.Identity)
	if errors.Is(err, ErrNotFound) {
		return "", true, nil
	}
	if err != nil {
		if hlErr := s.checkNewLookupError(it, c, err); hlErr != nil {
			return "", false, hlErr
		}
		return "", true, nil
	}
	if samePath(it.Path, c.path) {
		return "", false, lifespanConflict(c.path, it.ID)
	}
	return current, false, nil
}

func (b *watchBatchState) conflictIndices(st *State, key string) []int {
	indices := make([]int, 0, len(b.potentialConflicts)+len(b.byPath[key]))
	for _, idx := range b.potentialConflicts {
		if !b.deleted[st.Items[idx].ID] {
			indices = append(indices, idx)
		}
	}
	for _, idx := range b.byPath[key] {
		if !b.deleted[st.Items[idx].ID] && !slices.Contains(indices, idx) {
			indices = append(indices, idx)
		}
	}
	return indices
}

func (b *watchBatchState) lookup(id Identity) (int, bool) {
	idx, ok := b.byID[id.Normalized()]
	return idx, ok
}

func (b *watchBatchState) index(it Item) {
	idx := len(b.st.Items) - 1
	b.byID[it.Identity.Normalized()] = idx
	key := strings.ToLower(filepath.Clean(it.Path))
	b.byPath[key] = append(b.byPath[key], idx)
	if it.IsDir {
		b.potentialConflicts = append(b.potentialConflicts, idx)
	}
}

func (b *watchBatchState) compact() {
	if len(b.deleted) == 0 {
		return
	}
	b.st.Items = slices.DeleteFunc(b.st.Items, func(it Item) bool { return b.deleted[it.ID] })
}

func resetPOSIXWatchRetry(it *Item) {
	if posixWatchFile(*it) && strings.HasPrefix(it.LastError, "excluding concurrent writers is unavailable;") {
		it.Attempts, it.NextAttempt, it.LastError = 0, time.Time{}, ""
		it.Rev++
	}
}
