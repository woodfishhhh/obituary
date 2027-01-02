//go:build darwin

package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/cli/clitest"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/i18n"
)

func TestDarwinDoctorGUIRunnerStartupAndWatchTCC(t *testing.T) {
	root := t.TempDir()
	userHome := filepath.Join(root, "user")
	dataHome := filepath.Join(root, "data")
	configDir := filepath.Join(root, "config")
	t.Setenv("OBIT_USER_HOME", userHome)
	t.Setenv("OBIT_HOME", dataHome)
	t.Setenv("OBIT_CONFIG_DIR", configDir)

	diag := diagnostics{Localizer: i18n.NewLocalizer(i18n.English)}

	// 1. CLI-only install without obit-gui reports INFO; .app bundle checks obit-gui and version parity.
	cliDir := filepath.Join(root, "cli")
	cliDaemon := filepath.Join(cliDir, "obitd")
	clitest.WriteFixture(t, cliDaemon, "daemon")
	if got := diag.diagnoseGUI(cliDaemon, nil, func(string) string { return "v2.9.0" }); got.Status != "INFO" {
		t.Fatalf("expected CLI-only gui INFO, got %+v", got)
	}

	appMacOS := filepath.Join(root, "FileTomb.app", "Contents", "MacOS")
	appHelperMacOS := filepath.Join(root, "FileTomb.app", "Contents", "Helpers", "FileTomb Menu.app", "Contents", "MacOS")
	appDaemon := filepath.Join(appHelperMacOS, "obitd")
	appGUI := filepath.Join(appMacOS, "obit-gui")
	clitest.WriteFixture(t, appDaemon, "daemon")
	if got := diag.diagnoseGUI(appDaemon, nil, func(string) string { return "v2.9.0" }); got.Status != "WARN" {
		t.Fatalf("expected missing bundle obit-gui WARN, got %+v", got)
	}
	clitest.WriteFixture(t, appGUI, "gui")
	if got := diag.diagnoseGUI(appDaemon, nil, func(p string) string {
		if p == appGUI {
			return "v2.8.3"
		}
		return "v2.9.0"
	}); got.Status != "WARN" || !strings.Contains(got.Detail, "differs") {
		t.Fatalf("expected version mismatch WARN, got %+v", got)
	}
	if got := diag.diagnoseGUI(appDaemon, nil, func(string) string { return "v2.9.0" }); got.Status != "PASS" || got.GUI == nil || got.GUI.Path != appGUI {
		t.Fatalf("expected matching bundle gui PASS, got %+v", got)
	}

	// 2. diagnoseRunner recognizes running resident tray even without standalone user timer.
	oldInstalled, oldRunning := cmdutil.RunnerInstalled, cmdutil.RunnerRunning
	t.Cleanup(func() {
		cmdutil.RunnerInstalled = oldInstalled
		cmdutil.RunnerRunning = oldRunning
	})
	cmdutil.RunnerInstalled = func() bool { return false }
	cmdutil.RunnerRunning = func(h string) bool { return h == dataHome }
	if got := diag.diagnoseRunner(dataHome); got.Status != "PASS" || !strings.Contains(got.Detail, "resident daemon") {
		t.Fatalf("expected running resident PASS, got %+v", got)
	}

	// 3. diagnoseStartup checks plist presence, target binary existence, and launchctl loaded state.
	plistPath := filepath.Join(userHome, "Library", "LaunchAgents", "site.woodfish.obituary.tray.supervised.plist")
	writeLaunchd := func(daemonPath string) {
		t.Helper()
		content := fmt.Sprintf("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!-- obituary tray user agent v1 -->\n<plist version=\"1.0\"><dict>\n<key>Label</key><string>site.woodfish.obituary.tray.supervised</string>\n<key>ProgramArguments</key><array>\n<string>%s</string>\n<string>--tray</string>\n<string>--home</string>\n<string>%s</string>\n<string>--config-dir</string>\n<string>%s</string>\n<string>--managed</string>\n</array>\n<key>RunAtLoad</key><true/>\n<key>KeepAlive</key><dict><key>SuccessfulExit</key><false/></dict>\n<key>ThrottleInterval</key><integer>60</integer>\n<key>ProcessType</key><string>Interactive</string>\n</dict></plist>\n", daemonPath, dataHome, configDir)
		clitest.WriteFixture(t, plistPath, content)
	}
	writeLaunchd(filepath.Join(root, "Missing.app", "Contents", "MacOS", "obitd"))
	if got := diag.diagnoseStartup(appDaemon, dataHome); got.Status != "WARN" || !strings.Contains(got.Detail, "target binary is missing") {
		t.Fatalf("expected missing binary WARN, got %+v", got)
	}

	writeLaunchd(appDaemon)
	oldLoaded := darwinLaunchctlLoaded
	t.Cleanup(func() { darwinLaunchctlLoaded = oldLoaded })
	darwinLaunchctlLoaded = func() (bool, error) { return false, nil }
	if got := diag.diagnoseStartup(appDaemon, dataHome); got.Status != "WARN" || !strings.Contains(got.Detail, "not loaded in launchd") {
		t.Fatalf("expected unloaded launchd WARN, got %+v", got)
	}
	darwinLaunchctlLoaded = func() (bool, error) { return true, nil }
	if got := diag.diagnoseStartup(appDaemon, dataHome); got.Status != "PASS" {
		t.Fatalf("expected loaded launchd PASS, got %+v", got)
	}

	// 4. diagnoseWatches appends macOS TCC remediation hint when a managed policy hits os.ErrPermission.
	st := ledger.State{Watches: []ledger.WatchPolicy{{ID: 1, Path: filepath.Join(userHome, "Desktop"), Consent: "approved"}}}
	watchCheck := diag.diagnoseWatches(st, nil, time.Now(), func(p ledger.WatchPolicy) (string, error) {
		return "", &os.PathError{Op: "open", Path: p.Path, Err: os.ErrPermission}
	})
	if watchCheck.Status != "WARN" || !strings.Contains(watchCheck.Detail, "Privacy & Security") {
		t.Fatalf("expected macOS TCC hint in watch diagnosis, got %+v", watchCheck)
	}
}
