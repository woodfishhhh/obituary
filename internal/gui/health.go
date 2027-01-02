package gui

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/config"
	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/runkey"
)

const (
	HealthDaemonStopped     = "daemon_stopped"
	HealthAutostartDisabled = "autostart_disabled"
	HealthTrayStopped       = "tray_stopped"
	HealthAppBundleLocation = "app_bundle_location"
	HealthMissingWatchDirs  = "missing_watch_dirs"
	HealthVaultWarning      = "vault_warning"
	HealthActionOpenVault   = "open_vault_dir"
	HealthActionRepairAll   = "repair_all"

	vaultLowFreeBytes     = 2 << 30 // 2 GiB
	vaultQuotaWarnPercent = 85
)

// VaultHealth describes read-only accessibility and free-space facts for the
// graveyard/data directory.
type VaultHealth struct {
	Path       string
	Writable   bool
	FreeBytes  uint64
	TotalBytes uint64
	Error      string
}

// HealthHooks overrides OS-level daemon, tray, and vault probes in tests.
// Production leaves Dependencies.Health nil and uses platform defaults.
type HealthHooks struct {
	DaemonSupported   func() bool
	DaemonRunning     func(home string) bool
	StartDaemon       func(home string) error
	StopDaemon        func(home string) error
	SupervisorProblem func(home string) (string, error)
	ResidentAutostart func(home string) bool
	TraySupported     func() bool
	TrayRunning       func(home string) bool
	StartTray         func(home string) error
	BundleLocation    func(exe string) (reason, bundle string)
	LoginItemDisabled func(home string) (bool, string)
	ProbeVault        func(home, graveyard string) VaultHealth
	OpenDir           func(path string) error
	planAutostart     func(store runkey.Registry, daemon, home, config string, enabled bool) (*app.AutostartPlan, error)
}

// MissingWatchDir identifies one configured folder policy whose target
// directory is currently missing, inaccessible, or replaced on disk.
type MissingWatchDir struct {
	ID     int64  `json:"id"`
	Path   string `json:"path"`
	Reason string `json:"reason,omitempty"`
}

// HealthIssue represents one actionable, user-facing protection anomaly.
type HealthIssue struct {
	ID             string            `json:"id"`
	Severity       string            `json:"severity"`
	ActionID       string            `json:"actionId,omitempty"`
	CanAutoRepair  bool              `json:"canAutoRepair"`
	ReasonCode     string            `json:"reasonCode,omitempty"`
	Detail         string            `json:"detail,omitempty"`
	Path           string            `json:"path,omitempty"`
	Paths          []string          `json:"paths,omitempty"`
	MissingWatches []MissingWatchDir `json:"missingWatches,omitempty"`
	FreeBytes      int64             `json:"freeBytes,omitempty"`
	UsedBytes      int64             `json:"usedBytes,omitempty"`
	LimitBytes     int64             `json:"limitBytes,omitempty"`
}

// HealthSummary aggregates read-only desktop protection health checks.
type HealthSummary struct {
	Healthy          bool          `json:"healthy"`
	DaemonRunning    bool          `json:"daemonRunning"`
	AutostartEnabled bool          `json:"autostartEnabled"`
	TraySupported    bool          `json:"traySupported"`
	TrayRunning      bool          `json:"trayRunning"`
	VaultPath        string        `json:"vaultPath"`
	Issues           []HealthIssue `json:"issues"`
	CheckedAt        time.Time     `json:"checkedAt"`
}

// HealthRepairResult reports the verified outcome of RepairHealthAction.
type HealthRepairResult struct {
	ActionID     string        `json:"actionId"`
	Repaired     bool          `json:"repaired"`
	Changed      bool          `json:"changed"`
	RemovedPaths []string      `json:"removedPaths,omitempty"`
	Message      string        `json:"message,omitempty"`
	Error        string        `json:"error,omitempty"`
	Health       HealthSummary `json:"health"`
}

// HealthSummary runs read-only health checks for daemon, autostart, tray,
// watched folders, and vault storage so the GUI can surface one-click repairs.
func (a *API) HealthSummary() (HealthSummary, error) {
	a.healthMu.Lock()
	defer a.healthMu.Unlock()
	return a.inspectHealthLocked(), nil
}

func (a *API) resolveHealthHooks() HealthHooks {
	hooks := platformHealthHooks()
	if override := a.deps.Health; override != nil {
		overlayHealthHooks(&hooks, override)
	}
	if hooks.StartTray == nil {
		hooks.StartTray = func(home string) error {
			return ensureTrayStarted(home, hooks)
		}
	}
	if hooks.planAutostart == nil {
		hooks.planAutostart = app.PlanAutostart
	}
	return hooks
}

func overlayHealthHooks(dst, src *HealthHooks) {
	if src.DaemonSupported != nil {
		dst.DaemonSupported = src.DaemonSupported
	}
	if src.DaemonRunning != nil {
		dst.DaemonRunning = src.DaemonRunning
	}
	if src.StartDaemon != nil {
		dst.StartDaemon = src.StartDaemon
	}
	if src.StopDaemon != nil {
		dst.StopDaemon = src.StopDaemon
	}
	if src.SupervisorProblem != nil {
		dst.SupervisorProblem = src.SupervisorProblem
	}
	if src.ResidentAutostart != nil {
		dst.ResidentAutostart = src.ResidentAutostart
	}
	if src.TraySupported != nil {
		dst.TraySupported = src.TraySupported
	}
	if src.TrayRunning != nil {
		dst.TrayRunning = src.TrayRunning
	}
	if src.StartTray != nil {
		dst.StartTray = src.StartTray
	}
	if src.BundleLocation != nil {
		dst.BundleLocation = src.BundleLocation
	}
	if src.LoginItemDisabled != nil {
		dst.LoginItemDisabled = src.LoginItemDisabled
	}
	if src.ProbeVault != nil {
		dst.ProbeVault = src.ProbeVault
	}
	if src.OpenDir != nil {
		dst.OpenDir = src.OpenDir
	}
	if src.planAutostart != nil {
		dst.planAutostart = src.planAutostart
	}
}

type autostartHealth struct {
	supported  bool
	enabled    bool
	reasonCode string
	detail     string
	repairable bool
}

func (a *API) inspectHealthLocked() HealthSummary {
	hooks := a.resolveHealthHooks()
	home := a.deps.Service.Store.Home
	cfg, watches, storeErr := a.readHealthInputs()

	daemonSupported := hooks.DaemonSupported()
	daemonRunning := daemonSupported && hooks.DaemonRunning(home)
	autostart := a.checkAutostartStatus(hooks)
	bundleReason, bundlePath := a.checkBundleLocation(hooks)
	if bundleReason != "" {
		autostart.repairable = false
	}
	traySupported := hooks.TraySupported()
	trayRunning := traySupported && hooks.TrayRunning(home)

	issues := a.collectRuntimeIssues(home, hooks, cfg, daemonSupported, daemonRunning, autostart, bundleReason, bundlePath, traySupported, trayRunning)
	if issue, ok := a.checkMissingWatchesIssue(watches); ok {
		issues = append(issues, issue)
	}
	vaultPath := filepath.Join(home, "graveyard")
	if issue, path, ok := a.checkVaultIssue(hooks, cfg, storeErr); ok {
		vaultPath = path
		issues = append(issues, issue)
	} else if path != "" {
		vaultPath = path
	}
	return HealthSummary{
		Healthy:          len(issues) == 0,
		DaemonRunning:    daemonRunning,
		AutostartEnabled: autostart.enabled,
		TraySupported:    traySupported,
		TrayRunning:      trayRunning,
		VaultPath:        vaultPath,
		Issues:           list(issues),
		CheckedAt:        a.deps.Now().UTC(),
	}
}

func (a *API) checkBundleLocation(hooks HealthHooks) (string, string) {
	if hooks.BundleLocation == nil {
		return "", ""
	}
	return hooks.BundleLocation(a.deps.Executable)
}

func (a *API) collectRuntimeIssues(
	home string,
	hooks HealthHooks,
	cfg config.Config,
	daemonSupported, daemonRunning bool,
	autostart autostartHealth,
	bundleReason, bundlePath string,
	traySupported, trayRunning bool,
) []HealthIssue {
	issues := make([]HealthIssue, 0, 6)
	if bundleReason != "" {
		issues = append(issues, HealthIssue{
			ID:            HealthAppBundleLocation,
			Severity:      "warning",
			CanAutoRepair: false,
			ReasonCode:    bundleReason,
			Path:          bundlePath,
		})
	}
	if daemonSupported && !daemonRunning {
		issues = append(issues, buildDaemonIssue(home, hooks))
	}
	if autostart.supported && !autostart.enabled {
		issues = append(issues, HealthIssue{
			ID:            HealthAutostartDisabled,
			Severity:      "warning",
			ActionID:      HealthAutostartDisabled,
			CanAutoRepair: autostart.repairable,
			ReasonCode:    autostart.reasonCode,
			Detail:        autostart.detail,
		})
	}
	if traySupported && daemonRunning && cfg.UI.Tray && !trayRunning {
		issues = append(issues, HealthIssue{
			ID:            HealthTrayStopped,
			Severity:      "warning",
			ActionID:      HealthTrayStopped,
			CanAutoRepair: true,
		})
	}
	return issues
}

func (a *API) readHealthInputs() (config.Config, []ledger.WatchPolicy, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	cfg, err := a.readConfig()
	if err != nil {
		cfg = config.Default()
	}
	state, storeErr := a.deps.Service.Store.Inspect()
	return cfg, state.Watches, storeErr
}

func buildDaemonIssue(home string, hooks HealthHooks) HealthIssue {
	issue := HealthIssue{
		ID:            HealthDaemonStopped,
		Severity:      "error",
		ActionID:      HealthDaemonStopped,
		CanAutoRepair: true,
	}
	if hooks.LoginItemDisabled != nil {
		if disabled, detail := hooks.LoginItemDisabled(home); disabled {
			issue.ReasonCode = "login_item_disabled"
			issue.Detail = detail
			return issue
		}
	}
	if hooks.SupervisorProblem != nil {
		if problem, err := hooks.SupervisorProblem(home); err == nil && problem != "" {
			issue.ReasonCode = "supervision"
			issue.Detail = problem
		}
	}
	return issue
}

func resolvePlanAutostart(hooks HealthHooks) func(runkey.Registry, string, string, string, bool) (*app.AutostartPlan, error) {
	if hooks.planAutostart != nil {
		return hooks.planAutostart
	}
	return app.PlanAutostart
}

func (a *API) checkAutostartStatus(hooks HealthHooks) autostartHealth {
	home := a.deps.Service.Store.Home
	planFn := resolvePlanAutostart(hooks)
	a.mu.Lock()
	plan, err := planFn(a.deps.RunKey, a.deps.Daemon, home, a.deps.ConfigDir, false)
	a.mu.Unlock()
	// Query OS scheduled-task / systemd autostart outside a.mu so subprocess
	// calls never stall unrelated Wails API reads; a.healthMu serializes health.
	resident := hooks.ResidentAutostart != nil && hooks.ResidentAutostart(home)
	if err != nil {
		if resident {
			return checkLoginItemOverride(home, hooks, autostartHealth{supported: true, enabled: true, repairable: true})
		}
		if errors.Is(err, corefs.ErrUnsupported) {
			return autostartHealth{}
		}
		return autostartHealth{supported: true, detail: err.Error()}
	}
	enabled := (plan != nil && plan.Before != "") || resident
	return checkLoginItemOverride(home, hooks, autostartHealth{supported: true, enabled: enabled, repairable: true})
}

func checkLoginItemOverride(home string, hooks HealthHooks, st autostartHealth) autostartHealth {
	if !st.enabled || hooks.LoginItemDisabled == nil {
		return st
	}
	if disabled, detail := hooks.LoginItemDisabled(home); disabled {
		st.enabled = false
		st.reasonCode = "login_item_disabled"
		st.detail = detail
		st.repairable = false
	}
	return st
}

func (a *API) checkMissingWatchesIssue(watches []ledger.WatchPolicy) (HealthIssue, bool) {
	missing := a.findMissingWatches(watches)
	if len(missing) == 0 {
		return HealthIssue{}, false
	}
	paths := make([]string, len(missing))
	for i, item := range missing {
		paths[i] = item.Path
	}
	return HealthIssue{
		ID:             HealthMissingWatchDirs,
		Severity:       "warning",
		ActionID:       HealthMissingWatchDirs,
		CanAutoRepair:  true,
		Paths:          paths,
		MissingWatches: missing,
	}, true
}

func (a *API) findMissingWatches(watches []ledger.WatchPolicy) []MissingWatchDir {
	var missing []MissingWatchDir
	for _, policy := range watches {
		if _, err := a.deps.Service.WatchPath(policy); err != nil {
			missing = append(missing, MissingWatchDir{
				ID:     policy.ID,
				Path:   policy.Path,
				Reason: err.Error(),
			})
		}
	}
	return missing
}

func (a *API) checkVaultIssue(hooks HealthHooks, cfg config.Config, storeErr error) (HealthIssue, string, bool) {
	home := a.deps.Service.Store.Home
	graveyardDir := filepath.Join(home, "graveyard")
	probe := hooks.ProbeVault(home, graveyardDir)
	path := probe.Path
	if path == "" {
		path = graveyardDir
	}
	if storeErr != nil {
		return HealthIssue{
			ID:         HealthVaultWarning,
			Severity:   "error",
			ActionID:   HealthActionOpenVault,
			ReasonCode: "store_error",
			Detail:     storeErr.Error(),
			Path:       path,
		}, path, true
	}
	if !probe.Writable {
		return HealthIssue{
			ID:         HealthVaultWarning,
			Severity:   "error",
			ActionID:   HealthActionOpenVault,
			ReasonCode: "readonly",
			Detail:     probe.Error,
			Path:       path,
		}, path, true
	}
	if issue, ok := a.checkVaultQuotaIssue(cfg, path); ok {
		return issue, path, true
	}
	if probe.TotalBytes > 0 && probe.FreeBytes < vaultLowFreeBytes {
		return HealthIssue{
			ID:         HealthVaultWarning,
			Severity:   "warning",
			ActionID:   HealthActionOpenVault,
			ReasonCode: "low_disk_space",
			Path:       path,
			FreeBytes:  int64(probe.FreeBytes),
		}, path, true
	}
	return HealthIssue{}, path, false
}

func (a *API) checkVaultQuotaIssue(cfg config.Config, path string) (HealthIssue, bool) {
	maxBytes := cfg.Graveyard.MaxBytes()
	if maxBytes <= 0 {
		return HealthIssue{}, false
	}
	a.mu.Lock()
	_, usedBytes, err := a.deps.Service.GraveyardDiskUsage()
	a.mu.Unlock()
	if err != nil {
		return HealthIssue{}, false
	}
	threshold := (maxBytes * vaultQuotaWarnPercent) / 100
	if usedBytes < threshold {
		return HealthIssue{}, false
	}
	return HealthIssue{
		ID:         HealthVaultWarning,
		Severity:   "warning",
		ActionID:   HealthActionOpenVault,
		ReasonCode: "quota_tight",
		Path:       path,
		UsedBytes:  usedBytes,
		LimitBytes: maxBytes,
	}, true
}

func resolveVaultProbeTarget(home, graveyard string) (probePath, displayPath string, err error) {
	if info, statErr := os.Stat(graveyard); statErr == nil {
		if !info.IsDir() {
			return "", graveyard, errors.New("graveyard path is not a directory")
		}
		return graveyard, graveyard, nil
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "", graveyard, statErr
	}
	if info, statErr := os.Stat(home); statErr == nil {
		if !info.IsDir() {
			return "", home, errors.New("data path is not a directory")
		}
		return home, home, nil
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "", home, statErr
	}
	return nearestExistingDir(home), home, nil
}

func nearestExistingDir(start string) string {
	cur := filepath.Clean(start)
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return start
		}
		if info, err := os.Stat(parent); err == nil && info.IsDir() {
			return parent
		}
		cur = parent
	}
}
