//go:build windows

package gui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/desktop"
	"golang.org/x/sys/windows"
)

func defaultTrayRunning(home string) bool {
	if !app.Running(home) {
		return false
	}
	pid, ok := app.ResidentPID(home)
	if !ok {
		// Legacy resident without process receipt: avoid false positive.
		return true
	}
	return desktop.HasWindowForPID("SystrayClass", pid)
}

func checkPlatformVaultWritable(home, graveyard, fallbackTarget string) error {
	targets := []struct {
		path   string
		access uint32
		flags  uint32
		must   bool
	}{
		{fallbackTarget, windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA, windows.FILE_FLAG_BACKUP_SEMANTICS, true},
		{graveyard, windows.FILE_WRITE_DATA | windows.FILE_APPEND_DATA, windows.FILE_FLAG_BACKUP_SEMANTICS, false},
		{filepath.Join(home, "store.lock"), windows.GENERIC_READ | windows.GENERIC_WRITE, 0, false},
	}
	for _, item := range targets {
		if err := checkWindowsAccess(item.path, item.access, item.flags, item.must); err != nil {
			return err
		}
	}
	return nil
}

func checkWindowsAccess(path string, access, flags uint32, required bool) error {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return err
	}
	h, err := windows.CreateFile(
		name,
		access,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		flags,
		0,
	)
	if !required && errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return &os.PathError{Op: "check vault access", Path: path, Err: err}
	}
	windows.CloseHandle(h)
	return nil
}

func queryPlatformDiskSpace(path string) (freeBytes, totalBytes uint64, err error) {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, 0, err
	}
	var freeAvail, total, totalFree uint64
	if err := windows.GetDiskFreeSpaceEx(ptr, &freeAvail, &total, &totalFree); err != nil {
		return 0, 0, err
	}
	return freeAvail, total, nil
}

func openDirectoryOS(path string) error {
	dir, err := windows.GetWindowsDirectory()
	if err != nil {
		return err
	}
	cmd := exec.Command(filepath.Join(dir, "explorer.exe"), path)
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NEW_PROCESS_GROUP}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}
