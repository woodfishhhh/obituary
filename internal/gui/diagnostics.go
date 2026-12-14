package gui

import (
	"errors"

	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/explorer"
)

// RecoveryDiagnostics exposes actionable background anomalies (stuck graveyard
// purges such as internal-only hard links, and Explorer desktop.ini permission
// conflicts) so the desktop window can explain them plainly and resolve them.
type RecoveryDiagnostics struct {
	Graves            []lifecycle.GraveDiagnostic   `json:"graves"`
	ExplorerConflicts []explorer.PermissionConflict `json:"explorerConflicts"`
	Error             string                        `json:"error,omitempty"`
}

func (a *API) RecoveryDiagnostics() (RecoveryDiagnostics, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	graves, graveErr := a.deps.Service.DiagnosePendingGraves()
	conflicts, expErr := explorer.DiagnosePermissions(a.deps.Service)
	for i := range conflicts {
		conflicts[i].Items = list(conflicts[i].Items)
	}
	return RecoveryDiagnostics{
		Graves:            list(graves),
		ExplorerConflicts: list(conflicts),
		Error:             errorText(errors.Join(graveErr, expErr)),
	}, nil
}

// ForcePurgeInternalHardlink permanently cleans a stuck burial ONLY after
// real-time verification proves 0 hard links exist outside FileTomb's graveyard.
func (a *API) ForcePurgeInternalHardlink(id int64) (GraveReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	res, err := a.deps.Service.PurgeInternalHardlinkedBurial(id)
	return GraveReply{Results: []lifecycle.GraveResult{res}, Error: errorText(err)}, nil
}

// ResurrectStuckBurial clears a stuck purge intent and restores the verified
// buried object to its original location without overwriting existing files.
func (a *API) ResurrectStuckBurial(id int64) (GraveReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	res, err := a.deps.Service.ResurrectStuckBurial(id)
	return GraveReply{Results: []lifecycle.GraveResult{res}, Error: errorText(err)}, nil
}

// DismissMissingGrave safely removes a stale missing-grave or missing-volume
// record ONLY after real-time verification proves its grave/root is absent.
func (a *API) DismissMissingGrave(target string) (GraveReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	res, err := a.deps.Service.DismissMissingGrave(target)
	return GraveReply{Results: []lifecycle.GraveResult{res}, Error: errorText(err)}, nil
}

// DismissExplorerConflict stops FileTomb from writing desktop.ini labels in
// dir, cancels tracking for moved items currently inside dir (keeping all
// original files untouched), and removes dir from explorer.json.
func (a *API) DismissExplorerConflict(dir string) (explorer.DismissResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	res, err := explorer.DismissPermissionConflict(a.deps.Service, dir)
	res.CancelledIDs = list(res.CancelledIDs)
	res.CancelledPaths = list(res.CancelledPaths)
	return res, err
}
