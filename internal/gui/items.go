package gui

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	corelifespan "github.com/woodfishhhh/obituary/internal/core/lifespan"
)

type ItemList struct {
	Items []ledger.Item `json:"items"`
	// Effective [graveyard] mode executed by Bury: graveyard or recycle.
	Mode string `json:"mode,omitempty"`
}

func (a *API) effectiveMode() string {
	if a.deps.Service.Mode == lifecycle.ModeRecycle {
		return lifecycle.ModeRecycle
	}
	return lifecycle.ModeGraveyard
}

// Within is empty, "24h" or "7d". Already overdue entries remain visible.
func (a *API) Upcoming(within string) (ItemList, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	durations := map[string]time.Duration{"": 0, "24h": 24 * time.Hour, "7d": 7 * 24 * time.Hour}
	duration, ok := durations[within]
	if !ok {
		return ItemList{}, fmt.Errorf("within must be empty, 24h or 7d")
	}
	state, err := a.deps.Service.Store.ReadCommittedHot()
	if err != nil {
		return ItemList{}, err
	}
	items := make([]ledger.Item, 0, len(state.Items))
	for _, item := range state.Items {
		if duration == 0 || !item.ExpiresAt.After(a.deps.Now().Add(duration)) {
			items = append(items, item)
		}
	}
	slices.SortFunc(items, func(a, b ledger.Item) int {
		if n := a.ExpiresAt.Compare(b.ExpiresAt); n != 0 {
			return n
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return ItemList{Items: items, Mode: a.effectiveMode()}, nil
}

func (a *API) Extend(refs []string, lifespan string) (ItemReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := requireRefs(refs); err != nil {
		return ItemReply{Results: []lifecycle.Result{}}, err
	}
	duration, err := corelifespan.ParseDuration(lifespan)
	if err != nil {
		return ItemReply{Results: []lifecycle.Result{}}, err
	}
	results, err := a.deps.Service.Extend(refs, duration)
	return ItemReply{Results: list(results), Error: errorText(err)}, nil
}

// Retry makes items whose burial failed due again now.
func (a *API) Retry(refs []string) (ItemReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := requireRefs(refs); err != nil {
		return ItemReply{Results: []lifecycle.Result{}}, err
	}
	results, err := a.deps.Service.Retry(refs)
	return ItemReply{Results: list(results), Error: errorText(err)}, nil
}

func (a *API) Cancel(refs []string) (ItemReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := requireRefs(refs); err != nil {
		return ItemReply{Results: []lifecycle.Result{}}, err
	}
	results, err := a.deps.Service.Cancel(refs)
	return ItemReply{Results: list(results), Error: errorText(err)}, nil
}

// Bury moves tracked items into the graveyard right away (or Recycle Bin in recycle mode).
func (a *API) Bury(refs []string) (BuryReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := requireRefs(refs); err != nil {
		return BuryReply{Results: []lifecycle.GraveResult{}, BuriedIDs: []int64{}}, err
	}
	svc, err := a.service()
	if err != nil {
		return BuryReply{Results: []lifecycle.GraveResult{}, BuriedIDs: []int64{}, Error: errorText(err)}, nil
	}
	results, err := svc.BuryTracked(refs)
	return BuryReply{Results: list(results), BuriedIDs: buriedIDs(results), Error: errorText(err)}, nil
}

func buriedIDs(results []lifecycle.GraveResult) []int64 {
	ids := make([]int64, 0, len(results))
	for _, r := range results {
		if r.Action == ledger.ActionBuried && r.Burial != nil {
			ids = append(ids, r.Burial.ID)
		}
	}
	return ids
}

func cleanPaths(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// Add registers local file or folder paths with a lifespan, reusing Service.Add
// and Guard checks. Refused or failing paths stay in their slots without
// discarding other valid paths in the same batch.
func (a *API) Add(paths []string, lifespan string, note string) (AddReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cleaned := cleanPaths(paths)
	if err := requireRefs(cleaned); err != nil {
		return AddReply{Results: []AddItemResult{}}, err
	}
	duration, err := corelifespan.ParseDuration(lifespan)
	if err != nil {
		return AddReply{Results: []AddItemResult{}}, err
	}
	svc, err := a.service()
	if err != nil {
		return AddReply{Results: []AddItemResult{}, Error: errorText(err)}, nil
	}
	opts := lifecycle.AddOptions{
		ExpiresAt: a.deps.Now().Add(duration),
		Note:      strings.TrimSpace(note),
		Source:    "cli",
	}
	results, addErr := svc.Add(cleaned, opts)
	return summarizeAdd(results, addErr), nil
}

func summarizeAdd(results []lifecycle.Result, err error) AddReply {
	reply := AddReply{
		Results: make([]AddItemResult, 0, len(results)),
		Error:   errorText(err),
	}
	for _, r := range results {
		item := AddItemResult{Ref: r.Ref, Action: r.Action, Item: r.Item, Error: r.Error}
		var refused *guard.RefusedError
		switch {
		case errors.As(r.Err, &refused):
			item.Protected = true
			item.Reason = refused.Reason
			reply.ProtectedCount++
		case errors.Is(r.Err, lifecycle.ErrProtected):
			item.Protected = true
			item.Reason = r.Error
			reply.ProtectedCount++
		case r.Error != "":
			reply.FailedCount++
		default:
			reply.AddedCount++
		}
		reply.Results = append(reply.Results, item)
	}
	return reply
}

// BuryPaths moves local paths directly into the graveyard (or Recycle Bin in
// recycle mode) without bypassing Guard safety checks.
func (a *API) BuryPaths(paths []string, note string) (BuryPathsReply, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cleaned := cleanPaths(paths)
	if err := requireRefs(cleaned); err != nil {
		return BuryPathsReply{Results: []lifecycle.GraveResult{}, BuriedIDs: []int64{}}, err
	}
	svc, err := a.service()
	if err != nil {
		return BuryPathsReply{Results: []lifecycle.GraveResult{}, BuriedIDs: []int64{}, Error: errorText(err)}, nil
	}
	results, buryErr := svc.Bury(cleaned, false, strings.TrimSpace(note))
	return summarizeBuryPaths(results, buryErr), nil
}

func summarizeBuryPaths(results []lifecycle.GraveResult, err error) BuryPathsReply {
	out := make([]lifecycle.GraveResult, len(results))
	copy(out, results)
	reply := BuryPathsReply{
		Results:   out,
		BuriedIDs: buriedIDs(out),
		Error:     errorText(err),
	}
	for i := range out {
		r := &out[i]
		var refused *guard.RefusedError
		switch {
		case r.Action == ledger.ActionBuried:
			reply.BuriedCount++
		case r.Action == ledger.ActionRecycled:
			reply.RecycledCount++
		case r.Action == ledger.ActionRefused || errors.As(r.Err, &refused) || errors.Is(r.Err, lifecycle.ErrProtected):
			r.Action = ledger.ActionRefused
			reply.ProtectedCount++
		case r.Error != "":
			reply.FailedCount++
		}
	}
	return reply
}

// SpaceStats returns reclaimed disk space, current graveyard occupancy, and
// resurrection counts directly from the ledger without touching system registries.
func (a *API) SpaceStats() (SpaceStats, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	st, err := a.deps.Service.Store.Inspect()
	if err != nil {
		return SpaceStats{}, err
	}
	graveCount, graveBytes, _ := a.deps.Service.GraveyardDiskUsage()
	return SpaceStats{
		PurgedBytes: st.Stats.PurgedBytes,
		GraveBytes:  graveBytes,
		GraveCount:  graveCount,
		Buried:      st.Stats.Buried,
		BuriedBytes: st.Stats.BuriedBytes,
		Resurrected: st.Stats.Resurrected,
	}, nil
}
