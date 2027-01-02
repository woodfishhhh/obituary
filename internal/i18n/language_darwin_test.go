//go:build darwin

package i18n

import (
	"os"
	"path/filepath"
	"testing"

	"howett.net/plist"
)

func TestSystemLanguageDarwinReadsBinaryGlobalPreferencesInProcess(t *testing.T) {
	home := t.TempDir()
	t.Setenv("OBIT_USER_HOME", home)

	prefDir := filepath.Join(home, "Library", "Preferences")
	if err := os.MkdirAll(prefDir, 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := plist.Marshal(map[string]any{
		"AppleLanguages": []string{"zh-Hans-CN", "en-CN"},
	}, plist.BinaryFormat)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(prefDir, ".GlobalPreferences.plist"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	if got := SystemLanguage(); got != "zh-Hans-CN" {
		t.Fatalf("SystemLanguage() = %q, want zh-Hans-CN", got)
	}
}
