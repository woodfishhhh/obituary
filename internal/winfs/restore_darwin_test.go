//go:build darwin

package winfs

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
)

func TestVerifyRestoreParentChainOnMountedAPFSVolume(t *testing.T) {
	if testing.Short() {
		t.Skip("creates and mounts a temporary APFS DMG")
	}
	root, err := Canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dmg := filepath.Join(root, "ext.dmg")
	mnt := filepath.Join(root, "mnt")
	if err := os.Mkdir(mnt, 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("/usr/bin/hdiutil", "create", "-size", "20m", "-fs", "APFS", "-volname", "ObitTestVol", "-ov", dmg).CombinedOutput(); err != nil {
		t.Skipf("hdiutil create unavailable: %v: %s", err, out)
	}
	if out, err := exec.Command("/usr/bin/hdiutil", "attach", dmg, "-nobrowse", "-noautoopen", "-mountpoint", mnt).CombinedOutput(); err != nil {
		t.Skipf("hdiutil attach unavailable: %v: %s", err, out)
	}
	t.Cleanup(func() {
		_ = exec.Command("/usr/bin/hdiutil", "detach", mnt).Run()
	})

	sub := filepath.Join(mnt, "work")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	mntID := posixID(t, mnt)
	subID := posixID(t, sub)
	if mntID.Volume != mnt || subID.Volume != mnt {
		t.Fatalf("unexpected mount volumes: mnt=%+v sub=%+v", mntID, subID)
	}
	// VerifyRestoreParentChain expects leaf-first records (sub, then mount root).
	records := []corefs.RestoreParentRecord{
		{Path: sub, Identity: subID},
		{Path: mnt, Identity: mntID},
	}
	if err := (FS{}).VerifyRestoreParentChain(records); err != nil {
		t.Fatalf("VerifyRestoreParentChain on mounted APFS volume failed: %v", err)
	}
}
