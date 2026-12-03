package app

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/update"
	"golang.org/x/sys/windows"
)

func TestUpdaterTakesPendingRestartOnce(t *testing.T) {
	home := t.TempDir()
	owner, ok, err := supervisorEvent(home, supervisorSuffix)
	if err != nil || !ok {
		t.Fatalf("supervisor event: %v, %v", ok, err)
	}
	done := make(chan error, 1)
	go func() {
		retry, err := waitSupervisorRetry(home, owner)
		if err == nil && retry {
			err = errors.New("old supervisor restarted during update")
		}
		windows.CloseHandle(owner)
		done <- err
	}()
	t.Cleanup(func() { _, _ = signalSupervisor(home, supervisorSuffix, true) })
	if err := waitFor(func() bool { pending, e := signalSupervisor(home, retrySuffix, false); return pending && e == nil }, 5*time.Second, "supervisor never entered backoff"); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(home, "obit.exe")
	hooks := updateHooks(home, exe, false, 0)
	if err := hooks.Stop(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	// No replacement executable: one restart attempt must report its failure; a second is not owned.
	old := schtasks
	schtasks = func(...string) (string, error) { return "", schedulerExit(0x80070002) }
	t.Cleanup(func() { schtasks = old })
	if err := hooks.Restart(exe); err == nil {
		t.Fatal("lost the pending restart, or concealed its failure")
	}
	if err := hooks.Restart(exe); err != nil {
		t.Fatalf("retried the replacement: %v", err)
	}
}

func TestUpdaterDoesNotRestartAfterFailedStop(t *testing.T) {
	home := t.TempDir()
	owner, ok, err := supervisorEvent(home, supervisorSuffix)
	if err != nil || !ok {
		t.Fatalf("supervisor event: %v, %v", ok, err)
	}
	defer windows.CloseHandle(owner)
	if err := os.Mkdir(stopPath(home), 0700); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(home, "obit.exe")
	hooks := updateHooks(home, exe, false, 0)
	if err := hooks.Stop(); err == nil {
		t.Fatal("accepted unsuccessful stop")
	}
	if err := hooks.Restart(exe); err != nil {
		t.Fatalf("attempted replacement after failed handoff: %v", err)
	}
}

func TestUpdaterRejectsInvalidReadiness(t *testing.T) {
	for _, tc := range []struct{ message, want string }{
		{`{"Error":"an update is already in progress"}`, "already in progress"},
		{`{}`, "missing update handoff receipt"},
		{"", "EOF"},
	} {
		if _, err := readUpdaterReady(t.Context(), strings.NewReader(tc.message)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("message=%q err=%v", tc.message, err)
		}
	}
	spawnFailure := errors.New("spawn failed")
	if _, err := launchUpdater(t.Context(), &exec.Cmd{}, func(*exec.Cmd) error { return spawnFailure }); !errors.Is(err, spawnFailure) {
		t.Fatal(err)
	}
}

func TestUpdaterDetachedReadinessAndProcessWait(t *testing.T) {
	if os.Getenv("OBIT_TEST_UPDATE_CHILD") == "1" {
		if err := json.NewEncoder(os.Stdout).Encode(update.ApplyResult{TargetVersion: "9.0.0", LogPath: "test.log"}); err != nil {
			os.Exit(2)
		}
		_, err := io.Copy(io.Discard, os.Stdin)
		if err != nil {
			os.Exit(3)
		}
		os.Exit(0)
	}
	if testing.Short() {
		t.Skip("starts a detached process")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	in, release, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	defer release.Close()
	cmd := exec.Command(exe, "-test.run=^TestUpdaterDetachedReadinessAndProcessWait$")
	cmd.Stdin = in
	cmd.Env = append(os.Environ(), "OBIT_TEST_UPDATE_CHILD=1")
	detach(cmd)
	var wait func() error
	result, err := launchUpdater(t.Context(), cmd, func(cmd *exec.Cmd) error {
		if err := cmd.Start(); err != nil {
			return err
		}
		var closeHandle func()
		var err error
		wait, closeHandle, err = updaterWait(cmd.Process.Pid)
		if closeHandle != nil {
			t.Cleanup(closeHandle)
		}
		return err
	})
	if err != nil || result != (update.ApplyResult{TargetVersion: "9.0.0", LogPath: "test.log"}) {
		t.Fatalf("receipt=%+v, err=%v", result, err)
	}
	if err := release.Close(); err != nil {
		t.Fatal(err)
	}
	if err := wait(); err != nil {
		t.Fatal(err)
	}
}

func TestCopyUpdaterRegistersScratch(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "data")
	t.Setenv("OBIT_HOME", home)
	exe := filepath.Join(root, "obit.exe")
	if err := os.WriteFile(exe, []byte("original obit"), 0o700); err != nil {
		t.Fatal(err)
	}
	worker, err := copyUpdater(home, exe)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(worker)
	if err != nil || string(data) != "original obit" || worker == exe {
		t.Fatalf("worker=%s data=%q err=%v", worker, data, err)
	}
	svc, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	state, err := svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range state.Items {
		if filepath.Clean(item.Path) == filepath.Dir(worker) && !item.ExpiresAt.IsZero() {
			return
		}
	}
	t.Fatalf("worker directory %s has no registered lifespan", filepath.Dir(worker))
}

// The helper holds a handle to the window's process for its whole run, as
// updaterWait does, so the number is not reused while it asks this question.
func TestProcessRunningFollowsTheWindowsProcess(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a process")
	}
	if !processRunning(os.Getpid()) {
		t.Fatal("this process is not running")
	}
	cmd := exec.Command("cmd", "/c", "exit", "0")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_, closeHandle, err := updaterWait(cmd.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandle()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	if processRunning(cmd.Process.Pid) {
		t.Fatal("an exited process counts as running")
	}
}

// A failure before the window was asked to close leaves that window open,
// showing the error; relaunching would open a second one.
func TestRelaunchSkipsAWindowThatIsStillOpen(t *testing.T) {
	if testing.Short() {
		t.Skip("starts a process")
	}
	root := t.TempDir()
	exe := filepath.Join(root, "obit.exe") // no obit-gui.exe beside it: an attempt to start it fails
	open := updateHooks(root, exe, true, os.Getpid())
	if err := open.Relaunch(exe); err != nil {
		t.Fatalf("relaunched over a window that is still open: %v", err)
	}
	cmd := exec.Command("cmd", "/c", "exit", "0")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_, closeHandle, err := updaterWait(cmd.Process.Pid)
	if err != nil {
		t.Fatal(err)
	}
	defer closeHandle()
	if err := cmd.Wait(); err != nil {
		t.Fatal(err)
	}
	closed := updateHooks(root, exe, true, cmd.Process.Pid)
	if err := closed.Relaunch(exe); err == nil {
		t.Fatal("the window was not reopened after it closed")
	}
	if closed.Retire == nil {
		t.Fatal("manual installs need the Retire hook")
	}
}

func TestDetachFlagsAvoidConflictingConsoleModes(t *testing.T) {
	cmd := exec.Command("obitd.exe")
	detach(cmd)
	flags := cmd.SysProcAttr.CreationFlags
	if flags&windows.CREATE_NEW_PROCESS_GROUP == 0 || flags&windows.CREATE_NO_WINDOW == 0 {
		t.Fatalf("missing required detach flags: %#x", flags)
	}
	if flags&windows.DETACHED_PROCESS != 0 {
		t.Fatalf("DETACHED_PROCESS must not be combined with CREATE_NO_WINDOW: %#x", flags)
	}
}

func TestStartAtClearsStaleStopAndRetriesOnHealthProbeFailure(t *testing.T) {
	home := t.TempDir()
	cfgDir := t.TempDir()
	t.Setenv("OBIT_HOME", home)
	t.Setenv("OBIT_CONFIG_DIR", cfgDir)
	if err := os.WriteFile(stopPath(home), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	oldSchtasks, oldLaunch, oldProbe := schtasks, launchDetachedCommand, probeResidentHealth
	oldTimeout, oldRetry, oldDwell := daemonStartTimeout, daemonRetryDelay, residentStabilityDwell
	t.Cleanup(func() {
		schtasks, launchDetachedCommand, probeResidentHealth = oldSchtasks, oldLaunch, oldProbe
		daemonStartTimeout, daemonRetryDelay, residentStabilityDwell = oldTimeout, oldRetry, oldDwell
	})
	// Simulate login task query failure: startAt must fall back to direct --tray launch.
	schtasks = func(...string) (string, error) { return "access denied", errors.New("schtasks failed") }
	daemonStartTimeout = 250 * time.Millisecond
	daemonRetryDelay = 20 * time.Millisecond
	residentStabilityDwell = 20 * time.Millisecond

	var attempts int
	var gotArgs []string
	healthy := false
	launchDetachedCommand = func(exe string, args []string, _ func(*exec.Cmd)) (*exec.Cmd, error) {
		attempts++
		gotArgs = append([]string(nil), args...)
		if attempts == 2 {
			healthy = true
		}
		return &exec.Cmd{}, nil
	}
	probeResidentHealth = func(string) error {
		if healthy {
			return nil
		}
		return errors.New("not ready yet")
	}
	if err := startAt(home, filepath.Join(home, "obitd.exe")); err != nil {
		t.Fatalf("expected fallback retry to succeed: %v", err)
	}
	if attempts != 2 {
		t.Fatalf("expected 2 launch attempts (initial + 1 retry), got %d", attempts)
	}
	if _, err := os.Stat(stopPath(home)); !os.IsNotExist(err) {
		t.Fatalf("stale stop request not cleared before launch: %v", err)
	}
	joined := strings.Join(gotArgs, " ")
	if !strings.Contains(joined, "--tray") || !strings.Contains(joined, "--home "+home) || !strings.Contains(joined, "--config-dir "+cfgDir) {
		t.Fatalf("unexpected direct tray args: %v", gotArgs)
	}
}

func TestStartAtFailsWhenBothAttemptsFailHealthProbe(t *testing.T) {
	home := t.TempDir()
	cfgDir := t.TempDir()
	t.Setenv("OBIT_HOME", home)
	t.Setenv("OBIT_CONFIG_DIR", cfgDir)
	oldSchtasks, oldLaunch, oldProbe := schtasks, launchDetachedCommand, probeResidentHealth
	oldTimeout, oldRetry, oldDwell := daemonStartTimeout, daemonRetryDelay, residentStabilityDwell
	t.Cleanup(func() {
		schtasks, launchDetachedCommand, probeResidentHealth = oldSchtasks, oldLaunch, oldProbe
		daemonStartTimeout, daemonRetryDelay, residentStabilityDwell = oldTimeout, oldRetry, oldDwell
	})
	schtasks = func(...string) (string, error) { return "", schedulerExit(0x80070002) }
	daemonStartTimeout = 150 * time.Millisecond
	daemonRetryDelay = 10 * time.Millisecond
	residentStabilityDwell = 10 * time.Millisecond
	attempts := 0
	launchDetachedCommand = func(string, []string, func(*exec.Cmd)) (*exec.Cmd, error) {
		attempts++
		return &exec.Cmd{}, nil
	}
	probeResidentHealth = func(string) error { return errors.New("ipc unavailable") }
	err := startAt(home, filepath.Join(home, "obitd.exe"))
	if err == nil || !strings.Contains(err.Error(), "health probe") {
		t.Fatalf("expected health probe failure, got %v", err)
	}
	if attempts != 2 {
		t.Fatalf("expected 2 launch attempts, got %d", attempts)
	}
	logData, readErr := os.ReadFile(filepath.Join(home, "obitd.log"))
	if readErr != nil || !strings.Contains(string(logData), "tray launch attempt 2 failed") {
		t.Fatalf("expected failure logged in obitd.log, got err=%v content=%q", readErr, string(logData))
	}
}

func TestCheckResidentHealthRequiresLiveReceipt(t *testing.T) {
	home := t.TempDir()
	// Without a resident, health probe must fail.
	if err := checkResidentHealth(home); err == nil {
		t.Fatal("absent resident reported healthy")
	}
	// A closed process receipt must fail even if a stale mutex somehow existed.
	if err := writeDaemonProcess(home, true, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := residentProcessAlive(home); err == nil {
		t.Fatal("closed receipt reported alive")
	}
	// A live process receipt for this process passes liveness check.
	if err := writeDaemonProcess(home, false, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := residentProcessAlive(home); err != nil {
		t.Fatalf("live receipt rejected: %v", err)
	}
}
