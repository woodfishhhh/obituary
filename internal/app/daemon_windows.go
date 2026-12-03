package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/woodfishhhh/obituary/internal/daemonipc"
	"github.com/woodfishhhh/obituary/internal/userdirs"
	"golang.org/x/sys/windows"
)

const (
	daemonName  = "obitd.exe"
	quietPeriod = 10 * time.Minute // repeat an unchanged error at most this often
)

var (
	daemonStartTimeout     = 5 * time.Second
	daemonRetryDelay       = 500 * time.Millisecond
	residentStabilityDwell = 150 * time.Millisecond
	probeResidentHealth    = checkResidentHealth
	launchDetachedCommand  = startDetached
)

func stopPath(home string) string { return filepath.Join(home, "obitd.stop") }

func DesktopSession() bool { return true }

// Running reports whether a daemon is serving home.
func Running(home string) bool {
	name, err := daemonMutexName(home)
	if err != nil {
		return false
	}
	h, err := windows.OpenMutex(windows.SYNCHRONIZE, false, name)
	if err != nil {
		return false
	}
	windows.CloseHandle(h)
	return true
}

func ResidentEnabled(home string) bool {
	config, err := userdirs.Config()
	if err != nil {
		return false
	}
	daemon, err := DaemonPath()
	if err != nil {
		return false
	}
	current, err := installedLoginTask(home, daemon, config)
	return err == nil && current != ""
}

// DaemonPath is obitd.exe next to the running executable.
func DaemonPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	path := filepath.Join(filepath.Dir(exe), daemonName)
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("%s not found next to %s", daemonName, exe)
	}
	return path, nil
}

// Start launches the daemon for home in the background unless it is already running.
func Start(home string) error {
	if Running(home) {
		return nil
	}
	path, err := DaemonPath()
	if err != nil {
		return err
	}
	return startAt(home, path)
}

func startAt(home, path string) error {
	if err := clearStopRequest(home); err != nil {
		return fmt.Errorf("clear stale stop request: %w", err)
	}
	config, err := userdirs.Config()
	if err != nil {
		return err
	}
	if startSupervisedTask(home, path, config) {
		return nil
	}
	return startTrayWithRetry(home, path)
}

func startSupervisedTask(home, path, config string) bool {
	registration, err := installedLoginTask(home, path, config)
	if err != nil {
		logSupervisionFailure(home, fmt.Errorf("login task check failed; falling back to direct tray launch: %w", err))
		return false
	}
	if registration == "" {
		return false
	}
	if out, err := schtasks("/Run", "/TN", loginTaskName(home), "/HRESULT"); err != nil {
		logSupervisionFailure(home, fmt.Errorf("supervised login task run failed; falling back to direct tray launch: %w: %s", err, out))
		return false
	}
	if err := waitResidentHealthy(home, daemonStartTimeout, 0); err != nil {
		logSupervisionFailure(home, fmt.Errorf("supervised login task did not pass health probe; falling back to direct tray launch: %w", err))
		return false
	}
	return true
}

func startTrayWithRetry(home, path string) error {
	var lastErr error
	for attempt := range 2 {
		if attempt > 0 {
			time.Sleep(daemonRetryDelay)
			_ = clearStopRequest(home)
			if probeResidentHealth(home) == nil {
				return nil
			}
		}
		err := launchAndProbeTray(home, path)
		if err == nil {
			return nil
		}
		lastErr = err
		logSupervisionFailure(home, fmt.Errorf("tray launch attempt %d failed: %w", attempt+1, err))
	}
	return lastErr
}

func launchAndProbeTray(home, path string) error {
	args := append([]string{"--tray"}, daemonArgs(home)...)
	cmd, err := launchDetachedCommand(path, args, nil)
	if err != nil {
		return fmt.Errorf("start %s: %w", path, err)
	}
	var pid int
	if cmd != nil && cmd.Process != nil {
		pid = cmd.Process.Pid
		defer cmd.Process.Release()
	}
	return waitResidentHealthy(home, daemonStartTimeout, pid)
}

func waitResidentHealthy(home string, limit time.Duration, childPID int) error {
	childHandle := openChildProbeHandle(childPID)
	if childHandle != 0 {
		defer windows.CloseHandle(childHandle)
	}
	deadline := time.Now().Add(limit)
	var lastErr error
	for {
		if exitErr := childExitedError(childHandle); exitErr != nil {
			if probeResidentHealth(home) == nil {
				return nil
			}
			return fmt.Errorf("daemon exited before becoming healthy: %w", exitErr)
		}
		if err := probeResidentHealth(home); err == nil {
			if err := confirmResidentStable(home, childHandle); err == nil {
				return nil
			} else {
				lastErr = err
			}
		} else {
			lastErr = err
		}
		if !time.Now().Before(deadline) {
			return fmt.Errorf("daemon did not pass health probe within %s: %w", limit, lastErr)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func openChildProbeHandle(pid int) windows.Handle {
	if pid <= 0 {
		return 0
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return 0
	}
	return h
}

func childExitedError(h windows.Handle) error {
	if h == 0 {
		return nil
	}
	status, err := windows.WaitForSingleObject(h, 0)
	if err != nil || status == uint32(windows.WAIT_TIMEOUT) {
		return nil
	}
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return errors.New("process exited")
	}
	return fmt.Errorf("process exited with code %d", code)
}

func confirmResidentStable(home string, childHandle windows.Handle) error {
	if residentStabilityDwell <= 0 {
		return nil
	}
	time.Sleep(residentStabilityDwell)
	if exitErr := childExitedError(childHandle); exitErr != nil {
		if probeResidentHealth(home) == nil {
			return nil
		}
		return fmt.Errorf("daemon exited right after startup: %w", exitErr)
	}
	return probeResidentHealth(home)
}

func checkResidentHealth(home string) error {
	if !Running(home) {
		return errors.New("resident mutex not found")
	}
	started, err := waitDaemonStartup(home, 250*time.Millisecond)
	if err != nil {
		return err
	}
	if !started {
		return errors.New("resident startup not completed")
	}
	if _, err := residentProcessAlive(home); err != nil {
		return err
	}
	if os.Getenv("OBIT_TEST_NO_RESIDENT_IPC") == "1" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	_, err = daemonipc.List(ctx, home, daemonipc.ListRequest{Language: "en", JSON: true})
	if err != nil && !errors.Is(err, daemonipc.ErrUnavailable) {
		return fmt.Errorf("resident IPC probe: %w", err)
	}
	return nil
}

// daemonArgs pins what obitd must serve: the data directory and the
// configuration directory as this process resolved them, so a runner started
// from a shell with OBIT_HOME or OBIT_CONFIG_DIR set keeps using them.
func daemonArgs(home string) []string {
	args := []string{"--home", home}
	if dir, err := userdirs.Config(); err == nil {
		args = append(args, "--config-dir", dir)
	}
	return args
}

// detach puts a child in its own process group without a console window.
// Do not combine DETACHED_PROCESS with CREATE_NO_WINDOW (mutually exclusive in Win32).
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW,
	}
}

// startDetached starts exe detached from the parent process group and requests
// CREATE_BREAKAWAY_FROM_JOB so exiting updaters/terminals inside a kill-on-close
// Job Object do not terminate the restarted tray daemon. If the current Job
// Object forbids breakaway (ERROR_ACCESS_DENIED), it retries cleanly without it.
func startDetached(exe string, args []string, configure func(*exec.Cmd)) (*exec.Cmd, error) {
	run := func(flags uint32) (*exec.Cmd, error) {
		cmd := exec.Command(exe, args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: flags}
		if configure != nil {
			configure(cmd)
		}
		return cmd, cmd.Start()
	}
	base := uint32(windows.CREATE_NEW_PROCESS_GROUP | windows.CREATE_NO_WINDOW)
	cmd, err := run(base | windows.CREATE_BREAKAWAY_FROM_JOB)
	if err == nil {
		return cmd, nil
	}
	if errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return run(base)
	}
	return nil, err
}

// RunOnce starts a detached `obitd --once` that does one round of work for
// home and exits. It does not wait.
func RunOnce(home string) error {
	return runDaemonFlag(home, "--once")
}

func runDaemonFlag(home, flag string) error {
	path, err := DaemonPath()
	if err != nil {
		return err
	}
	cmd, err := startDetached(path, append([]string{flag}, daemonArgs(home)...), nil)
	if err != nil {
		return fmt.Errorf("start %s: %w", path, err)
	}
	return cmd.Process.Release()
}

// SpawnSelf starts this executable again, detached and without a window,
// with args; hooks use it to hand slow work to the background.
func SpawnSelf(args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	cmd, err := startDetached(exe, args, nil)
	if err != nil {
		return err
	}
	return cmd.Process.Release()
}

// Stop asks a running daemon to exit and waits for it.
func Stop(home string) error {
	_, err := stopForHandoff(home)
	return err
}

// The updater restores only an owner it actually stopped, including one in backoff.
func stopForHandoff(home string) (bool, error) {
	managed, err := signalSupervisor(home, supervisorSuffix, true)
	if err != nil {
		return false, err
	}
	if managed {
		if err := os.WriteFile(stopPath(home), nil, 0600); err != nil {
			return false, err
		}
		if err := waitFor(func() bool { alive, e := signalSupervisor(home, supervisorSuffix, false); return e == nil && !alive }, 10*time.Second, "supervisor did not stop"); err != nil {
			return false, err
		}
	}
	deadline := time.Now().Add(10 * time.Second)
	running, err := waitDaemonStartup(home, time.Until(deadline))
	if err != nil {
		return false, err
	}
	if !running {
		err := clearStopRequest(home)
		return managed && err == nil, err
	}
	err = stopAndVerifyResident(home, deadline)
	return err == nil, err
}

func stopAndVerifyResident(home string, deadline time.Time) error {
	check, closeHandle, verifyErr := daemonExitCheck(home)
	if closeHandle != nil {
		defer closeHandle()
	}
	if err := os.WriteFile(stopPath(home), nil, 0o600); err != nil {
		return err
	}
	if err := waitFor(func() bool { return !Running(home) }, time.Until(deadline), "daemon did not stop"); err != nil {
		return err
	}
	if verifyErr != nil {
		if errors.Is(verifyErr, os.ErrNotExist) {
			verifyErr = fmt.Errorf("daemon stopped; legacy resident has no shutdown receipt; cannot verify exit code: %w", verifyErr)
		}
		return errors.Join(verifyErr, clearStopRequest(home))
	}
	if err := check(); err != nil {
		var pending *daemonExitPending
		if errors.As(err, &pending) {
			return err
		}
		return errors.Join(err, clearStopRequest(home))
	}
	return clearStopRequest(home)
}

func clearStopRequest(home string) error {
	// The watcher can see creation before WriteFile closes its handle. The
	// writer removes the request after the resident exits, avoiding a Windows
	// sharing violation in the resident's shutdown path.
	err := os.Remove(stopPath(home))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func waitFor(cond func() bool, limit time.Duration, msg string) error {
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if cond() {
			return nil
		}
	}
	return errors.New(msg)
}

// errorLog repeats an unchanged message at most once per quietPeriod.
type errorLog struct {
	logger *log.Logger
	last   map[string]string
	at     map[string]time.Time
}

func (e *errorLog) report(key string, err error) {
	msg := err.Error()
	if e.last[key] == msg && time.Since(e.at[key]) < quietPeriod {
		return
	}
	e.last[key], e.at[key] = msg, time.Now()
	e.logger.Printf("%s: %v", key, err)
}

func (e *errorLog) clear(key string) { delete(e.last, key) }
