package guard

import (
	"path/filepath"
	"strings"

	"github.com/woodfishhhh/obituary/internal/core/internal/pathcheck"
)

// IsDesktopDir reports whether path refers to one of the configured Desktop
// containers, comparing both the cleaned spelling and canonical real path.
func (g Guard) IsDesktopDir(path string) bool {
	if path == "" || len(g.DesktopDirs) == 0 {
		return false
	}
	candidates := []string{filepath.Clean(path)}
	if g.Canonical != nil {
		if real, err := g.Canonical(path); err == nil {
			candidates = append(candidates, filepath.Clean(real))
		}
	}
	for _, c := range candidates {
		for _, d := range g.DesktopDirs {
			if pathcheck.SamePath(c, d) {
				return true
			}
		}
	}
	return false
}

// IsDesktopShortcut identifies desktop shortcut and app-launcher files that a
// Desktop folder policy must never register or expire automatically.
func IsDesktopShortcut(name string) bool {
	switch strings.ToLower(filepath.Ext(filepath.Base(name))) {
	case ".lnk", ".url", ".desktop", ".appref-ms", ".webloc", ".inetloc":
		return true
	default:
		return false
	}
}

// IsSystemMetadata identifies non-Explorer OS-managed hidden folder metadata
// files (.DS_Store, Thumbs.db, macOS custom folder Icon\r) that a folder policy
// must never register or expire automatically. Explorer metadata (desktop.ini)
// is checked separately by pathutil.IsExplorerMetadata so each guard stays
// independently testable.
func IsSystemMetadata(name string) bool {
	switch strings.ToLower(filepath.Base(name)) {
	case ".ds_store", "thumbs.db", "icon\r":
		return true
	default:
		return false
	}
}
