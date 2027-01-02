//go:build darwin

package i18n

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"

	"github.com/woodfishhhh/obituary/internal/userdirs"
	"howett.net/plist"
)

const maxGlobalPrefsBytes = 1 << 20

type darwinGlobalPrefs struct {
	AppleLanguages []string `plist:"AppleLanguages"`
}

var (
	appleLangMu    sync.Mutex
	appleLangHome  string
	appleLangValue string
	appleLangReady bool
)

// SystemLanguage resolves the user's preferred macOS UI language in-process
// from .GlobalPreferences.plist (falling back to defaults once per home) so
// GUI, tray, and Quick Action invocations avoid repeated subprocess forks.
func SystemLanguage() string {
	home, _ := userdirs.Home()
	appleLangMu.Lock()
	defer appleLangMu.Unlock()
	if appleLangReady && appleLangHome == home {
		return appleLangValue
	}
	val := resolveAppleLanguageForHome(home)
	appleLangHome = home
	appleLangValue = val
	appleLangReady = true
	return val
}

func resolveAppleLanguageForHome(home string) string {
	if home != "" {
		if lang := readGlobalPrefsLanguage(filepath.Join(home, "Library", "Preferences", ".GlobalPreferences.plist")); lang != "" {
			return lang
		}
	}
	if lang := readGlobalPrefsLanguage("/Library/Preferences/.GlobalPreferences.plist"); lang != "" {
		return lang
	}
	out, err := exec.Command("defaults", "read", "-g", "AppleLanguages").Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.Trim(line, " \t,()\"")
		if line != "" {
			return line
		}
	}
	return ""
}

func readGlobalPrefsLanguage(path string) string {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() <= 0 || info.Size() > maxGlobalPrefsBytes {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var prefs darwinGlobalPrefs
	if _, err := plist.Unmarshal(data, &prefs); err != nil {
		return ""
	}
	for _, entry := range prefs.AppleLanguages {
		if trimmed := strings.TrimSpace(entry); trimmed != "" {
			return trimmed
		}
	}
	return ""
}
