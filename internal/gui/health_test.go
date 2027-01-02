package gui

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/app"
	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/runkey"
	"github.com/woodfishhhh/obituary/internal/testenv"
)

type fakeHealthEnv struct {
	mu                sync.Mutex
	daemonSupported   bool
	daemonRunning     bool
	startDaemonErr    error
	startDaemonNoOp   bool
	startDaemonCalls  int
	stopDaemonCalls   int
	supervisorProblem string
	residentAutostart bool
	traySupported     bool
	trayRunning       bool
	startTrayCalls    int
	startTrayErr      error
	vault             VaultHealth
	openedDirs        []string
	openDirErr        error
}

func newHealthyEnv(home string) *fakeHealthEnv {
	return &fakeHealthEnv{
		daemonSupported:   true,
		daemonRunning:     true,
		residentAutostart: true,
		traySupported:     true,
		trayRunning:       true,
		vault: VaultHealth{
			Path:       filepath.Join(home, "graveyard"),
			Writable:   true,
			FreeBytes:  50 << 30,
			TotalBytes: 200 << 30,
		},
	}
}

func (f *fakeHealthEnv) hooks() *HealthHooks {
	return &HealthHooks{
		DaemonSupported: func() bool {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.daemonSupported
		},
		DaemonRunning: func(string) bool {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.daemonRunning
		},
		StartDaemon: func(string) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.startDaemonCalls++
			if f.startDaemonErr != nil {
				return f.startDaemonErr
			}
			if !f.startDaemonNoOp {
				f.daemonRunning = true
				if f.traySupported {
					f.trayRunning = true
				}
			}
			return nil
		},
		StopDaemon: func(string) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.stopDaemonCalls++
			f.daemonRunning = false
			f.trayRunning = false
			return nil
		},
		SupervisorProblem: func(string) (string, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.supervisorProblem, nil
		},
		ResidentAutostart: func(string) bool {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.residentAutostart
		},
		TraySupported: func() bool {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.traySupported
		},
		TrayRunning: func(string) bool {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.trayRunning
		},
		ProbeVault: func(string, string) VaultHealth {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.vault
		},
		OpenDir: func(path string) error {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.openDirErr != nil {
				return f.openDirErr
			}
			f.openedDirs = append(f.openedDirs, path)
			return nil
		},
	}
}

func fixtureWithHealth(t *testing.T) (*API, string, *fakeHealthEnv) {
	t.Helper()
	a, root := fixture(t)
	env := newHealthyEnv(a.deps.Service.Store.Home)
	a.deps.Health = env.hooks()
	return a, root, env
}

func findHealthIssue(summary HealthSummary, id string) (HealthIssue, bool) {
	for _, issue := range summary.Issues {
		if issue.ID == id {
			return issue, true
		}
	}
	return HealthIssue{}, false
}

func TestHealthSummaryHealthyHasZeroIssues(t *testing.T) {
	a, _, _ := fixtureWithHealth(t)
	summary, err := a.HealthSummary()
	if err != nil {
		t.Fatal(err)
	}
	if !summary.Healthy || len(summary.Issues) != 0 {
		t.Fatalf("expected healthy summary with 0 issues, got %+v", summary)
	}
	if !summary.DaemonRunning || !summary.AutostartEnabled || !summary.TrayRunning {
		t.Fatalf("expected active runtime flags, got %+v", summary)
	}
}

func TestHealthDaemonStoppedDetectRepairAndFailClosed(t *testing.T) {
	a, _, env := fixtureWithHealth(t)
	env.daemonRunning = false
	env.trayRunning = false
	env.supervisorProblem = "resident daemon was intentionally stopped"

	summary, err := a.HealthSummary()
	if err != nil {
		t.Fatal(err)
	}
	if summary.Healthy {
		t.Fatalf("expected unhealthy summary: %+v", summary)
	}
	issue, ok := findHealthIssue(summary, HealthDaemonStopped)
	if !ok || !issue.CanAutoRepair || issue.ReasonCode != "supervision" || !strings.Contains(issue.Detail, "intentionally stopped") {
		t.Fatalf("unexpected daemon issue: %+v", issue)
	}
	// Do not duplicate tray_stopped when daemon itself is stopped (starting daemon starts tray).
	if _, dup := findHealthIssue(summary, HealthTrayStopped); dup {
		t.Fatalf("tray_stopped should not duplicate daemon_stopped: %+v", summary.Issues)
	}

	// If StartDaemon succeeds without daemon actually reporting running, repair must fail honestly.
	env.startDaemonNoOp = true
	res, err := a.RepairHealthAction(HealthDaemonStopped)
	if err == nil || res.Repaired {
		t.Fatalf("expected verification failure when daemon stays stopped, got res=%+v err=%v", res, err)
	}

	// Real start succeeds and clears daemon_stopped.
	env.startDaemonNoOp = false
	res, err = a.RepairHealthAction(HealthDaemonStopped)
	if err != nil || !res.Repaired || !res.Changed || !res.Health.Healthy {
		t.Fatalf("expected verified daemon repair, got res=%+v err=%v", res, err)
	}
	if env.startDaemonCalls != 2 {
		t.Fatalf("expected 2 start attempts, got %d", env.startDaemonCalls)
	}
	// Repeat call is an idempotent no-op.
	res2, err := a.RepairHealthAction(HealthDaemonStopped)
	if err != nil || !res2.Repaired || res2.Changed || env.startDaemonCalls != 2 {
		t.Fatalf("expected idempotent repeat, got res=%+v err=%v calls=%d", res2, err, env.startDaemonCalls)
	}
}

func TestHealthAutostartDisabledDetectAndRepair(t *testing.T) {
	testenv.WindowsOnly(t, "Windows RunKey autostart fixture")
	a, _, env := fixtureWithHealth(t)
	env.residentAutostart = false

	summary, err := a.HealthSummary()
	if err != nil {
		t.Fatal(err)
	}
	issue, ok := findHealthIssue(summary, HealthAutostartDisabled)
	if !ok || !issue.CanAutoRepair {
		t.Fatalf("expected repairable autostart_disabled, got %+v", summary)
	}

	res, err := a.RepairHealthAction(HealthAutostartDisabled)
	if err != nil || !res.Repaired || !res.Changed || !res.Health.Healthy || !res.Health.AutostartEnabled {
		t.Fatalf("expected verified autostart repair, got res=%+v err=%v", res, err)
	}

	// Idempotent repeat does not report changed.
	res2, err := a.RepairHealthAction(HealthAutostartDisabled)
	if err != nil || !res2.Repaired || res2.Changed {
		t.Fatalf("expected idempotent autostart repeat, got res=%+v err=%v", res2, err)
	}
}

func TestHealthAutostartPreservesForeignRunKey(t *testing.T) {
	testenv.WindowsOnly(t, "Windows RunKey autostart fixture")
	a, _, env := fixtureWithHealth(t)
	env.residentAutostart = false
	plan, err := a.PlanAutostart(true)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.deps.RunKey.CompareAndSwap(plan.Changes[0].Target, runkey.Value{}, runkey.StringValue(`"C:\other\app.exe"`)); err != nil {
		t.Fatal(err)
	}
	summary, err := a.HealthSummary()
	if err != nil {
		t.Fatal(err)
	}
	issue, ok := findHealthIssue(summary, HealthAutostartDisabled)
	if !ok || issue.CanAutoRepair || issue.Detail == "" {
		t.Fatalf("foreign Run value should not be auto-repairable: %+v", issue)
	}
	if res, err := a.RepairHealthAction(HealthAutostartDisabled); err == nil || res.Repaired {
		t.Fatalf("repair must refuse foreign Run value, got res=%+v err=%v", res, err)
	}
}

func TestHealthTrayStoppedDetectRespectsConfigAndNoDuplicateLaunch(t *testing.T) {
	a, _, env := fixtureWithHealth(t)
	env.daemonRunning = true
	env.trayRunning = false

	summary, err := a.HealthSummary()
	if err != nil {
		t.Fatal(err)
	}
	if issue, ok := findHealthIssue(summary, HealthTrayStopped); !ok || !issue.CanAutoRepair {
		t.Fatalf("expected repairable tray_stopped, got %+v", summary)
	}

	// If user explicitly hid tray icon in config.toml, do not emit false-positive tray_stopped.
	cfgPath := filepath.Join(a.deps.ConfigDir, "config.toml")
	write(t, cfgPath, "[ui]\ntray = false\n")
	hiddenSummary, err := a.HealthSummary()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := findHealthIssue(hiddenSummary, HealthTrayStopped); ok {
		t.Fatalf("hidden tray config must not false-positive tray_stopped: %+v", hiddenSummary.Issues)
	}

	// Restore tray=true and repair via default ensureTrayStarted (stops headless daemon, starts tray once).
	write(t, cfgPath, "[ui]\ntray = true\n")
	res, err := a.RepairHealthAction(HealthTrayStopped)
	if err != nil || !res.Repaired || !res.Changed || !res.Health.TrayRunning || !res.Health.Healthy {
		t.Fatalf("expected verified tray launch, got res=%+v err=%v", res, err)
	}
	if env.stopDaemonCalls != 1 || env.startDaemonCalls != 1 {
		t.Fatalf("expected single headless->tray handoff, stop=%d start=%d", env.stopDaemonCalls, env.startDaemonCalls)
	}

	// Calling tray_stopped again when tray is already running must not launch a duplicate.
	res2, err := a.RepairHealthAction(HealthTrayStopped)
	if err != nil || !res2.Repaired || res2.Changed || env.startDaemonCalls != 1 {
		t.Fatalf("expected zero duplicate tray launches, got res=%+v err=%v starts=%d", res2, err, env.startDaemonCalls)
	}
}

func TestHealthMissingWatchDirsDetectAndSafeRemovalWithoutDiskDelete(t *testing.T) {
	a, root, _ := fixtureWithHealth(t)
	healthyDir := filepath.Join(root, "keep-watch")
	missingDir := filepath.Join(root, "gone-watch")
	keepFile := filepath.Join(healthyDir, "important.txt")
	write(t, keepFile, "never delete me")
	if err := os.MkdirAll(missingDir, 0o700); err != nil {
		t.Fatal(err)
	}

	keepPolicy, err := a.SetWatchApproved(healthyDir, "7d", "first-seen")
	if err != nil || keepPolicy.Error != "" {
		t.Fatalf("set healthy watch: %+v %v", keepPolicy, err)
	}
	gonePolicy, err := a.SetWatchApproved(missingDir, "7d", "first-seen")
	if err != nil || gonePolicy.Error != "" {
		t.Fatalf("set missing watch: %+v %v", gonePolicy, err)
	}
	if err := os.RemoveAll(missingDir); err != nil {
		t.Fatal(err)
	}

	summary, err := a.HealthSummary()
	if err != nil {
		t.Fatal(err)
	}
	issue, ok := findHealthIssue(summary, HealthMissingWatchDirs)
	if !ok || !issue.CanAutoRepair || len(issue.MissingWatches) != 1 || issue.MissingWatches[0].ID != gonePolicy.Policy.ID {
		t.Fatalf("expected single missing watch dir, got %+v", issue)
	}

	// Refuses to remove an accessible healthy watch via single-ID health action.
	healthyAction := HealthMissingWatchDirs + ":" + strconv.FormatInt(keepPolicy.Policy.ID, 10)
	if res, err := a.RepairHealthAction(healthyAction); err == nil || res.Repaired {
		t.Fatalf("healthy watch must not be removable via health repair, got res=%+v err=%v", res, err)
	}

	// Removes missing watch cleanly without touching healthy watch or files on disk.
	res, err := a.RepairHealthAction(HealthMissingWatchDirs)
	if err != nil || !res.Repaired || !res.Changed || !res.Health.Healthy {
		t.Fatalf("expected clean missing watch removal, got res=%+v err=%v", res, err)
	}
	if len(res.RemovedPaths) != 1 || res.RemovedPaths[0] != gonePolicy.Policy.Path {
		t.Fatalf("unexpected removedPaths: %+v", res.RemovedPaths)
	}
	watches, err := a.Watches()
	if err != nil || len(watches.Policies) != 1 || watches.Policies[0].ID != keepPolicy.Policy.ID {
		t.Fatalf("expected healthy watch preserved, got %+v %v", watches, err)
	}
	if data, err := os.ReadFile(keepFile); err != nil || string(data) != "never delete me" {
		t.Fatalf("disk file must remain intact: %q %v", data, err)
	}
}

func TestHealthVaultWarningsAndOpenVaultDir(t *testing.T) {
	a, root, env := fixtureWithHealth(t)
	if err := os.MkdirAll(a.deps.Service.Store.Home, 0o700); err != nil {
		t.Fatal(err)
	}

	// 1. Read-only / inaccessible vault.
	env.vault.Writable = false
	env.vault.Error = "access is denied"
	summary, err := a.HealthSummary()
	if err != nil {
		t.Fatal(err)
	}
	issue, ok := findHealthIssue(summary, HealthVaultWarning)
	if !ok || issue.CanAutoRepair || issue.ReasonCode != "readonly" || issue.Severity != "error" {
		t.Fatalf("expected readonly vault_warning, got %+v", issue)
	}

	// 2. Low disk space.
	env.vault.Writable = true
	env.vault.Error = ""
	env.vault.FreeBytes = 512 << 20
	summary, err = a.HealthSummary()
	if err != nil {
		t.Fatal(err)
	}
	issue, ok = findHealthIssue(summary, HealthVaultWarning)
	if !ok || issue.ReasonCode != "low_disk_space" || issue.FreeBytes != 512<<20 {
		t.Fatalf("expected low_disk_space vault_warning, got %+v", issue)
	}

	// 3. Quota tight (>= 85% of graveyard.max_size).
	env.vault.FreeBytes = 50 << 30
	write(t, filepath.Join(a.deps.ConfigDir, "config.toml"), "[graveyard]\nmax_size = \"1000\"\n")
	payload := filepath.Join(root, "big.bin")
	write(t, payload, strings.Repeat("x", 900))
	if _, err := a.deps.Service.Bury([]string{payload}, false, ""); err != nil {
		t.Fatal(err)
	}
	summary, err = a.HealthSummary()
	if err != nil {
		t.Fatal(err)
	}
	issue, ok = findHealthIssue(summary, HealthVaultWarning)
	if !ok || issue.ReasonCode != "quota_tight" || issue.UsedBytes != 900 || issue.LimitBytes != 1000 {
		t.Fatalf("expected quota_tight vault_warning, got %+v", issue)
	}

	// Open vault directory action targets backend-resolved directory only.
	res, err := a.RepairHealthAction(HealthActionOpenVault)
	if err != nil || !res.Repaired || len(env.openedDirs) != 1 || env.openedDirs[0] != filepath.Join(a.deps.Service.Store.Home, "graveyard") {
		t.Fatalf("unexpected open_vault_dir result: res=%+v err=%v opened=%+v", res, err, env.openedDirs)
	}

	// 4. Corrupted ledger triggers store_error vault warning.
	breakStore(t, a)
	summary, err = a.HealthSummary()
	if err != nil {
		t.Fatal(err)
	}
	issue, ok = findHealthIssue(summary, HealthVaultWarning)
	if !ok || issue.ReasonCode != "store_error" || issue.Severity != "error" {
		t.Fatalf("expected store_error vault_warning, got %+v", issue)
	}
}

func TestHealthRepairActionRejectsUnknownAndTraversalIDs(t *testing.T) {
	a, _, _ := fixtureWithHealth(t)
	badIDs := []string{
		"",
		"unknown",
		"daemon_stopped ",
		"missing_watch_dirs:",
		"missing_watch_dirs:0",
		"missing_watch_dirs:-5",
		"missing_watch_dirs:+1",
		"missing_watch_dirs:../evil",
		"missing_watch_dirs:1/../2",
		"open_vault_dir:C:\\Windows",
	}
	for _, id := range badIDs {
		res, err := a.RepairHealthAction(id)
		if err == nil || res.Repaired {
			t.Fatalf("expected rejection for actionID %q, got res=%+v err=%v", id, res, err)
		}
	}
}

func TestHealthRepairAllAndPartialFailure(t *testing.T) {
	a, root, env := fixtureWithHealth(t)
	env.daemonRunning = false
	env.trayRunning = false
	env.vault.FreeBytes = 256 << 20 // non-auto-repairable warning remains intact

	missingDir := filepath.Join(root, "vanished")
	if err := os.MkdirAll(missingDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if reply, err := a.SetWatchApproved(missingDir, "7d", "first-seen"); err != nil || reply.Error != "" {
		t.Fatalf("setup watch: %+v %v", reply, err)
	}
	if err := os.RemoveAll(missingDir); err != nil {
		t.Fatal(err)
	}

	res, err := a.RepairHealthAction(HealthActionRepairAll)
	if err != nil || !res.Repaired || !res.Changed {
		t.Fatalf("expected repair_all success, got res=%+v err=%v", res, err)
	}
	if len(res.RemovedPaths) != 1 || !res.Health.DaemonRunning {
		t.Fatalf("unexpected repair_all state: %+v", res)
	}
	// Vault warning is guidance-only and stays reported until user handles disk space.
	if _, ok := findHealthIssue(res.Health, HealthVaultWarning); !ok {
		t.Fatalf("expected vault_warning to remain after repair_all, got %+v", res.Health.Issues)
	}

	// Inject failure on daemon start -> repair_all reports honest failure without erroring Wails payload.
	env.daemonRunning = false
	env.trayRunning = false
	env.startDaemonErr = errors.New("task scheduler unavailable")
	partial, err := a.RepairHealthAction(HealthActionRepairAll)
	if err != nil || partial.Repaired || !strings.Contains(partial.Error, "task scheduler unavailable") {
		t.Fatalf("expected honest failure in repair_all, got res=%+v err=%v", partial, err)
	}
}

func TestHealthConcurrentCallsAreRaceFreeAndDoNotDuplicateStart(t *testing.T) {
	a, _, env := fixtureWithHealth(t)
	env.daemonRunning = false
	env.trayRunning = false

	const workers = 12
	var wg sync.WaitGroup
	var errCount atomic.Int32
	wg.Add(workers)
	for i := range workers {
		go func(idx int) {
			defer wg.Done()
			switch idx % 3 {
			case 0:
				if _, err := a.HealthSummary(); err != nil {
					errCount.Add(1)
				}
			case 1:
				if res, err := a.RepairHealthAction(HealthDaemonStopped); err != nil || !res.Repaired {
					errCount.Add(1)
				}
			default:
				if res, err := a.RepairHealthAction(HealthTrayStopped); err != nil || !res.Repaired {
					errCount.Add(1)
				}
			}
		}(i)
	}
	wg.Wait()

	if errCount.Load() != 0 {
		t.Fatalf("concurrent health calls had %d errors", errCount.Load())
	}
	if env.startDaemonCalls != 1 {
		t.Fatalf("expected exactly 1 daemon start under concurrency, got %d", env.startDaemonCalls)
	}
	final, err := a.HealthSummary()
	if err != nil || !final.Healthy {
		t.Fatalf("expected healthy final state, got %+v %v", final, err)
	}
}

func TestDefaultProbeVaultHandlesWritableAndNonDir(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "home")
	grave := filepath.Join(home, "graveyard")
	if err := os.MkdirAll(grave, 0o700); err != nil {
		t.Fatal(err)
	}
	okProbe := defaultProbeVault(home, grave)
	if !okProbe.Writable || okProbe.Path != grave || okProbe.Error != "" {
		t.Fatalf("expected writable temp vault, got %+v", okProbe)
	}

	notDir := filepath.Join(root, "file-home")
	write(t, notDir, "not a directory")
	badProbe := defaultProbeVault(notDir, filepath.Join(notDir, "graveyard"))
	if badProbe.Writable || badProbe.Error == "" {
		t.Fatalf("expected non-dir vault failure, got %+v", badProbe)
	}

	// Ensure orderedAutoRepairActions keeps deterministic priority and excludes non-repairable issues.
	order := orderedAutoRepairActions([]HealthIssue{
		{ID: HealthVaultWarning, CanAutoRepair: false},
		{ID: HealthMissingWatchDirs, CanAutoRepair: true},
		{ID: HealthAutostartDisabled, CanAutoRepair: true},
		{ID: HealthDaemonStopped, CanAutoRepair: true},
	})
	want := []string{HealthDaemonStopped, HealthAutostartDisabled, HealthMissingWatchDirs}
	if !slices.Equal(order, want) {
		t.Fatalf("order=%v want=%v", order, want)
	}
}

func TestHealthRepairDaemonWaitsBrieflyForTrayReady(t *testing.T) {
	oldWait, oldPoll := daemonTrayReadyWait, daemonTrayPollInterval
	daemonTrayReadyWait = 60 * time.Millisecond
	daemonTrayPollInterval = 2 * time.Millisecond
	t.Cleanup(func() {
		daemonTrayReadyWait, daemonTrayPollInterval = oldWait, oldPoll
	})

	a, _, env := fixtureWithHealth(t)
	env.daemonRunning = false
	env.trayRunning = false

	var trayChecks atomic.Int32
	hooks := env.hooks()
	hooks.StartDaemon = func(string) error {
		env.mu.Lock()
		env.daemonRunning = true
		env.mu.Unlock()
		return nil
	}
	hooks.TrayRunning = func(string) bool {
		if !env.daemonRunning {
			return false
		}
		return trayChecks.Add(1) >= 3
	}
	a.deps.Health = hooks

	res, err := a.RepairHealthAction(HealthDaemonStopped)
	if err != nil || !res.Repaired || !res.Changed || !res.Health.Healthy || !res.Health.TrayRunning {
		t.Fatalf("expected daemon repair to wait briefly for tray readiness, got res=%+v err=%v", res, err)
	}
}

func TestHealthCheckAutostartDoesNotHoldServiceMutex(t *testing.T) {
	a, _, env := fixtureWithHealth(t)
	hooks := env.hooks()
	hooks.ResidentAutostart = func(string) bool {
		// Calling Summary() requires a.mu; if checkAutostartStatus held a.mu
		// across ResidentAutostart, this call would deadlock immediately.
		if _, err := a.Summary(); err != nil {
			t.Errorf("Summary() during ResidentAutostart failed: %v", err)
		}
		return true
	}
	a.deps.Health = hooks

	summary, err := a.HealthSummary()
	if err != nil || !summary.Healthy || !summary.AutostartEnabled {
		t.Fatalf("unexpected health summary: %+v %v", summary, err)
	}
}

func TestHealthCheckAutostartUnsupportedPlanUsesResidentAutostart(t *testing.T) {
	a, _, env := fixtureWithHealth(t)
	hooks := env.hooks()
	hooks.planAutostart = func(runkey.Registry, string, string, string, bool) (*app.AutostartPlan, error) {
		return nil, corefs.ErrUnsupported
	}
	hooks.ResidentAutostart = func(string) bool {
		if _, err := a.Summary(); err != nil {
			t.Errorf("Summary() during ResidentAutostart failed: %v", err)
		}
		env.mu.Lock()
		defer env.mu.Unlock()
		return env.residentAutostart
	}
	a.deps.Health = hooks

	// Resident autostart active: must report supported+enabled and repair is an idempotent no-op.
	env.residentAutostart = true
	summary, err := a.HealthSummary()
	if err != nil || !summary.Healthy || !summary.AutostartEnabled || len(summary.Issues) != 0 {
		t.Fatalf("expected healthy resident autostart summary, got summary=%+v err=%v", summary, err)
	}
	res, err := a.RepairHealthAction(HealthAutostartDisabled)
	if err != nil || !res.Repaired || res.Changed || !res.Health.AutostartEnabled || !res.Health.Healthy {
		t.Fatalf("expected idempotent autostart repair when resident autostart active, got res=%+v err=%v", res, err)
	}

	// Resident autostart inactive with unsupported PlanAutostart: autostart stays unsupported (no false issue).
	env.residentAutostart = false
	summary, err = a.HealthSummary()
	if err != nil || !summary.Healthy || summary.AutostartEnabled || len(summary.Issues) != 0 {
		t.Fatalf("expected unsupported autostart summary with 0 issues, got summary=%+v err=%v", summary, err)
	}
	res, err = a.RepairHealthAction(HealthAutostartDisabled)
	if !errors.Is(err, corefs.ErrUnsupported) || res.Repaired || res.Health.AutostartEnabled {
		t.Fatalf("expected ErrUnsupported from autostart repair when unsupported, got res=%+v err=%v", res, err)
	}
}

func TestHealthAppBundleLocationAndLoginItemDisabledDistinction(t *testing.T) {
	a, _, env := fixtureWithHealth(t)
	hooks := env.hooks()
	hooks.BundleLocation = func(string) (string, string) {
		return "readonly_volume", "/Volumes/FileTomb/FileTomb.app"
	}
	env.residentAutostart = false
	hooks.planAutostart = func(runkey.Registry, string, string, string, bool) (*app.AutostartPlan, error) {
		return &app.AutostartPlan{Before: "", After: ""}, nil
	}
	a.deps.Health = hooks

	summary, err := a.HealthSummary()
	if err != nil || summary.Healthy {
		t.Fatalf("expected unhealthy summary for readonly volume bundle: %+v %v", summary, err)
	}
	loc, ok := findHealthIssue(summary, HealthAppBundleLocation)
	if !ok || loc.ReasonCode != "readonly_volume" || loc.Path != "/Volumes/FileTomb/FileTomb.app" || loc.CanAutoRepair {
		t.Fatalf("unexpected bundle location issue: %+v", loc)
	}
	autoIssue, ok := findHealthIssue(summary, HealthAutostartDisabled)
	if !ok || autoIssue.CanAutoRepair {
		t.Fatalf("autostart must not be auto-repairable from ephemeral volume: %+v", autoIssue)
	}

	// Distinguish macOS Login Item disabled from plain process-stopped.
	hooks.BundleLocation = func(string) (string, string) { return "", "" }
	env.residentAutostart = true
	hooks.LoginItemDisabled = func(string) (bool, string) {
		return true, "launchd login item disabled in System Settings"
	}
	env.daemonRunning = true
	summary, err = a.HealthSummary()
	if err != nil || summary.Healthy || summary.AutostartEnabled {
		t.Fatalf("expected autostart disabled when login item turned off: %+v %v", summary, err)
	}
	if _, stopped := findHealthIssue(summary, HealthDaemonStopped); stopped {
		t.Fatalf("daemon is running via fallback; should not report daemon_stopped: %+v", summary.Issues)
	}
	autoIssue, ok = findHealthIssue(summary, HealthAutostartDisabled)
	if !ok || autoIssue.ReasonCode != "login_item_disabled" || autoIssue.CanAutoRepair {
		t.Fatalf("unexpected login_item_disabled autostart issue: %+v", autoIssue)
	}

	// When daemon is also stopped while login item is disabled, daemon_stopped carries login_item_disabled
	// and stays auto-repairable so one-click Fix can start direct --tray fallback.
	env.daemonRunning = false
	summary, err = a.HealthSummary()
	if err != nil {
		t.Fatal(err)
	}
	daemonIssue, ok := findHealthIssue(summary, HealthDaemonStopped)
	if !ok || daemonIssue.ReasonCode != "login_item_disabled" || !daemonIssue.CanAutoRepair {
		t.Fatalf("unexpected daemon issue with login_item_disabled: %+v", daemonIssue)
	}
}
