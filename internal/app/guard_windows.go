package app

import (
	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/winfs"
	"golang.org/x/sys/windows"
)

// knownFolders are protected wherever the user has redirected them.
var knownFolders = []*windows.KNOWNFOLDERID{
	windows.FOLDERID_Profile, windows.FOLDERID_Desktop, windows.FOLDERID_Documents, windows.FOLDERID_Downloads,
	windows.FOLDERID_Pictures, windows.FOLDERID_Screenshots, windows.FOLDERID_Videos, windows.FOLDERID_Music,
	windows.FOLDERID_RoamingAppData, windows.FOLDERID_LocalAppData, windows.FOLDERID_Public, windows.FOLDERID_SkyDrive,
}

func explorerFolders() ([]string, error) {
	var folders []string
	for _, id := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Downloads, windows.FOLDERID_Desktop} {
		path, err := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT)
		if err != nil {
			return nil, err
		}
		folders = append(folders, path)
	}
	return folders, nil
}

// Guard returns the safety guard for the current user and data directory.
func Guard(home string) guard.Guard {
	var keep, watchAllowed, desktopDirs []string
	for _, id := range knownFolders {
		path, err := windows.KnownFolderPath(id, windows.KF_FLAG_DEFAULT)
		if err != nil {
			continue
		}
		keep = append(keep, path)
		if isWatchContainerID(id) {
			watchAllowed = append(watchAllowed, path)
		}
		if id == windows.FOLDERID_Desktop {
			desktopDirs = append(desktopDirs, path)
		}
	}
	keep, watchAllowed, desktopDirs = appendUserWatchDirs(keep, watchAllowed, desktopDirs)
	g := guard.DefaultGuard(home, keep...)
	g.Exempt = []string{ReportsDir(home)}
	return allowWatchContainers(g.WithCanonical(winfs.Canonical), watchAllowed, desktopDirs)
}

func isWatchContainerID(id *windows.KNOWNFOLDERID) bool {
	return id == windows.FOLDERID_Downloads || id == windows.FOLDERID_Desktop || id == windows.FOLDERID_Screenshots
}
