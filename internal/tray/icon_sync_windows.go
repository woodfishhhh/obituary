//go:build windows

package tray

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"log"
	"runtime"
	"sync"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/woodfishhhh/obituary/internal/desktop"
	"golang.org/x/sys/windows"
)

const (
	nimAdd    = 0x00000000
	nimModify = 0x00000001

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifState   = 0x00000008

	nisHidden = 0x00000001

	smCxIcon   = 11
	smCyIcon   = 12
	smCxSmIcon = 49
	smCySmIcon = 50

	wmNull          = 0x0000
	wmClose         = 0x0010
	wmQuit          = 0x0012
	smtoBlock       = 0x0001
	smtoAbortIfHung = 0x0002
)

var (
	iconUser32               = windows.NewLazySystemDLL("user32.dll")
	createIconFromResourceEx = iconUser32.NewProc("CreateIconFromResourceEx")
	destroyIconProc          = iconUser32.NewProc("DestroyIcon")
	findWindowW              = iconUser32.NewProc("FindWindowW")
	findWindowExW            = iconUser32.NewProc("FindWindowExW")
	getSystemMetrics         = iconUser32.NewProc("GetSystemMetrics")
	sendMessageTimeoutW      = iconUser32.NewProc("SendMessageTimeoutW")
	postMessageW             = iconUser32.NewProc("PostMessageW")
	postThreadMessageW       = iconUser32.NewProc("PostThreadMessageW")

	shell32             = windows.NewLazySystemDLL("shell32.dll")
	shellNotifyIconProc = shell32.NewProc("Shell_NotifyIconW")

	defaultStartupDelays      = []time.Duration{2 * time.Second, 6 * time.Second, 15 * time.Second}
	defaultTaskbarSettleDelay = 1500 * time.Millisecond
	defaultShellWaitTimeout   = 30 * time.Second
	defaultShellWaitPoll      = 250 * time.Millisecond
	defaultShellSettleDelay   = 500 * time.Millisecond
	defaultAbortRetryInterval = 100 * time.Millisecond
	defaultAbortMaxAttempts   = 50
)

type traySyncState struct {
	Visible bool
	Tooltip string
	Icon    windows.Handle
}

type traySyncConfig struct {
	hIcon              windows.Handle
	loadVisible        func() (bool, error)
	apply              func(context.Context, traySyncState) error
	startWatchConfig   func(context.Context, func(), *log.Logger) func()
	findShellTray      func() uintptr
	startupDelays      []time.Duration
	taskbarSettleDelay time.Duration
	logger             *log.Logger
}

type traySyncer struct {
	cfg traySyncConfig

	mu      sync.Mutex
	tooltip string

	configCh  chan struct{}
	taskbarCh chan struct{}
	tooltipCh chan struct{}

	visible       bool
	lastShellHWND uintptr
	lastErr       string
	failed        bool
	failures      int
}

func newTraySyncer(cfg traySyncConfig) *traySyncer {
	if cfg.startupDelays == nil {
		cfg.startupDelays = defaultStartupDelays
	}
	if cfg.taskbarSettleDelay <= 0 {
		cfg.taskbarSettleDelay = defaultTaskbarSettleDelay
	}
	if cfg.findShellTray == nil {
		cfg.findShellTray = findShellTrayWindow
	}
	return &traySyncer{
		cfg:       cfg,
		configCh:  make(chan struct{}, 1),
		taskbarCh: make(chan struct{}, 1),
		tooltipCh: make(chan struct{}, 1),
	}
}

func (s *traySyncer) setTooltip(tip string) bool {
	s.mu.Lock()
	changed := s.tooltip != tip
	s.tooltip = tip
	s.mu.Unlock()
	if changed {
		signalNonBlocking(s.tooltipCh)
	}
	return changed
}

func (s *traySyncer) currentTooltip() string {
	s.mu.Lock()
	tip := s.tooltip
	s.mu.Unlock()
	return tip
}

func (s *traySyncer) notifyConfigChanged()  { signalNonBlocking(s.configCh) }
func (s *traySyncer) notifyTaskbarCreated() { signalNonBlocking(s.taskbarCh) }

func signalNonBlocking(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func (s *traySyncer) run(ctx context.Context) {
	if s.cfg.startWatchConfig != nil {
		wait := s.cfg.startWatchConfig(ctx, s.notifyConfigChanged, s.cfg.logger)
		defer wait()
	}

	s.reloadVisibility("startup")
	s.lastShellHWND = s.cfg.findShellTray()
	// Initial startup sync reads the latest tooltip directly; drain any signal
	// queued before run() started so startup does not sync twice back-to-back.
	select {
	case <-s.tooltipCh:
	default:
	}
	s.syncOnce(ctx, "startup")
	s.eventLoop(ctx)
}

func (s *traySyncer) eventLoop(ctx context.Context) {
	startupIdx := 0
	startupTimer, startupC := nextStartupTimer(s.cfg.startupDelays, &startupIdx)
	defer func() { stopTimer(startupTimer) }()

	var settleTimer *time.Timer
	var settleC <-chan time.Time
	defer func() { stopTimer(settleTimer) }()

	for {
		select {
		case <-ctx.Done():
			return
		case <-s.configCh:
			if ctx.Err() != nil {
				return
			}
			s.reloadVisibility("config")
			s.syncOnce(ctx, "visibility")
		case <-s.tooltipCh:
			if ctx.Err() != nil {
				return
			}
			s.syncOnce(ctx, "tooltip")
		case <-s.taskbarCh:
			if ctx.Err() != nil {
				return
			}
			s.syncOnce(ctx, "taskbar-created")
			settleTimer, settleC = resetSettleTimer(settleTimer, s.cfg.taskbarSettleDelay)
		case <-startupC:
			if ctx.Err() != nil {
				return
			}
			s.syncOnce(ctx, "startup-retry")
			startupTimer, startupC = nextStartupTimer(s.cfg.startupDelays, &startupIdx)
		case <-settleC:
			if ctx.Err() != nil {
				return
			}
			settleTimer, settleC = nil, nil
			s.syncOnce(ctx, "taskbar-settled")
		}
	}
}

func (s *traySyncer) reloadVisibility(reason string) {
	if s.cfg.loadVisible == nil {
		s.visible = true
		return
	}
	enabled, err := s.cfg.loadVisible()
	if err != nil {
		if reason == "startup" {
			s.visible = true
		}
		s.logf("tray visibility (%s): %v", reason, err)
		return
	}
	s.visible = enabled
}

func (s *traySyncer) syncOnce(ctx context.Context, reason string) {
	if ctx.Err() != nil {
		return
	}
	if hwnd := s.cfg.findShellTray(); hwnd != s.lastShellHWND {
		if s.lastShellHWND != 0 || reason != "startup" {
			s.logf("tray: taskbar window changed (%#x -> %#x) on %s", s.lastShellHWND, hwnd, reason)
		}
		s.lastShellHWND = hwnd
	}
	if ctx.Err() != nil {
		return
	}
	err := s.cfg.apply(ctx, traySyncState{
		Visible: s.visible,
		Tooltip: s.currentTooltip(),
		Icon:    s.cfg.hIcon,
	})
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		s.failures++
		s.failed = true
		if msg := err.Error(); msg != s.lastErr {
			s.lastErr = msg
			s.logf("tray icon sync (%s): %v", reason, err)
		}
		return
	}
	if s.failed {
		s.logf("tray icon sync recovered on %s after %d failed attempt(s)", reason, s.failures)
		s.failed, s.failures, s.lastErr = false, 0, ""
	}
}

func (s *traySyncer) logf(format string, args ...any) {
	if s.cfg.logger != nil {
		s.cfg.logger.Printf(format, args...)
	}
}

func nextStartupTimer(delays []time.Duration, idx *int) (*time.Timer, <-chan time.Time) {
	if *idx >= len(delays) {
		return nil, nil
	}
	t := time.NewTimer(delays[*idx])
	*idx++
	return t, t.C
}

func resetSettleTimer(t *time.Timer, d time.Duration) (*time.Timer, <-chan time.Time) {
	stopTimer(t)
	next := time.NewTimer(d)
	return next, next.C
}

func stopTimer(t *time.Timer) {
	if t != nil && !t.Stop() {
		select {
		case <-t.C:
		default:
		}
	}
}

func buildNotifyIconData(hwnd windows.Handle, state traySyncState) iconState {
	data := iconState{
		Size:     uint32(unsafe.Sizeof(iconState{})),
		Window:   hwnd,
		ID:       100,
		Flags:    nifMessage | nifState,
		Callback: wmSystrayMessage,
		Mask:     nisHidden,
	}
	if !state.Visible {
		data.State = nisHidden
	}
	if state.Icon != 0 {
		data.Icon = state.Icon
		data.Flags |= nifIcon
	}
	if state.Tooltip != "" {
		encoded := utf16.Encode([]rune(state.Tooltip))
		if limit := len(data.Tip) - 1; len(encoded) > limit {
			encoded = encoded[:limit]
			if limit > 0 && encoded[limit-1] >= 0xD800 && encoded[limit-1] <= 0xDBFF {
				encoded = encoded[:limit-1]
			}
		}
		copy(data.Tip[:], encoded)
		data.Flags |= nifTip
	}
	return data
}

func applyTrayIconState(ctx context.Context, hwnd windows.Handle, state traySyncState, notify func(uint32, *iconState) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data := buildNotifyIconData(hwnd, state)
	modErr := notify(nimModify, &data)
	if modErr == nil {
		return nil
	}
	// Do not re-add the tray icon via NIM_ADD once shutdown has started and
	// systray.Quit() may already have deleted it with NIM_DELETE.
	if err := ctx.Err(); err != nil {
		return err
	}
	addErr := notify(nimAdd, &data)
	if addErr == nil {
		return nil
	}
	return fmt.Errorf("NIM_MODIFY (%w); NIM_ADD (%w)", modErr, addErr)
}

func applyLiveTrayState(ctx context.Context, state traySyncState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	hwnd, err := desktop.OwnWindow("SystrayClass")
	if err != nil {
		return err
	}
	return applyTrayIconState(ctx, hwnd, state, shellNotifyIcon)
}

func shellNotifyIcon(cmd uint32, data *iconState) error {
	res, _, err := shellNotifyIconProc.Call(uintptr(cmd), uintptr(unsafe.Pointer(data)))
	if res == 0 {
		if err == nil || errors.Is(err, windows.ERROR_SUCCESS) {
			return fmt.Errorf("Shell_NotifyIconW(%d) failed", cmd)
		}
		return fmt.Errorf("Shell_NotifyIconW(%d): %w", cmd, err)
	}
	return nil
}

func findShellTrayWindow() uintptr {
	name, err := windows.UTF16PtrFromString("Shell_TrayWnd")
	if err != nil {
		return 0
	}
	hwnd, _, _ := findWindowW.Call(uintptr(unsafe.Pointer(name)), 0)
	return hwnd
}

func findTrayNotifyWindow(shellTray uintptr) uintptr {
	if shellTray == 0 {
		return 0
	}
	name, err := windows.UTF16PtrFromString("TrayNotifyWnd")
	if err != nil {
		return 0
	}
	hwnd, _, _ := findWindowExW.Call(shellTray, 0, uintptr(unsafe.Pointer(name)), 0)
	return hwnd
}

func isWindowResponsive(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	var result uintptr
	ok, _, _ := sendMessageTimeoutW.Call(hwnd, wmNull, 0, 0, smtoBlock|smtoAbortIfHung, 500, uintptr(unsafe.Pointer(&result)))
	return ok != 0
}

func isShellTrayReady() bool {
	hwnd := findShellTrayWindow()
	return hwnd != 0 && findTrayNotifyWindow(hwnd) != 0 && isWindowResponsive(hwnd)
}

func postWindowClose(hwnd windows.Handle) bool {
	if hwnd == 0 {
		return false
	}
	ok, _, _ := postMessageW.Call(uintptr(hwnd), wmClose, 0, 0)
	return ok != 0
}

func postThreadQuit(tid uint32) bool {
	if tid == 0 {
		return false
	}
	ok, _, _ := postThreadMessageW.Call(uintptr(tid), wmQuit, 0, 0)
	return ok != 0
}

// waitForShellTray blocks (up to timeout) until Explorer's Shell_TrayWnd and
// TrayNotifyWnd exist and respond to messages before systray.Run registers the
// tray icon. On a warm desktop ready() succeeds immediately with zero delay.
// It returns nil when ready, errTrayHostStopped when stopRequested or ctx
// cancels the wait, or a non-nil error if timeout expires before Explorer is
// ready.
func waitForShellTray(
	ctx context.Context,
	timeout, poll, settle time.Duration,
	ready func() bool,
	stopRequested func() bool,
	logger *log.Logger,
) error {
	if stopRequested != nil && stopRequested() {
		logTrayf(logger, "tray: stop requested before taskbar check; exiting")
		return errTrayHostStopped
	}
	if ctx.Err() != nil {
		return fmt.Errorf("%w: %v", errTrayHostStopped, ctx.Err())
	}
	if ready == nil || ready() {
		return nil
	}
	if poll <= 0 {
		poll = 50 * time.Millisecond
	}
	started := time.Now()
	logTrayf(logger, "tray: waiting for Explorer taskbar before registering icon")
	deadline := time.NewTimer(timeout)
	defer stopTimer(deadline)
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: %v", errTrayHostStopped, ctx.Err())
		case <-deadline.C:
			if stopRequested != nil && stopRequested() {
				logTrayf(logger, "tray: stop requested while waiting for Explorer taskbar; exiting")
				return errTrayHostStopped
			}
			elapsed := time.Since(started).Round(time.Millisecond)
			logTrayf(logger, "tray: Explorer taskbar not ready after %s; exiting for retry", elapsed)
			return fmt.Errorf("Explorer taskbar not ready after %s", elapsed)
		case <-ticker.C:
			if stopRequested != nil && stopRequested() {
				logTrayf(logger, "tray: stop requested while waiting for Explorer taskbar; exiting")
				return errTrayHostStopped
			}
			if !ready() {
				continue
			}
			if settle > 0 {
				if err := waitShellSettle(ctx, settle, poll, stopRequested, logger); err != nil {
					return err
				}
			}
			logTrayf(logger, "tray: Explorer taskbar ready after %s", time.Since(started).Round(time.Millisecond))
			return nil
		}
	}
}

func waitShellSettle(ctx context.Context, settle, poll time.Duration, stopRequested func() bool, logger *log.Logger) error {
	settleTimer := time.NewTimer(settle)
	defer stopTimer(settleTimer)
	if stopRequested == nil {
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: %v", errTrayHostStopped, ctx.Err())
		case <-settleTimer.C:
			return nil
		}
	}
	stopPoll := poll
	if stopPoll <= 0 || stopPoll > 100*time.Millisecond {
		stopPoll = 100 * time.Millisecond
	}
	if stopPoll > settle {
		stopPoll = settle
	}
	ticker := time.NewTicker(stopPoll)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return fmt.Errorf("%w: %v", errTrayHostStopped, ctx.Err())
		case <-settleTimer.C:
			if stopRequested() {
				logTrayf(logger, "tray: stop requested while waiting for Explorer taskbar to settle; exiting")
				return errTrayHostStopped
			}
			return nil
		case <-ticker.C:
			if stopRequested() {
				logTrayf(logger, "tray: stop requested while waiting for Explorer taskbar to settle; exiting")
				return errTrayHostStopped
			}
		}
	}
}

func trayIconMetrics(metric func(int) int) (int, int) {
	cx, cy := metric(smCxSmIcon), metric(smCySmIcon)
	if cx <= 0 {
		cx = metric(smCxIcon)
	}
	if cy <= 0 {
		cy = metric(smCyIcon)
	}
	if cx <= 0 {
		cx = 16
	}
	if cy <= 0 {
		cy = 16
	}
	return cx, cy
}

func loadEmbeddedIcon(ico []byte) (windows.Handle, error) {
	cx, cy := trayIconMetrics(func(index int) int {
		v, _, _ := getSystemMetrics.Call(uintptr(index))
		return int(int32(v))
	})
	return loadEmbeddedIconForSize(ico, cx, cy)
}

func loadEmbeddedIconForSize(ico []byte, cx, cy int) (windows.Handle, error) {
	layer, err := selectIconLayer(ico, cx, cy)
	if err != nil {
		return 0, err
	}
	const icoVersion = 0x00030000
	h, _, err := createIconFromResourceEx.Call(
		uintptr(unsafe.Pointer(&layer[0])),
		uintptr(len(layer)),
		1,
		icoVersion,
		uintptr(cx),
		uintptr(cy),
		0,
	)
	runtime.KeepAlive(layer)
	if h == 0 {
		if err == nil || errors.Is(err, windows.ERROR_SUCCESS) {
			return 0, errors.New("CreateIconFromResourceEx returned NULL")
		}
		return 0, err
	}
	return windows.Handle(h), nil
}

func destroyIcon(h windows.Handle) {
	if h != 0 {
		_, _, _ = destroyIconProc.Call(uintptr(h))
	}
}

func selectIconLayer(ico []byte, targetW, targetH int) ([]byte, error) {
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[2:]) != 1 {
		return nil, errors.New("invalid ICO header")
	}
	count := int(binary.LittleEndian.Uint16(ico[4:]))
	if count == 0 || len(ico) < 6+count*16 {
		return nil, errors.New("truncated ICO directory")
	}
	target := max(targetW, targetH)
	bestIdx, bestDim := -1, 0
	for i := range count {
		entry := ico[6+i*16:]
		dim := max(icoDim(entry[0]), icoDim(entry[1]))
		if isBetterIconDim(dim, bestDim, target) {
			bestIdx, bestDim = i, dim
		}
	}
	if bestIdx < 0 {
		return nil, errors.New("empty ICO directory")
	}
	return iconLayerSlice(ico, bestIdx)
}

func icoDim(b byte) int {
	if b == 0 {
		return 256
	}
	return int(b)
}

func isBetterIconDim(dim, best, target int) bool {
	if best == 0 {
		return true
	}
	if dim == target {
		return true
	}
	if best == target {
		return false
	}
	if dim >= target {
		return best < target || dim < best
	}
	return best < target && dim > best
}

func iconLayerSlice(ico []byte, index int) ([]byte, error) {
	entry := ico[6+index*16:]
	length := binary.LittleEndian.Uint32(entry[8:])
	offset := binary.LittleEndian.Uint32(entry[12:])
	if length == 0 || uint64(offset)+uint64(length) > uint64(len(ico)) {
		return nil, errors.New("invalid ICO image bounds")
	}
	return ico[offset : offset+length], nil
}
