//go:build linux || darwin

package contextmenu

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/woodfishhhh/obituary/internal/i18n"
)

func TestUserMenuInstallAndRemove(t *testing.T) {
	home := t.TempDir()
	t.Setenv("OBIT_USER_HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	reg := UserRegistry()
	exe := filepath.Join(home, "bin", "obit")
	changes, err := PlanLanguage(reg, exe, false, i18n.English)
	if err != nil || len(changes) == 0 {
		t.Fatalf("install: %v (%d changes)", err, len(changes))
	}
	if err := Apply(reg, changes); err != nil {
		t.Fatal(err)
	}
	exe = filepath.Join(home, "moved", "obit")
	changes, err = PlanLanguage(reg, exe, false, i18n.Chinese)
	if err != nil || len(changes) == 0 {
		t.Fatalf("relocate and localize: %v", err)
	}
	if err := Apply(reg, changes); err != nil {
		t.Fatal(err)
	}
	installed, err := nativeMenus(exe, i18n.Chinese)
	if err != nil {
		t.Fatal(err)
	}
	var modified string
	for path := range installed {
		modified = path
		break
	}
	if err := os.WriteFile(modified, []byte("mine"), 0600); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(filepath.Dir(modified), "user-note")
	if err := os.WriteFile(foreign, []byte("mine"), 0600); err != nil {
		t.Fatal(err)
	}
	changes, err = PlanLanguage(reg, exe, true, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if err := Apply(reg, changes); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(foreign); err != nil || string(got) != "mine" {
		t.Fatalf("user file: %q %v", got, err)
	}
	if got, err := os.ReadFile(modified); err != nil || string(got) != "mine" {
		t.Fatalf("edited menu lost: %q %v", got, err)
	}
}

func TestUserMenuMigratesLegacy1xFiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("OBIT_USER_HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	reg := UserRegistry()
	legacy, err := legacyMenus()
	if err != nil || len(legacy) == 0 {
		t.Fatalf("legacyMenus: %v %v", legacy, err)
	}
	for _, path := range legacy {
		if err := prepareContainer(containerFor(path)); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0600)
		content := "<?xml version=\"1.0\"?><plist/>"
		if filepath.Ext(path) == "" {
			mode = 0700
			content = "#!/bin/sh\n# Obituary file action\n"
		}
		if err := os.WriteFile(path, []byte(stamped(content, mode)), mode); err != nil {
			t.Fatal(err)
		}
	}
	exe := filepath.Join(home, "bin", "obit")
	changes, err := PlanLanguage(reg, exe, false, i18n.English)
	if err != nil || len(changes) == 0 {
		t.Fatalf("migration plan: %v (%d)", err, len(changes))
	}
	if err := Apply(reg, changes); err != nil {
		t.Fatalf("migration apply: %v", err)
	}
	for _, path := range legacy {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("legacy 1.x menu file remained: %s (%v)", path, err)
		}
		if dir := containerFor(path); dir != "" {
			if _, err := os.Stat(dir); !os.IsNotExist(err) {
				t.Errorf("legacy 1.x container dir remained: %s (%v)", dir, err)
			}
		}
	}
}

func TestUserMenuFourLanguageSwitchAndUninstall(t *testing.T) {
	home := t.TempDir()
	t.Setenv("OBIT_USER_HOME", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, ".local", "share"))
	reg := UserRegistry()
	exe := filepath.Join(home, "bin", "obit")

	sequence := []i18n.Language{i18n.TraditionalChinese, i18n.Japanese, i18n.Chinese, i18n.English, i18n.Japanese}
	for i, target := range sequence {
		if i > 0 {
			st, err := InspectLanguage(reg, exe, target)
			if err != nil || !st.Installed || st.Current {
				t.Fatalf("inspect %s -> %s: %+v %v", sequence[i-1], target, st, err)
			}
		}
		changes, err := PlanLanguage(reg, exe, false, target)
		if err != nil || len(changes) == 0 {
			t.Fatalf("plan %s: %d %v", target, len(changes), err)
		}
		if err := Apply(reg, changes); err != nil {
			t.Fatalf("apply %s: %v", target, err)
		}
		want, err := nativeMenus(exe, target)
		if err != nil {
			t.Fatal(err)
		}
		for _, other := range i18n.SupportedLanguages() {
			if other == target {
				continue
			}
			old, err := nativeMenus(exe, other)
			if err != nil {
				t.Fatal(err)
			}
			for path := range old {
				if _, shared := want[path]; shared {
					continue
				}
				if _, err := os.Stat(path); !os.IsNotExist(err) {
					t.Errorf("old %s menu remained after switching to %s: %s", other, target, path)
				}
			}
		}
		st, err := InspectLanguage(reg, exe, target)
		if err != nil || !st.Installed || !st.Current {
			t.Fatalf("after switch to %s: %+v %v", target, st, err)
		}
	}
	uninstall, err := PlanLanguage(reg, exe, true, i18n.English)
	if err != nil || len(uninstall) == 0 {
		t.Fatalf("uninstall plan: %d %v", len(uninstall), err)
	}
	if err := Apply(reg, uninstall); err != nil {
		t.Fatalf("uninstall apply: %v", err)
	}
	for _, lang := range i18n.SupportedLanguages() {
		files, err := nativeMenus(exe, lang)
		if err != nil {
			t.Fatal(err)
		}
		for path := range files {
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Errorf("%s menu remained after uninstall: %s", lang, path)
			}
		}
	}
}
