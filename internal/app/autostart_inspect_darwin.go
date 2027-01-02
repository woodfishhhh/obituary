//go:build darwin

package app

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/woodfishhhh/obituary/internal/userdirs"
)

// DarwinTrayStartupStatus describes the read-only state of the user's macOS
// tray LaunchAgent plist without requiring the desktop build tag.
type DarwinTrayStartupStatus struct {
	PlistPath    string
	DaemonPath   string
	HomeDir      string
	ConfigDir    string
	Present      bool
	Owned        bool
	SameScope    bool
	ParseProblem error
}

// InspectDarwinTrayAutostart reads and verifies the user's tray LaunchAgent plist.
func InspectDarwinTrayAutostart(home, config string) (DarwinTrayStartupStatus, error) {
	dir, err := userdirs.LaunchAgents()
	if err != nil {
		return DarwinTrayStartupStatus{}, err
	}
	path := filepath.Join(dir, trayTaskName+".plist")
	st := DarwinTrayStartupStatus{PlistPath: path}
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return st, nil
	}
	if err != nil {
		return st, err
	}
	st.Present = true
	if !info.Mode().IsRegular() {
		st.ParseProblem = fmt.Errorf("preserving non-regular tray job: %s", path)
		return st, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return st, err
	}
	gotDaemon, gotHome, gotConfig, err := parseTrayLaunchd(data)
	if err != nil {
		st.ParseProblem = err
		return st, nil
	}
	st.Owned = filepath.Base(gotDaemon) == "obitd"
	st.DaemonPath = gotDaemon
	st.HomeDir = gotHome
	st.ConfigDir = gotConfig
	st.SameScope = st.Owned &&
		filepath.Clean(gotHome) == filepath.Clean(home) &&
		filepath.Clean(gotConfig) == filepath.Clean(config)
	return st, nil
}

// DarwinTrayLaunchdService returns the launchctl service target for the signed-in user.
func DarwinTrayLaunchdService(uid int) string {
	return fmt.Sprintf("gui/%d/%s", uid, trayTaskName)
}
