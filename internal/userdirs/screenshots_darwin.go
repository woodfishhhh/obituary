//go:build darwin

package userdirs

import (
	"os"
	"path/filepath"
	"strings"

	"howett.net/plist"
)

const maxScreenCapturePlistBytes = 1 << 20

type darwinScreenCapturePrefs struct {
	Location string `plist:"location"`
}

// Screenshots reads macOS com.apple.screencapture.plist in-process without
// spawning defaults(1). When unset, macOS saves captures to ~/Desktop, so we
// never fabricate a missing ~/Pictures/Screenshots folder.
func Screenshots() (string, error) {
	home, err := Home()
	if err != nil {
		return "", err
	}
	if custom := readDarwinScreenCaptureLocation(home); custom != "" {
		return custom, nil
	}
	return existingScreenshotsUnderPictures(filepath.Join(home, "Pictures")), nil
}

func readDarwinScreenCaptureLocation(home string) string {
	prefPath := filepath.Join(home, "Library", "Preferences", "com.apple.screencapture.plist")
	info, err := os.Stat(prefPath)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxScreenCapturePlistBytes {
		return ""
	}
	data, err := os.ReadFile(prefPath)
	if err != nil {
		return ""
	}
	var prefs darwinScreenCapturePrefs
	if _, err := plist.Unmarshal(data, &prefs); err != nil {
		return ""
	}
	return resolveDarwinScreenCaptureLocation(home, prefs.Location)
}

func resolveDarwinScreenCaptureLocation(home, raw string) string {
	loc := strings.TrimSpace(raw)
	if loc == "" || loc == "~" {
		return ""
	}
	if strings.HasPrefix(loc, "~/") {
		loc = filepath.Join(home, loc[2:])
	}
	if !filepath.IsAbs(loc) {
		return ""
	}
	abs, err := directoryAbs(loc)
	if err != nil || !isSafeDarwinScreenshotDir(home, abs) {
		return ""
	}
	if info, err := os.Stat(abs); err == nil && !info.IsDir() {
		return ""
	}
	return abs
}

func isSafeDarwinScreenshotDir(home, abs string) bool {
	if abs == "/" || abs == home || isStrictlyInside(home, abs) {
		return false
	}
	switch abs {
	case "/System", "/Library", "/Applications", "/Users", "/Volumes", "/bin", "/sbin", "/usr", "/etc", "/var", "/private":
		return false
	default:
		return true
	}
}
