package gui

import (
	"fmt"
	"slices"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

// WatchFilters holds optional protected-folder, extension and file-size filter
// rules for a folder policy, matching ledger.WatchFilters JSON field names.
type WatchFilters = ledger.WatchFilters

// WatchReapplyPreviewReply returns read-only recalculation counts before the
// user confirms applying a modified folder policy to existing tracked items.
type WatchReapplyPreviewReply struct {
	AffectedCount      int    `json:"affectedCount"`
	ShortenedCount     int    `json:"shortenedCount"`
	ImmediateCount     int    `json:"immediateCount"`
	SkippedCustomCount int    `json:"skippedCustomCount"`
	SkippedErrorCount  int    `json:"skippedErrorCount"`
	Error              string `json:"error,omitempty"`
}

// WatchUpdateRequest bundles an atomic folder policy edit from the desktop UI.
type WatchUpdateRequest struct {
	Lifespan         string        `json:"lifespan"`
	Age              string        `json:"age"`
	Scope            string        `json:"scope,omitempty"`
	CleanEmptyDirs   bool          `json:"cleanEmptyDirs,omitempty"`
	MaxDepth         int           `json:"maxDepth,omitempty"`
	MaxItems         int           `json:"maxItems,omitempty"`
	Filters          *WatchFilters `json:"filters,omitempty"`
	Confirmed        bool          `json:"confirmed,omitempty"`
	ApplyToExisting  bool          `json:"applyToExisting,omitempty"`
	ReapplyConfirmed bool          `json:"reapplyConfirmed,omitempty"`
}

// WatchCreateRequest configures an optional folder policy and recursive guardrails.
type WatchCreateRequest struct {
	Path           string        `json:"path"`
	Lifespan       string        `json:"lifespan"`
	Age            string        `json:"age"`
	Scope          string        `json:"scope,omitempty"`
	CleanEmptyDirs bool          `json:"cleanEmptyDirs,omitempty"`
	MaxDepth       int           `json:"maxDepth,omitempty"`
	MaxItems       int           `json:"maxItems,omitempty"`
	Filters        *WatchFilters `json:"filters,omitempty"`
	Approved       bool          `json:"approved,omitempty"`
}

// ResolveWatchIgnoreDirReply returns a normalized relative IgnoreDirs pattern
// resolved on the Go side via RealPath/LongPath, or a user-facing error.
type ResolveWatchIgnoreDirReply struct {
	Pattern string `json:"pattern,omitempty"`
	Error   string `json:"error,omitempty"`
}

// ResolveWatchIgnoreDir validates pickedPath against policy id using the
// backend's canonical RealPath/LongPath checks and returns its relative
// IgnoreDirs pattern.
func (a *API) ResolveWatchIgnoreDir(policyID int64, pickedPath string) (ResolveWatchIgnoreDirReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	policies, err := a.deps.Service.Watches()
	if err != nil {
		return ResolveWatchIgnoreDirReply{Error: errorText(err)}, nil
	}
	idx := slices.IndexFunc(policies, func(p ledger.WatchPolicy) bool { return p.ID == policyID })
	if idx < 0 {
		return ResolveWatchIgnoreDirReply{Error: fmt.Sprintf("no folder policy #%d", policyID)}, nil
	}
	pattern, err := a.deps.Service.ResolveWatchIgnoreDir(policies[idx], pickedPath)
	if err != nil {
		return ResolveWatchIgnoreDirReply{Error: errorText(err)}, nil
	}
	return ResolveWatchIgnoreDirReply{Pattern: pattern}, nil
}

// PickWatchIgnoreDir opens the native folder dialog and resolves the selected
// subfolder against policy id. Cancelling the dialog returns an empty reply.
func (a *API) PickWatchIgnoreDir(policyID int64) (ResolveWatchIgnoreDirReply, error) {
	picked, err := a.PickFolder()
	if err != nil {
		return ResolveWatchIgnoreDirReply{Error: errorText(err)}, nil
	}
	if picked == "" {
		return ResolveWatchIgnoreDirReply{}, nil
	}
	return a.ResolveWatchIgnoreDir(policyID, picked)
}

// UpdateWatchFilters updates an existing folder policy's extension and size
// filters, then schedules asynchronous reconciliation. Tightening protection
// takes effect immediately on approved policies; widening cleanup scope
// requires confirmed=true (explicit UI confirmation) or moves the policy to
// pending.
func (a *API) UpdateWatchFilters(id int64, filters WatchFilters, confirmed bool) (WatchReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	before, _ := a.deps.Service.Watches()
	var (
		policy ledger.WatchPolicy
		err    error
	)
	if confirmed {
		policy, err = a.deps.Service.UpdateWatchFiltersApproved(id, filters)
	} else {
		policy, err = a.deps.Service.UpdateWatchFilters(id, filters)
	}
	if err != nil && !ledger.OnlyAuditErrors(err) {
		return WatchReply{Policy: policy, Error: errorText(err)}, nil
	}
	unchanged := watchPolicyUnchanged(before, policy)
	scan := a.scheduleWatchScan(a.watchServiceSnapshot(), policy)
	return WatchReply{Policy: policy, Scan: scan, Unchanged: unchanged, Error: errorText(err)}, nil
}

// PreviewWatchReapply inspects how many existing active items under policy id
// would be recalculated for (lifespan, age) without mutating the ledger.
func (a *API) PreviewWatchReapply(id int64, lifespan, age string) (WatchReapplyPreviewReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if age == "" {
		age = ledger.WatchFirstSeen
	}
	preview, err := a.deps.Service.PreviewWatchReapply(id, lifespan, age)
	if err != nil {
		return WatchReapplyPreviewReply{Error: errorText(err)}, nil
	}
	return WatchReapplyPreviewReply{
		AffectedCount:      preview.AffectedCount,
		ShortenedCount:     preview.ShortenedCount,
		ImmediateCount:     preview.ImmediateCount,
		SkippedCustomCount: preview.SkippedCustomCount,
		SkippedErrorCount:  preview.SkippedErrorCount,
	}, nil
}

// UpdateWatchWithOptions atomically saves lifespan, age basis, optional
// filters, and optional existing-item recalculation in one ledger transaction.
func (a *API) UpdateWatchWithOptions(id int64, req WatchUpdateRequest) (WatchReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	age := req.Age
	if age == "" {
		age = ledger.WatchFirstSeen
	}
	before, _ := a.deps.Service.Watches()
	scopeCfg := watchRequestScope(req.Scope, req.CleanEmptyDirs, req.MaxDepth, req.MaxItems)
	policy, reapply, err := a.deps.Service.UpdateWatchWithOptions(id, lifecycle.WatchUpdateOptions{
		Lifespan:              req.Lifespan,
		Age:                   age,
		Filters:               req.Filters,
		Scope:                 scopeCfg,
		ExplicitConfirm:       req.Confirmed,
		ApplyToExisting:       req.ApplyToExisting,
		RequireShortenConfirm: req.ApplyToExisting && !req.ReapplyConfirmed,
	})
	if err != nil && !ledger.OnlyAuditErrors(err) {
		return WatchReply{Policy: policy, Error: errorText(err)}, nil
	}
	unchanged := watchPolicyUnchanged(before, policy) && reapply.RecalculatedCount == 0
	scan := a.scheduleWatchScan(a.watchServiceSnapshot(), policy)
	return WatchReply{
		Policy:             policy,
		Scan:               scan,
		Unchanged:          unchanged,
		RecalculatedCount:  reapply.RecalculatedCount,
		ShortenedCount:     reapply.ShortenedCount,
		ImmediateCount:     reapply.ImmediateCount,
		SkippedCustomCount: reapply.SkippedCustomCount,
		SkippedErrorCount:  reapply.SkippedErrorCount,
		Error:              errorText(err),
	}, nil
}

// UpdateWatchWithFilters atomically saves lifespan, age basis, and filters in
// one ledger transaction so partial commits cannot occur when editing both.
func (a *API) UpdateWatchWithFilters(id int64, lifespan, age string, filters WatchFilters, confirmed bool) (WatchReply, error) {
	return a.UpdateWatchWithOptions(id, WatchUpdateRequest{
		Lifespan:  lifespan,
		Age:       age,
		Filters:   &filters,
		Confirmed: confirmed,
	})
}

func watchRequestScope(scope string, cleanEmptyDirs bool, maxDepth, maxItems int) *ledger.WatchScopeConfig {
	if scope == "" && !cleanEmptyDirs && maxDepth == 0 && maxItems == 0 {
		return nil
	}
	return &ledger.WatchScopeConfig{Scope: scope, CleanEmptyDirs: cleanEmptyDirs, MaxDepth: maxDepth, MaxItems: maxItems}
}

// SetWatchWithOptions creates or updates a folder policy with optional recursive
// guardrails, then schedules reconciliation without blocking the GUI request.
func (a *API) SetWatchWithOptions(req WatchCreateRequest) (WatchReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	age := req.Age
	if age == "" {
		age = ledger.WatchFirstSeen
	}
	before, _ := a.deps.Service.Watches()
	policy, err := a.setWatchRequest(req, age)
	if err != nil && !ledger.OnlyAuditErrors(err) {
		return WatchReply{Policy: policy, Error: errorText(err)}, nil
	}
	unchanged := watchPolicyUnchanged(before, policy)
	scan := a.scheduleWatchScan(a.watchServiceSnapshot(), policy)
	return WatchReply{Policy: policy, Scan: scan, Unchanged: unchanged, Error: errorText(err)}, nil
}

func (a *API) setWatchRequest(req WatchCreateRequest, age string) (ledger.WatchPolicy, error) {
	scopeCfg := watchRequestScope(req.Scope, req.CleanEmptyDirs, req.MaxDepth, req.MaxItems)
	if req.Approved {
		return a.deps.Service.SetWatchApprovedWithConfig(req.Path, req.Lifespan, age, req.Filters, scopeCfg)
	}
	opts := lifecycle.WatchSetOptions{Scope: watchScopePatch(scopeCfg)}
	if req.Filters != nil {
		filters, err := ledger.NormalizeWatchFilters(*req.Filters)
		if err != nil {
			return ledger.WatchPolicy{}, err
		}
		opts.Filters = &lifecycle.WatchFilterPatch{
			IgnoreDirs:   &filters.IgnoreDirs,
			IgnoreExts:   &filters.IgnoreExts,
			OnlyExts:     &filters.OnlyExts,
			MinSizeBytes: &filters.MinSizeBytes,
			MaxSizeBytes: &filters.MaxSizeBytes,
		}
	}
	return a.deps.Service.SetWatchWithConfig(req.Path, req.Lifespan, age, opts)
}

func watchScopePatch(cfg *ledger.WatchScopeConfig) *ledger.WatchScopePatch {
	if cfg == nil {
		return nil
	}
	return &ledger.WatchScopePatch{Scope: &cfg.Scope, CleanEmptyDirs: &cfg.CleanEmptyDirs, MaxDepth: &cfg.MaxDepth, MaxItems: &cfg.MaxItems}
}
