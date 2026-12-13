package lifecycle

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

type WatchFilters = ledger.WatchFilters

type WatchFilterPatch = ledger.WatchFilterPatch

// SetWatchWithFilters creates or updates a folder policy, replacing all filter
// fields with filters. Tightening filters on an already approved policy with
// unchanged lifespan and age takes effect immediately via reviseScope; widening
// cleanup scope or changing lifespan/age requires fresh approval.
func (s *Service) SetWatchWithFilters(path, lifespan, age string, filters WatchFilters) (WatchPolicy, error) {
	norm, err := ledger.NormalizeWatchFilters(filters)
	if err != nil {
		return WatchPolicy{}, err
	}
	ignoreDirs := norm.IgnoreDirs
	ignore, only := norm.IgnoreExts, norm.OnlyExts
	minB, maxB := norm.MinSizeBytes, norm.MaxSizeBytes
	patch := WatchFilterPatch{
		IgnoreDirs:   &ignoreDirs,
		IgnoreExts:   &ignore,
		OnlyExts:     &only,
		MinSizeBytes: &minB,
		MaxSizeBytes: &maxB,
	}
	return s.SetWatchWithFilterPatch(path, lifespan, age, patch)
}

// SetWatchWithFilterPatch creates or updates a folder policy, merging only the
// non-nil fields in patch onto any existing policy's filters inside the hot
// ledger transaction so unspecified CLI flags never silently clear other rules.
func (s *Service) SetWatchWithFilterPatch(path, lifespan, age string, patch WatchFilterPatch) (WatchPolicy, error) {
	return s.SetWatchWithFilterPatchAndOptions(path, lifespan, age, patch, false)
}

// SetWatchWithFilterPatchAndOptions merges patch onto any existing policy and
// optionally marks a pending approval proposal to recalculate existing active
// watch items once approved.
func (s *Service) SetWatchWithFilterPatchAndOptions(path, lifespan, age string, patch WatchFilterPatch, applyToExisting bool) (WatchPolicy, error) {
	if err := patch.Validate(); err != nil {
		return WatchPolicy{}, err
	}
	policy, err := s.prepareWatchPolicy(path, lifespan, age)
	if err != nil {
		return WatchPolicy{}, err
	}
	out, err := s.saveWatchPolicyWithOptions(policy, &patch, applyToExisting, nil)
	if err == nil && out.Consent == ConsentApproved && len(out.IgnoreDirs) > 0 {
		err = s.pruneWatchItemsForIgnoreDirs(out)
	}
	return out, err
}

// SetWatchApprovedWithFilters creates or updates a folder policy with filters
// and activates it atomically after explicit user confirmation.
func (s *Service) SetWatchApprovedWithFilters(path, lifespan, age string, filters WatchFilters) (WatchPolicy, error) {
	norm, err := ledger.NormalizeWatchFilters(filters)
	if err != nil {
		return WatchPolicy{}, err
	}
	policy, err := s.prepareWatchPolicy(path, lifespan, age)
	if err != nil {
		return WatchPolicy{}, err
	}
	policy.ApplyFilters(norm)
	out, err := s.commitApprovedWatch(policy, true, false)
	return out, err
}

// UpdateWatchFilters updates an existing policy's filters. Tightening protection
// on an approved policy takes effect immediately; widening cleanup scope without
// explicit confirmation transitions the policy back to pending approval.
func (s *Service) UpdateWatchFilters(id int64, filters WatchFilters) (WatchPolicy, error) {
	return s.updateWatchFilters(id, filters, false)
}

// UpdateWatchFiltersApproved updates an existing policy's filters after explicit
// user confirmation (for example from Settings after a scope-widening prompt).
// An already approved policy stays approved via reviseScope; an unapproved
// policy remains pending with its updated review snapshot.
func (s *Service) UpdateWatchFiltersApproved(id int64, filters WatchFilters) (WatchPolicy, error) {
	return s.updateWatchFilters(id, filters, true)
}

// UpdateWatchWithFilters atomically updates a folder policy's lifespan, age
// basis, and extension/size filters in a single hot-ledger transaction.
func (s *Service) UpdateWatchWithFilters(id int64, lifespan, age string, filters WatchFilters, explicitConfirm bool) (WatchPolicy, error) {
	out, _, err := s.UpdateWatchWithOptions(id, WatchUpdateOptions{
		Lifespan:        lifespan,
		Age:             age,
		Filters:         &filters,
		ExplicitConfirm: explicitConfirm,
	})
	return out, err
}

func applyWatchCombinedConsent(st *State, p *WatchPolicy, old WatchPolicy, timingChanged, filtersChanged, tightened, explicitConfirm, applyToExisting bool, now time.Time) (string, string) {
	if !timingChanged {
		return applyWatchFilterConsent(st, p, old, tightened, explicitConfirm, applyToExisting, now)
	}
	if explicitlyApproved(old) && (tightened || explicitConfirm) {
		reviseScope(p)
		if filtersChanged {
			return "watch-updated", fmt.Sprintf("folder policy updated: %s from %s (filters updated)", p.Lifespan, p.Age)
		}
		return "watch-updated", fmt.Sprintf("folder policy updated: %s from %s", p.Lifespan, p.Age)
	}
	p.Rev = old.Rev + 1
	p.Consent, p.ApprovedRev = "pending", 0
	proposeWatchWithOptions(st, *p, now, applyToExisting)
	if explicitlyApproved(old) {
		return "watch-filters-pending", "folder policy updated with widened filters; approval required"
	}
	return "watch-updated", fmt.Sprintf("pending folder policy updated: %s from %s", p.Lifespan, p.Age)
}

func (s *Service) updateWatchFilters(id int64, filters WatchFilters, explicitConfirm bool) (WatchPolicy, error) {
	norm, err := ledger.NormalizeWatchFilters(filters)
	if err != nil {
		return WatchPolicy{}, err
	}
	var out WatchPolicy
	var action, detail string
	err = s.Store.UpdateHot(func(st *State) error {
		idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == id })
		if idx < 0 {
			return fmt.Errorf("no folder policy #%d", id)
		}
		old := st.Watches[idx]
		if _, err := s.WatchPath(old); err != nil {
			return err
		}
		if old.Filters().Equal(norm) {
			out = old
			return nil
		}
		p := old
		p.ApplyFilters(norm)
		tightened := ledger.WatchFiltersTighterOrEqual(old.Filters(), norm)
		st.Proposals = slices.DeleteFunc(st.Proposals, func(prop Proposal) bool { return prop.WatchID == p.ID })
		action, detail = applyWatchFilterConsent(st, &p, old, tightened, explicitConfirm, false, s.now())
		st.Watches[idx] = p
		out = p
		return nil
	})
	if err != nil {
		return out, err
	}
	var auditErr error
	if action != "" {
		auditErr = s.Store.RecordCommitted(Event{Time: s.now(), Action: action, ID: out.ID, Path: out.Path, Detail: detail})
	}
	if out.Consent == ConsentApproved {
		pruned, pruneErr := s.pruneWatchItemsForPolicyChangeCount(out)
		if pruneErr != nil {
			return out, errors.Join(auditErr, pruneErr)
		}
		if pruned > 0 {
			s.notifyChange()
		}
	}
	return out, auditErr
}

func applyWatchFilterConsent(st *State, p *WatchPolicy, old WatchPolicy, tightened, explicitConfirm, applyToExisting bool, now time.Time) (string, string) {
	if explicitlyApproved(old) && (tightened || explicitConfirm) {
		reviseScope(p)
		if tightened {
			return "watch-filters-updated", "folder policy filters tightened"
		}
		return "watch-filters-updated", "folder policy filters widened (explicit consent)"
	}
	p.Rev = old.Rev + 1
	p.Consent, p.ApprovedRev = "pending", 0
	proposeWatchWithOptions(st, *p, now, applyToExisting)
	if explicitlyApproved(old) {
		return "watch-filters-pending", "folder policy filters widened; approval required"
	}
	return "watch-filters-updated", "pending folder policy filters updated"
}

func watchFilterSkipReason(p WatchPolicy, name string, size int64, isDir bool) string {
	return ledger.WatchFilterSkipReason(p, name, size, isDir)
}

func (s *Service) dropFilteredWatchItem(st *State, watchID int64, c *candidate, err error) (*Event, bool) {
	var refused *RefusedError
	if !errors.As(err, &refused) {
		return nil, false
	}
	idx := st.FindIdentity(c.identity)
	if idx < 0 || st.Items[idx].Source != "watch" || st.Items[idx].WatchID != watchID {
		return nil, false
	}
	it := st.Items[idx]
	dropWatchBurial(st, it.ID)
	dropQuotaProposal(st, it.ID, it.Identity)
	st.Items = slices.Delete(st.Items, idx, idx+1)
	detail := "folder policy filter: " + refused.Reason
	if refused.Reason == WatchEmptyDirRepopulatedReason {
		detail = WatchEmptyDirRepopulatedReason
	}
	return &Event{Time: s.now(), Action: ActionCanceled, ID: it.ID, Path: c.path, Detail: detail}, true
}

// checkWatchFilter enforces protected-folder, extension and size filters on
// the canonical path and verified file identity.
func (s *Service) checkWatchFilter(p WatchPolicy, realPath, rel string, id Identity, isDir bool) error {
	if err := s.checkWatchIgnoreDirTarget(p, realPath, rel, isDir); err != nil {
		return err
	}
	if !p.HasFilters() {
		return nil
	}
	if rel == "" {
		rel = filepath.Base(realPath)
	}
	var size int64
	if !isDir && p.HasSizeFilter() {
		snap, release, err := s.FS.ObserveWatch(realPath, false)
		if err != nil {
			return err
		}
		release()
		if !sameWatchIdentity(snap.Identity, id) {
			return fmt.Errorf("object identity changed during filter check: %w", ErrUnsafe)
		}
		size = snap.Size
	}
	if reason := watchFilterSkipReason(p, rel, size, isDir); reason != "" {
		return &RefusedError{Path: realPath, Reason: reason}
	}
	return nil
}
