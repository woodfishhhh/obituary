package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/woodfishhhh/obituary/internal/update"
	"golang.org/x/sys/windows"
)

const updaterCopyName = "obit.exe"

func updaterSourceCLI(exe string) string { return exe }
func prepareUpdaterCmd(cmd *exec.Cmd)    { detach(cmd) }

func ApplyUpdate(ctx context.Context, home, exe, current string, waitPID int, relaunch bool, out io.Writer) error {
	if origin := os.Getenv(updateOrigin); origin != "" && waitPID > 0 {
		return runUpdater(ctx, home, origin, current, waitPID, relaunch, out)
	}
	if waitPID > 0 {
		wait, closeHandle, err := updaterWait(waitPID)
		if err != nil {
			return err
		}
		defer closeHandle()
		if err := wait(); err != nil {
			return err
		}
	}
	result, err := StartUpdater(ctx, exe, current, relaunch)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Update to %s scheduled; progress log: %s\n", result.TargetVersion, result.LogPath)
	return err
}

func updateHooks(home, original string, relaunch bool, pid int) update.ApplyHooks {
	var restart bool
	hooks := update.ApplyHooks{
		Retire: retireUpdateFiles,
		Stop: func() error {
			var err error
			restart, err = stopForHandoff(home)
			return err
		},
		Restart: func(exe string) error {
			if !restart {
				return nil
			}
			restart = false
			if probeResidentHealth(home) == nil {
				return nil
			}
			path := installedSibling(exe, original, daemonName)
			if err := startAt(home, path); err != nil {
				logSupervisionFailure(home, fmt.Errorf("updater restart resident failed: %w", err))
				return fmt.Errorf("restart resident: %w", err)
			}
			return nil
		},
	}
	if relaunch {
		hooks.Relaunch = func(exe string) error {
			// An update that failed before the window was asked to close leaves
			// that window open, showing the error; a second one would be a copy.
			if processRunning(pid) {
				return nil
			}
			cmd, err := launchDetachedCommand(installedSibling(exe, original, "obit-gui.exe"), nil, nil)
			if err != nil {
				return fmt.Errorf("relaunch GUI: %w", err)
			}
			return cmd.Process.Release()
		}
	}
	return hooks
}

func installedSibling(preferred, original, base string) string {
	path := filepath.Join(filepath.Dir(preferred), base)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return filepath.Join(filepath.Dir(original), base)
	}
	return path
}

// processRunning reports whether pid is alive. The updater holds a handle to
// it for the whole run, so the number cannot have been reused.
func processRunning(pid int) bool {
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return false
	}
	defer windows.CloseHandle(h)
	status, err := windows.WaitForSingleObject(h, 0)
	return err == nil && status == uint32(windows.WAIT_TIMEOUT)
}

func updaterWait(pid int) (func() error, func(), error) {
	if pid <= 0 || pid == os.Getpid() || uint64(pid) > uint64(^uint32(0)) {
		return nil, nil, fmt.Errorf("invalid update wait PID %d", pid)
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		return nil, nil, fmt.Errorf("open process %d: %w", pid, err)
	}
	wait := func() error {
		status, err := windows.WaitForSingleObject(h, uint32(updateExitTimeout/time.Millisecond))
		if err != nil {
			return fmt.Errorf("wait for process %d: %w", pid, err)
		}
		if status != windows.WAIT_OBJECT_0 {
			return fmt.Errorf("process %d did not exit within %s", pid, updateExitTimeout)
		}
		return nil
	}
	return wait, func() { windows.CloseHandle(h) }, nil
}
