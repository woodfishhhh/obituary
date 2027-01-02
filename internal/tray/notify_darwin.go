//go:build darwin && desktop

package tray

/*
#cgo darwin CFLAGS: -x objective-c -fobjc-arc
#cgo darwin LDFLAGS: -framework Foundation -framework UserNotifications
#include <stdlib.h>

extern void obitEnsureNotificationDelegate(void);
extern void obitPostNotification(const char *title, const char *text, const char *page);
*/
import "C"

import (
	"sync"
	"unsafe"

	"github.com/woodfishhhh/obituary/internal/app"
)

var (
	darwinNotifyClickMu      sync.RWMutex
	darwinNotifyClickHandler func(string)
)

func setDarwinNotificationClickHandler(fn func(string)) {
	darwinNotifyClickMu.Lock()
	darwinNotifyClickHandler = fn
	darwinNotifyClickMu.Unlock()
}

func dispatchDarwinNotificationClick(raw string) bool {
	page := normalizeNotificationPage(raw)
	if page == "" {
		return false
	}
	darwinNotifyClickMu.RLock()
	handler := darwinNotifyClickHandler
	darwinNotifyClickMu.RUnlock()
	if handler == nil {
		return false
	}
	handler(page)
	return true
}

//export obitHandleDarwinNotificationClick
func obitHandleDarwinNotificationClick(page *C.char) {
	if page == nil {
		return
	}
	dispatchDarwinNotificationClick(C.GoString(page))
}

func initDarwinNotifications(onClick func(string)) {
	setDarwinNotificationClickHandler(onClick)
	C.obitEnsureNotificationDelegate()
}

func postDarwinNotification(title, text, page string) error {
	titlePtr := C.CString(title)
	defer C.free(unsafe.Pointer(titlePtr))
	textPtr := C.CString(text)
	defer C.free(unsafe.Pointer(textPtr))
	pagePtr := C.CString(normalizeNotificationPage(page))
	defer C.free(unsafe.Pointer(pagePtr))
	C.obitPostNotification(titlePtr, textPtr, pagePtr)
	return nil
}

func showBalloon(title, text string) error {
	return postDarwinNotification(title, text, "")
}

func deliverNotification(n app.Notification) error {
	return postDarwinNotification(n.Title, n.Body, n.Page)
}
