package lifecycle

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

// ErrWatchReapplyConfirmRequired is returned when ApplyToExisting would shorten
// or immediately expire active items without explicit confirmation.
var ErrWatchReapplyConfirmRequired = errors.New("confirmation required before shortening existing items")

// WatchReapplyPreview reports what recalculating existing active items under a
// modified folder policy would change, without mutating the ledger.
type WatchReapplyPreview struct {
	AffectedCount      int `json:"affectedCount"`
	ShortenedCount     int `json:"shortenedCount"`
	ImmediateCount     int `json:"immediateCount"`
	SkippedCustomCount int `json:"skippedCustomCount"`
	SkippedErrorCount  int `json:"skippedErrorCount"`
}

// WatchReapplyResult summarizes existing active watch items recalculated after
// updating or approving a folder policy with ApplyToExisting enabled.
type WatchReapplyResult struct {
	RecalculatedCount  int `json:"recalculatedCount"`
	ShortenedCount     int `json:"shortenedCount"`
	ImmediateCount     int `json:"immediateCount"`
	SkippedCustomCount int `json:"skippedCustomCount"`
	SkippedErrorCount  int `json:"skippedErrorCount"`
}

// WatchUpdateOptions configures an atomic folder policy update.
type WatchUpdateOptions struct {
	Lifespan              string
	Age                   string
	Filters               *WatchFilters
	ExplicitConfirm       bool
	ApplyToExisting       bool
	RequireShortenConfirm bool
}

type watchItemObservation struct {
	snap    WatchSnapshot
	hasSnap bool
	err     error
}

// PreviewWatchReapply computes how many existing active items under policy id
// would be recalculated for (lifespan, age) without modifying ledger state.
func (s *Service) PreviewWatchReapply(id int64, lifespan, age string) (WatchReapplyPreview, error) {
	newDur, err := validateWatchTiming(lifespan, age)
	if err != nil {
		return WatchReapplyPreview{}, err
	}
	st, err := s.Store.ReadHot()
	if err != nil {
		return WatchReapplyPreview{}, err
	}
	if !slices.ContainsFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == id }) {
		return WatchReapplyPreview{}, fmt.Errorf("no folder policy #%d", id)
	}
	obs := s.observeWatchItemsForReapply(&st, id, age)
	return computeWatchReapplyPreview(&st, id, lifespan, age, newDur, obs, s.now()), nil
}

// UpdateWatchWithOptions atomically updates a folder policy's lifespan, age
// basis, and optional filters, and when ApplyToExisting is set on an approved
// policy recalculates eligible existing watch items in the same transaction.
func (s *Service) UpdateWatchWithOptions(id int64, opts WatchUpdateOptions) (WatchPolicy, WatchReapplyResult, error) {
	newDur, norm, hasFilters, err := validateWatchUpdateOptions(opts)
	if err != nil {
		return WatchPolicy{}, WatchReapplyResult{}, err
	}
	obs, skipIDs := s.prepareWatchReapplyInputs(id, opts, norm, hasFilters)
	var out WatchPolicy
	var reapplyRes WatchReapplyResult
	var action, detail string
	err = s.Store.UpdateHot(func(st *State) error {
		var txErr error
		out, reapplyRes, action, detail, txErr = s.applyWatchUpdateTx(st, id, opts, newDur, norm, hasFilters, obs, skipIDs)
		return txErr
	})
	if err != nil {
		return WatchPolicy{}, WatchReapplyResult{}, err
	}
	return out, reapplyRes, s.finishWatchUpdate(out, reapplyRes, action, detail)
}

// ReapplyWatchExisting recalculates eligible existing watch items under an
// already-approved folder policy without changing the policy definition.
func (s *Service) ReapplyWatchExisting(id int64) (WatchReapplyResult, error) {
	st, err := s.Store.ReadHot()
	if err != nil {
		return WatchReapplyResult{}, err
	}
	idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == id })
	if idx < 0 {
		return WatchReapplyResult{}, fmt.Errorf("no folder policy #%d", id)
	}
	snapPolicy := st.Watches[idx]
	if !explicitlyApproved(snapPolicy) {
		return WatchReapplyResult{}, fmt.Errorf("folder policy #%d awaits approval", id)
	}
	obs := s.observeWatchItemsForReapply(&st, id, snapPolicy.Age)
	var out WatchPolicy
	var res WatchReapplyResult
	err = s.Store.UpdateHot(func(st *State) error {
		i := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == id })
		if i < 0 {
			return fmt.Errorf("no folder policy #%d", id)
		}
		p := st.Watches[i]
		if !explicitlyApproved(p) {
			return fmt.Errorf("folder policy #%d awaits approval", id)
		}
		if _, err := s.WatchPath(p); err != nil {
			return err
		}
		dur, err := ParseDuration(p.Lifespan)
		if err != nil {
			return err
		}
		out = p
		res, err = s.applyWatchReapplyInState(st, p, dur, obs, s.now(), false, nil)
		return err
	})
	if err != nil {
		return WatchReapplyResult{}, err
	}
	if res.RecalculatedCount == 0 {
		return res, nil
	}
	auditErr := s.Store.RecordCommitted(Event{
		Time:   s.now(),
		Action: "watch-reapplied",
		ID:     out.ID,
		Path:   out.Path,
		Detail: formatWatchReapplyDetail(out, res),
	})
	s.notifyChange()
	return res, auditErr
}

func validateWatchTiming(lifespan, age string) (time.Duration, error) {
	dur, err := ParseDuration(lifespan)
	if err != nil {
		return 0, err
	}
	if age != WatchFirstSeen && age != WatchModified {
		return 0, fmt.Errorf("age must be first-seen or modified")
	}
	return dur, nil
}

func validateWatchUpdateOptions(opts WatchUpdateOptions) (time.Duration, WatchFilters, bool, error) {
	dur, err := validateWatchTiming(opts.Lifespan, opts.Age)
	if err != nil {
		return 0, WatchFilters{}, false, err
	}
	if opts.Filters == nil {
		return dur, WatchFilters{}, false, nil
	}
	norm, err := ledger.NormalizeWatchFilters(*opts.Filters)
	if err != nil {
		return 0, WatchFilters{}, false, err
	}
	return dur, norm, true, nil
}

func (s *Service) prepareWatchReapplyInputs(id int64, opts WatchUpdateOptions, norm WatchFilters, hasFilters bool) (map[int64]watchItemObservation, map[int64]bool) {
	if !opts.ApplyToExisting {
		return nil, nil
	}
	st, err := s.Store.ReadHot()
	if err != nil {
		return nil, nil
	}
	obs := s.observeWatchItemsForReapply(&st, id, opts.Age)
	if !hasFilters || len(norm.IgnoreDirs) == 0 {
		return obs, nil
	}
	idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == id })
	if idx < 0 {
		return obs, nil
	}
	probePolicy := st.Watches[idx]
	probePolicy.ApplyFilters(norm)
	watchRoot, err := s.WatchPath(probePolicy)
	if err != nil {
		return obs, nil
	}
	var owned []Item
	for _, it := range st.Items {
		if it.Source == ledger.SourceWatch && it.WatchID == id {
			owned = append(owned, it)
		}
	}
	dropped, _ := s.findIgnoreDirItemsToDrop(probePolicy, watchRoot, owned)
	if len(dropped) == 0 {
		return obs, nil
	}
	skipIDs := make(map[int64]bool, len(dropped))
	for itemID := range dropped {
		skipIDs[itemID] = true
	}
	return obs, skipIDs
}

func (s *Service) applyWatchUpdateTx(st *State, id int64, opts WatchUpdateOptions, newDur time.Duration, norm WatchFilters, hasFilters bool, obs map[int64]watchItemObservation, skipIDs map[int64]bool) (WatchPolicy, WatchReapplyResult, string, string, error) {
	idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == id })
	if idx < 0 {
		return WatchPolicy{}, WatchReapplyResult{}, "", "", fmt.Errorf("no folder policy #%d", id)
	}
	old := st.Watches[idx]
	if _, err := s.WatchPath(old); err != nil {
		return WatchPolicy{}, WatchReapplyResult{}, "", "", err
	}
	timingChanged := old.Lifespan != opts.Lifespan || old.Age != opts.Age
	filtersChanged := hasFilters && !old.Filters().Equal(norm)
	p := old
	var action, detail string
	if timingChanged || filtersChanged {
		p.Lifespan, p.Age = opts.Lifespan, opts.Age
		if hasFilters {
			p.ApplyFilters(norm)
		}
		tightened := !filtersChanged || ledger.WatchFiltersTighterOrEqual(old.Filters(), norm)
		st.Proposals = slices.DeleteFunc(st.Proposals, func(prop Proposal) bool { return prop.WatchID == p.ID })
		action, detail = applyWatchCombinedConsent(st, &p, old, timingChanged, filtersChanged, tightened, opts.ExplicitConfirm, s.now())
	}
	var reapplyRes WatchReapplyResult
	if opts.ApplyToExisting && explicitlyApproved(p) {
		var err error
		reapplyRes, err = s.applyWatchReapplyInState(st, p, newDur, obs, s.now(), opts.RequireShortenConfirm, skipIDs)
		if err != nil {
			return WatchPolicy{}, WatchReapplyResult{}, "", "", err
		}
		action, detail = mergeWatchReapplyAudit(action, detail, p, reapplyRes)
	}
	if timingChanged || filtersChanged {
		st.Watches[idx] = p
	}
	return p, reapplyRes, action, detail, nil
}

func mergeWatchReapplyAudit(action, detail string, p WatchPolicy, res WatchReapplyResult) (string, string) {
	if res.RecalculatedCount == 0 {
		return action, detail
	}
	if action == "" {
		return "watch-reapplied", formatWatchReapplyDetail(p, res)
	}
	return action, detail + fmt.Sprintf(" (reapplied to %d existing items, skipped %d custom)", res.RecalculatedCount, res.SkippedCustomCount)
}

func (s *Service) finishWatchUpdate(out WatchPolicy, reapplyRes WatchReapplyResult, action, detail string) error {
	var auditErr error
	if action != "" {
		auditErr = s.Store.RecordCommitted(Event{Time: s.now(), Action: action, ID: out.ID, Path: out.Path, Detail: detail})
	}
	if reapplyRes.RecalculatedCount > 0 {
		s.notifyChange()
	}
	if out.Consent == ConsentApproved && len(out.IgnoreDirs) > 0 {
		if pruneErr := s.pruneWatchItemsForIgnoreDirs(out); pruneErr != nil {
			return errors.Join(auditErr, pruneErr)
		}
	}
	return auditErr
}

func (s *Service) preObserveWatchReapply(watchID int64, review *WatchReview, wantReapply bool) map[int64]watchItemObservation {
	if !wantReapply || review == nil || review.Age != WatchModified {
		return nil
	}
	st, err := s.Store.ReadHot()
	if err != nil {
		return nil
	}
	return s.observeWatchItemsForReapply(&st, watchID, WatchModified)
}

func (s *Service) observeWatchItemsForReapply(st *State, watchID int64, age string) map[int64]watchItemObservation {
	if age != WatchModified {
		return nil
	}
	obs := make(map[int64]watchItemObservation)
	for _, it := range st.Items {
		eligible, _ := isEligibleWatchReapplyItem(st, watchID, it)
		if !eligible {
			continue
		}
		if it.Identity == nil {
			obs[it.ID] = watchItemObservation{err: ErrUnsafe}
			continue
		}
		currentPath, err := s.LocateKnown(it.Path, *it.Identity)
		if err != nil {
			obs[it.ID] = watchItemObservation{err: err}
			continue
		}
		snap, release, err := s.observeWatchChild(currentPath, *it.Identity, it.IsDir, WatchModified)
		if err != nil {
			obs[it.ID] = watchItemObservation{err: err}
			continue
		}
		release()
		obs[it.ID] = watchItemObservation{snap: snap, hasSnap: true}
	}
	return obs
}

func isEligibleWatchReapplyItem(st *State, watchID int64, it Item) (eligible bool, custom bool) {
	if !it.IsFile() || it.WatchID != watchID {
		return false, false
	}
	if it.Identity != nil && watchExempt(st, watchID, *it.Identity) {
		return false, false
	}
	if it.Source != ledger.SourceWatch || it.Watch == nil || it.Watch.Automatic.IsZero() || !it.ExpiresAt.Equal(it.Watch.Automatic) {
		return false, true
	}
	return true, false
}

func computeWatchReapplyDeadline(it Item, age string, dur time.Duration, obs map[int64]watchItemObservation) (time.Time, *WatchSnapshot, bool) {
	switch age {
	case WatchFirstSeen:
		if it.CreatedAt.IsZero() {
			return time.Time{}, nil, false
		}
		return it.CreatedAt.Add(dur), nil, true
	case WatchModified:
		o, ok := obs[it.ID]
		if !ok || o.err != nil || !o.hasSnap || o.snap.Modified.IsZero() {
			return time.Time{}, nil, false
		}
		snap := o.snap
		return snap.Modified.Add(dur), &snap, true
	default:
		return time.Time{}, nil, false
	}
}

func watchReapplyItemChanged(it Item, age string, newDur time.Duration, newExpires time.Time) bool {
	oldDur, err := ParseDuration(it.Watch.Lifespan)
	return err != nil || oldDur != newDur || it.Watch.Age != age || !it.ExpiresAt.Equal(newExpires)
}

func computeWatchReapplyPreview(st *State, watchID int64, _, age string, newDur time.Duration, obs map[int64]watchItemObservation, now time.Time) WatchReapplyPreview {
	var preview WatchReapplyPreview
	for _, it := range st.Items {
		eligible, custom := isEligibleWatchReapplyItem(st, watchID, it)
		if custom {
			preview.SkippedCustomCount++
			continue
		}
		if !eligible {
			continue
		}
		newExpires, _, ok := computeWatchReapplyDeadline(it, age, newDur, obs)
		if !ok {
			preview.SkippedErrorCount++
			continue
		}
		if !watchReapplyItemChanged(it, age, newDur, newExpires) {
			continue
		}
		preview.AffectedCount++
		if newExpires.Before(it.ExpiresAt) {
			preview.ShortenedCount++
		}
		if !newExpires.After(now) {
			preview.ImmediateCount++
		}
	}
	return preview
}

func (s *Service) applyWatchReapplyInState(st *State, p WatchPolicy, newDur time.Duration, obs map[int64]watchItemObservation, now time.Time, requireConfirm bool, skipIDs map[int64]bool) (WatchReapplyResult, error) {
	if requireConfirm && hasWatchReapplyRisk(st, p, newDur, obs, now, skipIDs) {
		return WatchReapplyResult{}, ErrWatchReapplyConfirmRequired
	}
	var res WatchReapplyResult
	window := s.watchStableWindow()
	for i := range st.Items {
		it := &st.Items[i]
		if skipIDs[it.ID] {
			continue
		}
		reapplyOneWatchItem(st, it, p, newDur, obs, now, window, &res)
	}
	return res, nil
}

func hasWatchReapplyRisk(st *State, p WatchPolicy, newDur time.Duration, obs map[int64]watchItemObservation, now time.Time, skipIDs map[int64]bool) bool {
	for _, it := range st.Items {
		if skipIDs[it.ID] {
			continue
		}
		eligible, _ := isEligibleWatchReapplyItem(st, p.ID, it)
		if !eligible {
			continue
		}
		newExpires, _, ok := computeWatchReapplyDeadline(it, p.Age, newDur, obs)
		if !ok || !watchReapplyItemChanged(it, p.Age, newDur, newExpires) {
			continue
		}
		if newExpires.Before(it.ExpiresAt) || !newExpires.After(now) {
			return true
		}
	}
	return false
}

func reapplyOneWatchItem(st *State, it *Item, p WatchPolicy, newDur time.Duration, obs map[int64]watchItemObservation, now time.Time, window time.Duration, res *WatchReapplyResult) {
	eligible, custom := isEligibleWatchReapplyItem(st, p.ID, *it)
	if custom {
		res.SkippedCustomCount++
		return
	}
	if !eligible {
		return
	}
	newExpires, snap, ok := computeWatchReapplyDeadline(*it, p.Age, newDur, obs)
	if !ok {
		res.SkippedErrorCount++
		return
	}
	if !watchReapplyItemChanged(*it, p.Age, newDur, newExpires) {
		return
	}
	oldExpires := it.ExpiresAt
	shortened := newExpires.Before(oldExpires)
	immediate := !newExpires.After(now)
	applyRecalculatedWatchTiming(it, p, newExpires, snap, now, window, shortened)
	dropWatchBurial(st, it.ID)
	dropQuotaProposal(st, it.ID, it.Identity)
	res.RecalculatedCount++
	if shortened {
		res.ShortenedCount++
	}
	if immediate {
		res.ImmediateCount++
	}
}

func applyRecalculatedWatchTiming(it *Item, p WatchPolicy, newExpires time.Time, snap *WatchSnapshot, now time.Time, window time.Duration, shortened bool) {
	w := *it.Watch
	w.Lifespan = p.Lifespan
	w.Age = p.Age
	w.Automatic = newExpires
	if snap != nil {
		if !sameWatchSnapshot(w.Snapshot, *snap) {
			w.StableSince = now
		}
		w.Snapshot = *snap
	}
	if shortened || !newExpires.After(now.Add(window)) || w.StableSince.IsZero() || now.Before(w.StableSince) {
		w.StableSince = now
	}
	it.Watch = &w
	it.ExpiresAt = newExpires
	it.Rev++
	it.Attempts, it.NextAttempt, it.LastError = 0, time.Time{}, ""
}

func formatWatchReapplyDetail(p WatchPolicy, res WatchReapplyResult) string {
	return fmt.Sprintf("folder policy %s from %s reapplied to %d existing items (shortened=%d, immediate=%d, skipped_custom=%d, skipped_error=%d)",
		p.Lifespan, p.Age, res.RecalculatedCount, res.ShortenedCount, res.ImmediateCount, res.SkippedCustomCount, res.SkippedErrorCount)
}
