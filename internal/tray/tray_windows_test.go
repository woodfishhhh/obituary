package tray

import (
	"context"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/i18n"
)

func TestUpdateMenuLocalizedAndOpensGUI(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	home := t.TempDir()
	items := &fakeItem{}
	r := &app.Resident{Service: &lifecycle.Service{Store: ledger.Store{Home: home}}}
	opened := make(chan string, 1)
	gui := guiAction{enabled: true, path: "fixture-gui", start: func(path string, _ ...string) error { opened <- path; return nil }}
	language := i18n.Chinese
	m := makeMenu(r, gui, menuUI{addItem: items.AddSubMenuItem, addSeparator: func() {}, tooltip: func(string) {}, notify: func(string, string) error { return nil }}, func() i18n.Language { return language })
	m.refreshUpdate()
	if items.children[1] != m.update || !m.update.(*fakeItem).hidden {
		t.Fatal("empty cache displayed update, or the update item is not under the window item")
	}
	cache := filepath.Join(home, "update.json")
	if err := os.WriteFile(cache, []byte(`{"latest":{"version":"9.0.0"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m.refreshUpdate()
	if m.update.(*fakeItem).title != "发现新版本 9.0.0" || m.update.(*fakeItem).hidden {
		t.Fatal(m.update)
	}
	language = i18n.English
	m.localize()
	m.refreshUpdate()
	if m.update.(*fakeItem).title != "New version available: 9.0.0" {
		t.Fatal(m.update)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); m.run(ctx, cancel, make(chan struct{}), log.New(io.Discard, "", 0)) }()
	select {
	case m.update.(*fakeItem).clicked <- struct{}{}:
	case <-time.After(time.Second):
		t.Fatal("menu did not accept click")
	}
	select {
	case path := <-opened:
		if path != "fixture-gui" {
			t.Fatal(path)
		}
	case <-time.After(time.Second):
		t.Fatal("menu did not open GUI")
	}
	cancel()
	<-done
	if err := os.WriteFile(cache, []byte(`{"latest":{"version":"0.0.0"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	m.refreshUpdate()
	if !m.update.(*fakeItem).hidden {
		t.Fatal("obsolete update menu retained")
	}
}

func TestRowTitleNamesDayFileAndFolder(t *testing.T) {
	now := time.Date(2026, 11, 14, 0, 20, 0, 0, time.Local)
	for _, tc := range []struct {
		at   time.Time
		want string
	}{
		{time.Date(2026, 11, 14, 0, 39, 0, 0, time.Local), `今天 00:39   debug.log  ·  scratch`},
		{time.Date(2026, 11, 15, 23, 59, 0, 0, time.Local), `明天 23:59   debug.log  ·  scratch`},
		{time.Date(2026, 11, 13, 9, 5, 0, 0, time.Local), `昨天 09:05   debug.log  ·  scratch`},
		{time.Date(2026, 11, 16, 0, 0, 0, 0, time.Local), `11-16 00:00   debug.log  ·  scratch`},
	} {
		if got := rowTitle(i18n.Chinese, `C:\work\scratch\debug.log`, tc.at, now); got != tc.want {
			t.Fatalf("rowTitle(%s) = %q, want %q", tc.at, got, tc.want)
		}
	}
	if got := rowTitle(i18n.English, "debug.log", now, now); got != "Today 00:20   debug.log" {
		t.Fatalf("bare name: %q", got)
	}
}

func TestFailedClickIsToldAfterTheMenuCloses(t *testing.T) {
	items := &fakeItem{}
	r := &app.Resident{Service: &lifecycle.Service{Store: ledger.Store{Home: t.TempDir()}}}
	told := make(chan string, 1)
	m := makeMenu(r, guiAction{}, menuUI{addItem: items.AddSubMenuItem, addSeparator: func() {}, tooltip: func(string) {},
		notify: func(title, text string) error { told <- title + " | " + text; return nil }}, func() i18n.Language { return i18n.Chinese })
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); m.run(ctx, cancel, make(chan struct{}), log.New(io.Discard, "", 0)) }()
	m.actions <- func() error { return errors.New("磁盘已满") }
	select {
	case got := <-told:
		if got != "没有完成 | 磁盘已满" {
			t.Fatal(got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("failure was not told")
	}
	cancel()
	<-done
}

func TestMissingGUIClickNotifiesWithoutLaunching(t *testing.T) {
	for _, language := range []i18n.Language{i18n.Chinese, i18n.English} {
		t.Run(string(language), func(t *testing.T) {
			root := t.TempDir()
			items, told := &fakeItem{}, make(chan string, 1)
			r := &app.Resident{Service: &lifecycle.Service{Store: ledger.Store{Home: root}}}
			gui := newGUIAction(filepath.Join(root, "obitd.exe"), func(string, ...string) error {
				t.Error("missing executable launched")
				return nil
			})
			m := makeMenu(r, gui, menuUI{addItem: items.AddSubMenuItem, addSeparator: func() {}, tooltip: func(string) {},
				notify: func(title, text string) error { told <- title + " | " + text; return nil }}, func() i18n.Language { return language })
			if m.gui.(*fakeItem).disabled {
				t.Fatal("Open must stay clickable when the GUI is missing")
			}
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() { defer close(done); m.run(ctx, cancel, make(chan struct{}), log.New(io.Discard, "", 0)) }()
			defer func() { cancel(); <-done }()
			select {
			case m.gui.(*fakeItem).clicked <- struct{}{}:
			case <-time.After(time.Second):
				t.Fatal("menu did not accept click")
			}
			select {
			case got := <-told:
				if !strings.Contains(got, gui.path) || !strings.Contains(got, "obit doctor") || !strings.HasPrefix(got, language.Text(i18n.NotCompleted)) {
					t.Fatal(got)
				}
			case <-time.After(time.Second):
				t.Fatal("missing GUI was not reported")
			}
		})
	}
}

func TestDoubleClickOpensGUIAndCoalesces(t *testing.T) {
	home := t.TempDir()
	items := &fakeItem{}
	r := &app.Resident{Service: &lifecycle.Service{Store: ledger.Store{Home: home}}}
	started := make(chan string, 2)
	release := make(chan struct{})
	gui := guiAction{enabled: true, path: "fixture-gui", start: func(path string, _ ...string) error {
		started <- path
		<-release
		return nil
	}}
	m := makeMenu(r, gui, menuUI{addItem: items.AddSubMenuItem, addSeparator: func() {}, tooltip: func(string) {}, notify: func(string, string) error { return nil }}, func() i18n.Language { return i18n.Chinese })
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); m.run(ctx, cancel, make(chan struct{}), log.New(io.Discard, "", 0)) }()
	defer func() { cancel(); <-done }()

	m.triggerOpenGUI()
	select {
	case path := <-started:
		if path != "fixture-gui" {
			t.Fatal(path)
		}
	case <-time.After(time.Second):
		t.Fatal("double-click did not open GUI")
	}
	m.triggerOpenGUI()
	m.triggerOpenGUI()
	close(release)
	select {
	case path := <-started:
		if path != "fixture-gui" {
			t.Fatal(path)
		}
	case <-time.After(time.Second):
		t.Fatal("coalesced double-click did not run")
	}
	select {
	case extra := <-started:
		t.Fatalf("unexpected extra launch: %s", extra)
	case <-time.After(100 * time.Millisecond):
	}
}

func TestDoubleClickMissingGUINotifies(t *testing.T) {
	for _, language := range []i18n.Language{i18n.Chinese, i18n.English} {
		t.Run(string(language), func(t *testing.T) {
			root := t.TempDir()
			items, told := &fakeItem{}, make(chan string, 1)
			r := &app.Resident{Service: &lifecycle.Service{Store: ledger.Store{Home: root}}}
			gui := newGUIAction(filepath.Join(root, "obitd.exe"), func(string, ...string) error {
				t.Error("missing executable launched")
				return nil
			})
			m := makeMenu(r, gui, menuUI{addItem: items.AddSubMenuItem, addSeparator: func() {}, tooltip: func(string) {},
				notify: func(title, text string) error { told <- title + " | " + text; return nil }}, func() i18n.Language { return language })
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			go func() { defer close(done); m.run(ctx, cancel, make(chan struct{}), log.New(io.Discard, "", 0)) }()
			defer func() { cancel(); <-done }()
			m.triggerOpenGUI()
			select {
			case got := <-told:
				if !strings.Contains(got, gui.path) || !strings.Contains(got, "obit doctor") || !strings.HasPrefix(got, language.Text(i18n.NotCompleted)) {
					t.Fatal(got)
				}
			case <-time.After(time.Second):
				t.Fatal("missing GUI was not reported on double-click")
			}
		})
	}
}
