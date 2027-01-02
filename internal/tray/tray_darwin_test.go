//go:build darwin && desktop

package tray

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/i18n"
)

type darwinFakeItem struct {
	mu      sync.Mutex
	title   string
	tooltip string
	hidden  bool
	clicked chan struct{}
}

func (f *darwinFakeItem) SetTitle(s string)       { f.mu.Lock(); f.title = s; f.mu.Unlock() }
func (f *darwinFakeItem) SetTooltip(s string)     { f.mu.Lock(); f.tooltip = s; f.mu.Unlock() }
func (f *darwinFakeItem) Disable()                {}
func (f *darwinFakeItem) Hide()                   { f.mu.Lock(); f.hidden = true; f.mu.Unlock() }
func (f *darwinFakeItem) Show()                   { f.mu.Lock(); f.hidden = false; f.mu.Unlock() }
func (f *darwinFakeItem) Remove()                 {}
func (f *darwinFakeItem) clicks() <-chan struct{} { return f.clicked }
func (f *darwinFakeItem) AddSubMenuItem(title, tooltip string) menuItem {
	return &darwinFakeItem{title: title, tooltip: tooltip, clicked: make(chan struct{})}
}

func TestDarwinDataDirectoryLauncherOpensFolderDirectly(t *testing.T) {
	path := "/Users/example/Library/Application Support/obituary"
	cmd, err := directoryCommand(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cmd.Path); err != nil {
		t.Fatalf("open launcher missing: %v", err)
	}
	if len(cmd.Args) != 2 || cmd.Args[0] != "/usr/bin/open" || cmd.Args[1] != path {
		t.Fatalf("directoryCommand args = %q, want [/usr/bin/open %s]", cmd.Args, path)
	}
}

func TestDarwinNotificationNoBundleIsSafeAndClickRoutesAllowedPage(t *testing.T) {
	t.Cleanup(func() { setDarwinNotificationClickHandler(nil) })

	// Running under `go test` has no .app bundle; calling ObjC hooks must not
	// raise NSInternalInconsistencyException.
	initDarwinNotifications(nil)
	if err := deliverNotification(app.Notification{
		Kind:  app.NotifyUpcoming,
		Title: "FileTomb",
		Body:  "Expiring soon",
		Page:  "upcoming",
	}); err != nil {
		t.Fatalf("deliverNotification outside bundle: %v", err)
	}

	opened := make(chan []string, 2)
	gui := guiAction{
		enabled: true,
		path:    "/Applications/FileTomb.app/Contents/MacOS/obit-gui",
		start: func(path string, args ...string) error {
			opened <- append([]string{path}, args...)
			return nil
		},
	}
	r := &app.Resident{Service: &lifecycle.Service{Store: ledger.Store{Home: t.TempDir()}}}
	root := &darwinFakeItem{clicked: make(chan struct{})}
	m := makeMenu(r, gui, menuUI{
		addItem:      root.AddSubMenuItem,
		addSeparator: func() {},
		tooltip:      func(string) {},
		title:        func(string) {},
		notify:       func(string, string) error { return nil },
	}, func() i18n.Language { return i18n.English })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); m.run(ctx, make(chan struct{}), log.New(io.Discard, "", 0)) }()
	defer func() { cancel(); <-done }()

	setDarwinNotificationClickHandler(m.triggerNotificationPage)
	if dispatchDarwinNotificationClick("../evil") {
		t.Fatal("disallowed page was dispatched")
	}
	if !dispatchDarwinNotificationClick("  Decisions ") {
		t.Fatal("allowed page was not dispatched")
	}
	select {
	case got := <-opened:
		if len(got) != 3 || got[1] != "--page" || got[2] != "decisions" {
			t.Fatalf("opened = %v, want --page decisions", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for notification click routing")
	}
}

func TestDarwinMenuBarBadgeTracksPendingAttentionCount(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	candidate := filepath.Join(t.TempDir(), "pending.tmp")
	if err := os.WriteFile(candidate, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := &lifecycle.Service{Store: ledger.Store{Home: home}}
	if err := svc.Store.Update(func(st *ledger.State) error {
		st.Proposals = []ledger.Proposal{
			{ID: 1, Kind: ledger.ProposalOnboard, Candidates: []ledger.Candidate{{Path: candidate, Lifespan: "1d"}}},
			{ID: 2, Kind: ledger.ProposalLarge, Candidates: []ledger.Candidate{{Path: candidate, Lifespan: "1d"}}},
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	var gotTitle string
	root := &darwinFakeItem{clicked: make(chan struct{})}
	m := makeMenu(&app.Resident{Service: svc}, guiAction{}, menuUI{
		addItem:      root.AddSubMenuItem,
		addSeparator: func() {},
		tooltip:      func(string) {},
		title:        func(s string) { gotTitle = s },
		notify:       func(string, string) error { return nil },
	}, func() i18n.Language { return i18n.English })

	m.refreshDecisions()
	if gotTitle != "· 2" {
		t.Fatalf("badge title with 2 pending = %q, want %q", gotTitle, "· 2")
	}

	if err := svc.Store.Update(func(st *ledger.State) error {
		st.Proposals = nil
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	m.refreshDecisions()
	if gotTitle != "" {
		t.Fatalf("badge title after clearing = %q, want empty", gotTitle)
	}
}
