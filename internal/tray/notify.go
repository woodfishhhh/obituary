//go:build windows || ((darwin || linux) && desktop)

package tray

import "github.com/woodfishhhh/obituary/internal/app"

type trayNotifier struct {
	send func(app.Notification) error
}

func newTrayNotifier(send func(app.Notification) error) app.Notifier {
	if send == nil {
		send = deliverNotification
	}
	return trayNotifier{send: send}
}

func (n trayNotifier) Notify(msg app.Notification) error {
	return n.send(msg)
}
