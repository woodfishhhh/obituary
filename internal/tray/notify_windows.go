//go:build windows

package tray

import (
	"sync"

	"github.com/woodfishhhh/obituary/internal/app"
)

var (
	notifyPageMu   sync.RWMutex
	lastNotifyPage string
)

func recordNotificationPage(page string) {
	notifyPageMu.Lock()
	lastNotifyPage = normalizeNotificationPage(page)
	notifyPageMu.Unlock()
}

func latestNotificationPage() string {
	notifyPageMu.RLock()
	page := lastNotifyPage
	notifyPageMu.RUnlock()
	return page
}

func sendBalloonNotification(n app.Notification, send func(title, text string) error) error {
	page := normalizeNotificationPage(n.Page)
	recordNotificationPage(page)
	if err := send(n.Title, n.Body); err != nil {
		recordNotificationPage("")
		return err
	}
	return nil
}

func deliverNotification(n app.Notification) error {
	return sendBalloonNotification(n, showBalloon)
}
