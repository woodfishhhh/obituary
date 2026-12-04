package update

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
)

type plan struct {
	version  string
	channel  string
	dir      string
	source   string
	wingetID string
}

// CanApply reports channel support, independently of whether a release is newer.
// "manual" is not a detected channel: resolve gives it to a manual install that
// meets every condition of manualBlocker.
func CanApply(channel string) bool {
	switch channel {
	case "scoop", "winget", "homebrew", "script", "installer", "appbundle", "manual":
		return true
	}
	return false
}

// Target validates the cached release before starting an update process.
func Target(home, exe, current string) (string, error) {
	exe, channel, err := resolve(exe, current)
	if err != nil {
		return "", err
	}
	state, err := Read(home)
	if err != nil {
		return "", err
	}
	p, err := newPlan(channel, exe, current, state.Latest.Version)
	return p.version, err
}

func newPlan(channel, exe, current, target string) (plan, error) {
	if !CanApply(channel) {
		return plan{}, fmt.Errorf("in-app update is not supported for channel %s", channel)
	}
	if !Newer(current, target) {
		return plan{}, errors.New("no newer stable release; run obit update --check to refresh release information")
	}
	return plan{
		version:  strings.TrimPrefix(target, "v"),
		channel:  channel,
		dir:      filepath.Dir(exe),
		source:   DetectSource(exe),
		wingetID: wingetPackageID(exe),
	}, nil
}

func (p plan) script() string {
	if p.channel != "script" {
		return ""
	}
	if runtime.GOOS == "windows" {
		return "install.ps1"
	}
	return "install.sh"
}

func (p plan) argv(script string) []string {
	switch p.channel {
	case "scoop":
		return []string{"scoop", "update", "obituary"}
	case "winget":
		id := p.wingetID
		if id == "" {
			id = wingetPackageID(filepath.Join(p.dir, "obit.exe"))
		}
		return []string{"winget", "upgrade", "--id", id, "--exact", "--silent", "--accept-source-agreements", "--accept-package-agreements"}
	case "homebrew":
		return []string{"brew", "upgrade", "--cask", "obituary"}
	}
	return p.scriptArgs(script, runtime.GOOS == "windows")
}

func (p plan) scriptArgs(script string, windows bool) []string {
	if windows {
		args := []string{"powershell.exe", "-NoProfile", "-NonInteractive", "-ExecutionPolicy", "Bypass", "-File", script, "-Version", p.version, "-InstallDir", p.dir}
		if p.source == "mirror" {
			args = append(args, "-Mirror", "cn")
		}
		return args
	}
	args := []string{"bash", script, "--version", p.version, "--install-dir", p.dir}
	if p.source == "mirror" {
		args = append(args, "--mirror", "cn")
	}
	return args
}

func (p plan) installedExe(original string) string {
	switch p.channel {
	case "scoop":
		return filepath.Join(filepath.Dir(p.dir), "current", filepath.Base(original))
	case "homebrew":
		room := filepath.Dir(filepath.Dir(p.dir))
		if strings.EqualFold(filepath.Base(room), "Caskroom") {
			return filepath.Join(filepath.Dir(room), "bin", filepath.Base(original))
		}
	case "appbundle":
		if bundle, ok := appBundleRoot(original); ok {
			return appBundleCLI(bundle)
		}
	}
	return original
}

// finishExe returns the executable path passed to Restart and Relaunch after
// an update attempt. When an appbundle update fails or rolls back, it always
// stays on the original bundle instead of switching to a pre-existing target.
func (p plan) finishExe(original string, succeeded bool) string {
	if p.channel == "appbundle" {
		if bundle, ok := appBundleRoot(original); ok {
			if succeeded {
				return appBundleCLI(appBundleTarget(bundle))
			}
			return appBundleCLI(bundle)
		}
	}
	return p.installedExe(original)
}
