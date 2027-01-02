//go:build !windows && !darwin

package userdirs

import "path/filepath"

// Screenshots is ~/Pictures/Screenshots (or localized ~/Pictures/屏幕截图 if present).
func Screenshots() (string, error) {
	home, err := Home()
	if err != nil {
		return "", err
	}
	return screenshotsUnderPictures(filepath.Join(home, "Pictures")), nil
}
