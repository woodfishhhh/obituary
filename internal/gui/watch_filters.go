package gui

import (
	"fmt"
	"slices"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

// WatchFilters holds optional protected-folder, extension and file-size filter
// rules for a folder policy, matching ledger.WatchFilters JSON field names.
type WatchFilters = ledger.WatchFilters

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

// UpdateWatchWithFilters atomically saves lifespan, age basis, and filters in
// one ledger transaction so partial commits cannot occur when editing both.
func (a *API) UpdateWatchWithFilters(id int64, lifespan, age string, filters WatchFilters, confirmed bool) (WatchReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if age == "" {
		age = ledger.WatchFirstSeen
	}
	before, _ := a.deps.Service.Watches()
	policy, err := a.deps.Service.UpdateWatchWithFilters(id, lifespan, age, filters, confirmed)
	if err != nil && !ledger.OnlyAuditErrors(err) {
		return WatchReply{Policy: policy, Error: errorText(err)}, nil
	}
	unchanged := watchPolicyUnchanged(before, policy)
	scan := a.scheduleWatchScan(a.watchServiceSnapshot(), policy)
	return WatchReply{Policy: policy, Scan: scan, Unchanged: unchanged, Error: errorText(err)}, nil
}
