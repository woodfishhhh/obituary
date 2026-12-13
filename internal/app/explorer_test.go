//go:build windows

package app

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/testenv"
	"github.com/woodfishhhh/obituary/internal/watch"
	"github.com/woodfishhhh/obituary/internal/winfs"
	"golang.org/x/sys/windows"
)

func explorerService(t *testing.T) (*lifecycle.Service, string) {
	t.Helper()
	t.Setenv("OBIT_HOME", t.TempDir())
	t.Setenv("OBIT_CONFIG_DIR", t.TempDir())
	if err := os.WriteFile(filepath.Join(os.Getenv("OBIT_CONFIG_DIR"), "config.toml"), []byte("[explorer]\neverywhere=true\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "report.log"), []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc.Now = func() time.Time { return time.Date(2026, 11, 10, 0, 0, 0, 0, time.Local) }
	return svc, dir
}

func labelText(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "desktop.ini"))
	if err != nil {
		t.Fatal(err)
	}
	if len(data) < 2 || data[0] != 255 || data[1] != 254 {
		t.Fatalf("bad encoding: %x", data)
	}
	units := make([]uint16, (len(data)-2)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(data[2+i*2:])
	}
	return string(utf16.Decode(units))
}

func addLabel(t *testing.T, svc *lifecycle.Service, path string) string {
	t.Helper()
	r, err := svc.Add([]string{path}, lifecycle.AddOptions{ExpiresAt: svc.Now().Add(3 * 24 * time.Hour)})
	if err != nil || len(r) != 1 || r[0].Error != "" || r[0].Item == nil {
		t.Fatalf("add: %+v %v", r, err)
	}
	return strconv.FormatInt(r[0].Item.ID, 10)
}

func assertNoINI(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, "desktop.ini")); !os.IsNotExist(err) {
		t.Fatalf("INI remains: %v", err)
	}
}

func TestExplorerDefaultScopeLeavesScratchAlone(t *testing.T) {
	fixture, dir := explorerService(t)
	if err := os.WriteFile(filepath.Join(os.Getenv("OBIT_CONFIG_DIR"), "config.toml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	svc, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	svc.Now = fixture.Now
	addLabel(t, svc, dir)
	assertNoINI(t, filepath.Dir(dir))
	assertNoINI(t, dir)
	if data, err := os.ReadFile(filepath.Join(svc.Store.Home, "explorer.log")); !os.IsNotExist(err) {
		t.Fatalf("unexpected sync failure: %s %v", data, err)
	}
}

func labelTextIfPresent(t *testing.T, dir string) string {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, "desktop.ini")); os.IsNotExist(err) {
		return ""
	}
	return labelText(t, dir)
}

func TestExplorerOldServiceUsesCurrentConfig(t *testing.T) {
	for _, trigger := range []string{"tick", "change"} {
		t.Run(trigger, func(t *testing.T) {
			svc, dir := explorerService(t)
			addLabel(t, svc, filepath.Join(dir, "report.log"))
			configPath := filepath.Join(os.Getenv("OBIT_CONFIG_DIR"), "config.toml")
			if err := os.WriteFile(configPath, []byte("[explorer]\nenabled=false\neverywhere=true\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			for round := range 2 {
				if round == 1 {
					fresh, err := Open()
					if err != nil {
						t.Fatal(err)
					}
					fresh.AfterChange(fresh)
				}
				if trigger == "tick" {
					before := labelTextIfPresent(t, dir)
					if _, _, err := Tick(svc); err != nil {
						t.Fatal(err)
					}
					if after := labelTextIfPresent(t, dir); before != after {
						t.Fatal("idle tick synchronized Explorer without a ledger change")
					}
					svc.AfterChange(svc)
				} else {
					svc.AfterChange(svc)
				}
				if _, err := os.Stat(filepath.Join(dir, "desktop.ini")); !os.IsNotExist(err) {
					t.Fatalf("old service ignored disabled Explorer config: round=%d err=%v", round, err)
				}
			}
		})
	}
}

func TestExplorerLifespanChangesAndRename(t *testing.T) {
	t.Setenv("OBIT_LANG", "zh-CN")
	svc, dir := explorerService(t)
	path := filepath.Join(dir, "report.log")
	id := addLabel(t, svc, path)
	if !strings.Contains(labelText(t, dir), "report.log=report（11-13 下葬）") {
		t.Fatal("registration label missing")
	}
	if _, err := svc.Extend([]string{id}, 24*time.Hour); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(labelText(t, dir), "report.log=report（11-14 下葬）") {
		t.Fatal("extended label missing")
	}
	renamed := filepath.Join(dir, "renamed.log")
	if err := os.Rename(path, renamed); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Sweep(false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(labelText(t, dir), "report.log=") {
		t.Fatal("idle sweep unexpectedly synchronized Explorer")
	}
	svc.AfterChange(svc)
	text := labelText(t, dir)
	if strings.Contains(text, "report.log=") || !strings.Contains(text, "renamed.log=renamed（11-14 下葬）") {
		t.Fatal(text)
	}
	if _, err := svc.Cancel([]string{id}); err != nil {
		t.Fatal(err)
	}
	assertNoINI(t, dir)
	data, err := os.ReadFile(renamed)
	if err != nil || string(data) != "payload" {
		t.Fatalf("real file changed: %q %v", data, err)
	}
}

func TestExplorerLabelLanguages(t *testing.T) {
	for _, locale := range []string{"zh-CN", "en", "zh-TW", "ja", "ko", "es", "fr", "de", "pt-BR", "ru"} {
		t.Run(locale, func(t *testing.T) {
			t.Setenv("OBIT_LANG", locale)
			svc, dir := explorerService(t)
			addLabel(t, svc, filepath.Join(dir, "report.log"))
			want := "report.log=report (11-13 burial)\r\n"
			switch locale {
			case "zh-CN", "zh-TW":
				want = "report.log=report（11-13 下葬）\r\n"
			case "ja":
				want = "report.log=report（11-13 埋葬）\r\n"
			}
			if !strings.Contains(labelText(t, dir), want) {
				t.Errorf("missing %q in desktop.ini", want)
			}
		})
	}
}

func TestExplorerTickRefreshesLabelLanguage(t *testing.T) {
	for _, previous := range []string{"language switch", "1.7.0 stamp"} {
		t.Run(previous, func(t *testing.T) {
			t.Setenv("OBIT_LANG", "")
			svc, dir := explorerService(t)
			setLanguage := func(lang string) {
				t.Helper()
				cfg := fmt.Sprintf("[explorer]\neverywhere=true\n[ui]\nlanguage=%q\n", lang)
				if err := os.WriteFile(filepath.Join(os.Getenv("OBIT_CONFIG_DIR"), "config.toml"), []byte(cfg), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			setLanguage("zh-CN")
			addLabel(t, svc, filepath.Join(dir, "report.log"))
			if !strings.Contains(labelText(t, dir), "report.log=report（11-13 下葬）\r\n") {
				t.Fatal("missing original Chinese label")
			}
			if previous == "1.7.0 stamp" {
				// 1.7.0 used the same Chinese receipt but stamped only the ledger.
				info, err := os.Stat(filepath.Join(svc.Store.Home, "store.json"))
				if err != nil {
					t.Fatal(err)
				}
				stamp := fmt.Sprintf("%d %d", info.Size(), info.ModTime().UnixNano())
				if err := os.WriteFile(filepath.Join(svc.Store.Home, explorerStampFile), []byte(stamp), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			setLanguage("en")
			if _, _, err := Tick(svc); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(labelText(t, dir), "report.log=report (11-13 burial)\r\n") {
				t.Fatal("unchanged ledger kept Chinese label after refresh")
			}
		})
	}
}

func TestExplorerBurialAndResurrection(t *testing.T) {
	svc, dir := explorerService(t)
	path := filepath.Join(dir, "report.log")
	addLabel(t, svc, path)
	r, err := svc.Bury([]string{path}, false, "")
	if err != nil || len(r) != 1 || r[0].Action != ledger.ActionBuried {
		t.Fatalf("bury: %+v %v", r, err)
	}
	assertNoINI(t, dir)
	r, err = svc.Resurrect([]string{strconv.FormatInt(r[0].Burial.ID, 10)})
	if err != nil || len(r) != 1 || r[0].Action != ledger.ActionResurrected {
		t.Fatalf("resurrect: %+v %v", r, err)
	}
	assertNoINI(t, dir)
	data, err := os.ReadFile(path)
	if err != nil || string(data) != "payload" {
		t.Fatalf("restore: %q %v", data, err)
	}
}

func TestExplorerFailureDoesNotFailBurialOrResurrection(t *testing.T) {
	svc, dir := explorerService(t)
	path := filepath.Join(dir, "report.log")
	addLabel(t, svc, path)
	if err := os.Rename(filepath.Join(dir, "desktop.ini"), filepath.Join(dir, "old.ini")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, "desktop.ini"), 0o700); err != nil {
		t.Fatal(err)
	}
	r, err := svc.Bury([]string{path}, false, "")
	if err != nil || len(r) != 1 || r[0].Action != ledger.ActionBuried {
		t.Fatalf("label failure blocked bury: %+v %v", r, err)
	}
	r, err = svc.Resurrect([]string{strconv.FormatInt(r[0].Burial.ID, 10)})
	if err != nil || len(r) != 1 || r[0].Action != ledger.ActionResurrected {
		t.Fatalf("label failure blocked resurrection: %+v %v", r, err)
	}
	data, err := os.ReadFile(filepath.Join(svc.Store.Home, "explorer.log"))
	if err != nil || !strings.Contains(string(data), "desktop.ini") {
		t.Fatalf("missing error log: %q %v", data, err)
	}
}

func TestExplorerGitOptInAndDisableCleanup(t *testing.T) {
	if testing.Short() {
		t.Skip("checks Explorer exclusions with a real Git repository")
	}
	svc, dir := explorerService(t)
	git := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git: %v %s", err, out)
		}
		return string(out)
	}
	testenv.InitRepo(t, dir)
	addLabel(t, svc, filepath.Join(dir, "report.log"))
	assertNoINI(t, dir)
	svc.AfterChange = func(current *lifecycle.Service) {
		syncExplorer(current, config.Config{Explorer: config.Explorer{Enabled: true, InGit: true, Everywhere: true}})
	}
	svc.AfterChange(svc)
	if !strings.Contains(labelText(t, dir), "report.log=") {
		t.Fatal("opt-in missing")
	}
	if out := git("check-ignore", "desktop.ini"); strings.TrimSpace(out) != "desktop.ini" {
		t.Fatal(out)
	}
	if err := os.WriteFile(filepath.Join(dir, "another.txt"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc.AfterChange = func(current *lifecycle.Service) { syncExplorer(current, config.Config{}) }
	svc.AfterChange(svc)
	assertNoINI(t, dir)
}

func TestExplorerTracksMovedParentAndBuriedChildLabels(t *testing.T) {
	if testing.Short() {
		t.Skip("resolves moved and buried directory identities across the real volume")
	}
	svc, dir := explorerService(t)
	path := filepath.Join(dir, "report.log")
	addLabel(t, svc, path)
	identity, err := (winfs.FS{}).Identify(dir)
	if err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(t.TempDir(), "moved")
	if err := os.Rename(dir, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Sweep(false); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(labelText(t, moved), "report.log=") {
		t.Fatal("parent rename lost labels")
	}
	svc.Now = func() time.Time { return time.Date(2026, 11, 14, 0, 0, 0, 0, time.Local) }
	r, err := svc.Bury([]string{moved}, false, "")
	if err != nil || len(r) != 1 || r[0].Action != ledger.ActionBuried {
		t.Fatalf("bury: %+v %v", r, err)
	}
	grave, err := svc.FS.Locate(identity)
	if err != nil {
		t.Fatal(err)
	}
	// Explorer sync never mutates directories while they reside inside a graveyard;
	// cleanup runs once the directory is resurrected back outside the graveyard.
	if !strings.Contains(labelText(t, grave), "report.log=") {
		t.Fatal("burial sync unexpectedly modified graveyard desktop.ini")
	}
	r, err = svc.Resurrect([]string{strconv.FormatInt(r[0].Burial.ID, 10)})
	if err != nil || len(r) != 1 || r[0].Action != ledger.ActionResurrected {
		t.Fatalf("restore: %+v %v", r, err)
	}
	assertNoINI(t, moved)
}

func TestExplorerDoesNotLabelUncommittedBurial(t *testing.T) {
	svc, dir := explorerService(t)
	path := filepath.Join(dir, "report.log")
	addLabel(t, svc, path)
	grave := filepath.Join(svc.Store.Home, "graveyard", "pending")
	if err := os.MkdirAll(grave, 0o700); err != nil {
		t.Fatal(err)
	}
	// A move can succeed before its ledger commit. Its stale Item is still
	// live in the ledger, but adding desktop.ini would corrupt the grave.
	if err := os.Rename(path, filepath.Join(grave, "report.log")); err != nil {
		t.Fatal(err)
	}
	svc.AfterChange(svc)
	assertNoINI(t, grave)
	if data, err := os.ReadFile(filepath.Join(grave, "report.log")); err != nil || string(data) != "payload" {
		t.Fatalf("payload: %q %v", data, err)
	}
}

// A folder that keeps failing adds a line on every sync; the log stays bounded.
func TestExplorerLogRotates(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "explorer.log")
	old := strings.Repeat("x", explorerLogLimit+1)
	if err := os.WriteFile(path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	logExplorerError(&lifecycle.Service{Store: ledger.Store{Home: home}}, os.ErrPermission)
	if data, err := os.ReadFile(path + ".1"); err != nil || string(data) != old {
		t.Fatalf("full log not rotated: %d bytes %v", len(data), err)
	}
	if data, err := os.ReadFile(path); err != nil || len(data) > 200 || !strings.Contains(string(data), "Explorer labels: "+os.ErrPermission.Error()) {
		t.Fatalf("new log: %q %v", data, err)
	}
}

func TestExplorerRemoveWatchClearsLabelsImmediately(t *testing.T) {
	t.Setenv("OBIT_LANG", "zh-CN")
	for _, byID := range []bool{false, true} {
		name := "RemoveWatch"
		if byID {
			name = "RemoveWatchID"
		}
		t.Run(name, func(t *testing.T) {
			svc, dir := explorerService(t)
			subDir := filepath.Join(dir, "bundle")
			if err := os.MkdirAll(subDir, 0o700); err != nil {
				t.Fatal(err)
			}
			subFile := filepath.Join(subDir, "note.txt")
			if err := os.WriteFile(subFile, []byte("keep"), 0o600); err != nil {
				t.Fatal(err)
			}

			policy, err := svc.SetWatchApproved(dir, "3d", ledger.WatchFirstSeen)
			if err != nil {
				t.Fatalf("SetWatchApproved: %v", err)
			}
			if err := watch.Reconcile(svc); err != nil {
				t.Fatalf("watch.Reconcile: %v", err)
			}

			// Verify desktop.ini burial labels, folder READONLY bit, and explorer.json entry exist.
			text := labelText(t, dir)
			if !strings.Contains(text, "report.log=report（11-13 下葬）") || !strings.Contains(text, "bundle=bundle（11-13 下葬）") {
				t.Fatalf("missing expected folder-policy labels in desktop.ini: %q", text)
			}
			dirPtr, err := windows.UTF16PtrFromString(dir)
			if err != nil {
				t.Fatal(err)
			}
			attrsBefore, err := windows.GetFileAttributes(dirPtr)
			if err != nil || attrsBefore&windows.FILE_ATTRIBUTE_READONLY == 0 {
				t.Fatalf("expected READONLY attribute on labelled folder, attrs=%#x err=%v", attrsBefore, err)
			}
			indexPath := filepath.Join(svc.Store.Home, "explorer.json")
			var beforeDirs map[string]any
			if raw, err := os.ReadFile(indexPath); err != nil || json.Unmarshal(raw, &beforeDirs) != nil || len(beforeDirs) == 0 {
				t.Fatalf("expected explorer.json to record watched folder, raw=%q err=%v", raw, err)
			}

			// Remove the folder policy without calling Tick or manually invoking AfterChange.
			if byID {
				err = svc.RemoveWatchID(policy.ID)
			} else {
				err = svc.RemoveWatch(dir)
			}
			if err != nil {
				t.Fatalf("%s: %v", name, err)
			}

			// Immediately verify desktop.ini is removed, READONLY bit is restored, and explorer.json is cleared.
			assertNoINI(t, dir)
			attrsAfter, err := windows.GetFileAttributes(dirPtr)
			if err != nil || attrsAfter&windows.FILE_ATTRIBUTE_READONLY != 0 {
				t.Fatalf("READONLY attribute lingered after %s: attrs=%#x err=%v", name, attrsAfter, err)
			}
			var afterDirs map[string]any
			if raw, err := os.ReadFile(indexPath); err != nil || json.Unmarshal(raw, &afterDirs) != nil || len(afterDirs) != 0 {
				t.Fatalf("explorer.json retained directory after %s: raw=%q err=%v", name, raw, err)
			}
			if data, err := os.ReadFile(filepath.Join(dir, "report.log")); err != nil || string(data) != "payload" {
				t.Fatalf("user file modified: %q %v", data, err)
			}
			if data, err := os.ReadFile(subFile); err != nil || string(data) != "keep" {
				t.Fatalf("user subdir file modified: %q %v", data, err)
			}
		})
	}
}
