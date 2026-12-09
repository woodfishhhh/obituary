//go:build windows

package tray

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

func guiObjectCounts(t *testing.T) (gdi, user uint32) {
	t.Helper()
	const (
		grGDIObjects  = 0
		grUserObjects = 1
	)
	getGuiResources := iconUser32.NewProc("GetGuiResources")
	proc := windows.CurrentProcess()
	g, _, _ := getGuiResources.Call(uintptr(proc), grGDIObjects)
	u, _, _ := getGuiResources.Call(uintptr(proc), grUserObjects)
	return uint32(g), uint32(u)
}

func TestEmbeddedIconLoadsInMemoryWithoutHandleOrTempLeaks(t *testing.T) {
	// Warm up one load/destroy cycle so DLL/system lazy initialization settles.
	warm, err := loadEmbeddedIcon(icon)
	if err != nil {
		t.Fatalf("warmup loadEmbeddedIcon: %v", err)
	}
	destroyIcon(warm)

	tempBefore, err := os.ReadDir(os.TempDir())
	if err != nil {
		t.Fatalf("ReadDir(TempDir): %v", err)
	}
	gdiBefore, userBefore := guiObjectCounts(t)

	hIcon, err := loadEmbeddedIcon(icon)
	if err != nil || hIcon == 0 {
		t.Fatalf("loadEmbeddedIcon: h=%#x err=%v", hIcon, err)
	}
	for i := range 100 {
		data := buildNotifyIconData(windows.Handle(0x1234), traySyncState{
			Visible: i%2 == 0,
			Tooltip: "FileTomb",
			Icon:    hIcon,
		})
		if data.Icon != hIcon || data.Flags&nifIcon == 0 {
			t.Fatalf("iteration %d missing cached HICON: flags=%#x icon=%#x", i, data.Flags, data.Icon)
		}
	}
	destroyIcon(hIcon)

	for i := range 100 {
		h, err := loadEmbeddedIcon(icon)
		if err != nil || h == 0 {
			t.Fatalf("iteration %d loadEmbeddedIcon: h=%#x err=%v", i, h, err)
		}
		destroyIcon(h)
	}

	gdiAfter, userAfter := guiObjectCounts(t)
	tempAfter, err := os.ReadDir(os.TempDir())
	if err != nil {
		t.Fatalf("ReadDir(TempDir) after: %v", err)
	}
	if gdiAfter != gdiBefore || userAfter != userBefore {
		t.Fatalf("handle leak detected: GDI %d->%d, USER %d->%d", gdiBefore, gdiAfter, userBefore, userAfter)
	}
	if len(tempAfter) != len(tempBefore) {
		t.Fatalf("temp directory entries changed: %d -> %d", len(tempBefore), len(tempAfter))
	}
}

func TestBuildNotifyIconDataFlagsAndSurrogateTruncation(t *testing.T) {
	longTip := strings.Repeat("😀", 128) // 256 UTF-16 code units (> 127)
	data := buildNotifyIconData(windows.Handle(0xABCD), traySyncState{
		Visible: false,
		Tooltip: longTip,
		Icon:    windows.Handle(0x5678),
	})
	wantFlags := uint32(nifMessage | nifIcon | nifTip | nifState)
	if data.Flags != wantFlags {
		t.Fatalf("Flags = %#x, want %#x", data.Flags, wantFlags)
	}
	if data.State != nisHidden || data.Mask != nisHidden {
		t.Fatalf("State=%#x Mask=%#x, want hidden", data.State, data.Mask)
	}
	if data.Tip[len(data.Tip)-1] != 0 {
		t.Fatal("tooltip not NUL-terminated")
	}
	// Check there is no unpaired trailing high surrogate before the NUL terminator.
	n := 0
	for n < len(data.Tip) && data.Tip[n] != 0 {
		n++
	}
	if n == 0 || n >= len(data.Tip) {
		t.Fatalf("unexpected encoded tooltip length %d", n)
	}
	if last := data.Tip[n-1]; last >= 0xD800 && last <= 0xDBFF {
		t.Fatalf("truncated tooltip left unpaired high surrogate %#x", last)
	}
	decoded := string(utf16.Decode(data.Tip[:n]))
	if !strings.HasPrefix(longTip, decoded) {
		t.Fatalf("decoded tooltip %q not a valid prefix", decoded)
	}

	// Zero HICON must not set NIF_ICON.
	noIcon := buildNotifyIconData(windows.Handle(0xABCD), traySyncState{Visible: true})
	if noIcon.Flags&nifIcon != 0 {
		t.Fatalf("zero icon should not set NIF_ICON: %#x", noIcon.Flags)
	}
}

func TestApplyTrayIconStateModifyAndAddFallback(t *testing.T) {
	state := traySyncState{Visible: true, Tooltip: "FileTomb", Icon: windows.Handle(0x42)}

	t.Run("modify succeeds without add", func(t *testing.T) {
		var cmds []uint32
		err := applyTrayIconState(0x10, state, func(cmd uint32, data *iconState) error {
			cmds = append(cmds, cmd)
			if data.Flags != (nifMessage|nifIcon|nifTip|nifState) || data.Icon != 0x42 {
				t.Fatalf("unexpected notify payload: %+v", data)
			}
			return nil
		})
		if err != nil || len(cmds) != 1 || cmds[0] != nimModify {
			t.Fatalf("cmds=%v err=%v", cmds, err)
		}
	})

	t.Run("modify fails and add succeeds", func(t *testing.T) {
		var cmds []uint32
		err := applyTrayIconState(0x10, state, func(cmd uint32, data *iconState) error {
			cmds = append(cmds, cmd)
			if cmd == nimModify {
				return errors.New("slot missing")
			}
			if data.Flags != (nifMessage|nifIcon|nifTip|nifState) || data.Icon != 0x42 {
				t.Fatalf("fallback add missing icon/flags: %+v", data)
			}
			return nil
		})
		if err != nil || len(cmds) != 2 || cmds[0] != nimModify || cmds[1] != nimAdd {
			t.Fatalf("cmds=%v err=%v", cmds, err)
		}
	})

	t.Run("both modify and add fail returns error", func(t *testing.T) {
		err := applyTrayIconState(0x10, state, func(cmd uint32, _ *iconState) error {
			return fmt.Errorf("err-%d", cmd)
		})
		if err == nil || !strings.Contains(err.Error(), "NIM_MODIFY") || !strings.Contains(err.Error(), "NIM_ADD") {
			t.Fatalf("expected combined error, got %v", err)
		}
	})
}

func TestTraySyncerBootRaceRecoveryAndZeroIdlePolling(t *testing.T) {
	var logBuf syncBuffer
	var calls atomic.Int32
	var states []traySyncState
	var mu sync.Mutex

	readyCh := make(chan struct{})
	syncer := newTraySyncer(traySyncConfig{
		hIcon:         windows.Handle(0x999),
		loadVisible:   func() (bool, error) { return true, nil },
		findShellTray: func() uintptr { return 0x1000 },
		startupDelays: []time.Duration{10 * time.Millisecond, 10 * time.Millisecond, 10 * time.Millisecond},
		logger:        log.New(&logBuf, "", 0),
		apply: func(st traySyncState) error {
			n := calls.Add(1)
			mu.Lock()
			states = append(states, st)
			mu.Unlock()
			if n <= 2 {
				return errors.New("explorer taskbar initializing")
			}
			if n == 4 {
				close(readyCh)
			}
			return nil
		},
	})
	syncer.setTooltip("FileTomb")

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		syncer.run(ctx)
	}()

	select {
	case <-readyCh:
	case <-time.After(2 * time.Second):
		t.Fatalf("startup retries did not complete, calls=%d", calls.Load())
	}

	// Zero idle polling once bounded startup retries finish.
	time.Sleep(80 * time.Millisecond)
	if got := calls.Load(); got != 4 {
		t.Fatalf("expected 4 total calls (1 initial + 3 bounded retries) and zero steady-state polling, got %d", got)
	}

	cancel()
	<-done

	mu.Lock()
	defer mu.Unlock()
	for i, st := range states {
		if st.Icon != 0x999 || st.Tooltip != "FileTomb" || !st.Visible {
			t.Fatalf("state[%d] = %+v, want full icon+tooltip+visible", i, st)
		}
	}

	logs := logBuf.String()
	if strings.Count(logs, "explorer taskbar initializing") != 1 {
		t.Fatalf("expected deduplicated failure log, got:\n%s", logs)
	}
	if !strings.Contains(logs, "recovered on startup-retry after 2 failed attempt(s)") {
		t.Fatalf("expected recovery log, got:\n%s", logs)
	}
}

func TestTraySyncerTaskbarCreatedAndShellWindowChange(t *testing.T) {
	var logBuf syncBuffer
	var shellHWND atomic.Uintptr
	shellHWND.Store(0x100)

	applied := make(chan traySyncState, 16)
	syncer := newTraySyncer(traySyncConfig{
		hIcon:              windows.Handle(0x777),
		loadVisible:        func() (bool, error) { return false, nil },
		findShellTray:      func() uintptr { return shellHWND.Load() },
		startupDelays:      []time.Duration{},
		taskbarSettleDelay: 15 * time.Millisecond,
		logger:             log.New(&logBuf, "", 0),
		apply: func(st traySyncState) error {
			applied <- st
			return nil
		},
	})
	syncer.setTooltip("Paused")

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		syncer.run(ctx)
	}()

	// Initial startup sync.
	first := waitState(t, applied)
	if first.Visible || first.Icon != 0x777 || first.Tooltip != "Paused" {
		t.Fatalf("unexpected startup state: %+v", first)
	}

	// Simulate Explorer restart: Shell_TrayWnd HWND changes and TaskbarCreated fires.
	shellHWND.Store(0x200)
	syncer.notifyTaskbarCreated()

	imm := waitState(t, applied)
	settled := waitState(t, applied)
	if imm.Visible || imm.Icon != 0x777 || settled.Visible || settled.Icon != 0x777 {
		t.Fatalf("TaskbarCreated did not preserve hidden+icon state: imm=%+v settled=%+v", imm, settled)
	}

	select {
	case extra := <-applied:
		t.Fatalf("unexpected extra sync after settle: %+v", extra)
	case <-time.After(60 * time.Millisecond):
	}

	cancel()
	<-done

	if !strings.Contains(logBuf.String(), "taskbar window changed (0x100 -> 0x200)") {
		t.Fatalf("expected taskbar window change log, got:\n%s", logBuf.String())
	}
}

func TestTraySyncerVisibilityToggleAndTooltipCarryFullIconState(t *testing.T) {
	var visible atomic.Bool
	visible.Store(false)
	applied := make(chan traySyncState, 16)

	syncer := newTraySyncer(traySyncConfig{
		hIcon:         windows.Handle(0x555),
		loadVisible:   func() (bool, error) { return visible.Load(), nil },
		findShellTray: func() uintptr { return 0x10 },
		startupDelays: []time.Duration{},
		logger:        log.New(&syncBuffer{}, "", 0),
		apply: func(st traySyncState) error {
			applied <- st
			return nil
		},
	})
	syncer.setTooltip("FileTomb")

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		syncer.run(ctx)
	}()
	defer func() { cancel(); <-done }()

	s0 := waitState(t, applied)
	if s0.Visible || s0.Icon != 0x555 || s0.Tooltip != "FileTomb" {
		t.Fatalf("initial state=%+v", s0)
	}

	// Visibility toggle false -> true must carry HICON and tooltip.
	visible.Store(true)
	syncer.notifyConfigChanged()
	s1 := waitState(t, applied)
	if !s1.Visible || s1.Icon != 0x555 || s1.Tooltip != "FileTomb" {
		t.Fatalf("toggle on state=%+v", s1)
	}

	// Duplicate tooltip does not wake; changed tooltip does and keeps Icon + Visible.
	if syncer.setTooltip("FileTomb") {
		t.Fatal("unchanged tooltip reported changed")
	}
	if !syncer.setTooltip("FileTomb (Paused)") {
		t.Fatal("changed tooltip reported unchanged")
	}
	s2 := waitState(t, applied)
	if !s2.Visible || s2.Icon != 0x555 || s2.Tooltip != "FileTomb (Paused)" {
		t.Fatalf("tooltip update state=%+v", s2)
	}
}

func TestTraySyncerCancelsImmediatelyWithoutWaitingForLongTimers(t *testing.T) {
	syncer := newTraySyncer(traySyncConfig{
		hIcon:              windows.Handle(0x333),
		loadVisible:        func() (bool, error) { return true, nil },
		findShellTray:      func() uintptr { return 0x10 },
		startupDelays:      []time.Duration{30 * time.Second},
		taskbarSettleDelay: 30 * time.Second,
		apply:              func(traySyncState) error { return nil },
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		syncer.run(ctx)
	}()

	syncer.notifyTaskbarCreated()
	cancel()
	select {
	case <-done:
	case <-time.After(300 * time.Millisecond):
		t.Fatal("traySyncer did not exit promptly on context cancellation")
	}
}

func waitState(t *testing.T, ch <-chan traySyncState) traySyncState {
	t.Helper()
	select {
	case st := <-ch:
		return st
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for tray sync state")
		return traySyncState{}
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
