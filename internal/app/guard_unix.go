//go:build linux || darwin

package app

import (
	"path/filepath"

	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/userdirs"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

func Guard(home string) guard.Guard {
	keep := []string{home, "/", "/home", "/Users", "/Volumes", "/mnt", "/media"}
	var watchAllowed, desktopDirs []string
	if user, err := userdirs.Home(); err == nil {
		keep = append(keep, user)
		for _, name := range []string{"Desktop", "Documents", "Downloads", "Pictures", "Music", "Videos", "Movies", "Applications", "Library", ".config", ".local"} {
			keep = append(keep, filepath.Join(user, name))
		}
	}
	keep, watchAllowed, desktopDirs = appendUserWatchDirs(keep, watchAllowed, desktopDirs)
	g := (guard.Guard{Keep: keep, System: []string{home, "/bin", "/sbin", "/usr", "/etc", "/var", "/proc", "/sys", "/dev", "/boot", "/run", "/System", "/Library", "/Applications"}, Exempt: []string{ReportsDir(home)}}).WithCanonical(winfs.ManagedPath)
	return allowWatchContainers(g, watchAllowed, desktopDirs)
}
