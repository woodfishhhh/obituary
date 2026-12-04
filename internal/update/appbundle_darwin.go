//go:build darwin

package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

const dmgDetachTimeout = 15 * time.Second

func extractMacDMG(ctx context.Context, log io.Writer, dmgPath, destAppDir string) error {
	mountDir, err := os.MkdirTemp(filepath.Dir(dmgPath), "mount-*")
	if err != nil {
		return err
	}
	defer os.Remove(mountDir)
	defer detachMacDMG(mountDir, log)

	attach := exec.CommandContext(ctx, "/usr/bin/hdiutil", "attach", dmgPath, "-nobrowse", "-readonly", "-noautoopen", "-mountpoint", mountDir)
	attach.Stdout, attach.Stderr = log, log
	if err := attach.Run(); err != nil {
		return fmt.Errorf("mount disk image: %w", err)
	}

	srcApp, err := findMountedAppBundle(mountDir)
	if err != nil {
		return err
	}
	cp := exec.CommandContext(ctx, "/usr/bin/ditto", srcApp, destAppDir)
	cp.Stdout, cp.Stderr = log, log
	if err := cp.Run(); err != nil {
		return fmt.Errorf("copy app bundle from disk image: %w", err)
	}
	return nil
}

func findMountedAppBundle(mountDir string) (string, error) {
	for _, name := range []string{"FileTomb.app", "Obituary.app"} {
		candidate := filepath.Join(mountDir, name)
		err := rejectReparseDir(candidate)
		if err == nil {
			return candidate, nil
		}
		if !errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("invalid app bundle in disk image (%s): %w", name, err)
		}
	}
	return "", errors.New("disk image does not contain FileTomb.app")
}

func mountDirHasEntries(mountDir string) bool {
	entries, err := os.ReadDir(mountDir)
	return err == nil && len(entries) > 0
}

func detachMacDMG(mountDir string, log io.Writer) {
	if !mountDirHasEntries(mountDir) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), dmgDetachTimeout)
	defer cancel()
	detach := exec.CommandContext(ctx, "/usr/bin/hdiutil", "detach", mountDir)
	detach.Stdout, detach.Stderr = log, log
	if detach.Run() == nil || !mountDirHasEntries(mountDir) {
		return
	}
	forceCtx, forceCancel := context.WithTimeout(context.Background(), dmgDetachTimeout)
	defer forceCancel()
	force := exec.CommandContext(forceCtx, "/usr/bin/hdiutil", "detach", "-force", mountDir)
	force.Stdout, force.Stderr = log, log
	_ = force.Run()
}
