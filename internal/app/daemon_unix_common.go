//go:build darwin || linux

package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

const daemonName = "obitd"

func Running(home string) bool {
	lockPath := filepath.Join(home, "obitd.lock")
	if _, err := os.Lstat(lockPath); errors.Is(err, os.ErrNotExist) {
		return false
	}
	release, ok, err := ledger.TryLockExclusive(lockPath)
	if err != nil || !ok {
		return err == nil && !ok
	}
	release()
	return false
}

func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }

func spawnDetached(path string, args ...string) error {
	cmd := exec.Command(path, args...)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func daemonPathUnix() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	path := filepath.Join(filepath.Dir(exe), daemonName)
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return "", fmt.Errorf("%s is not executable", path)
	}
	return path, nil
}
