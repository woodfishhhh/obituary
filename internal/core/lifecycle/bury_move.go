package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// An injected interruption leaves recovery entirely to persisted evidence.
func (s *Service) burialStep(step string) error {
	if s.afterBurialStep != nil {
		return s.afterBurialStep(step)
	}
	return nil
}

type preparedBurial struct {
	out              Outcome
	burial           Burial
	manifest         string
	moved            bool
	emptyDirEntombed bool // empty leaf directory verified and entombed inside the batch transaction
	retained         bool // an unverified directory stays quarantined with its manifest
	watch            *WatchSnapshot
	sourceParent     *os.Root
	owner            *ownershipBatch
}

func (s *Service) prepareBurial(out Outcome, reason string) *preparedBurial {
	p := &preparedBurial{out: out}
	if err := s.burialStep("reserved"); err != nil {
		p.out = ledgerOutcome(out, err)
		return p
	}
	now := s.now()
	path, longNames, err := s.FS.LongPath(out.Path)
	if err != nil {
		p.out = failedMove(out, err)
		return p
	}
	out.Path = path
	path, parents, err := s.captureParents(out.Path)
	if err != nil {
		p.out = failedMove(out, err)
		return p
	}
	out.Path = path
	grave, graveID, err := s.prepareGrave(out.Path, out.Item.ID, now)
	if err != nil {
		p.out = failedMove(out, err)
		return p
	}
	if err := s.burialStep("prepared"); err != nil {
		p.out = ledgerOutcome(out, err)
		return p
	}
	purgeAt := now.Add(s.retention())
	if out.Item.Source == "quota-decision" {
		purgeAt = now
	}
	b := Burial{ID: out.Item.ID, Path: out.Path, Grave: grave, GraveID: graveID,
		Parents: parents, LongNames: longNames,
		Identity: out.Item.Identity, IsDir: out.Item.IsDir, BuriedAt: now, PurgeAt: purgeAt,
		Reason: reason, Note: out.Item.Note, Source: out.Item.Source, Project: out.Item.Project, Session: out.Item.Session,
		WatchID: out.Item.WatchID, WatchRootID: out.watchRootID}
	if reason == ReasonBury {
		b.Operation = s.burialOperation
	}
	manifest := filepath.Dir(grave) + ".json"
	if err := writeManifest(manifest, b); err != nil {
		_ = os.Remove(manifest + ".tmp") // only this attempt's metadata
		p.out = failedMove(out, errors.Join(err, s.discardEmptyGrave(manifest, b)))
		return p
	}
	p.out, p.burial, p.manifest = out, b, manifest
	if err := s.burialStep("manifest"); err != nil {
		p.out = ledgerOutcome(out, err)
	}
	return p
}

// Caller owns store.lock and graveyard.lock. Complete all potentially slow
// validation, including child manifests and rules, before the final Git query.
func (s *Service) validatePrepared(st *State, p *preparedBurial, reason string) (string, error) {
	out, b := &p.out, &p.burial
	if err := requireAuditSpace(st); err != nil {
		return "", err
	}
	if _, err := s.burialRevision(st, out.Item, reason); err != nil {
		*out = ledgerOutcome(*out, err)
		return "", out.err
	}
	if s.approvedWatch != nil {
		s.approvedWatchItem = out.Item.ID
		if err := s.checkWatchBurialReview(st, *s.approvedWatch); err != nil {
			if isEmptyDirWatchItem(out.Item) && isRepopulatedEmptyDirError(err) {
				s.withdrawRepopulatedEmptyDir(st, out.Item, out.Path)
				out.Action, out.Detail = ActionCanceled, WatchEmptyDirRepopulatedReason
				return "", nil
			}
			*out = failedMove(*out, err)
			if errors.Is(err, ErrProposalChanged) {
				out.Action = ActionSkipped
			}
			return "", nil
		}
	}
	if st.BurialIndex(b.ID) >= 0 || st.ProposalIndex(b.ID) >= 0 {
		return "", fmt.Errorf("#%d is already in use", b.ID)
	}
	if err := s.validateBurialChildren(st, p, reason); err != nil {
		if errors.Is(err, errLifespanBudget) {
			return "", err
		}
		if isEmptyDirWatchItem(out.Item) && isRepopulatedEmptyDirError(err) {
			s.withdrawRepopulatedEmptyDir(st, out.Item, out.Path)
			out.Action, out.Detail = ActionCanceled, WatchEmptyDirRepopulatedReason
			return "", nil
		}
		*out = failedMove(*out, err)
		return "", nil
	}
	// Refuse an unrepresentable recovery record before a directory scan can
	// consume the guard budget. The guard still precedes every move.
	guardCtx, cancelGuard := context.WithTimeout(s.Store.Context(), sweepBatchWork)
	guardErr := s.Guard.CheckContext(guardCtx, out.Path, out.Item.Force)
	cancelGuard()
	if out.searched && errors.Is(guardErr, context.DeadlineExceeded) {
		// The full search finished before the lock; repeat only the checks
		// that need no walk. A repository found in time still refuses.
		guardErr = s.Guard.CheckContext(s.Store.Context(), out.Path, true)
	}
	if guardErr != nil {
		*out = failedMove(*out, guardErr)
		return "", nil
	}
	if reason == ReasonExpired && automatic(out.Item) || s.approvedWatch != nil {
		real, action, detail := s.recheckAutomaticRules(out.Item, out.Path)
		if action != "" {
			out.Action, out.Detail = action, detail
		}
		return real, nil
	}
	return "", nil
}

func (s *Service) validateBurialChildren(st *State, p *preparedBurial, reason string) error {
	out, b := &p.out, &p.burial
	children, err := s.commitChildLifespans(st, *out, reason)
	if err != nil {
		return err
	}
	hadChildren := len(b.Children) > 0
	setBurialChildren(b, children)
	if hadChildren || len(children) > 0 {
		// Publish this transaction's children before moving their parent.
		if err := writeManifest(p.manifest, *b); err != nil {
			return err
		}
	}
	return nil
}

// guardWalkBudget bounds the search for a .git repository inside an expired
// folder before its burial takes store.lock. Under the lock the search gets
// only sweepBatchWork, which a folder of thousands of entries never fits; an
// unfinished search is a refusal, never a pass.
const guardWalkBudget = 30 * time.Second

func setBurialChildren(b *Burial, children []Item) {
	b.Children, b.Contains = nil, nil
	for _, child := range children {
		b.Children = append(b.Children, BuriedChild{ID: child.ID, Identity: child.Identity, WatchID: child.WatchID})
		b.Contains = append(b.Contains, child.ID)
	}
}

func (s *Service) movePrepared(st *State, p *preparedBurial, reason string) error {
	out := &p.out
	real, err := s.validatePrepared(st, p, reason)
	if err != nil || out.Action != "" {
		return err
	}
	release, err := s.holdWatchForMove(st, out.Item, out.Path, reason)
	if err != nil {
		if posixWatchFile(out.Item) {
			out.Item = st.Items[st.Index(out.Item.ID)]
		}
		*out = failedMove(*out, err)
		return nil
	}
	defer release()
	defer func() {
		if p.sourceParent != nil {
			p.sourceParent.Close()
			p.sourceParent = nil
		}
	}()
	if err := s.prepareWatchVerification(st, p, reason); err != nil {
		*out = failedMove(*out, err)
		return nil
	}
	if s.watchMove(out.Item, reason) {
		if err := p.checkWatchOriginalDownload(); err != nil {
			*out = failedMove(*out, err)
			return nil
		}
	}
	return s.finishPreparedMove(st, p, reason, real)
}

func (s *Service) finishPreparedMove(st *State, p *preparedBurial, reason, real string) error {
	out, b := &p.out, &p.burial
	var gitCheckedAt time.Time
	if reason == ReasonExpired && automatic(out.Item) || s.approvedWatch != nil {
		action, detail, checkedAt, err := s.finalGitForMove(out.Item, real, p.owner)
		if err != nil {
			return err
		}
		if action != "" {
			out.Action, out.Detail = action, detail
			return nil
		}
		gitCheckedAt = checkedAt
	}
	if snap := out.lifespans; snap != nil && snap.changes != nil {
		if err := snap.changes.Check(); err != nil {
			*out = failedMove(*out, err)
			return nil
		}
		if !gitCheckedAt.IsZero() && time.Since(gitCheckedAt) > gitMoveFreshness {
			out.Action, out.Detail = ActionRetry, "final Git verification expired during directory change check"
			return nil
		}
	}
	if err := s.FS.MovePinned(out.Path, *out.Item.Identity, b.Grave); err != nil {
		*out = failedMove(*out, err)
		return retainMoveMismatch(p, err)
	}
	if !s.verifyWatchMovement(st, p) {
		return nil
	}
	p.moved = true
	out.Grave, out.GraveID = b.Grave, b.GraveID
	if err := s.burialStep("moved"); err != nil {
		return err
	}
	if b.IsDir {
		if len(b.Children) == 0 && isEmptyDirWatchItem(out.Item) {
			if err := s.verifyMovedEmptyDirGrave(st, *b); err == nil {
				p.emptyDirEntombed = true
				return s.entomb(st, b, map[string]bool{})
			}
		}
		return nil
	}
	return s.entomb(st, b, nil)
}

// Finalize only after the complete transaction is durably confirmed. Failed
// and unconfirmed commits retain every moved object's independent manifest.
func (s *Service) finishBurial(p *preparedBurial, commitErr error) error {
	if p.moved && p.burial.IsDir && !p.emptyDirEntombed && !commitFailed(commitErr) {
		p.out.lifespans.close()
		checkErr, err := s.publishBurial(&p.burial)
		if checkErr != nil {
			p.out.Action = ActionRecoveryPending
			p.out.Detail = fmt.Sprintf("retained at %s for verification: %v", p.burial.Grave, checkErr)
			return commitErr
		}
		commitErr = errors.Join(commitErr, err)
	}
	if p.retained {
		return commitErr
	}
	if !p.moved {
		if p.manifest != "" {
			return errors.Join(commitErr, s.discardEmptyGrave(p.manifest, p.burial))
		}
		return commitErr
	}
	if commitFailed(commitErr) {
		p.out = ledgerOutcome(p.out, commitErr)
		return commitErr
	}
	p.out.Action, p.out.Burial = ActionBuried, &p.burial
	if err := s.burialStep("committed"); err != nil {
		return err
	}
	if err := os.Remove(p.manifest); err != nil {
		return err
	}
	return commitErr
}

func (s *Service) moveToGrave(out Outcome, reason string) Outcome {
	p := s.prepareBurial(out, reason)
	if p.out.Action != "" || p.out.err != nil {
		return p.out
	}
	var owners *ownershipBatch
	if reason == ReasonExpired && automatic(out.Item) || s.approvedWatch != nil {
		// Folder policies also use this single-item path in recycle mode.
		item := out.Item
		item.Path = out.Path
		owners = s.prepareBatchOwners([]Item{item}, nil)
	}
	err := s.commitPreparedBurial(p, reason, owners)
	if commitFailed(err) || !p.moved || p.out.Action == ActionRecoveryPending {
		return ledgerOutcome(p.out, err)
	}
	return s.measureBurial(p, err)
}

func (s *Service) commitPreparedBurial(p *preparedBurial, reason string, owners *ownershipBatch) error {
	defer p.out.lifespans.close()
	for {
		s.prepareWideInventory(&p.out)
		if p.out.Action != "" {
			return s.withGraveyardLock(func() error { return s.finishBurial(p, nil) })
		}
		if owners != nil {
			owners.prefetch(s.Store.Context(), []*preparedBurial{p})
			p.owner = owners
		}
		err := s.withGraveyardLock(func() error {
			commitErr := s.Store.UpdateGraveyard(func(st *State) error { return s.movePrepared(st, p, reason) })
			if errors.Is(commitErr, errOwnerSnapshotRefresh) || errors.Is(commitErr, errLifespanBudget) {
				return commitErr // Keep the prepared grave for the next transaction.
			}
			return s.finishBurial(p, commitErr)
		})
		if !errors.Is(err, errOwnerSnapshotRefresh) && !errors.Is(err, errLifespanBudget) {
			return err
		}
	}
}

// Size accounting follows committed movement and manifest cleanup, outside
// both locks. Preserve the interruption points around the potentially long walk.
func (s *Service) measureBurial(p *preparedBurial, commitErr error) Outcome {
	if stop := s.burialStep("cleaned"); stop != nil {
		return ledgerOutcome(p.out, stop)
	}
	// Large walks never hold store.lock or graveyard.lock.
	measured := p.burial
	measured.Size = treeSize(measured.Grave)
	if stop := s.burialStep("measured"); stop != nil {
		return ledgerOutcome(p.out, stop)
	}
	sizeErr := s.saveBurialSizes([]Burial{measured})
	if commitFailed(sizeErr) {
		return ledgerOutcome(p.out, sizeErr)
	}
	p.out.Size, p.out.Burial = measured.Size, &measured
	return ledgerOutcome(p.out, errors.Join(commitErr, sizeErr))
}
