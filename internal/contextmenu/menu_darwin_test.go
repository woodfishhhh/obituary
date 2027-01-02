//go:build darwin

package contextmenu

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/i18n"
	"howett.net/plist"
)

func TestDarwinQuickActionMetadataUnifiedPrefixesAndPbsRefresh(t *testing.T) {
	home := t.TempDir()
	t.Setenv("OBIT_USER_HOME", home)
	t.Setenv("OBIT_HOME", filepath.Join(home, "data"))

	pbsCalls := 0
	oldPbs := darwinServicesUpdate
	t.Cleanup(func() { darwinServicesUpdate = oldPbs })
	darwinServicesUpdate = func() { pbsCalls++ }

	exe := "/Applications/FileTomb.app/Contents/MacOS/obit"
	reg := UserRegistry()
	changes, err := PlanLanguage(reg, exe, false, i18n.Chinese)
	if err != nil || len(changes) != 14 {
		t.Fatalf("PlanLanguage(zh-CN): changes=%d err=%v", len(changes), err)
	}
	if err := Apply(reg, changes); err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if pbsCalls != 1 {
		t.Fatalf("expected 1 pbs -update call after applying workflows, got %d", pbsCalls)
	}

	// Applying an empty diff must NOT invoke pbs -update.
	noop, err := PlanLanguage(reg, exe, false, i18n.Chinese)
	if err != nil || len(noop) != 0 {
		t.Fatalf("expected 0 noop changes, got %d (%v)", len(noop), err)
	}
	if err := Apply(reg, noop); err != nil {
		t.Fatalf("Apply(noop): %v", err)
	}
	if pbsCalls != 1 {
		t.Fatalf("noop Apply should not invoke pbs -update, calls=%d", pbsCalls)
	}

	// Verify all 7 workflows carry unified brand prefix, quickAction identifier, and --notify command.
	files, err := nativeMenus(exe, i18n.Chinese)
	if err != nil {
		t.Fatal(err)
	}
	wflowCount := 0
	for path, tree := range files {
		rel, err := filepath.Rel(filepath.Join(home, "Library", "Services"), path)
		if err != nil {
			t.Fatal(err)
		}
		bundle := strings.Split(rel, string(filepath.Separator))[0]
		if !strings.HasPrefix(bundle, "文件墓碑 · ") {
			t.Fatalf("workflow bundle missing unified brand prefix: %q", bundle)
		}
		if filepath.Base(path) != "document.wflow" {
			continue
		}
		wflowCount++
		raw := tree[""]["data"]
		if idx := strings.LastIndex(raw, "\n<!-- obituary-menu-v1 "); idx > 0 {
			raw = raw[:idx]
		}
		var doc struct {
			Meta struct {
				Type string `plist:"workflowTypeIdentifier"`
			} `plist:"workflowMetaData"`
			Actions []struct {
				Action struct {
					Params struct {
						Cmd string `plist:"COMMAND_STRING"`
					} `plist:"ActionParameters"`
				} `plist:"action"`
			} `plist:"actions"`
		}
		if _, err := plist.Unmarshal([]byte(raw), &doc); err != nil {
			t.Fatalf("unmarshal %s: %v", path, err)
		}
		if doc.Meta.Type != "com.apple.Automator.quickAction" {
			t.Fatalf("%s workflowTypeIdentifier = %q, want com.apple.Automator.quickAction", bundle, doc.Meta.Type)
		}
		if len(doc.Actions) != 1 || !strings.Contains(doc.Actions[0].Action.Params.Cmd, "context-menu --notify ") {
			t.Fatalf("%s unexpected command string: %+v", bundle, doc.Actions)
		}
	}
	if wflowCount != 7 {
		t.Fatalf("expected 7 Quick Action workflows, got %d", wflowCount)
	}
}
