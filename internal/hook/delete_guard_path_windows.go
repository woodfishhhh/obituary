//go:build windows

package hook

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func lookupObitOnPATH() (string, error) {
	pathEnv := os.Getenv("PATH")
	if pathEnv == "" {
		return "", os.ErrNotExist
	}
	exts := windowsPathExts()
	for _, dir := range filepath.SplitList(pathEnv) {
		dir = strings.Trim(dir, `"`)
		if dir == "" {
			continue
		}
		if match, ok := findObitInDir(dir, exts); ok {
			return match, nil
		}
	}
	return "", os.ErrNotExist
}

func windowsPathExts() []string {
	raw := os.Getenv("PATHEXT")
	if raw == "" {
		return []string{".com", ".exe", ".bat", ".cmd"}
	}
	var exts []string
	for _, e := range strings.Split(raw, ";") {
		if e == "" {
			continue
		}
		if e[0] != '.' {
			e = "." + e
		}
		exts = append(exts, strings.ToLower(e))
	}
	return exts
}

func findObitInDir(dir string, exts []string) (string, bool) {
	pattern, err := windows.UTF16PtrFromString(filepath.Join(dir, "obit.*"))
	if err != nil {
		return "", false
	}
	var data windows.Win32finddata
	h, err := windows.FindFirstFile(pattern, &data)
	if err != nil {
		return "", false
	}
	defer windows.FindClose(h)
	bestIdx := len(exts)
	bestName := ""
	for {
		if data.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
			name := windows.UTF16ToString(data.FileName[:])
			if len(name) > 4 && strings.EqualFold(name[:4], "obit") {
				ext := strings.ToLower(name[4:])
				for i := range bestIdx {
					if exts[i] == ext {
						bestIdx = i
						bestName = name
						break
					}
				}
			}
		}
		if err := windows.FindNextFile(h, &data); err != nil {
			if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
				break
			}
			break
		}
	}
	if bestName == "" {
		return "", false
	}
	return filepath.Join(dir, bestName), true
}
