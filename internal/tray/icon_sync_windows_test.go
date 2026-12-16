//go:build windows

package tray

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/woodfishhhh/obituary/internal/app"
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
		err := applyTrayIconState(context.Background(), 0x10, state, func(cmd uint32, data *iconState) error {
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
		err := applyTrayIconState(context.Background(), 0x10, state, func(cmd uint32, data *iconState) error {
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
		err := applyTrayIconState(context.Background(), 0x10, state, func(cmd uint32, _ *iconState) error {
			return fmt.Errorf("err-%d", cmd)
		})
		if err == nil || !strings.Contains(err.Error(), "NIM_MODIFY") || !strings.Contains(err.Error(), "NIM_ADD") {
			t.Fatalf("expected combined error, got %v", err)
		}
	})
}

func TestApplyTrayIconStateAbortsOnCanceledContextBeforeAdd(t *testing.T) {
	state := traySyncState{Visible: true, Tooltip: "FileTomb", Icon: windows.Handle(0x42)}

	t.Run("already canceled before modify", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		var cmds []uint32
		err := applyTrayIconState(ctx, 0x10, state, func(cmd uint32, _ *iconState) error {
			cmds = append(cmds, cmd)
			return nil
		})
		if !errors.Is(err, context.Canceled) || len(cmds) != 0 {
			t.Fatalf("expected canceled with 0 calls, got err=%v cmds=%v", err, cmds)
		}
	})

	t.Run("canceled during modify suppresses NIM_ADD fallback", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		var cmds []uint32
		err := applyTrayIconState(ctx, 0x10, state, func(cmd uint32, _ *iconState) error {
			cmds = append(cmds, cmd)
			cancel()
			return errors.New("transient shutdown failure")
		})
		if !errors.Is(err, context.Canceled) || len(cmds) != 1 || cmds[0] != nimModify {
			t.Fatalf("expected canceled after NIM_MODIFY without NIM_ADD, got err=%v cmds=%v", err, cmds)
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
		apply: func(_ context.Context, st traySyncState) error {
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
		apply: func(_ context.Context, st traySyncState) error {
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
		apply: func(_ context.Context, st traySyncState) error {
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
		apply:              func(context.Context, traySyncState) error { return nil },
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

func TestSelectIconLayerRejectsMalformedICO(t *testing.T) {
	cases := []struct {
		name string
		ico  []byte
	}{
		{name: "empty", ico: nil},
		{name: "short header", ico: []byte{0, 0, 1, 0, 1}},
		{name: "non-icon type", ico: []byte{0, 0, 2, 0, 1, 0, 16, 16, 0, 0, 1, 0, 32, 0, 4, 0, 0, 0, 22, 0, 0, 0, 1, 2, 3, 4}},
		{name: "zero count", ico: []byte{0, 0, 1, 0, 0, 0}},
		{name: "count overflow truncated directory", ico: []byte{0, 0, 1, 0, 0xFF, 0xFF, 16, 16, 0, 0, 1, 0, 32, 0, 4, 0, 0, 0, 22, 0, 0, 0}},
		{name: "zero image length", ico: []byte{0, 0, 1, 0, 1, 0, 16, 16, 0, 0, 1, 0, 32, 0, 0, 0, 0, 0, 22, 0, 0, 0}},
		{name: "offset out of bounds", ico: []byte{0, 0, 1, 0, 1, 0, 16, 16, 0, 0, 1, 0, 32, 0, 4, 0, 0, 0, 30, 0, 0, 0, 1, 2}},
		{name: "uint32 offset wraparound", ico: []byte{0, 0, 1, 0, 1, 0, 16, 16, 0, 0, 1, 0, 32, 0, 10, 0, 0, 0, 0xFF, 0xFF, 0xFF, 0xFF, 1, 2, 3, 4}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			layer, err := selectIconLayer(tc.ico, 16, 16)
			if err == nil || len(layer) != 0 {
				t.Fatalf("selectIconLayer(%s) = (%d bytes, %v), want error", tc.name, len(layer), err)
			}
		})
	}
}

func TestTrayIconMetricsUsesSmallIconWithFallbacks(t *testing.T) {
	cx, cy := trayIconMetrics(func(idx int) int {
		switch idx {
		case smCxSmIcon:
			return 24
		case smCySmIcon:
			return 24
		case smCxIcon, smCyIcon:
			return 48
		default:
			return 0
		}
	})
	if cx != 24 || cy != 24 {
		t.Fatalf("small icon metrics = %dx%d, want 24x24", cx, cy)
	}

	cx, cy = trayIconMetrics(func(idx int) int {
		switch idx {
		case smCxIcon:
			return 32
		case smCyIcon:
			return 32
		default:
			return 0
		}
	})
	if cx != 32 || cy != 32 {
		t.Fatalf("fallback regular icon metrics = %dx%d, want 32x32", cx, cy)
	}

	cx, cy = trayIconMetrics(func(int) int { return -1 })
	if cx != 16 || cy != 16 {
		t.Fatalf("zero/negative metrics fallback = %dx%d, want 16x16", cx, cy)
	}
}

func TestTraySyncerSkipsSyncWhenContextAlreadyCanceled(t *testing.T) {
	var calls atomic.Int32
	syncer := newTraySyncer(traySyncConfig{
		hIcon:         windows.Handle(0x111),
		loadVisible:   func() (bool, error) { return true, nil },
		findShellTray: func() uintptr { return 0x10 },
		startupDelays: []time.Duration{},
		apply: func(context.Context, traySyncState) error {
			calls.Add(1)
			return nil
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	syncer.run(ctx)
	if got := calls.Load(); got != 0 {
		t.Fatalf("expected 0 apply calls after canceled ctx, got %d", got)
	}
}

func TestWatchVisibilityHandlesNilLoggerWithoutStartupRace(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte("true"), 0o600); err != nil {
		t.Fatal(err)
	}
	applied := make(chan bool, 4)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		watchVisibility(ctx, cfgPath, func() (bool, error) {
			b, err := os.ReadFile(cfgPath)
			if err != nil {
				return false, err
			}
			return strings.TrimSpace(string(b)) == "true", nil
		}, func(v bool) error {
			applied <- v
			return nil
		}, nil)
	}()

	if got := <-applied; !got {
		t.Fatalf("initial visibility = %v, want true", got)
	}
	if err := os.WriteFile(cfgPath, []byte("false"), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-applied:
		if got {
			t.Fatalf("reloaded visibility = %v, want false", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for config reload")
	}
	cancel()
	<-done
}

func TestSetTrayIconAndTooltipUseSingleWriterWhenSyncerActive(t *testing.T) {
	prev := activeWinTrayRun.Load()
	t.Cleanup(func() { activeWinTrayRun.Store(prev) })

	// Active run with in-memory HICON must own icon & tooltip exclusively.
	run := &winTrayRun{
		hIcon: windows.Handle(0xABC),
		syncer: newTraySyncer(traySyncConfig{
			hIcon: windows.Handle(0xABC),
		}),
	}
	activeWinTrayRun.Store(run)

	var iconFallbacks, tipFallbacks int
	setTrayIconWithFallback(func([]byte) { iconFallbacks++ })
	setTrayTooltipWithFallback("FileTomb", func(string) { tipFallbacks++ })
	if iconFallbacks != 0 || tipFallbacks != 0 {
		t.Fatalf("expected 0 systray fallbacks while active, got icon=%d tip=%d", iconFallbacks, tipFallbacks)
	}
	if got := run.syncer.currentTooltip(); got != "FileTomb" {
		t.Fatalf("syncer tooltip = %q, want FileTomb", got)
	}

	// Missing HICON (hIcon == 0) still allows icon fallback, while syncer owns tooltip.
	runNoIcon := &winTrayRun{
		hIcon:  0,
		syncer: newTraySyncer(traySyncConfig{}),
	}
	activeWinTrayRun.Store(runNoIcon)
	setTrayIconWithFallback(func([]byte) { iconFallbacks++ })
	setTrayTooltipWithFallback("Paused", func(string) { tipFallbacks++ })
	if iconFallbacks != 1 || tipFallbacks != 0 {
		t.Fatalf("hIcon==0 fallbacks icon=%d tip=%d, want 1 and 0", iconFallbacks, tipFallbacks)
	}

	// Inactive run falls back for both.
	activeWinTrayRun.Store(nil)
	setTrayIconWithFallback(func([]byte) { iconFallbacks++ })
	setTrayTooltipWithFallback("Fallback", func(string) { tipFallbacks++ })
	if iconFallbacks != 2 || tipFallbacks != 1 {
		t.Fatalf("inactive fallbacks icon=%d tip=%d, want 2 and 1", iconFallbacks, tipFallbacks)
	}
}

type testIconInfo struct {
	FIcon    int32
	XHotspot uint32
	YHotspot uint32
	HbmMask  windows.Handle
	HbmColor windows.Handle
}

type testBitmap struct {
	BmType       int32
	BmWidth      int32
	BmHeight     int32
	BmWidthBytes int32
	BmPlanes     uint16
	BmBitsPixel  uint16
	BmBits       uintptr
}

type testBitmapInfoHeader struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

func inspectHICONPixels(t *testing.T, hIcon windows.Handle) (w, h, nonZeroAlpha, nonZeroRGB int) {
	t.Helper()
	gdi32 := windows.NewLazySystemDLL("gdi32.dll")
	getIconInfo := iconUser32.NewProc("GetIconInfo")
	getDC := iconUser32.NewProc("GetDC")
	releaseDC := iconUser32.NewProc("ReleaseDC")
	getObjectW := gdi32.NewProc("GetObjectW")
	getDIBits := gdi32.NewProc("GetDIBits")
	deleteObject := gdi32.NewProc("DeleteObject")

	var ii testIconInfo
	if r, _, err := getIconInfo.Call(uintptr(hIcon), uintptr(unsafe.Pointer(&ii))); r == 0 {
		t.Fatalf("GetIconInfo(%#x): %v", hIcon, err)
	}
	defer func() {
		if ii.HbmMask != 0 {
			deleteObject.Call(uintptr(ii.HbmMask))
		}
		if ii.HbmColor != 0 {
			deleteObject.Call(uintptr(ii.HbmColor))
		}
	}()
	if ii.HbmColor == 0 {
		t.Fatalf("HICON %#x has NULL HbmColor", hIcon)
	}
	var bm testBitmap
	if r, _, err := getObjectW.Call(uintptr(ii.HbmColor), unsafe.Sizeof(bm), uintptr(unsafe.Pointer(&bm))); r == 0 {
		t.Fatalf("GetObjectW: %v", err)
	}
	w, h = int(bm.BmWidth), int(bm.BmHeight)
	if w <= 0 || h <= 0 {
		t.Fatalf("invalid HICON bitmap dimensions %dx%d", w, h)
	}
	hdc, _, _ := getDC.Call(0)
	if hdc == 0 {
		t.Fatal("GetDC(0) returned NULL")
	}
	defer releaseDC.Call(0, hdc)

	pixels := make([]byte, w*h*4)
	bih := testBitmapInfoHeader{
		BiSize:     uint32(unsafe.Sizeof(testBitmapInfoHeader{})),
		BiWidth:    bm.BmWidth,
		BiHeight:   -bm.BmHeight,
		BiPlanes:   1,
		BiBitCount: 32,
	}
	scanLines, _, err := getDIBits.Call(
		hdc, uintptr(ii.HbmColor), 0, uintptr(h),
		uintptr(unsafe.Pointer(&pixels[0])), uintptr(unsafe.Pointer(&bih)), 0,
	)
	if scanLines == 0 {
		t.Fatalf("GetDIBits returned 0 scanlines: %v", err)
	}
	for i := 0; i < len(pixels); i += 4 {
		b, g, r, a := pixels[i], pixels[i+1], pixels[i+2], pixels[i+3]
		if a > 0 {
			nonZeroAlpha++
		}
		if r > 0 || g > 0 || b > 0 {
			nonZeroRGB++
		}
	}
	return w, h, nonZeroAlpha, nonZeroRGB
}

func TestEmbeddedIconHasVisibleNonBlankPixelsAcrossDPISizes(t *testing.T) {
	for _, size := range []int{16, 20, 24, 32, 40, 48} {
		t.Run(fmt.Sprintf("%dx%d", size, size), func(t *testing.T) {
			hIcon, err := loadEmbeddedIconForSize(icon, size, size)
			if err != nil || hIcon == 0 {
				t.Fatalf("loadEmbeddedIconForSize(%d): h=%#x err=%v", size, hIcon, err)
			}
			defer destroyIcon(hIcon)

			w, h, nzA, nzRGB := inspectHICONPixels(t, hIcon)
			if w != size || h != size {
				t.Fatalf("icon dimensions = %dx%d, want %dx%d", w, h, size, size)
			}
			minVisible := (size * size) * 40 / 100
			if nzA < minVisible || nzRGB < minVisible {
				t.Fatalf("blank or nearly empty HICON (%dx%d): nonZeroAlpha=%d nonZeroRGB=%d (want >= %d)",
					w, h, nzA, nzRGB, minVisible)
			}
		})
	}

	// Also verify default host metric selection produces a non-blank HICON.
	hHost, err := loadEmbeddedIcon(icon)
	if err != nil || hHost == 0 {
		t.Fatalf("loadEmbeddedIcon: h=%#x err=%v", hHost, err)
	}
	defer destroyIcon(hHost)
	w, h, nzA, nzRGB := inspectHICONPixels(t, hHost)
	if w <= 0 || h <= 0 || nzA == 0 || nzRGB == 0 {
		t.Fatalf("host HICON blank: %dx%d nzA=%d nzRGB=%d", w, h, nzA, nzRGB)
	}
}

func TestWaitForShellTrayImmediateDelayedTimeoutAndCancel(t *testing.T) {
	t.Run("already ready returns immediately with zero log", func(t *testing.T) {
		var buf syncBuffer
		start := time.Now()
		err := waitForShellTray(context.Background(), time.Second, 20*time.Millisecond, 200*time.Millisecond, func() bool { return true }, nil, log.New(&buf, "", 0))
		if err != nil {
			t.Fatalf("expected nil error, got %v", err)
		}
		if elapsed := time.Since(start); elapsed > 100*time.Millisecond {
			t.Fatalf("warm desktop waited %s, want immediate return", elapsed)
		}
		if buf.String() != "" {
			t.Fatalf("unexpected log on warm desktop: %q", buf.String())
		}
	})

	t.Run("waits through boot race until ready and settles", func(t *testing.T) {
		var buf syncBuffer
		var checks atomic.Int32
		err := waitForShellTray(context.Background(), time.Second, 10*time.Millisecond, 25*time.Millisecond, func() bool {
			return checks.Add(1) >= 4
		}, func() bool { return false }, log.New(&buf, "", 0))
		if err != nil {
			t.Fatalf("expected nil error after boot delay, got %v", err)
		}
		logs := buf.String()
		if !strings.Contains(logs, "waiting for Explorer taskbar") || !strings.Contains(logs, "Explorer taskbar ready") {
			t.Fatalf("unexpected boot wait logs:\n%s", logs)
		}
	})

	t.Run("bounded timeout returns non-stopped error", func(t *testing.T) {
		var buf syncBuffer
		err := waitForShellTray(context.Background(), 40*time.Millisecond, 10*time.Millisecond, 10*time.Millisecond, func() bool { return false }, nil, log.New(&buf, "", 0))
		if err == nil {
			t.Fatal("expected timeout error")
		}
		if errors.Is(err, errTrayHostStopped) {
			t.Fatalf("timeout error should not wrap errTrayHostStopped: %v", err)
		}
		if !strings.Contains(buf.String(), "not ready after") || !strings.Contains(buf.String(), "exiting for retry") {
			t.Fatalf("expected timeout retry log, got:\n%s", buf.String())
		}
	})

	t.Run("context cancel stops wait promptly", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			time.Sleep(20 * time.Millisecond)
			cancel()
		}()
		start := time.Now()
		err := waitForShellTray(ctx, 5*time.Second, 10*time.Millisecond, time.Second, func() bool { return false }, nil, nil)
		if !errors.Is(err, errTrayHostStopped) {
			t.Fatalf("expected errTrayHostStopped on cancel, got %v", err)
		}
		if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
			t.Fatalf("did not exit promptly on cancel: %s", elapsed)
		}
	})

	t.Run("stop marker before check aborts immediately even on warm desktop", func(t *testing.T) {
		home := t.TempDir()
		if err := os.WriteFile(filepath.Join(home, "obitd.stop"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		readyCalled := false
		err := waitForShellTray(
			context.Background(),
			time.Second,
			10*time.Millisecond,
			time.Second,
			func() bool { readyCalled = true; return true },
			func() bool { return app.StopRequested(home) },
			nil,
		)
		if !errors.Is(err, errTrayHostStopped) {
			t.Fatalf("expected errTrayHostStopped, got %v", err)
		}
		if readyCalled {
			t.Fatal("ready() should not run when obitd.stop already exists")
		}
	})

	t.Run("obitd.stop during polling aborts promptly", func(t *testing.T) {
		home := t.TempDir()
		var buf syncBuffer
		go func() {
			time.Sleep(25 * time.Millisecond)
			_ = os.WriteFile(filepath.Join(home, "obitd.stop"), nil, 0o600)
		}()
		start := time.Now()
		err := waitForShellTray(
			context.Background(),
			5*time.Second,
			10*time.Millisecond,
			time.Second,
			func() bool { return false },
			func() bool { return app.StopRequested(home) },
			log.New(&buf, "", 0),
		)
		if !errors.Is(err, errTrayHostStopped) {
			t.Fatalf("expected errTrayHostStopped during poll, got %v", err)
		}
		if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
			t.Fatalf("poll did not abort promptly on obitd.stop: %s", elapsed)
		}
		if !strings.Contains(buf.String(), "stop requested") {
			t.Fatalf("expected stop log, got:\n%s", buf.String())
		}
	})

	t.Run("obitd.stop during settle delay aborts promptly", func(t *testing.T) {
		home := t.TempDir()
		var buf syncBuffer
		var checks atomic.Int32
		enteredSettle := make(chan struct{})
		var once sync.Once
		go func() {
			<-enteredSettle
			time.Sleep(15 * time.Millisecond)
			_ = os.WriteFile(filepath.Join(home, "obitd.stop"), nil, 0o600)
		}()
		start := time.Now()
		err := waitForShellTray(
			context.Background(),
			5*time.Second,
			10*time.Millisecond,
			5*time.Second,
			func() bool {
				if checks.Add(1) >= 2 {
					once.Do(func() { close(enteredSettle) })
					return true
				}
				return false
			},
			func() bool { return app.StopRequested(home) },
			log.New(&buf, "", 0),
		)
		if !errors.Is(err, errTrayHostStopped) {
			t.Fatalf("expected errTrayHostStopped during settle, got %v", err)
		}
		if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
			t.Fatalf("settle did not abort promptly on obitd.stop: %s", elapsed)
		}
		if !strings.Contains(buf.String(), "stop requested") {
			t.Fatalf("expected settle stop log, got:\n%s", buf.String())
		}
	})
}

func TestRunTraySessionHostWaitBranching(t *testing.T) {
	t.Run("host timeout skips systray and returns error", func(t *testing.T) {
		wantErr := errors.New("Explorer taskbar not ready after 30s")
		hostReadyCalled := false
		systrayCalled := false
		entered, err := runTraySession(
			context.Background(),
			50*time.Millisecond,
			nil,
			func(context.Context, func() bool, *log.Logger) error { return wantErr },
			nil,
			func() { hostReadyCalled = true },
			func(_, _ func()) { systrayCalled = true },
			nil,
			func() {},
			func() {},
		)
		if entered || !errors.Is(err, wantErr) {
			t.Fatalf("entered=%v err=%v, want false and %v", entered, err, wantErr)
		}
		if hostReadyCalled || systrayCalled {
			t.Fatalf("timeout must skip systray: hostReady=%v systray=%v", hostReadyCalled, systrayCalled)
		}
	})

	t.Run("stop during host wait skips systray and returns nil", func(t *testing.T) {
		hostReadyCalled := false
		systrayCalled := false
		entered, err := runTraySession(
			context.Background(),
			50*time.Millisecond,
			nil,
			func(context.Context, func() bool, *log.Logger) error { return errTrayHostStopped },
			func() bool { return true },
			func() { hostReadyCalled = true },
			func(_, _ func()) { systrayCalled = true },
			nil,
			func() {},
			func() {},
		)
		if entered || err != nil {
			t.Fatalf("entered=%v err=%v, want false and nil", entered, err)
		}
		if hostReadyCalled || systrayCalled {
			t.Fatalf("stop must skip systray: hostReady=%v systray=%v", hostReadyCalled, systrayCalled)
		}
	})

	t.Run("host ready records thread before entering systray", func(t *testing.T) {
		var order []string
		entered, err := runTraySession(
			context.Background(),
			200*time.Millisecond,
			nil,
			func(context.Context, func() bool, *log.Logger) error {
				order = append(order, "waitHost")
				return nil
			},
			nil,
			func() { order = append(order, "onHostReady") },
			func(onReady, _ func()) {
				order = append(order, "runSystray")
				onReady()
			},
			nil,
			func() { order = append(order, "onReady") },
			func() {},
		)
		if !entered || err != nil {
			t.Fatalf("entered=%v err=%v, want true and nil", entered, err)
		}
		want := "waitHost,onHostReady,runSystray,onReady"
		if got := strings.Join(order, ","); got != want {
			t.Fatalf("call order = %s, want %s", got, want)
		}
	})
}

func TestRunTrayLoopGuardsAgainstSilentSystrayInitFailure(t *testing.T) {
	t.Run("normal ready returns nil and does not abort", func(t *testing.T) {
		var aborted atomic.Bool
		var onReadyRan atomic.Bool
		err := runTrayLoop(
			context.Background(),
			500*time.Millisecond,
			nil,
			func(onReady, _ func()) {
				onReady()
			},
			func(<-chan struct{}) { aborted.Store(true) },
			func() { onReadyRan.Store(true) },
			func() {},
		)
		if err != nil || !onReadyRan.Load() || aborted.Load() {
			t.Fatalf("err=%v onReadyRan=%v aborted=%v", err, onReadyRan.Load(), aborted.Load())
		}
	})

	t.Run("duplicate onReady does not panic or run callback twice", func(t *testing.T) {
		var readyCount atomic.Int32
		err := runTrayLoop(
			context.Background(),
			500*time.Millisecond,
			nil,
			func(onReady, _ func()) {
				onReady()
				onReady()
			},
			nil,
			func() { readyCount.Add(1) },
			func() {},
		)
		if err != nil || readyCount.Load() != 1 {
			t.Fatalf("err=%v readyCount=%d, want nil and 1", err, readyCount.Load())
		}
	})

	t.Run("stuck nativeLoop without onReady aborts and waits for stopWatch", func(t *testing.T) {
		var buf syncBuffer
		unblock := make(chan struct{})
		var onReadyRan atomic.Bool
		var abortSawStop atomic.Bool
		var lateReady func()
		err := runTrayLoop(
			context.Background(),
			40*time.Millisecond,
			log.New(&buf, "", 0),
			func(onReady, _ func()) {
				lateReady = onReady
				<-unblock
			},
			func(stop <-chan struct{}) {
				close(unblock)
				<-stop
				abortSawStop.Store(true)
			},
			func() { onReadyRan.Store(true) },
			func() {},
		)
		if err == nil || !strings.Contains(err.Error(), "did not become ready") {
			t.Fatalf("expected readiness timeout error, got %v", err)
		}
		if onReadyRan.Load() {
			t.Fatal("onReady should not have run")
		}
		if !abortSawStop.Load() {
			t.Fatal("abort did not observe stopWatch close")
		}
		// Late onReady callback after abort must be suppressed.
		lateReady()
		if onReadyRan.Load() {
			t.Fatal("late onReady ran after abort")
		}
		if !strings.Contains(buf.String(), "Explorer taskbar unavailable") {
			t.Fatalf("expected watchdog log, got:\n%s", buf.String())
		}
	})

	t.Run("external ctx cancel before ready invokes abort", func(t *testing.T) {
		for _, timeout := range []time.Duration{0, time.Second} {
			t.Run(fmt.Sprintf("timeout=%s", timeout), func(t *testing.T) {
				ctx, cancel := context.WithCancel(context.Background())
				unblock := make(chan struct{})
				var abortCalls atomic.Int32
				go func() {
					time.Sleep(20 * time.Millisecond)
					cancel()
				}()
				err := runTrayLoop(
					ctx,
					timeout,
					nil,
					func(_, _ func()) { <-unblock },
					func(stop <-chan struct{}) {
						abortCalls.Add(1)
						close(unblock)
						<-stop
					},
					func() { t.Error("onReady should not run after ctx cancel") },
					func() {},
				)
				if !errors.Is(err, context.Canceled) {
					t.Fatalf("err=%v, want context.Canceled", err)
				}
				if abortCalls.Load() != 1 {
					t.Fatalf("abortCalls=%d, want 1", abortCalls.Load())
				}
			})
		}
	})

	t.Run("exiting before onReady returns error without deadlock", func(t *testing.T) {
		err := runTrayLoop(
			context.Background(),
			0,
			nil,
			func(_, _ func()) {},
			nil,
			func() {},
			func() {},
		)
		if err == nil {
			t.Fatal("expected error when systray exited before ready")
		}
	})
}

func TestAbortUnreadyTrayBoundedRetryAndThreadPairing(t *testing.T) {
	t.Run("retries WM_CLOSE and WM_QUIT until stop closes and calls Quit once", func(t *testing.T) {
		stop := make(chan struct{})
		var quitCalls, closeCalls, postQuitCalls atomic.Int32
		abortUnreadyTrayWith(
			stop,
			10*time.Millisecond,
			20,
			func() { quitCalls.Add(1) },
			func() (windows.Handle, error) { return windows.Handle(0x42), nil },
			func(h windows.Handle) bool {
				if h != 0x42 {
					t.Errorf("unexpected hwnd %#x", h)
				}
				closeCalls.Add(1)
				return true
			},
			func() uint32 { return 9999 },
			func(tid uint32) bool {
				if tid != 9999 {
					t.Errorf("unexpected tid %d", tid)
				}
				if postQuitCalls.Add(1) >= 3 {
					close(stop)
					return true
				}
				return false
			},
		)
		if quitCalls.Load() != 1 {
			t.Fatalf("quitCalls=%d, want 1", quitCalls.Load())
		}
		if closeCalls.Load() != 3 || postQuitCalls.Load() != 3 {
			t.Fatalf("closeCalls=%d postQuitCalls=%d, want 3 and 3", closeCalls.Load(), postQuitCalls.Load())
		}
	})

	t.Run("stops at maxAttempts when stop never closes", func(t *testing.T) {
		stop := make(chan struct{})
		var quitCalls, postQuitCalls atomic.Int32
		abortUnreadyTrayWith(
			stop,
			5*time.Millisecond,
			4,
			func() { quitCalls.Add(1) },
			func() (windows.Handle, error) { return 0, errors.New("not ready") },
			func(windows.Handle) bool { t.Error("should not post close without hwnd"); return false },
			func() uint32 { return 1234 },
			func(uint32) bool { postQuitCalls.Add(1); return false },
		)
		if quitCalls.Load() != 1 || postQuitCalls.Load() != 4 {
			t.Fatalf("quitCalls=%d postQuitCalls=%d, want 1 and 4", quitCalls.Load(), postQuitCalls.Load())
		}
	})

	t.Run("isolated locked OS thread receives retried WM_QUIT after queue creation", func(t *testing.T) {
		type winMsg struct {
			Hwnd    windows.Handle
			Message uint32
			WParam  uintptr
			LParam  uintptr
			Time    uint32
			Pt      struct{ X, Y int32 }
		}
		peekMessageW := iconUser32.NewProc("PeekMessageW")
		getMessageW := iconUser32.NewProc("GetMessageW")

		tidReady := make(chan uint32, 1)
		firstMiss := make(chan struct{}, 1)
		loopDone := make(chan int32, 1)
		stop := make(chan struct{})

		go func() {
			runtime.LockOSThread()
			defer runtime.UnlockOSThread()

			tid := windows.GetCurrentThreadId()
			tidReady <- tid
			// Wait until at least one PostThreadMessageW attempt has failed before
			// creating the thread's message queue.
			select {
			case <-firstMiss:
			case <-time.After(time.Second):
			}
			var msg winMsg
			peekMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0, 0)
			r, _, _ := getMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			close(stop)
			loopDone <- int32(r)
		}()

		tid := <-tidReady
		var attempts atomic.Int32
		abortUnreadyTrayWith(
			stop,
			10*time.Millisecond,
			50,
			nil,
			nil,
			nil,
			func() uint32 { return tid },
			func(target uint32) bool {
				attempts.Add(1)
				ok := postThreadQuit(target)
				if !ok {
					select {
					case firstMiss <- struct{}{}:
					default:
					}
				}
				return ok
			},
		)

		select {
		case ret := <-loopDone:
			if ret != 0 {
				t.Fatalf("GetMessageW returned %d, want 0 (WM_QUIT)", ret)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("isolated message loop did not exit on retried WM_QUIT")
		}
		if attempts.Load() < 1 {
			t.Fatalf("expected at least 1 postThreadQuit attempt, got %d", attempts.Load())
		}
	})

	t.Run("prepareTrayRun locks OS thread and cleanup unlocks idempotently", func(t *testing.T) {
		prev := activeWinTrayRun.Load()
		t.Cleanup(func() { activeWinTrayRun.Store(prev) })

		errCh := make(chan error, 1)
		go func() {
			cleanup, _ := prepareTrayRun()
			tid1 := windows.GetCurrentThreadId()
			run := activeWinTrayRun.Load()
			if run == nil {
				cleanup()
				errCh <- errors.New("activeWinTrayRun is nil after prepareTrayRun")
				return
			}
			runtime.Gosched()
			recordTrayMainThread()
			tid2 := windows.GetCurrentThreadId()
			gotTID := run.mainThreadID.Load()
			cleanup()
			cleanup() // idempotent
			if tid1 != tid2 || gotTID != tid2 {
				errCh <- fmt.Errorf("thread lock broken: tid1=%d tid2=%d stored=%d", tid1, tid2, gotTID)
				return
			}
			if activeWinTrayRun.Load() != nil {
				errCh <- errors.New("activeWinTrayRun not cleared after cleanup")
				return
			}
			errCh <- nil
		}()
		if err := <-errCh; err != nil {
			t.Fatal(err)
		}
	})
}

func TestBuildNotifyIconDataInvariants(t *testing.T) {
	tips := []string{"", "FileTomb", "FileTomb (Paused)", strings.Repeat("墓", 200), strings.Repeat("😀", 100)}
	icons := []windows.Handle{0, windows.Handle(0x1234)}
	for _, visible := range []bool{true, false} {
		for _, tip := range tips {
			for _, hIcon := range icons {
				data := buildNotifyIconData(windows.Handle(0x7777), traySyncState{
					Visible: visible,
					Tooltip: tip,
					Icon:    hIcon,
				})
				if unsafe.Sizeof(uintptr(0)) == 8 && data.Size != 976 {
					t.Fatalf("cbSize = %d, want 976", data.Size)
				}
				if data.ID != 100 || data.Callback != wmSystrayMessage || data.Mask != nisHidden {
					t.Fatalf("unexpected base fields: id=%d cb=%#x mask=%#x", data.ID, data.Callback, data.Mask)
				}
				if data.Flags&(nifMessage|nifState) != (nifMessage | nifState) {
					t.Fatalf("missing required NIF_MESSAGE|NIF_STATE flags: %#x", data.Flags)
				}
				if gotIconFlag := data.Flags&nifIcon != 0; gotIconFlag != (hIcon != 0) {
					t.Fatalf("NIF_ICON=%v for hIcon=%#x", gotIconFlag, hIcon)
				}
				if gotTipFlag := data.Flags&nifTip != 0; gotTipFlag != (tip != "") {
					t.Fatalf("NIF_TIP=%v for tip len=%d", gotTipFlag, len(tip))
				}
				if gotHidden := data.State == nisHidden; gotHidden != !visible {
					t.Fatalf("hidden=%v for visible=%v", gotHidden, visible)
				}
				if data.Tip[len(data.Tip)-1] != 0 {
					t.Fatalf("Tip not NUL-terminated for tip len=%d", len(tip))
				}
			}
		}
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
