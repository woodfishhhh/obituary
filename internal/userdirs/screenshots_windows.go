//go:build windows

package userdirs

import (
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// Screenshots is the current user's Screenshots folder, following
// FOLDERID_Screenshots or Pictures\Screenshots (and localized Pictures\屏幕截图).
// An explicit OBIT_USER_HOME keeps tests inside their isolated environment.
func Screenshots() (string, error) {
	if os.Getenv("OBIT_USER_HOME") != "" {
		home, err := Home()
		if err != nil {
			return "", err
		}
		return screenshotsUnderPictures(filepath.Join(home, "Pictures")), nil
	}
	if path, err := windows.KnownFolderPath(windows.FOLDERID_Screenshots, windows.KF_FLAG_DEFAULT); err == nil && path != "" {
		return path, nil
	}
	if pics, err := windows.KnownFolderPath(windows.FOLDERID_Pictures, windows.KF_FLAG_DEFAULT); err == nil && pics != "" {
		return screenshotsUnderPictures(pics), nil
	}
	home, err := Home()
	if err != nil {
		return "", err
	}
	return screenshotsUnderPictures(filepath.Join(home, "Pictures")), nil
}
