package gui

import (
	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/explorer"
	"github.com/woodfishhhh/obituary/internal/rules"
)

type Summary struct {
	TrackedCount      int    `json:"trackedCount"`
	GraveCount        int    `json:"graveCount"`
	GraveBytes        int64  `json:"graveBytes"`
	GraveQuotaBytes   int64  `json:"graveQuotaBytes,omitempty"`
	GraveMaxBytes     int64  `json:"graveMaxBytes,omitempty"`
	QuotaPendingCount int    `json:"quotaPendingCount,omitempty"`
	PendingGraveCount int    `json:"pendingGraveCount"`
	RecoveryCount     int    `json:"recoveryCount,omitempty"`
	DecisionCount     int    `json:"decisionCount"`
	Paused            bool   `json:"paused"`
	Error             string `json:"error,omitempty"`
	AutoMode          string `json:"autoMode,omitempty"` // [proposals] mode, for the home page
	Mode              string `json:"mode,omitempty"`     // [graveyard] mode: graveyard or recycle
}

func (a *API) Summary() (Summary, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	state, graveSum, err := a.deps.Service.Store.ReadSummary()
	if err != nil {
		return Summary{}, err
	}
	paused, err := app.Paused(a.deps.Service.Store.Home)
	if err != nil {
		return Summary{}, err
	}
	files, err := a.ruleFilesFromState(state)
	if err != nil {
		return Summary{}, err
	}
	out := a.buildHotSummary(state, files, paused)
	out.GraveCount = graveSum.Count
	out.GraveBytes = graveSum.Bytes
	out.GraveQuotaBytes = graveSum.LocalBytes
	if graveSum.PendingCount > 0 || a.deps.Service.HasPendingManifests(state) {
		if err := a.applyPendingGraveyard(&out); err != nil {
			return out, err
		}
	}
	if conflicts, expErr := explorer.DiagnosePermissions(a.deps.Service); expErr == nil && len(conflicts) > 0 {
		out.RecoveryCount += len(conflicts)
		out.DecisionCount += len(conflicts)
	}
	return out, nil
}

func (a *API) buildHotSummary(state ledger.State, files RuleList, paused bool) Summary {
	existing := lifecycle.ExistingProposals(state.Proposals)
	quotaPending := 0
	for _, p := range existing {
		if p.Kind == ledger.ProposalGraveyardQuota {
			quotaPending++
		}
	}
	out := Summary{
		TrackedCount:      len(state.Items),
		DecisionCount:     len(existing),
		QuotaPendingCount: quotaPending,
		Paused:            paused,
		Mode:              a.effectiveMode(),
	}
	if cfg, err := a.readConfig(); err == nil {
		out.AutoMode = cfg.Proposals.Mode
		out.GraveMaxBytes = cfg.Graveyard.MaxBytes()
	}
	for _, it := range state.Items {
		if it.Stuck() { // retries stopped: it waits for Retry or Stop tracking
			out.DecisionCount++
		}
	}
	for _, f := range files.Rules {
		if f.Status == rules.Untrusted || f.Status == rules.Changed || f.Status == rules.Missing {
			out.DecisionCount++
		}
	}
	return out
}

func (a *API) applyPendingGraveyard(out *Summary) error {
	view, err := a.deps.Service.ReadGraveyard()
	if view == nil {
		return err
	}
	out.Error = errorText(err)
	out.PendingGraveCount = len(view.Pending)
	out.RecoveryCount += len(view.Pending)
	out.DecisionCount += len(view.Pending)
	out.GraveCount, out.GraveBytes, out.GraveQuotaBytes = graveTotals(view)
	return nil
}

func graveTotals(view *lifecycle.GraveyardView) (int, int64, int64) {
	var count int
	var bytes, quotaBytes int64
	seen := map[int64]bool{}
	for _, row := range graveRows(view, "", "recent") {
		if row.Burial == nil || seen[row.ID] {
			continue
		}
		seen[row.ID] = true
		count++
		bytes += row.Burial.Size
		if row.Burial.IsFile() && row.Burial.Source != "quota-decision" {
			quotaBytes += row.Burial.Size
		}
	}
	return count, bytes, quotaBytes
}
