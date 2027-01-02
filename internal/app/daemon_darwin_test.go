//go:build darwin && desktop

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrayLaunchdContentAndOwnership(t *testing.T) {
	data, err := trayLaunchdContent("/Applications/FileTomb.app/Contents/Helpers/FileTomb Menu.app/Contents/MacOS/obitd", "/tmp/data <x>", "/tmp/config")
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyTrayLaunchd(data); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"<key>SuccessfulExit</key><false/>", "<key>ThrottleInterval</key><integer>60</integer>", "<string>--managed</string>"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("missing %s in tray job", want)
		}
	}
	if !strings.Contains(string(data), "<key>RunAtLoad</key><true/>") || !strings.Contains(string(data), "&lt;x&gt;") {
		t.Fatalf("unexpected tray agent: %s", data)
	}
	if err := verifyTrayLaunchd(append(data, '\n')); err == nil {
		t.Fatal("edited tray agent accepted")
	}
}

func TestTrayAutostartPlanPreviewAndLegacyMigration(t *testing.T) {
	root := t.TempDir()
	t.Setenv("OBIT_USER_HOME", root)
	home := filepath.Join(root, "data")
	cfg := filepath.Join(root, "config")
	plan, err := PlanAutostart(nil, "/Applications/FileTomb.app/Contents/Helpers/FileTomb Menu.app/Contents/MacOS/obitd", home, cfg, true)
	if err != nil {
		t.Fatal(err)
	}
	if !plan.Pending() || !strings.HasSuffix(plan.Name, trayTaskName+".plist") {
		t.Fatalf("plan=%+v", plan)
	}
	if _, err := os.Stat(plan.Name); !os.IsNotExist(err) {
		t.Fatalf("preview wrote %s: %v", plan.Name, err)
	}
	// Existing plist from legacy Obituary.app for the same home/config migrates cleanly.
	legacy, err := trayLaunchdContent("/Applications/Obituary.app/Contents/Helpers/Obituary Menu.app/Contents/MacOS/obitd", home, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(plan.Name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plan.Name, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	migrated, err := PlanAutostart(nil, "/Applications/FileTomb.app/Contents/Helpers/FileTomb Menu.app/Contents/MacOS/obitd", home, cfg, true)
	if err != nil || !migrated.Pending() || !strings.Contains(migrated.After, "FileTomb.app") {
		t.Fatalf("migration plan=%+v err=%v", migrated, err)
	}

	fakeCtl := filepath.Join(root, "fake-launchctl")
	if err := os.WriteFile(fakeCtl, []byte("#!/bin/sh\nif [ \"$1\" = \"print\" ]; then exit 0; fi\nexit 0\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	oldCtl := trayLaunchctlExecutable
	t.Cleanup(func() { trayLaunchctlExecutable = oldCtl })
	trayLaunchctlExecutable = fakeCtl

	removePlan, err := PlanAutostart(nil, "/Applications/FileTomb.app/Contents/MacOS/obit", home, cfg, false)
	if err != nil || !removePlan.Pending() || removePlan.After != "" {
		t.Fatalf("remove plan=%+v err=%v", removePlan, err)
	}
	if err := removePlan.Apply(); err != nil {
		t.Fatalf("remove apply: %v", err)
	}
	if _, err := os.Stat(removePlan.Name); !os.IsNotExist(err) {
		t.Fatalf("plist remained after uninstall apply: %v", err)
	}
}

func TestDarwinStartAtFallsBackToDirectTrayWhenLaunchctlFails(t *testing.T) {
	root := t.TempDir()
	t.Setenv("OBIT_USER_HOME", root)
	home := filepath.Join(root, "data")
	cfg := filepath.Join(root, "config")
	t.Setenv("OBIT_CONFIG_DIR", cfg)
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	daemon := "/Applications/FileTomb.app/Contents/Helpers/FileTomb Menu.app/Contents/MacOS/obitd"
	plistData, err := trayLaunchdContent(daemon, home, cfg)
	if err != nil {
		t.Fatal(err)
	}
	plistDir := filepath.Join(root, "Library", "LaunchAgents")
	if err := os.MkdirAll(plistDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plistDir, trayTaskName+".plist"), plistData, 0o600); err != nil {
		t.Fatal(err)
	}

	fakeCtl := filepath.Join(root, "fake-launchctl-fail")
	script := "#!/bin/sh\nif [ \"$1\" = \"print\" ]; then exit 113; fi\necho 'Bootstrap failed: 5: Input/output error' >&2\nexit 5\n"
	if err := os.WriteFile(fakeCtl, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	oldCtl := trayLaunchctlExecutable
	oldRun := darwinRunningCheck
	oldLaunch := darwinLaunchDirectTray
	t.Cleanup(func() {
		trayLaunchctlExecutable = oldCtl
		darwinRunningCheck = oldRun
		darwinLaunchDirectTray = oldLaunch
	})
	trayLaunchctlExecutable = fakeCtl

	running := false
	directLaunched := false
	darwinRunningCheck = func(string) bool { return running }
	darwinLaunchDirectTray = func(h, p string) error {
		if h != home || p != daemon {
			t.Fatalf("direct launch got (%q, %q), want (%q, %q)", h, p, home, daemon)
		}
		directLaunched = true
		running = true
		return nil
	}

	if err := startAt(home, daemon); err != nil {
		t.Fatalf("startAt fallback failed: %v", err)
	}
	if !directLaunched {
		t.Fatal("expected direct --tray fallback after launchctl bootstrap failure")
	}
	logBytes, err := os.ReadFile(filepath.Join(home, "obitd.log"))
	if err != nil {
		t.Fatalf("obitd.log missing: %v", err)
	}
	if !strings.Contains(string(logBytes), "falling back to direct tray launch") {
		t.Fatalf("obitd.log = %q, want fallback message", string(logBytes))
	}
	// A plist owned by home must not be selected when starting a different isolated home.
	if got := managedAutostartFor(filepath.Join(root, "other-data")); got != "" {
		t.Fatalf("managedAutostartFor(other) = %q, want empty", got)
	}
}

func TestDarwinLoginItemDisabledDetection(t *testing.T) {
	root := t.TempDir()
	t.Setenv("OBIT_USER_HOME", root)
	home := filepath.Join(root, "data")
	cfg := filepath.Join(root, "config")
	t.Setenv("OBIT_CONFIG_DIR", cfg)

	oldPrint := darwinLaunchctlPrintDisabled
	t.Cleanup(func() { darwinLaunchctlPrintDisabled = oldPrint })
	darwinLaunchctlPrintDisabled = func(int) ([]byte, error) {
		return []byte("disabled services = {\n\t\"site.woodfish.obituary.tray.supervised\" => disabled\n}\n"), nil
	}

	// Without a managed plist, it is not reported as disabled in System Settings.
	if disabled, _ := DarwinLoginItemDisabled(home); disabled {
		t.Fatal("reported login item disabled without plist")
	}

	// Write matching managed plist.
	daemon := "/Applications/FileTomb.app/Contents/Helpers/FileTomb Menu.app/Contents/MacOS/obitd"
	plistData, err := trayLaunchdContent(daemon, home, cfg)
	if err != nil {
		t.Fatal(err)
	}
	plistDir := filepath.Join(root, "Library", "LaunchAgents")
	if err := os.MkdirAll(plistDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(plistDir, trayTaskName+".plist"), plistData, 0o600); err != nil {
		t.Fatal(err)
	}

	disabled, detail := DarwinLoginItemDisabled(home)
	if !disabled || !strings.Contains(detail, trayTaskName) {
		t.Fatalf("DarwinLoginItemDisabled = (%v, %q), want (true, detail)", disabled, detail)
	}

	darwinLaunchctlPrintDisabled = func(int) ([]byte, error) {
		return []byte("disabled services = {\n\t\"site.woodfish.obituary.tray.supervised\" => enabled\n}\n"), nil
	}
	if disabled, _ := DarwinLoginItemDisabled(home); disabled {
		t.Fatal("reported enabled login item as disabled")
	}
}
