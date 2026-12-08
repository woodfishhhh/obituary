package gui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
)

const trayReadyWait = 3 * time.Second

var (
	daemonTrayReadyWait    = 800 * time.Millisecond
	daemonTrayPollInterval = 100 * time.Millisecond
)

// RepairHealthAction runs one safe, user-initiated self-heal action, verifies
// the real post-repair state, and returns the updated HealthSummary.
// Unknown or malformed action IDs always return a non-nil error.
func (a *API) RepairHealthAction(actionID string) (HealthRepairResult, error) {
	a.healthMu.Lock()
	defer a.healthMu.Unlock()

	hooks := a.resolveHealthHooks()
	switch {
	case actionID == HealthDaemonStopped:
		return a.repairDaemonStopped(hooks)
	case actionID == HealthAutostartDisabled:
		return a.repairAutostartDisabled(hooks)
	case actionID == HealthTrayStopped:
		return a.repairTrayStopped(hooks)
	case actionID == HealthMissingWatchDirs:
		return a.repairMissingWatches(0, actionID)
	case strings.HasPrefix(actionID, HealthMissingWatchDirs+":"):
		id, err := parseMissingWatchActionID(actionID)
		if err != nil {
			return HealthRepairResult{}, err
		}
		return a.repairMissingWatches(id, actionID)
	case actionID == HealthActionOpenVault:
		return a.repairOpenVaultDir(hooks)
	case actionID == HealthActionRepairAll:
		return a.repairAllIssues(hooks)
	default:
		return HealthRepairResult{}, fmt.Errorf("unknown health repair action %q", actionID)
	}
}

func parseMissingWatchActionID(actionID string) (int64, error) {
	raw := strings.TrimPrefix(actionID, HealthMissingWatchDirs+":")
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 || strconv.FormatInt(id, 10) != raw {
		return 0, fmt.Errorf("invalid missing watch repair action %q", actionID)
	}
	return id, nil
}

func (a *API) repairDaemonStopped(hooks HealthHooks) (HealthRepairResult, error) {
	home := a.deps.Service.Store.Home
	if !hooks.DaemonSupported() {
		err := fmt.Errorf("background daemon is unsupported here: %w", corefs.ErrUnsupported)
		return a.failedRepairResult(HealthDaemonStopped, err), err
	}
	if hooks.DaemonRunning(home) {
		return HealthRepairResult{
			ActionID: HealthDaemonStopped,
			Repaired: true,
			Changed:  false,
			Health:   a.inspectHealthLocked(),
		}, nil
	}
	if err := hooks.StartDaemon(home); err != nil {
		return a.failedRepairResult(HealthDaemonStopped, err), err
	}
	if !hooks.DaemonRunning(home) {
		err := errors.New("background daemon did not confirm running after start")
		return a.failedRepairResult(HealthDaemonStopped, err), err
	}
	waitTrayReadyAfterDaemonStart(home, hooks)
	return HealthRepairResult{
		ActionID: HealthDaemonStopped,
		Repaired: true,
		Changed:  true,
		Health:   a.inspectHealthLocked(),
	}, nil
}

// waitTrayReadyAfterDaemonStart gives systray.Run a brief bounded window to
// create its native tray window after obitd finishes resident startup, so
// slower hosts do not emit a transient tray_stopped right after starting obitd.
func waitTrayReadyAfterDaemonStart(home string, hooks HealthHooks) {
	if !hooks.TraySupported() || hooks.TrayRunning(home) {
		return
	}
	deadline := time.Now().Add(daemonTrayReadyWait)
	for time.Now().Before(deadline) {
		time.Sleep(daemonTrayPollInterval)
		if hooks.TrayRunning(home) {
			return
		}
	}
}

func (a *API) repairAutostartDisabled(hooks HealthHooks) (HealthRepairResult, error) {
	supported, enabled, _, _ := a.checkAutostartStatus(hooks)
	if !supported {
		err := fmt.Errorf("autostart is unsupported here: %w", corefs.ErrUnsupported)
		return a.failedRepairResult(HealthAutostartDisabled, err), err
	}
	if enabled {
		return HealthRepairResult{
			ActionID: HealthAutostartDisabled,
			Repaired: true,
			Changed:  false,
			Health:   a.inspectHealthLocked(),
		}, nil
	}
	if err := a.applyAutostartEnable(hooks); err != nil {
		return a.failedRepairResult(HealthAutostartDisabled, err), err
	}
	if _, enabledNow, _, _ := a.checkAutostartStatus(hooks); !enabledNow {
		err := errors.New("autostart is still inactive after applying configuration")
		return a.failedRepairResult(HealthAutostartDisabled, err), err
	}
	return HealthRepairResult{
		ActionID: HealthAutostartDisabled,
		Repaired: true,
		Changed:  true,
		Health:   a.inspectHealthLocked(),
	}, nil
}

func (a *API) applyAutostartEnable(hooks HealthHooks) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := os.Stat(a.deps.Daemon); err != nil {
		return err
	}
	plan, err := resolvePlanAutostart(hooks)(a.deps.RunKey, a.deps.Daemon, a.deps.Service.Store.Home, a.deps.ConfigDir, true)
	if err != nil {
		return err
	}
	return plan.Apply()
}

func (a *API) repairTrayStopped(hooks HealthHooks) (HealthRepairResult, error) {
	home := a.deps.Service.Store.Home
	if !hooks.TraySupported() {
		err := fmt.Errorf("system tray is unsupported here: %w", corefs.ErrUnsupported)
		return a.failedRepairResult(HealthTrayStopped, err), err
	}
	if hooks.TrayRunning(home) {
		return HealthRepairResult{
			ActionID: HealthTrayStopped,
			Repaired: true,
			Changed:  false,
			Health:   a.inspectHealthLocked(),
		}, nil
	}
	if err := hooks.StartTray(home); err != nil {
		return a.failedRepairResult(HealthTrayStopped, err), err
	}
	if !hooks.TrayRunning(home) {
		err := errors.New("system tray did not confirm running after launch")
		return a.failedRepairResult(HealthTrayStopped, err), err
	}
	return HealthRepairResult{
		ActionID: HealthTrayStopped,
		Repaired: true,
		Changed:  true,
		Health:   a.inspectHealthLocked(),
	}, nil
}

func (a *API) repairMissingWatches(targetID int64, actionID string) (HealthRepairResult, error) {
	watches, err := a.readWatchesLocked()
	if err != nil {
		return a.failedRepairResult(actionID, err), err
	}
	targets, err := a.selectBrokenWatches(watches, targetID)
	if err != nil {
		return a.failedRepairResult(actionID, err), err
	}
	removed, removeErr := a.removeBrokenWatches(targets)
	after := a.inspectHealthLocked()
	if removeErr != nil {
		return HealthRepairResult{
			ActionID:     actionID,
			Repaired:     false,
			Changed:      len(removed) > 0,
			RemovedPaths: list(removed),
			Error:        removeErr.Error(),
			Health:       after,
		}, removeErr
	}
	return HealthRepairResult{
		ActionID:     actionID,
		Repaired:     true,
		Changed:      len(removed) > 0,
		RemovedPaths: list(removed),
		Health:       after,
	}, nil
}

func (a *API) readWatchesLocked() ([]MissingWatchDir, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	policies, err := a.deps.Service.Watches()
	if err != nil {
		return nil, err
	}
	out := make([]MissingWatchDir, len(policies))
	for i, p := range policies {
		reason := ""
		if _, watchErr := a.deps.Service.WatchPath(p); watchErr != nil {
			reason = watchErr.Error()
		}
		out[i] = MissingWatchDir{ID: p.ID, Path: p.Path, Reason: reason}
	}
	return out, nil
}

func (a *API) selectBrokenWatches(all []MissingWatchDir, targetID int64) ([]MissingWatchDir, error) {
	if targetID == 0 {
		var broken []MissingWatchDir
		for _, w := range all {
			if w.Reason != "" {
				broken = append(broken, w)
			}
		}
		return broken, nil
	}
	for _, w := range all {
		if w.ID != targetID {
			continue
		}
		if w.Reason == "" {
			return nil, fmt.Errorf("folder policy #%d is accessible and cannot be removed by health repair", targetID)
		}
		return []MissingWatchDir{w}, nil
	}
	return nil, fmt.Errorf("no folder policy #%d", targetID)
}

func (a *API) removeBrokenWatches(targets []MissingWatchDir) ([]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var removed []string
	var errs []error
	for _, target := range targets {
		a.cancelWatchScan(target.ID)
		if err := a.deps.Service.RemoveWatchID(target.ID); err != nil {
			errs = append(errs, err)
			continue
		}
		removed = append(removed, target.Path)
	}
	if policies, listErr := a.deps.Service.Watches(); listErr == nil {
		a.syncWatchScans(policies)
	}
	return removed, errors.Join(errs...)
}

func (a *API) repairOpenVaultDir(hooks HealthHooks) (HealthRepairResult, error) {
	target, err := a.resolveVaultOpenTarget()
	if err != nil {
		return a.failedRepairResult(HealthActionOpenVault, err), err
	}
	if err := hooks.OpenDir(target); err != nil {
		return a.failedRepairResult(HealthActionOpenVault, err), err
	}
	return HealthRepairResult{
		ActionID: HealthActionOpenVault,
		Repaired: true,
		Changed:  false,
		Message:  target,
		Health:   a.inspectHealthLocked(),
	}, nil
}

func (a *API) resolveVaultOpenTarget() (string, error) {
	home := filepath.Clean(a.deps.Service.Store.Home)
	graveyard := filepath.Join(home, "graveyard")
	for _, candidate := range []string{graveyard, home} {
		info, err := os.Stat(candidate)
		if err == nil && info.IsDir() {
			return candidate, nil
		}
	}
	return "", fmt.Errorf("vault directory does not exist: %s", home)
}

func (a *API) repairAllIssues(hooks HealthHooks) (HealthRepairResult, error) {
	before := a.inspectHealthLocked()
	var changed bool
	var removed []string
	var errs []error
	for _, action := range orderedAutoRepairActions(before.Issues) {
		res, err := a.runOneAutoRepair(action, hooks)
		changed = changed || res.Changed
		removed = append(removed, res.RemovedPaths...)
		if err != nil {
			errs = append(errs, err)
		}
	}
	after := a.inspectHealthLocked()
	joined := errors.Join(errs...)
	return HealthRepairResult{
		ActionID:     HealthActionRepairAll,
		Repaired:     joined == nil,
		Changed:      changed,
		RemovedPaths: list(removed),
		Error:        errorText(joined),
		Health:       after,
	}, nil
}

func orderedAutoRepairActions(issues []HealthIssue) []string {
	has := map[string]bool{}
	for _, issue := range issues {
		if issue.CanAutoRepair {
			has[issue.ID] = true
		}
	}
	order := []string{
		HealthDaemonStopped,
		HealthTrayStopped,
		HealthAutostartDisabled,
		HealthMissingWatchDirs,
	}
	var actions []string
	for _, id := range order {
		if has[id] {
			actions = append(actions, id)
		}
	}
	return actions
}

func (a *API) runOneAutoRepair(action string, hooks HealthHooks) (HealthRepairResult, error) {
	switch action {
	case HealthDaemonStopped:
		return a.repairDaemonStopped(hooks)
	case HealthTrayStopped:
		return a.repairTrayStopped(hooks)
	case HealthAutostartDisabled:
		return a.repairAutostartDisabled(hooks)
	case HealthMissingWatchDirs:
		return a.repairMissingWatches(0, HealthMissingWatchDirs)
	default:
		return HealthRepairResult{}, fmt.Errorf("unknown health repair action %q", action)
	}
}

func (a *API) failedRepairResult(actionID string, err error) HealthRepairResult {
	return HealthRepairResult{
		ActionID: actionID,
		Repaired: false,
		Changed:  false,
		Error:    errorText(err),
		Health:   a.inspectHealthLocked(),
	}
}

// ensureTrayStarted safely brings up the single resident tray instance without
// spawning duplicate processes. If a headless daemon is running without tray,
// it stops the headless process first before launching the tray resident.
func ensureTrayStarted(home string, hooks HealthHooks) error {
	if hooks.TrayRunning(home) {
		return nil
	}
	if hooks.DaemonRunning(home) && hooks.StopDaemon != nil {
		if err := hooks.StopDaemon(home); err != nil {
			return fmt.Errorf("stop headless daemon before launching tray: %w", err)
		}
	}
	if err := hooks.StartDaemon(home); err != nil {
		return err
	}
	deadline := time.Now().Add(trayReadyWait)
	for !hooks.TrayRunning(home) {
		if !time.Now().Before(deadline) {
			return errors.New("tray icon did not become ready after launch")
		}
		time.Sleep(100 * time.Millisecond)
	}
	return nil
}
