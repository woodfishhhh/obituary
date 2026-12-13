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
	Scope                 *WatchScopeConfig
	ExplicitConfirm       bool
	ApplyToExisting       bool
	RequireShortenConfirm bool
}

type watchItemObservation struct {
	snap    WatchSnapshot
	hasSnap bool
	err     error
}

type watchReapplyPrepared struct {
	obs        map[int64]watchItemObservation
	skipIDs    map[int64]bool
	errSkipIDs map[int64]bool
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
	idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == id })
	if idx < 0 {
		return WatchReapplyPreview{}, fmt.Errorf("no folder policy #%d", id)
	}
	prepared := s.prepareWatchReapplyForPolicy(&st, st.Watches[idx], age)
	return computeWatchReapplyPreview(&st, id, age, newDur, prepared, s.now()), nil
}

type validatedWatchUpdate struct {
	dur        time.Duration
	filters    WatchFilters
	hasFilters bool
	scope      WatchScopeConfig
	hasScope   bool
}

// UpdateWatchWithOptions atomically updates a folder policy's lifespan, age
// basis, and optional filters, and when ApplyToExisting is set on an approved
// policy recalculates eligible existing watch items in the same transaction.
func (s *Service) UpdateWatchWithOptions(id int64, opts WatchUpdateOptions) (WatchPolicy, WatchReapplyResult, error) {
	validated, err := validateWatchUpdateOptions(opts)
	if err != nil {
		return WatchPolicy{}, WatchReapplyResult{}, err
	}
	prepared := s.prepareWatchReapplyInputs(id, opts, validated)
	var out WatchPolicy
	var reapplyRes WatchReapplyResult
	var action, detail string
	err = s.Store.UpdateHot(func(st *State) error {
		var txErr error
		out, reapplyRes, action, detail, txErr = s.applyWatchUpdateTx(st, id, opts, validated, prepared)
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
	prepared := s.prepareWatchReapplyForPolicy(&st, snapPolicy, snapPolicy.Age)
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
		res, err = s.applyWatchReapplyInState(st, p, dur, prepared, s.now(), false)
		return err
	})
	if err != nil {
		return WatchReapplyResult{}, err
	}
	return res, s.finishApprovedWatch(out, res)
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

func validateWatchUpdateOptions(opts WatchUpdateOptions) (validatedWatchUpdate, error) {
	var out validatedWatchUpdate
	if opts.Scope != nil {
		normScope, err := ledger.NormalizeWatchScope(*opts.Scope)
		if err != nil {
			return validatedWatchUpdate{}, err
		}
		out.scope = normScope
		out.hasScope = true
	}
	dur, normFilters, hasFilters, err := validateWatchFilterTimingOptions(opts)
	if err != nil {
		return validatedWatchUpdate{}, err
	}
	out.dur, out.filters, out.hasFilters = dur, normFilters, hasFilters
	return out, nil
}

func validateWatchFilterTimingOptions(opts WatchUpdateOptions) (time.Duration, WatchFilters, bool, error) {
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

func (s *Service) prepareWatchReapplyInputs(id int64, opts WatchUpdateOptions, validated validatedWatchUpdate) watchReapplyPrepared {
	if !opts.ApplyToExisting {
		return watchReapplyPrepared{}
	}
	st, err := s.Store.ReadHot()
	if err != nil {
		return watchReapplyPrepared{}
	}
	idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == id })
	if idx < 0 {
		return watchReapplyPrepared{}
	}
	probePolicy := st.Watches[idx]
	if validated.hasScope {
		probePolicy.ApplyScope(validated.scope)
	}
	if validated.hasFilters {
		probePolicy.ApplyFilters(validated.filters)
	}
	return s.prepareWatchReapplyForPolicy(&st, probePolicy, opts.Age)
}

func (s *Service) preObserveWatchReapply(watchID int64, review *WatchReview, wantReapply bool) watchReapplyPrepared {
	if !wantReapply || review == nil {
		return watchReapplyPrepared{}
	}
	st, err := s.Store.ReadHot()
	if err != nil {
		return watchReapplyPrepared{}
	}
	idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == watchID })
	if idx < 0 {
		return watchReapplyPrepared{}
	}
	probePolicy := st.Watches[idx]
	probePolicy.Scope, probePolicy.CleanEmptyDirs, probePolicy.MaxDepth, probePolicy.MaxItems = review.Scope, review.CleanEmptyDirs, review.MaxDepth, review.MaxItems
	probePolicy.IgnoreDirs = slices.Clone(review.IgnoreDirs)
	return s.prepareWatchReapplyForPolicy(&st, probePolicy, review.Age)
}

func (s *Service) prepareWatchReapplyForPolicy(st *State, policy WatchPolicy, age string) watchReapplyPrepared {
	skipIDs, errSkipIDs := s.watchReapplyPolicyExclusions(st, policy)
	obs := s.observeWatchItemsForReapply(st, policy.ID, age, skipIDs, errSkipIDs)
	return watchReapplyPrepared{obs: obs, skipIDs: skipIDs, errSkipIDs: errSkipIDs}
}

func (s *Service) watchReapplyPolicyExclusions(st *State, policy WatchPolicy) (map[int64]bool, map[int64]bool) {
	skipIDs := make(map[int64]bool)
	errSkipIDs := make(map[int64]bool)
	watchRoot, rootErr := s.WatchPath(policy)
	var nested []resolvedNestedPolicy
	var nestedErr error
	if rootErr == nil && policy.IsRecursive() {
		nested, nestedErr = s.resolveNestedWatchPolicies(st.Watches, policy, watchRoot)
	}
	for _, it := range st.Items {
		eligible, _ := isEligibleWatchReapplyItem(st, policy.ID, it)
		if !eligible {
			continue
		}
		skip, err := s.watchReapplyPolicyExcluded(policy, watchRoot, rootErr, nested, nestedErr, it)
		if err != nil {
			errSkipIDs[it.ID] = true
		} else if skip {
			skipIDs[it.ID] = true
		}
	}
	return skipIDs, errSkipIDs
}

func (s *Service) watchReapplyPolicyExcluded(policy WatchPolicy, watchRoot string, rootErr error, nested []resolvedNestedPolicy, nestedErr error, it Item) (bool, error) {
	if policy.IsRecursive() && it.IsDir && (!policy.EffectiveCleanEmptyDirs() || !isEmptyDirWatchItem(it)) {
		return true, nil
	}
	if !policy.IsRecursive() && isEmptyDirWatchItem(it) {
		return true, nil
	}
	if rootErr != nil {
		return false, rootErr
	}
	real, ok := s.resolveWatchItemRealPath(it)
	if !ok {
		return false, ErrUnsafe
	}
	rel, ancestors, err := s.walkWatchAncestors(policy, watchRoot, it.Path, real, "not a child of the watched folder")
	if err == nil {
		err = s.checkWatchAncestors(policy, real, ancestors, "not a child of the watched folder")
	}
	if err == nil {
		err = s.checkWatchIgnoreDirTarget(policy, real, rel, it.IsDir)
	}
	if err == nil && policy.IsRecursive() {
		if nestedErr != nil {
			err = nestedErr
		} else {
			err = matchNestedWatchPolicy(nested, real)
		}
	}
	if err == nil {
		return false, nil
	}
	var refused *RefusedError
	if errors.As(err, &refused) {
		return true, nil
	}
	return false, err
}

func (s *Service) applyWatchUpdateTx(st *State, id int64, opts WatchUpdateOptions, validated validatedWatchUpdate, prepared watchReapplyPrepared) (WatchPolicy, WatchReapplyResult, string, string, error) {
	idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == id })
	if idx < 0 {
		return WatchPolicy{}, WatchReapplyResult{}, "", "", fmt.Errorf("no folder policy #%d", id)
	}
	old := st.Watches[idx]
	if _, err := s.WatchPath(old); err != nil {
		return WatchPolicy{}, WatchReapplyResult{}, "", "", err
	}
	timingChanged := old.Lifespan != opts.Lifespan || old.Age != opts.Age
	filtersChanged := validated.hasFilters && !old.Filters().Equal(validated.filters)
	scopeChanged := validated.hasScope && !old.ScopeConfig().Equal(validated.scope)
	p := old
	var action, detail string
	if timingChanged || filtersChanged || scopeChanged {
		p.Lifespan, p.Age = opts.Lifespan, opts.Age
		if validated.hasFilters {
			p.ApplyFilters(validated.filters)
		}
		if validated.hasScope {
			p.ApplyScope(validated.scope)
		}
		tightened := (!filtersChanged || ledger.WatchFiltersTighterOrEqual(old.Filters(), validated.filters)) &&
			(!scopeChanged || ledger.WatchScopeTighterOrEqual(old.ScopeConfig(), p.ScopeConfig()))
		st.Proposals = slices.DeleteFunc(st.Proposals, func(prop Proposal) bool { return prop.WatchID == p.ID })
		action, detail = applyWatchCombinedConsent(st, &p, old, timingChanged, filtersChanged, tightened, opts.ExplicitConfirm, opts.ApplyToExisting, s.now())
	} else if opts.ApplyToExisting && !explicitlyApproved(p) && !hasWatchReview(st, p, true) {
		st.Proposals = slices.DeleteFunc(st.Proposals, func(prop Proposal) bool { return prop.WatchID == p.ID })
		proposeWatchWithOptions(st, p, s.now(), true)
	}
	var reapplyRes WatchReapplyResult
	if opts.ApplyToExisting && explicitlyApproved(p) {
		var err error
		reapplyRes, err = s.applyWatchReapplyInState(st, p, validated.dur, prepared, s.now(), opts.RequireShortenConfirm)
		if err != nil {
			return WatchPolicy{}, WatchReapplyResult{}, "", "", err
		}
		action, detail = mergeWatchReapplyAudit(action, detail, p, reapplyRes)
	}
	if timingChanged || filtersChanged || scopeChanged {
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
	var pruned int
	var pruneErr error
	if out.Consent == ConsentApproved {
		pruned, pruneErr = s.pruneWatchItemsForPolicyChangeCount(out)
	}
	if out.IsRecursive() || reapplyRes.RecalculatedCount > 0 || pruned > 0 {
		s.notifyChange()
	}
	return errors.Join(auditErr, pruneErr)
}

func hasPendingWatchReapplyCandidates(st *State, watchID int64, policy WatchPolicy) bool {
	newDur, err := ParseDuration(policy.Lifespan)
	if err != nil {
		return false
	}
	for _, it := range st.Items {
		eligible, _ := isEligibleWatchReapplyItem(st, watchID, it)
		if !eligible {
			continue
		}
		if policy.Age == WatchModified {
			return true
		}
		if it.CreatedAt.IsZero() {
			continue
		}
		if watchReapplyItemChanged(it, policy.Age, newDur, it.CreatedAt.Add(newDur)) {
			return true
		}
	}
	return false
}

func (s *Service) observeWatchItemsForReapply(st *State, watchID int64, age string, skipIDs, errSkipIDs map[int64]bool) map[int64]watchItemObservation {
	if age != WatchModified {
		return nil
	}
	obs := make(map[int64]watchItemObservation)
	for _, it := range st.Items {
		if skipIDs[it.ID] || errSkipIDs[it.ID] {
			continue
		}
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
	if isEmptyDirWatchItem(it) {
		base := it.Watch.EmptySince
		if base.IsZero() {
			base = it.CreatedAt
		}
		if base.IsZero() {
			return time.Time{}, nil, false
		}
		return base.Add(dur), nil, true
	}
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

func computeWatchReapplyPreview(st *State, watchID int64, age string, newDur time.Duration, prepared watchReapplyPrepared, now time.Time) WatchReapplyPreview {
	var preview WatchReapplyPreview
	for _, it := range st.Items {
		if prepared.skipIDs[it.ID] {
			continue
		}
		eligible, custom := isEligibleWatchReapplyItem(st, watchID, it)
		if custom {
			preview.SkippedCustomCount++
			continue
		}
		if !eligible {
			continue
		}
		if prepared.errSkipIDs[it.ID] {
			preview.SkippedErrorCount++
			continue
		}
		newExpires, _, ok := computeWatchReapplyDeadline(it, age, newDur, prepared.obs)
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

func (s *Service) applyWatchReapplyInState(st *State, p WatchPolicy, newDur time.Duration, prepared watchReapplyPrepared, now time.Time, requireConfirm bool) (WatchReapplyResult, error) {
	if requireConfirm && hasWatchReapplyRisk(st, p, newDur, prepared, now) {
		return WatchReapplyResult{}, ErrWatchReapplyConfirmRequired
	}
	var res WatchReapplyResult
	window := s.watchStableWindow()
	for i := range st.Items {
		it := &st.Items[i]
		if prepared.skipIDs[it.ID] {
			continue
		}
		reapplyOneWatchItem(st, it, p, newDur, prepared, now, window, &res)
	}
	return res, nil
}

func hasWatchReapplyRisk(st *State, p WatchPolicy, newDur time.Duration, prepared watchReapplyPrepared, now time.Time) bool {
	for _, it := range st.Items {
		if prepared.skipIDs[it.ID] || prepared.errSkipIDs[it.ID] {
			continue
		}
		eligible, _ := isEligibleWatchReapplyItem(st, p.ID, it)
		if !eligible {
			continue
		}
		newExpires, _, ok := computeWatchReapplyDeadline(it, p.Age, newDur, prepared.obs)
		if !ok || !watchReapplyItemChanged(it, p.Age, newDur, newExpires) {
			continue
		}
		if newExpires.Before(it.ExpiresAt) || !newExpires.After(now) {
			return true
		}
	}
	return false
}

func reapplyOneWatchItem(st *State, it *Item, p WatchPolicy, newDur time.Duration, prepared watchReapplyPrepared, now time.Time, window time.Duration, res *WatchReapplyResult) {
	eligible, custom := isEligibleWatchReapplyItem(st, p.ID, *it)
	if custom {
		res.SkippedCustomCount++
		return
	}
	if !eligible {
		return
	}
	if prepared.errSkipIDs[it.ID] {
		res.SkippedErrorCount++
		return
	}
	newExpires, snap, ok := computeWatchReapplyDeadline(*it, p.Age, newDur, prepared.obs)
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
