//go:build darwin

package update

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestFindMountedAppBundleIgnoresApplicationsSymlink(t *testing.T) {
	mnt := t.TempDir()
	if err := os.Symlink("/Applications", filepath.Join(mnt, "Applications")); err != nil {
		t.Fatal(err)
	}
	bundle := filepath.Join(mnt, "FileTomb.app")
	makeFakeAppBundle(t, bundle, "2.10.0")

	got, err := findMountedAppBundle(mnt)
	if err != nil {
		t.Fatalf("findMountedAppBundle failed: %v", err)
	}
	if got != bundle {
		t.Fatalf("findMountedAppBundle = %q, want %q", got, bundle)
	}
}

func TestExtractMacDMGWithApplicationsAlias(t *testing.T) {
	if testing.Short() {
		t.Skip("creates and mounts a real DMG via hdiutil")
	}
	root := t.TempDir()
	stage := filepath.Join(root, "stage")
	if err := os.MkdirAll(stage, 0o700); err != nil {
		t.Fatal(err)
	}
	makeFakeAppBundle(t, filepath.Join(stage, "FileTomb.app"), "2.10.0")
	if err := os.Symlink("/Applications", filepath.Join(stage, "Applications")); err != nil {
		t.Fatal(err)
	}
	dmgPath := filepath.Join(root, "FileTomb-2.10.0-darwin-universal.dmg")
	out, err := exec.Command("/usr/bin/hdiutil", "create", "-volname", "FileTomb", "-srcfolder", stage, "-ov", "-format", "UDZO", dmgPath).CombinedOutput()
	if err != nil {
		t.Fatalf("hdiutil create: %v: %s", err, out)
	}
	dest := filepath.Join(root, "extracted", "FileTomb.app")
	var logBuf bytes.Buffer
	if err := extractMacDMG(context.Background(), &logBuf, dmgPath, dest); err != nil {
		t.Fatalf("extractMacDMG: %v (log=%s)", err, logBuf.String())
	}
	if err := validateAppBundle(dest); err != nil {
		t.Fatalf("validateAppBundle(extracted): %v", err)
	}
}
