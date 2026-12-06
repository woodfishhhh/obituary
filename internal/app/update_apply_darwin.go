//go:build darwin

package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/woodfishhhh/obituary/internal/update"
)

const updaterCopyName = "obit"

func updaterSourceCLI(exe string) string { return darwinUpdaterCLI(exe) }
func prepareUpdaterCmd(cmd *exec.Cmd)    { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func updaterWait(pid int) (func() error, func(), error) {
	return func() error { return waitDarwinProcess(pid) }, func() {}, nil
}

func ApplyUpdate(ctx context.Context, home, exe, current string, waitPID int, relaunch bool, out io.Writer) error {
	if origin := os.Getenv(updateOrigin); origin != "" && waitPID > 0 {
		return runUpdater(ctx, home, origin, current, waitPID, relaunch, out)
	}
	if waitPID > 0 {
		if err := waitDarwinProcess(waitPID); err != nil {
			return err
		}
	}
	if relaunch {
		result, err := StartUpdater(ctx, exe, current, true)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "Update to %s scheduled; progress log: %s\n", result.TargetVersion, result.LogPath)
		return err
	}
	target, err := update.Target(home, exe, current)
	if err != nil {
		return err
	}
	result, err := update.Apply(ctx, home, exe, current, target, updateHooks(home, exe, false, 0))
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Updated to %s; log: %s\n", result.Version, result.LogPath)
	return err
}

func updateHooks(home, original string, relaunch bool, pid int) update.ApplyHooks {
	var restart bool
	hooks := update.ApplyHooks{
		Retire: retireUpdateFiles,
		Stop: func() error {
			if !Running(home) {
				return nil
			}
			if err := Stop(home); err != nil {
				return err
			}
			restart = true
			return nil
		},
		Restart: func(exe string) error {
			daemon := resolveUpdatedDarwinDaemon(exe, original)
			migErr := errors.Join(
				migrateAutostartIfOwned(home, daemon),
				migrateScheduleIfOwned(home, daemon),
			)
			if !restart {
				return migErr
			}
			restart = false
			return errors.Join(migErr, startAt(home, daemon))
		},
	}
	if relaunch {
		hooks.Relaunch = func(exe string) error {
			if pid > 0 && darwinProcessAlive(pid) {
				return nil
			}
			return relaunchDarwinGUI(exe, original)
		}
	}
	return hooks
}

func resolveUpdatedDarwinDaemon(preferred, original string) string {
	for _, candidate := range []string{preferred, original} {
		path := darwinBundleDaemon(candidate)
		if real, err := filepath.EvalSymlinks(path); err == nil {
			return real
		}
	}
	return darwinBundleDaemon(original)
}

func relaunchDarwinGUI(preferred, original string) error {
	for _, candidate := range []string{preferred, original} {
		if bundle := darwinBundleRoot(candidate); bundle != "" {
			cmd := exec.Command("/usr/bin/open", "-n", bundle)
			if err := cmd.Start(); err != nil {
				return fmt.Errorf("relaunch app bundle: %w", err)
			}
			return cmd.Process.Release()
		}
	}
	return nil
}

func darwinProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func waitDarwinProcess(pid int) error {
	if pid <= 0 || pid == os.Getpid() {
		return fmt.Errorf("invalid update wait PID %d", pid)
	}
	deadline := time.Now().Add(updateExitTimeout)
	for time.Now().Before(deadline) {
		if !darwinProcessAlive(pid) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("process %d did not exit within %s", pid, updateExitTimeout)
}
