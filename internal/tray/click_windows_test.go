//go:build windows

package tray

import (
	"reflect"
	"runtime"
	"sync"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmLButtonDown = 0x0201
	wmRButtonDown = 0x0204
	wmRButtonUp   = 0x0205
	wmCommand     = 0x0111
)

func TestTrayMessageDispatch(t *testing.T) {
	tests := []struct {
		name        string
		msg         uint32
		lParam      uintptr
		wantHandled bool
		wantDblClk  int
	}{
		{"left double click opens panel", wmSystrayMessage, wmLButtonDblClk, true, 1},
		{"left single click swallowed to avoid blocking double click", wmSystrayMessage, wmLButtonUp, true, 0},
		{"right click forwarded to native popup menu", wmSystrayMessage, wmRButtonUp, false, 0},
		{"left button down forwarded", wmSystrayMessage, wmLButtonDown, false, 0},
		{"right button down forwarded", wmSystrayMessage, wmRButtonDown, false, 0},
		{"menu command forwarded", wmCommand, 1, false, 0},
		{"ncdestroy forwarded", wmNCDestroy, 0, false, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			clicks := 0
			got := dispatchTrayMessage(tc.msg, tc.lParam, func() { clicks++ })
			if got != tc.wantHandled || clicks != tc.wantDblClk {
				t.Fatalf("dispatch(%#x, %#x) handled=%v clicks=%d, want handled=%v clicks=%d",
					tc.msg, tc.lParam, got, clicks, tc.wantHandled, tc.wantDblClk)
			}
		})
	}
	if !dispatchTrayMessage(wmSystrayMessage, wmLButtonDblClk, nil) {
		t.Fatal("nil double-click callback should still consume WM_LBUTTONDBLCLK")
	}
	balloonClicks := 0
	if !dispatchTrayMessageWithBalloon(wmSystrayMessage, ninBalloonUserClick, nil, func() { balloonClicks++ }) || balloonClicks != 1 {
		t.Fatalf("balloon click dispatch failed: count=%d", balloonClicks)
	}
	if !dispatchTrayMessageWithBalloon(wmSystrayMessage, ninBalloonUserClick, nil, nil) {
		t.Fatal("nil balloon callback should still consume NIN_BALLOONUSERCLICK")
	}
}

type forwardedMessage struct {
	msg    uint32
	lParam uintptr
}

var (
	testWndMu       sync.Mutex
	testWndPrev     uintptr
	testWndMessages []forwardedMessage
	testWndOnce     sync.Once
	testWndProcPtr  uintptr

	testTaskbarWndMu   sync.Mutex
	testTaskbarPrev    uintptr
	testTaskbarMsg     uint32
	testTaskbarRecord  func(string)
	testTaskbarWndOnce sync.Once
	testTaskbarWndProc uintptr
)

func testOrigWndProc(hwnd windows.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	testWndMu.Lock()
	if msg == wmSystrayMessage || msg == wmCommand || msg == wmNCDestroy {
		testWndMessages = append(testWndMessages, forwardedMessage{msg: msg, lParam: lParam})
	}
	prev := testWndPrev
	testWndMu.Unlock()
	ret, _, _ := callWindowProcW.Call(prev, uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}

func testTaskbarOrigWndProc(hwnd windows.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	testTaskbarWndMu.Lock()
	prev := testTaskbarPrev
	targetMsg := testTaskbarMsg
	record := testTaskbarRecord
	testTaskbarWndMu.Unlock()
	if targetMsg != 0 && msg == targetMsg && record != nil {
		record("origWndProc")
	}
	ret, _, _ := callWindowProcW.Call(prev, uintptr(hwnd), uintptr(msg), wParam, lParam)
	return ret
}

func newMessageOnlyWindow(t *testing.T) windows.Handle {
	t.Helper()
	className, err := windows.UTF16PtrFromString("STATIC")
	if err != nil {
		t.Fatal(err)
	}
	const hwndMessage = ^uintptr(2) // HWND_MESSAGE (-3)
	createWindowExW := clickUser32.NewProc("CreateWindowExW")
	hwnd, _, err := createWindowExW.Call(
		0, uintptr(unsafe.Pointer(className)), 0, 0,
		0, 0, 0, 0, hwndMessage, 0, 0, 0,
	)
	if hwnd == 0 {
		t.Fatalf("CreateWindowExW: %v", err)
	}
	destroyWindow := clickUser32.NewProc("DestroyWindow")
	t.Cleanup(func() { destroyWindow.Call(hwnd) })
	return windows.Handle(hwnd)
}

func TestSubclassWindowDispatchesTrayMessages(t *testing.T) {
	runtime.LockOSThread()
	t.Cleanup(runtime.UnlockOSThread)

	hwnd := newMessageOnlyWindow(t)
	testWndOnce.Do(func() { testWndProcPtr = windows.NewCallback(testOrigWndProc) })
	basePrev, err := setWindowProc(hwnd, testWndProcPtr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = setWindowProc(hwnd, basePrev) }()
	testWndMu.Lock()
	testWndPrev = basePrev
	testWndMessages = nil
	testWndMu.Unlock()

	dblClicks, balloonClicks := 0, 0
	uninstall, err := attachTrayHook(hwnd, func() { dblClicks++ }, func() { balloonClicks++ })
	if err != nil {
		t.Fatal(err)
	}
	defer uninstall()

	sendMessageW := clickUser32.NewProc("SendMessageW")
	send := func(msg uint32, wParam, lParam uintptr) {
		sendMessageW.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	}

	// Full Windows double-click sequence, balloon click, and right-click for the menu.
	send(wmSystrayMessage, 100, wmLButtonDown)
	send(wmSystrayMessage, 100, wmLButtonUp)
	send(wmSystrayMessage, 100, wmLButtonDblClk)
	send(wmSystrayMessage, 100, ninBalloonUserClick)
	send(wmSystrayMessage, 100, wmLButtonUp)
	send(wmSystrayMessage, 100, wmRButtonDown)
	send(wmSystrayMessage, 100, wmRButtonUp)

	if dblClicks != 1 || balloonClicks != 1 {
		t.Fatalf("double-click=%d balloon-click=%d, want 1 and 1", dblClicks, balloonClicks)
	}
	testWndMu.Lock()
	got := append([]forwardedMessage(nil), testWndMessages...)
	testWndMessages = nil
	testWndMu.Unlock()
	want := []forwardedMessage{
		{wmSystrayMessage, wmLButtonDown},
		{wmSystrayMessage, wmRButtonDown},
		{wmSystrayMessage, wmRButtonUp},
	}
	if len(got) != len(want) {
		t.Fatalf("forwarded = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("forwarded[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}

	// Restoring the original WndProc lets WM_LBUTTONUP reach it again.
	uninstall()
	send(wmSystrayMessage, 100, wmLButtonUp)
	testWndMu.Lock()
	afterUninstall := append([]forwardedMessage(nil), testWndMessages...)
	testWndMu.Unlock()
	if len(afterUninstall) != 1 || afterUninstall[0] != (forwardedMessage{wmSystrayMessage, wmLButtonUp}) {
		t.Fatalf("after uninstall forwarded = %+v", afterUninstall)
	}
	if activeTrayHook.Load() != nil {
		t.Fatal("activeTrayHook not cleared after uninstall")
	}
}

func TestSubclassWindowForwardsAndDispatchesTaskbarCreated(t *testing.T) {
	cases := []struct {
		name           string
		swallowTaskbar bool
		wantOrder      []string
	}{
		{
			name:           "swallowTaskbar keeps single writer and blocks systray blank NIM_ADD",
			swallowTaskbar: true,
			wantOrder:      []string{"onTaskbarCreated"},
		},
		{
			name:           "fallback mode forwards TaskbarCreated before resync",
			swallowTaskbar: false,
			wantOrder:      []string{"origWndProc", "onTaskbarCreated"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			runtime.LockOSThread()
			t.Cleanup(runtime.UnlockOSThread)

			hwnd := newMessageOnlyWindow(t)
			const fakeTaskbarMsg = 0xC123
			var orderMu sync.Mutex
			var callOrder []string
			recordCall := func(name string) {
				orderMu.Lock()
				callOrder = append(callOrder, name)
				orderMu.Unlock()
			}
			origPrev, err := getWindowProc(hwnd)
			if err != nil {
				t.Fatal(err)
			}
			testTaskbarWndMu.Lock()
			testTaskbarPrev = origPrev
			testTaskbarMsg = fakeTaskbarMsg
			testTaskbarRecord = recordCall
			testTaskbarWndMu.Unlock()
			defer func() {
				testTaskbarWndMu.Lock()
				testTaskbarRecord = nil
				testTaskbarWndMu.Unlock()
			}()

			testTaskbarWndOnce.Do(func() { testTaskbarWndProc = windows.NewCallback(testTaskbarOrigWndProc) })
			actualPrev, err := setWindowProc(hwnd, testTaskbarWndProc)
			if err != nil {
				t.Fatal(err)
			}
			if actualPrev != origPrev {
				testTaskbarWndMu.Lock()
				testTaskbarPrev = actualPrev
				testTaskbarWndMu.Unlock()
			}
			defer func() { _, _ = setWindowProc(hwnd, actualPrev) }()

			uninstall, err := attachTrayHookWithTaskbar(hwnd, fakeTaskbarMsg, nil, nil, func() {
				recordCall("onTaskbarCreated")
			}, tc.swallowTaskbar)
			if err != nil {
				t.Fatal(err)
			}
			defer uninstall()

			sendMessageW := clickUser32.NewProc("SendMessageW")
			sendMessageW.Call(uintptr(hwnd), fakeTaskbarMsg, 0, 0)

			orderMu.Lock()
			gotOrder := append([]string(nil), callOrder...)
			orderMu.Unlock()
			if !reflect.DeepEqual(gotOrder, tc.wantOrder) {
				t.Fatalf("call order = %v, want %v", gotOrder, tc.wantOrder)
			}
		})
	}
}
