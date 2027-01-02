package userdirs

import (
	"os"
	"path/filepath"
)

func existingScreenshotsUnderPictures(pictures string) string {
	for _, name := range []string{"Screenshots", "屏幕截图"} {
		p := filepath.Join(pictures, name)
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			return p
		}
	}
	return ""
}

func screenshotsUnderPictures(pictures string) string {
	if found := existingScreenshotsUnderPictures(pictures); found != "" {
		return found
	}
	return filepath.Join(pictures, "Screenshots")
}
