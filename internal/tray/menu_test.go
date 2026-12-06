//go:build windows

package tray

import (
	"context"
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/i18n"
)

type fakeItemSnapshot struct {
	title, tooltip            string
	disabled, removed, hidden bool
}

type fakeItem struct {
	mu                        sync.Mutex
	title, tooltip            string
	disabled, removed, hidden bool
	children                  []*fakeItem
	clicked                   chan struct{}
}

func (f *fakeItem) SetTitle(title string) {
	f.mu.Lock()
	f.title = title
	f.mu.Unlock()
}

func (f *fakeItem) SetTooltip(tooltip string) {
	f.mu.Lock()
	f.tooltip = tooltip
	f.mu.Unlock()
}

func (f *fakeItem) Disable() {
	f.mu.Lock()
	f.disabled = true
	f.mu.Unlock()
}

func (f *fakeItem) Remove() {
	f.mu.Lock()
	f.removed = true
	f.mu.Unlock()
}

func (f *fakeItem) Hide() {
	f.mu.Lock()
	f.hidden = true
	f.mu.Unlock()
}

func (f *fakeItem) Show() {
	f.mu.Lock()
	f.hidden = false
	f.mu.Unlock()
}

func (f *fakeItem) clicks() <-chan struct{} { return f.clicked }

func (f *fakeItem) AddSubMenuItem(title, tooltip string) menuItem {
	child := &fakeItem{title: title, tooltip: tooltip, clicked: make(chan struct{})}
	f.mu.Lock()
	f.children = append(f.children, child)
	f.mu.Unlock()
	return child
}

func (f *fakeItem) snapshot() fakeItemSnapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	return fakeItemSnapshot{
		title:    f.title,
		tooltip:  f.tooltip,
		disabled: f.disabled,
		removed:  f.removed,
		hidden:   f.hidden,
	}
}

func (f *fakeItem) liveChildren() []*fakeItem {
	f.mu.Lock()
	children := append([]*fakeItem(nil), f.children...)
	f.mu.Unlock()
	var out []*fakeItem
	for _, c := range children {
		if !c.snapshot().removed {
			out = append(out, c)
		}
	}
	return out
}

func TestMenuRefreshUsesCurrentLanguage(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	root := t.TempDir()
	t.Setenv("OBIT_CONFIG_DIR", root)
	items := &fakeItem{}
	var tooltip string
	r := &app.Resident{Service: &lifecycle.Service{Store: ledger.Store{Home: filepath.Join(root, "home")}}}
	gui := newGUIAction(filepath.Join(root, "obitd.exe"), func(string, ...string) error { t.Fatal("desktop launcher called"); return nil })
	m := makeMenu(r, gui, menuUI{addItem: items.AddSubMenuItem, addSeparator: func() {}, tooltip: func(text string) { tooltip = text }, notify: func(string, string) error { return nil }}, config.UILanguage)
	defer func() {
		if m.rowCancel != nil {
			m.rowCancel()
		}
	}()
	for _, tc := range []struct {
		language                              string
		titles                                []string
		empty, upcoming, paused, resume, name string
		pausedSummary                         string
	}{
		{"zh-CN", []string{"打开文件墓碑", "空间体检", "24 小时内下葬 0 项 · 墓地 0 座", "最近下葬的（点一条复活）", "即将下葬的（24 小时内）", "暂停", "打开数据目录", "退出"}, "暂无墓地记录", "24 小时内没有要下葬的", "文件墓碑 FileTomb（已暂停）", "继续", "文件墓碑 FileTomb", "已暂停，不会自动下葬 · 墓地 0 座"},
		{"zh-TW", []string{"開啟文件墓碑", "空間健檢", "24 小時內下葬 0 項 · 墓地 0 座", "最近下葬的（點一筆復活）", "即將下葬的（24 小時內）", "暫停", "開啟資料夾", "結束"}, "目前沒有墓地記錄", "24 小時內沒有要下葬的項目", "文件墓碑 FileTomb（已暫停）", "繼續", "文件墓碑 FileTomb", "已暫停，不會自動下葬 · 墓地 0 座"},
		{"ja", []string{"FileTomb を開く", "容量診断", "24 時間以内に埋葬 0 件 · 墓地 0 件", "最近の埋葬（クリックで復活）", "まもなく埋葬（24 時間以内）", "一時停止", "データフォルダーを開く", "終了"}, "墓地に記録はありません", "24 時間以内に埋葬予定の項目はありません", "FileTomb（一時停止中）", "再開", "FileTomb", "一時停止中（自動埋葬オフ） · 墓地 0 件"},
		{"en", []string{"Open FileTomb", "Space checkup", "Next 24 hours: 0 to bury · 0 in the graveyard", "Recently buried (click one to resurrect)", "Expiring soon (within 24 hours)", "Pause", "Open data directory", "Quit"}, "No graveyard records", "No items expire within 24 hours", "FileTomb (paused)", "Resume", "FileTomb", "Paused, nothing is buried · 0 in the graveyard"},
	} {
		if err := os.WriteFile(filepath.Join(root, "config.toml"), []byte("[ui]\nlanguage='"+tc.language+"'\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		prior := append([]menuItem(nil), m.rows...)
		m.refresh(context.Background())
		var got []string
		for _, item := range items.children {
			if !item.hidden {
				got = append(got, item.title)
			}
		}
		if !reflect.DeepEqual(got, tc.titles) || tooltip != tc.name {
			t.Fatalf("%s menu: %q tooltip=%s", tc.language, got, tooltip)
		}
		if m.rows[0].(*fakeItem).title != tc.empty || m.rows[1].(*fakeItem).title != tc.upcoming {
			t.Fatalf("%s empty rows: %+v", tc.language, m.rows)
		}
		for _, old := range prior {
			if !old.(*fakeItem).removed {
				t.Fatal("stale row retained")
			}
		}
		// Without a newer release or pending attention, both items stay hidden.
		if !items.children[1].hidden || !items.children[1].disabled || !m.decisions.(*fakeItem).hidden {
			t.Fatal("release or decisions item shown unexpectedly")
		}
		if m.gui.(*fakeItem).disabled || !strings.Contains(m.gui.(*fakeItem).tooltip, "obit-gui.exe") || m.recent.(*fakeItem).tooltip == "" || m.pause.(*fakeItem).tooltip == "" || m.quit.(*fakeItem).tooltip == "" {
			t.Fatal("missing action state or hints")
		}
		if err := app.SetPaused(r.Service.Store.Home, true); err != nil {
			t.Fatal(err)
		}
		m.refresh(context.Background())
		if tooltip != tc.paused || m.pause.(*fakeItem).title != tc.resume || m.status.(*fakeItem).title != tc.pausedSummary {
			t.Fatal("paused text did not refresh")
		}
		if err := app.SetPaused(r.Service.Store.Home, false); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTrayDecisionsBadgeAndPageDeepLinks(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	root := t.TempDir()
	home := filepath.Join(root, "home")
	expDir := filepath.Join(root, "locked")
	itemFile := filepath.Join(root, "soon.tmp")
	if err := os.MkdirAll(home, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(expDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(itemFile, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := &lifecycle.Service{Store: ledger.Store{Home: home}}
	now := time.Now()
	if err := svc.Store.Update(func(st *ledger.State) error {
		st.Items = []ledger.Item{{ID: 1, Path: itemFile, ExpiresAt: now.Add(2 * time.Hour)}}
		st.Proposals = []ledger.Proposal{{ID: 2, Kind: ledger.ProposalOnboard, Candidates: []ledger.Candidate{{Path: itemFile, Lifespan: "1d"}}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "explorer.json"), []byte(`{"d1":{"path":`+"\""+strings.ReplaceAll(expDir, `\`, `\\`)+"\""+`,"permissionError":"denied","failureCount":1}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	opened := make(chan []string, 4)
	gui := guiAction{
		enabled: true,
		path:    "fixture-gui",
		start: func(path string, args ...string) error {
			call := append([]string{path}, args...)
			opened <- call
			return nil
		},
	}
	items := &fakeItem{}
	lang := i18n.Chinese
	r := &app.Resident{Service: svc}
	m := makeMenu(r, gui, menuUI{addItem: items.AddSubMenuItem, addSeparator: func() {}, tooltip: func(string) {}, notify: func(string, string) error { return nil }}, func() i18n.Language { return lang })

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); m.run(ctx, cancel, make(chan struct{}), log.New(io.Discard, "", 0)) }()
	defer func() { cancel(); <-done }()

	waitOpen := func(wantPage string) {
		t.Helper()
		select {
		case got := <-opened:
			if len(got) != 3 || got[0] != "fixture-gui" || got[1] != "--page" || got[2] != wantPage {
				t.Fatalf("launched %v, want --page %s", got, wantPage)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("timed out waiting for --page %s", wantPage)
		}
	}

	// inspect runs inside m.run's single-goroutine loop after the previous
	// refresh has fully completed and before the next refresh begins.
	inspect := func(fn func()) {
		t.Helper()
		doneCh := make(chan struct{})
		m.actions <- func() error {
			fn()
			close(doneCh)
			return nil
		}
		select {
		case <-doneCh:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for menu loop inspection")
		}
	}

	var decSnap, radarSnap fakeItemSnapshot
	inspect(func() {
		decSnap = m.decisions.(*fakeItem).snapshot()
		radarSnap = m.radar.(*fakeItem).snapshot()
	})
	if decSnap.hidden || !strings.Contains(decSnap.title, "待你决定 (2") || !strings.Contains(decSnap.title, "1 项异常") {
		t.Fatalf("zh-CN decisions badge = %+v", decSnap)
	}

	m.decisions.(*fakeItem).clicked <- struct{}{}
	waitOpen("decisions")

	if radarSnap.title != "空间体检" || radarSnap.tooltip == "" {
		t.Fatalf("zh-CN radar item = %+v", radarSnap)
	}
	m.radar.(*fakeItem).clicked <- struct{}{}
	waitOpen("radar")

	// Switch to English inside the menu loop, let its trailing m.refresh(ctx)
	// finish, then capture a consistent snapshot on the next loop turn.
	m.actions <- func() error { lang = i18n.English; return nil }
	var recentChildren []*fakeItem
	inspect(func() {
		decSnap = m.decisions.(*fakeItem).snapshot()
		recentChildren = m.recent.(*fakeItem).liveChildren()
	})
	if !strings.Contains(decSnap.title, "Needs attention (2") || !strings.Contains(decSnap.title, "1 recovery") {
		t.Fatalf("en decisions badge = %+v", decSnap)
	}
	if len(recentChildren) == 0 {
		t.Fatalf("expected graveyard submenu row")
	}
	recentChildren[len(recentChildren)-1].clicked <- struct{}{}
	waitOpen("graveyard")

	// Wait for the post-click m.refresh(ctx) to rebuild upcoming rows, then inspect.
	var upcomingChildren []*fakeItem
	inspect(func() {
		upcomingChildren = m.upcoming.(*fakeItem).liveChildren()
	})
	if len(upcomingChildren) == 0 {
		t.Fatalf("expected upcoming submenu rows")
	}
	upcomingChildren[0].clicked <- struct{}{}
	waitOpen("upcoming")
}
