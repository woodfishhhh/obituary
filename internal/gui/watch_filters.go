package gui

import (
	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

// WatchFilters holds optional extension and file-size filter rules for a
// folder policy, matching ledger.WatchFilters JSON field names.
type WatchFilters = ledger.WatchFilters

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
