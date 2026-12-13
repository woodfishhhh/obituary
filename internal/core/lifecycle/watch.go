package lifecycle

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

const (
	WatchFirstSeen           = ledger.WatchFirstSeen
	WatchModified            = ledger.WatchModified
	ProposalWatch            = ledger.ProposalWatch
	WatchScopeTopLevel       = ledger.WatchScopeTopLevel
	WatchScopeRecursive      = ledger.WatchScopeRecursive
	DefaultRecursiveMaxDepth = ledger.DefaultRecursiveMaxDepth
	HardRecursiveMaxDepth    = ledger.HardRecursiveMaxDepth
	DefaultRecursiveMaxItems = ledger.DefaultRecursiveMaxItems
	HardRecursiveMaxItems    = ledger.HardRecursiveMaxItems
)

type WatchPolicy = ledger.WatchPolicy
type WatchScopeConfig = ledger.WatchScopeConfig
type WatchScopePatch = ledger.WatchScopePatch

// WatchSetOptions configures optional filters, recursive scope and reapplication.
type WatchSetOptions struct {
	Filters         *WatchFilterPatch
	Scope           *WatchScopePatch
	ApplyToExisting bool
}

// SetWatchWithConfig configures filters and recursive guardrails together.
func (s *Service) SetWatchWithConfig(path, lifespan, age string, opts WatchSetOptions) (WatchPolicy, error) {
	if opts.Filters != nil {
		if err := opts.Filters.Validate(); err != nil {
			return WatchPolicy{}, err
		}
	}
	if opts.Scope != nil {
		if err := opts.Scope.Validate(); err != nil {
			return WatchPolicy{}, err
		}
	}
	policy, err := s.prepareWatchPolicy(path, lifespan, age)
	if err != nil {
		return WatchPolicy{}, err
	}
	out, err := s.saveWatchPolicyWithOptions(policy, opts.Filters, opts.ApplyToExisting, opts.Scope)
	if err == nil && out.Consent == ConsentApproved {
		pruned, pruneErr := s.pruneWatchItemsForPolicyChangeCount(out)
		if pruned > 0 {
			s.notifyChange()
		}
		err = pruneErr
	}
	return out, err
}

// Watches returns persisted policies, including policies waiting for approval.
func (s *Service) Watches() ([]WatchPolicy, error) {
	st, err := s.Store.ReadHot() // policies live in the hot ledger
	return st.Watches, err
}

// SetWatch is an explicit request to manage a directory's children. Existing
// lifespans are preserved; a changed duration applies to new registrations.
func (s *Service) SetWatch(path, lifespan, age string) (WatchPolicy, error) {
	return s.SetWatchWithOptions(path, lifespan, age, false)
}

// SetWatchWithOptions configures a folder policy and optionally marks its
// pending approval proposal to recalculate existing active watch items once
// approved. When applyToExisting is false it behaves identically to SetWatch.
func (s *Service) SetWatchWithOptions(path, lifespan, age string, applyToExisting bool) (WatchPolicy, error) {
	policy, err := s.prepareWatchPolicy(path, lifespan, age)
	if err != nil {
		return WatchPolicy{}, err
	}
	return s.saveWatchPolicyWithOptions(policy, nil, applyToExisting, nil)
}

func (s *Service) saveWatchPolicyWithOptions(policy WatchPolicy, patch *WatchFilterPatch, applyToExisting bool, scopePatch *WatchScopePatch) (WatchPolicy, error) {
	out := policy
	var auditEvent *Event
	err := s.Store.UpdateHot(func(st *State) error {
		out.ID, out.Rev, out.Consent, out.CreatedAt = st.NextID, 1, "pending", s.now()
		idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return sameWatchIdentity(p.Identity, out.Identity) || p.Path == out.Path })
		if idx >= 0 {
			var err error
			out, auditEvent, err = s.mergeWatchPolicy(st, st.Watches[idx], out, patch, applyToExisting, scopePatch)
			if err != nil {
				return err
			}
			st.Watches[idx] = out
			return nil
		}
		if patch != nil {
			merged, err := patch.Apply(WatchFilters{})
			if err != nil {
				return err
			}
			out.ApplyFilters(merged)
		}
		if scopePatch != nil {
			merged, err := scopePatch.Apply(out.ScopeConfig())
			if err != nil {
				return err
			}
			out.ApplyScope(merged)
		}
		st.NextID++
		proposeWatchWithOptions(st, out, s.now(), applyToExisting)
		st.Watches = append(st.Watches, out)
		return nil
	})
	if err != nil || auditEvent == nil {
		return out, err
	}
	return out, s.Store.RecordCommitted(*auditEvent)
}

func (s *Service) mergeWatchPolicy(st *State, old, out WatchPolicy, patch *WatchFilterPatch, applyToExisting bool, scopePatch *WatchScopePatch) (WatchPolicy, *Event, error) {
	out.Exclusions = old.Exclusions
	if patch == nil {
		out.ApplyFilters(old.Filters())
	} else {
		merged, err := patch.Apply(old.Filters())
		if err != nil {
			return out, nil, err
		}
		out.ApplyFilters(merged)
	}
	scopePatch, err := mergeWatchScopePatch(old, scopePatch)
	if err != nil {
		return out, nil, err
	}
	scope, err := scopePatch.Apply(old.ScopeConfig())
	if err != nil {
		return out, nil, err
	}
	out.ApplyScope(scope)
	out.Aliases = slices.Compact(slices.Sorted(slices.Values(append(slices.Clone(old.Aliases), out.Aliases...))))
	oldDuration, _ := ParseDuration(old.Lifespan)
	newDuration, _ := ParseDuration(out.Lifespan)
	sameBase := sameWatchIdentity(old.Identity, out.Identity) && old.Project == out.Project && oldDuration == newDuration && old.Age == out.Age
	tighter := ledger.WatchFiltersTighterOrEqual(old.Filters(), out.Filters()) && ledger.WatchScopeTighterOrEqual(old.ScopeConfig(), out.ScopeConfig())
	sameConfig := sameBase && old.Filters().Equal(out.Filters()) && old.ScopeConfig().Equal(out.ScopeConfig())
	reviewed := out
	reviewed.ID, reviewed.Rev, reviewed.Consent = old.ID, old.Rev, old.Consent
	needsReapplyConsent := applyToExisting && explicitlyApproved(old) && hasPendingWatchReapplyCandidates(st, old.ID, out)
	if !needsReapplyConsent && sameConfig && (old.Consent != ConsentApproved || explicitlyApproved(old)) && hasWatchReview(st, reviewed, applyToExisting) {
		out.ID, out.Rev, out.Consent, out.CreatedAt = old.ID, old.Rev, old.Consent, old.CreatedAt
		out.ApprovedRev = old.ApprovedRev
		return out, nil, nil
	}
	if !needsReapplyConsent && sameBase && explicitlyApproved(old) && tighter {
		out.ID, out.Rev, out.Consent, out.ApprovedRev, out.CreatedAt = old.ID, old.Rev, old.Consent, old.ApprovedRev, old.CreatedAt
		reviseScope(&out)
		st.Proposals = slices.DeleteFunc(st.Proposals, func(p Proposal) bool { return p.WatchID == old.ID })
		return out, &Event{Time: s.now(), Action: "watch-filters-updated", ID: out.ID, Path: out.Path, Detail: "folder policy filters or recursive scope tightened"}, nil
	}
	out.ID, out.Rev, out.CreatedAt = old.ID, old.Rev+1, old.CreatedAt
	out.Consent, out.ApprovedRev = "pending", 0
	st.Proposals = slices.DeleteFunc(st.Proposals, func(p Proposal) bool { return p.WatchID == old.ID })
	proposeWatchWithOptions(st, out, s.now(), applyToExisting)
	return out, nil, nil
}

func mergeWatchScopePatch(old WatchPolicy, patch *WatchScopePatch) (*WatchScopePatch, error) {
	if patch == nil {
		cfg := old.ScopeConfig()
		return &WatchScopePatch{Scope: &cfg.Scope, CleanEmptyDirs: &cfg.CleanEmptyDirs, MaxDepth: &cfg.MaxDepth, MaxItems: &cfg.MaxItems}, nil
	}
	cfg, err := patch.Apply(old.ScopeConfig())
	if err != nil {
		return nil, err
	}
	return &WatchScopePatch{Scope: &cfg.Scope, CleanEmptyDirs: &cfg.CleanEmptyDirs, MaxDepth: &cfg.MaxDepth, MaxItems: &cfg.MaxItems}, nil
}

// ApproveWatch is called while the existing proposal claim is held.
func (s *Service) ApproveWatch(proposal Proposal) error {
	_, err := s.ApproveWatchWithResult(proposal)
	return err
}

// ApproveWatchWithResult approves a pending watch policy proposal and, when
// the reviewed proposal explicitly opted into ApplyToExisting, atomically
// recalculates eligible active watch items in the same hot-ledger transaction.
func (s *Service) ApproveWatchWithResult(proposal Proposal) (WatchReapplyResult, error) {
	wantReapply := proposal.WatchReview != nil && proposal.WatchReview.ApplyToExisting
	prepared := s.preObserveWatchReapply(proposal.WatchID, proposal.WatchReview, wantReapply)
	var approved WatchPolicy
	var reapplyRes WatchReapplyResult
	err := s.Store.UpdateHot(func(st *State) error {
		idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == proposal.WatchID })
		if idx < 0 || len(proposal.Candidates) != 1 || st.ProposalIndex(proposal.ID) < 0 {
			return fmt.Errorf("folder policy proposal is no longer pending")
		}
		p := &st.Watches[idx]
		if err := checkWatchReview(proposal, *p); err != nil {
			return err
		}
		if err := checkProposalReview(st.Proposals[st.ProposalIndex(proposal.ID)], ProposalFingerprint(proposal)); err != nil {
			return err
		}
		_, id, err := s.watchDirectory(p.Path)
		if err != nil {
			return err
		}
		if id != p.Identity {
			return fmt.Errorf("watched directory was replaced: %w", ErrUnsafe)
		}
		p.Consent = ConsentApproved
		p.ApprovedRev = p.Rev
		approved = *p
		if wantReapply {
			dur, durErr := ParseDuration(approved.Lifespan)
			if durErr != nil {
				return durErr
			}
			reapplyRes, err = s.applyWatchReapplyInState(st, approved, dur, prepared, s.now(), false)
			return err
		}
		return nil
	})
	if err != nil {
		return WatchReapplyResult{}, err
	}
	return reapplyRes, s.finishApprovedWatch(approved, reapplyRes)
}

func (s *Service) finishApprovedWatch(approved WatchPolicy, reapplyRes WatchReapplyResult) error {
	var auditErr error
	if reapplyRes.RecalculatedCount > 0 {
		auditErr = s.Store.RecordCommitted(Event{
			Time:   s.now(),
			Action: "watch-reapplied",
			ID:     approved.ID,
			Path:   approved.Path,
			Detail: formatWatchReapplyDetail(approved, reapplyRes),
		})
	}
	pruned, pruneErr := s.pruneWatchItemsForPolicyChangeCount(approved)
	if approved.IsRecursive() || reapplyRes.RecalculatedCount > 0 || pruned > 0 {
		s.notifyChange()
	}
	return errors.Join(auditErr, pruneErr)
}

func (s *Service) watchDirectory(path string) (string, Identity, error) {
	path, _, err := s.FS.LongPath(path)
	if err != nil {
		return "", Identity{}, err
	}
	info, err := os.Lstat(path)
	if err != nil {
		return "", Identity{}, err
	}
	if !info.IsDir() || isLink(info) {
		return "", Identity{}, fmt.Errorf("watch requires an ordinary directory: %w", ErrUnsafe)
	}
	path, err = s.FS.RealPath(path)
	if err != nil {
		return "", Identity{}, err
	}
	if insideGitMetadata(path) {
		return "", Identity{}, &RefusedError{Path: path, Reason: "Git metadata cannot have a folder policy"}
	}
	if reason := s.watchGuard().ProtectedReason(path); reason != "" {
		return "", Identity{}, &RefusedError{Path: path, Reason: reason}
	}
	id, err := s.FS.Identify(path)
	if err == nil {
		err = id.RequirePersistent()
	}
	return filepath.Clean(path), id, err
}

func insideGitMetadata(path string) bool {
	for parent := filepath.Dir(path); parent != path; parent = filepath.Dir(path) {
		if strings.EqualFold(filepath.Base(path), ".git") {
			return true
		}
		path = parent
	}
	return false
}
