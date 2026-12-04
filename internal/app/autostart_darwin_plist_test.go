package app

import (
	"strings"
	"testing"
)

func TestTrayLaunchdPlistAllowsObituaryToFileTombMigrationOnly(t *testing.T) {
	home := "/Users/alice/Library/Application Support/obituary"
	cfg := "/Users/alice/Library/Application Support/obituary"
	legacyDaemon := "/Applications/Obituary.app/Contents/Helpers/Obituary Menu.app/Contents/MacOS/obitd"
	newDaemon := "/Applications/FileTomb.app/Contents/Helpers/FileTomb Menu.app/Contents/MacOS/obitd"

	legacyPlist, err := trayLaunchdContent(legacyDaemon, home, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := verifyTrayLaunchd(legacyPlist); err != nil {
		t.Fatalf("legacy plist rejected: %v", err)
	}
	if !trayLaunchdOwnedFor(string(legacyPlist), home, cfg) {
		t.Fatal("legacy Obituary.app plist was not recognized as owned for migration")
	}
	newPlist, err := trayLaunchdContent(newDaemon, home, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !trayLaunchdOwnedFor(string(newPlist), home, cfg) {
		t.Fatal("FileTomb.app plist was not recognized as owned")
	}
	if trayLaunchdOwnedFor(string(legacyPlist), "/Users/alice/other-home", cfg) {
		t.Fatal("accepted plist belonging to another home directory")
	}
	if trayLaunchdOwnedFor(string(legacyPlist), home, "/Users/alice/other-cfg") {
		t.Fatal("accepted plist belonging to another config directory")
	}
	foreignDaemon, err := trayLaunchdContent("/usr/local/bin/other-daemon", home, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if trayLaunchdOwnedFor(string(foreignDaemon), home, cfg) {
		t.Fatal("accepted plist for non-obitd binary")
	}
	edited := strings.Replace(string(legacyPlist), "<integer>60</integer>", "<integer>30</integer>", 1)
	if trayLaunchdOwnedFor(edited, home, cfg) {
		t.Fatal("accepted user-edited plist")
	}
}
