package gui

import (
	"errors"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/watch"
)

// WatchFilters holds optional extension and file-size filter rules for a
// folder policy, matching ledger.WatchFilters JSON field names.
type WatchFilters = ledger.WatchFilters

// UpdateWatchFilters updates an existing folder policy's extension and size
// filters, then reconciles tracked children. Tightening protection takes effect
// immediately on approved policies; widening cleanup scope requires
// confirmed=true (explicit UI confirmation) or moves the policy to pending.
func (a *API) UpdateWatchFilters(id int64, filters WatchFilters, confirmed bool) (WatchReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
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
	reconcileErr := watch.Reconcile(a.deps.Service)
	return WatchReply{Policy: policy, Error: errorText(errors.Join(err, reconcileErr))}, nil
}

// UpdateWatchWithFilters atomically saves lifespan, age basis, and filters in
// one ledger transaction so partial commits cannot occur when editing both.
func (a *API) UpdateWatchWithFilters(id int64, lifespan, age string, filters WatchFilters, confirmed bool) (WatchReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if age == "" {
		age = ledger.WatchFirstSeen
	}
	policy, err := a.deps.Service.UpdateWatchWithFilters(id, lifespan, age, filters, confirmed)
	if err != nil && !ledger.OnlyAuditErrors(err) {
		return WatchReply{Policy: policy, Error: errorText(err)}, nil
	}
	reconcileErr := watch.Reconcile(a.deps.Service)
	return WatchReply{Policy: policy, Error: errorText(errors.Join(err, reconcileErr))}, nil
}
