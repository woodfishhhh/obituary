//go:build darwin

package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/contextmenu"
	"github.com/woodfishhhh/obituary/internal/i18n"
)

func TestRefreshDarwinContextMenuBestEffortAfterUpdate(t *testing.T) {
	root := t.TempDir()
	t.Setenv("OBIT_USER_HOME", root)
	t.Setenv("OBIT_HOME", filepath.Join(root, "data"))
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(root, "config"))
	t.Setenv("OBIT_LANG", "en")
	t.Setenv("OBIT_TEST_NO_UPDATE", "1")
	home := filepath.Join(root, "data")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}

	oldBundleCLI := filepath.Join(root, "Applications", "Obituary.app", "Contents", "MacOS", "obit")
	newBundleCLI := filepath.Join(root, "Applications", "FileTomb.app", "Contents", "MacOS", "obit")
	for _, cli := range []string{oldBundleCLI, newBundleCLI} {
		if err := os.MkdirAll(filepath.Dir(cli), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(cli, []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
	}

	reg := contextmenu.UserRegistry()

	// When Finder quick actions are NOT installed, self-update must not install them.
	refreshDarwinContextMenuBestEffort(home, newBundleCLI, oldBundleCLI)
	st, err := contextmenu.InspectLanguage(reg, newBundleCLI, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if st.Installed {
		t.Fatal("refreshDarwinContextMenuBestEffort installed Finder quick actions when none existed")
	}

	// Install Finder quick actions pointing to legacy Obituary.app CLI.
	changes, err := contextmenu.PlanLanguage(reg, oldBundleCLI, false, i18n.English)
	if err != nil || len(changes) == 0 {
		t.Fatalf("PlanLanguage(old): len=%d err=%v", len(changes), err)
	}
	if err := contextmenu.Apply(reg, changes); err != nil {
		t.Fatalf("Apply(old): %v", err)
	}

	// After appbundle update, refreshDarwinContextMenuBestEffort updates them to FileTomb.app.
	refreshDarwinContextMenuBestEffort(home, newBundleCLI, oldBundleCLI)
	st, err = contextmenu.InspectLanguage(reg, newBundleCLI, i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if !st.Installed || !st.Current {
		t.Fatalf("after update refresh: InspectLanguage = %+v, want Installed=true Current=true", st)
	}

	// Confirm the generated workflow command references FileTomb.app, not Obituary.app.
	servicesDir := filepath.Join(root, "Library", "Services")
	entries, err := os.ReadDir(servicesDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("expected workflows in %s: %v", servicesDir, err)
	}
	wflow, err := os.ReadFile(filepath.Join(servicesDir, entries[0].Name(), "Contents", "document.wflow"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(wflow), "FileTomb.app/Contents/MacOS/obit") {
		t.Fatalf("workflow was not refreshed to new bundle CLI: %s", string(wflow))
	}
}
