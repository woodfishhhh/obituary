package userdirs

import (
	"os"
	"path/filepath"
)

func screenshotsUnderPictures(pictures string) string {
	candidates := []string{
		filepath.Join(pictures, "Screenshots"),
		filepath.Join(pictures, "屏幕截图"),
	}
	for _, p := range candidates {
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			return p
		}
	}
	return candidates[0]
}
