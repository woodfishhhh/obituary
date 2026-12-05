//go:build windows

package doctor

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/cli/clitest"
	"github.com/woodfishhhh/obituary/internal/cli/cmdutil"
	"golang.org/x/sys/windows"
)

func TestDoctorChecksTrayStartupCommand(t *testing.T) {
	t.Setenv("OBIT_CONFIG_DIR", `C:\config`)
	old := cmdutil.RunnerAutostart
	t.Cleanup(func() { cmdutil.RunnerAutostart = old })
	for _, tc := range []struct{ command, status string }{
		{"", "WARN"}, {"unrelated.exe", "WARN"},
		{windows.ComposeCommandLine([]string{`C:\obitd.exe`, "--supervise", "--home", `C:\data`, "--config-dir", `C:\config`}), "PASS"},
		{windows.ComposeCommandLine([]string{`C:\obitd.exe`, "--supervise", "--home", `C:\other`, "--config-dir", `C:\config`}), "WARN"},
		{windows.ComposeCommandLine([]string{`C:\obitd.exe`, "--tray", "--home", `C:\data`, "--config-dir", `C:\config`}), "PASS"},
	} {
		cmdutil.RunnerAutostart = func() string { return tc.command }
		if got := english.diagnoseStartup(`C:\obitd.exe`, `C:\data`); got.Status != tc.status {
			t.Fatal(got)
		}
	}
}

func TestDoctorTrayStartupClearsStaleStopReasonAfterRestart(t *testing.T) {
	root, executable := clitest.DoctorFixture(t)
	home := filepath.Join(root, "data")
	configDir := filepath.Join(root, "config")
	daemon := filepath.Join(root, "bin", "obitd.exe")
	cmdutil.RunnerAutostart = func() string {
		return windows.ComposeCommandLine([]string{daemon, "--supervise", "--home", home, "--config-dir", configDir})
	}

	// 1. Simulate obit daemon stop recording Reason="stopped normally".
	if err := app.ManagedTray(home, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	checks, err := doctorChecks(t, executable)
	if err != nil {
		t.Fatalf("doctorChecks after stop: %v", err)
	}
	if got := checks["tray-startup"]; got.Status != "WARN" || !strings.Contains(got.Detail, "resident daemon was intentionally stopped") {
		t.Fatalf("expected intentional-stop warning while stopped, got: %+v", got)
	}

	// 2. Simulate daemon restart entering managedAttempt (Open=true).
	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- app.ManagedTray(home, func() error {
			close(started)
			<-release
			return nil
		})
	}()
	<-started

	checks, err = doctorChecks(t, executable)
	if err != nil {
		close(release)
		<-done
		t.Fatalf("doctorChecks after restart: %v", err)
	}
	if got := checks["tray-startup"]; got.Status != "PASS" || strings.Contains(got.Detail, "intentionally stopped") {
		close(release)
		<-done
		t.Fatalf("expected tray-startup PASS after restart, got: %+v", got)
	}

	// 3. Stop cleanly again and confirm intentional-stop warning returns.
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	checks, err = doctorChecks(t, executable)
	if err != nil {
		t.Fatalf("doctorChecks after second stop: %v", err)
	}
	if got := checks["tray-startup"]; got.Status != "WARN" || !strings.Contains(got.Detail, "resident daemon was intentionally stopped") {
		t.Fatalf("expected intentional-stop warning after second stop, got: %+v", got)
	}
}
