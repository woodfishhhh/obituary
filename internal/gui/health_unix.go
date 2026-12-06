//go:build darwin || linux

package gui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/woodfishhhh/obituary/internal/app"
	"golang.org/x/sys/unix"
)

func platformHealthHooks() HealthHooks {
	return HealthHooks{
		DaemonSupported:   app.DesktopSession,
		DaemonRunning:     app.Running,
		StartDaemon:       app.Start,
		StopDaemon:        app.Stop,
		SupervisorProblem: app.SupervisorProblem,
		ResidentAutostart: app.ResidentEnabled,
		TraySupported:     app.DesktopSession,
		TrayRunning:       app.Running,
		ProbeVault:        defaultProbeVault,
		OpenDir:           openDirectoryOS,
	}
}

func defaultProbeVault(home, graveyard string) VaultHealth {
	target, display, err := resolveVaultProbeTarget(home, graveyard)
	res := VaultHealth{Path: display, Writable: true}
	if err != nil {
		res.Writable = false
		res.Error = err.Error()
		return res
	}
	if err := checkUnixVaultWritable(home, graveyard, target); err != nil {
		res.Writable = false
		res.Error = err.Error()
		return res
	}
	var st unix.Statfs_t
	if err := unix.Statfs(target, &st); err == nil && st.Bsize > 0 {
		block := uint64(st.Bsize)
		res.FreeBytes = uint64(st.Bavail) * block
		res.TotalBytes = uint64(st.Blocks) * block
	}
	return res
}

func checkUnixVaultWritable(home, graveyard, fallbackTarget string) error {
	if err := unix.Access(fallbackTarget, unix.W_OK|unix.X_OK); err != nil {
		return &os.PathError{Op: "check vault access", Path: fallbackTarget, Err: err}
	}
	for _, item := range []struct {
		path string
		mode uint32
	}{
		{graveyard, unix.W_OK | unix.X_OK},
		{filepath.Join(home, "store.lock"), unix.R_OK | unix.W_OK},
	} {
		if _, err := os.Lstat(item.path); errors.Is(err, os.ErrNotExist) {
			continue
		} else if err != nil {
			return err
		}
		if err := unix.Access(item.path, item.mode); err != nil {
			return &os.PathError{Op: "check vault access", Path: item.path, Err: err}
		}
	}
	return nil
}

func openDirectoryOS(path string) error {
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("/usr/bin/open", path)
	} else {
		cmd = exec.Command("xdg-open", path)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
