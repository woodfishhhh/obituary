package doctor

import (
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

type WatchCheck struct {
	Policies         int                   `json:"policies"`
	Pending          int                   `json:"pending"`
	Unavailable      int                   `json:"unavailable"`
	Unstable         int                   `json:"unstable"`
	Recursive        int                   `json:"recursive,omitempty"`
	CleanEmptyDirs   int                   `json:"cleanEmptyDirs,omitempty"`
	EmptyDirItems    int                   `json:"emptyDirItems,omitempty"`
	AtCap            int                   `json:"atCap,omitempty"`
	Exclusions       int                   `json:"exclusions"`
	Exemptions       int                   `json:"exemptions"`
	FirstUnavailable string                `json:"firstUnavailable,omitempty"`
	FirstUnstable    string                `json:"firstUnstable,omitempty"`
	Skipped          []lifecycle.WatchSkip `json:"skipped,omitempty"`
}

func (lang diagnostics) diagnoseWatches(state ledger.State, err error, now time.Time, watchPath func(ledger.WatchPolicy) (string, error)) DoctorCheck {
	c := DoctorCheck{Name: "watch", Status: "PASS"}
	if err != nil {
		c.Status, c.Detail = "FAIL", lang.Text("cli.doctor.cannot_inspect_folder_policies", nil)+err.Error()+lang.Text("cli.doctor.check_store_json", nil)
		return c
	}
	w := &WatchCheck{Policies: len(state.Watches), Exemptions: len(state.WatchExemptions)}
	c.Watch = w
	firstError, permDenied := collectWatchPolicyStats(state, w, watchPath)
	collectWatchItemStats(state.Items, now, w)
	c.Status, c.Detail = lang.formatWatchDiagnosis(w, firstError, permDenied)
	return c
}

func collectWatchPolicyStats(state ledger.State, w *WatchCheck, watchPath func(ledger.WatchPolicy) (string, error)) (string, bool) {
	activeByPolicy := watchItemsByPolicy(state.Items)
	firstError := ""
	permDenied := false
	for _, policy := range state.Watches {
		err := inspectOneWatchPolicy(policy, activeByPolicy[policy.ID], w, watchPath)
		if err == nil {
			continue
		}
		w.Unavailable++
		permDenied = permDenied || errors.Is(err, os.ErrPermission)
		if w.FirstUnavailable == "" {
			w.FirstUnavailable, firstError = policy.Path, err.Error()
		}
	}
	return firstError, permDenied
}

func inspectOneWatchPolicy(policy ledger.WatchPolicy, activeCount int, w *WatchCheck, watchPath func(ledger.WatchPolicy) (string, error)) error {
	w.Exclusions += len(policy.Exclusions)
	if policy.IsRecursive() {
		countRecursiveWatchPolicy(policy, activeCount, w)
	}
	if policy.Consent == "pending" {
		w.Pending++
	}
	path, err := watchPath(policy)
	if err != nil {
		return err
	}
	skips, skipErr := lifecycle.WatchDownloadSkips(path)
	w.Skipped = append(w.Skipped, skips...)
	return skipErr
}

func countRecursiveWatchPolicy(policy ledger.WatchPolicy, activeCount int, w *WatchCheck) {
	w.Recursive++
	if policy.CleanEmptyDirs {
		w.CleanEmptyDirs++
	}
	if activeCount >= policy.EffectiveMaxItems() {
		w.AtCap++
	}
}

func collectWatchItemStats(items []ledger.Item, now time.Time, w *WatchCheck) {
	for _, item := range items {
		if lifecycle.IsEmptyDirWatchItem(item) {
			w.EmptyDirItems++
		}
		if watchAwaitingStability(item, now) {
			w.Unstable++
			if w.FirstUnstable == "" {
				w.FirstUnstable = item.Path
			}
		}
	}
}

func (lang diagnostics) formatWatchDiagnosis(w *WatchCheck, firstError string, permDenied bool) (string, string) {
	status := "PASS"
	if w.Pending+w.Unavailable+w.Unstable+w.AtCap > 0 {
		status = "WARN"
	}
	detail := fmt.Sprintf(
		lang.Text("cli.doctor.pending_approval_older_than_day_still_awaiting", nil),
		lang.Count("cli.count.folder_policy", w.Policies),
		w.Pending,
		lang.Count("cli.count.unavailable_changed_folder", w.Unavailable),
		lang.Count("cli.count.exclusion", w.Exclusions),
		lang.Count("cli.count.exemption", w.Exemptions),
		lang.Count("cli.count.item", w.Unstable),
	)
	if w.Recursive > 0 {
		detail += fmt.Sprintf(lang.Text("cli.doctor.recursive_summary", nil), w.Recursive)
	}
	if w.CleanEmptyDirs > 0 {
		detail += fmt.Sprintf(lang.Text("cli.doctor.recursive_clean_empty_dirs", nil), w.CleanEmptyDirs, w.EmptyDirItems)
	}
	if w.AtCap > 0 {
		detail += fmt.Sprintf(lang.Text("cli.doctor.recursive_at_cap", nil), w.AtCap)
	}
	if w.Unavailable > 0 {
		detail += fmt.Sprintf(lang.Text("cli.doctor.first_unavailable_reconnect_the_folder_or_review", nil), w.FirstUnavailable, firstError)
		if permDenied && runtime.GOOS == "darwin" {
			detail += lang.Text("cli.doctor.macos_tcc_hint", nil)
		}
	}
	if w.Unstable > 0 {
		detail += lang.Text("cli.doctor.first_awaiting_stability", nil) + w.FirstUnstable + lang.Text("cli.doctor.check_for_unfinished_downloads_or_open_writers", nil)
	}
	for _, skip := range w.Skipped {
		detail += fmt.Sprintf("; %s: %s; %s", skip.Path, skip.Reason, skip.Manage)
	}
	return status, detail
}

func watchItemsByPolicy(items []ledger.Item) map[int64]int {
	activeByPolicy := make(map[int64]int)
	for _, item := range items {
		if item.Source == "watch" && item.WatchID != 0 {
			activeByPolicy[item.WatchID]++
		}
	}
	return activeByPolicy
}

func watchAwaitingStability(item ledger.Item, now time.Time) bool {
	if item.Source != "watch" || item.CreatedAt.IsZero() || !item.CreatedAt.Before(now.Add(-24*time.Hour)) {
		return false
	}
	// StableSince is the latest observation, not the start of an uninterrupted
	// wait. Report old items still waiting, never a claimed continuous duration.
	if item.Watch != nil && !item.Watch.StableSince.IsZero() && !item.Watch.StableSince.After(now) && now.Sub(item.Watch.StableSince) < ledger.WatchStableWindow {
		return true
	}
	return strings.HasPrefix(item.LastError, "folder child is still active") ||
		strings.HasPrefix(item.LastError, "download temporary name is still present:")
}
