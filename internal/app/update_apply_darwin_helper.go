package app

import (
	"path/filepath"
	"strings"
)

// darwinBundleRoot returns the outermost FileTomb.app or Obituary.app root
// containing exe, or "" when exe is not inside one.
func darwinBundleRoot(exe string) string {
	slashed := filepath.ToSlash(exe)
	lower := strings.ToLower(slashed)
	idx := strings.Index(lower, ".app/contents/")
	if idx < 0 {
		return ""
	}
	bundle := slashed[:idx+4]
	base := filepath.Base(bundle)
	if !strings.EqualFold(base, "FileTomb.app") && !strings.EqualFold(base, "Obituary.app") {
		return ""
	}
	return filepath.FromSlash(bundle)
}

// darwinUpdaterCLI locates the obit CLI executable that should be copied out
// as the detached macOS updater helper.
func darwinUpdaterCLI(exe string) string {
	if bundle := darwinBundleRoot(exe); bundle != "" {
		return filepath.Join(bundle, "Contents", "MacOS", "obit")
	}
	if filepath.Base(exe) == "obit-gui" || filepath.Base(exe) == "obitd" {
		return filepath.Join(filepath.Dir(exe), "obit")
	}
	return exe
}

// darwinBundleDaemon resolves the obitd helper executable path inside a
// FileTomb.app or legacy Obituary.app bundle, or falls back to a sibling obitd.
func darwinBundleDaemon(exe string) string {
	if bundle := darwinBundleRoot(exe); bundle != "" {
		return filepath.Join(bundle, "Contents", "MacOS", "obitd")
	}
	return filepath.Join(filepath.Dir(exe), "obitd")
}
