//go:build windows

package guardrm

import (
	"errors"
	"path/filepath"

	"golang.org/x/sys/windows"
)

func checkLeadingGlob(cwd string) string {
	if cwd == "" {
		return ""
	}
	if len(cwd) >= 240 {
		return checkLeadingGlobScan(cwd)
	}
	pattern, err := windows.UTF16PtrFromString(filepath.Join(cwd, "-*"))
	if err != nil {
		return checkLeadingGlobScan(cwd)
	}
	var data windows.Win32finddata
	h, err := windows.FindFirstFile(pattern, &data)
	if err == nil {
		_ = windows.FindClose(h)
		return "leading glob before -- may expand into options"
	}
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) || errors.Is(err, windows.ERROR_DIRECTORY) {
		return ""
	}
	return checkLeadingGlobScan(cwd)
}
