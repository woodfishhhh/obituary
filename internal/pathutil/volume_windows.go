package pathutil

import (
	"path/filepath"
	"strings"
)

// VolumeRoot includes the host and share for extended UNC. Go 1.26's
// internal/filepathlite/path_windows.go volumeNameLen includes them only for
// \\.\UNC; use the ordinary UNC parser and put the verbatim prefix back.
func VolumeRoot(path string) string {
	if len(path) >= 3 && path[1] == ':' && (path[0] >= 'A' && path[0] <= 'Z' || path[0] >= 'a' && path[0] <= 'z') {
		if path[2] == '\\' {
			return path[:3]
		}
		if path[2] == '/' {
			return path[:2] + `\`
		}
	}
	if len(path) >= 8 && strings.EqualFold(path[:8], `\\?\unc\`) {
		return path[:8] + strings.TrimPrefix(filepath.VolumeName(`\\`+path[8:]), `\\`) + `\`
	}
	return filepath.VolumeName(path) + `\`
}
