//go:build linux && desktop

package tray

import (
	"context"
	_ "embed"
	"log"
	"os/exec"
	"path/filepath"

	"fyne.io/systray"
	"github.com/godbus/dbus/v5"
	"github.com/woodfishhhh/obituary/internal/app"
)

// Embedded Linux PNG icon from docs/assets/brand/obituary-icon-128.png.
//
//go:embed obituary.png
var icon []byte

const (
	localizeSetsPaused = false
	refreshAfterPause  = true
	trayReadyTimeout   = 0
)

func watcherAvailable() bool {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return false
	}
	defer conn.Close()
	return conn.Object("org.kde.StatusNotifierWatcher", "/StatusNotifierWatcher").Call("org.freedesktop.DBus.Peer.Ping", 0).Err == nil
}

func setTrayIcon()              { systray.SetIcon(icon) }
func setTrayTooltip(tip string) { systray.SetTooltip(tip) }
func setTrayTitle(string)       {}
func recordTrayMainThread()     {}
func waitForTrayHost(_ context.Context, stopRequested func() bool, _ *log.Logger) error {
	if stopRequested != nil && stopRequested() {
		return errTrayHostStopped
	}
	return nil
}
func abortUnreadyTray(<-chan struct{}) {}

func prepareTrayRun() (func(), chan struct{}) {
	// Register Activate before systray.Run so ItemIsMenu is exported as false
	// without racing nativeStart while Menu stays available for right-click.
	activate := make(chan struct{}, 1)
	systray.SetOnTapped(func() {
		select {
		case activate <- struct{}{}:
		default:
		}
	})
	return func() { systray.SetOnTapped(nil) }, activate
}

func trayLoopCancel(context.CancelFunc) context.CancelFunc { return nil }

func onTrayReady(ctx context.Context, cancel context.CancelFunc, m *menu, _ *log.Logger) {
	// systray drops clicks with no receiver. Quit must work during a menu refresh.
	go func() {
		select {
		case <-ctx.Done():
		case <-m.quit.clicks():
			cancel()
		}
	}()
}

func (m *menu) run(ctx context.Context, changed <-chan struct{}, logger *log.Logger) {
	m.runLoop(ctx, nil, changed, logger)
}

func guiBinaryPath(daemon string) string {
	return filepath.Join(filepath.Dir(daemon), "obit-gui")
}

func startGUI(path string, args ...string) error {
	cmd := exec.Command(path, args...)
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func directoryCommand(path string) (*exec.Cmd, error) {
	return exec.Command("xdg-open", path), nil
}

func showBalloon(title, text string) error {
	conn, err := dbus.ConnectSessionBus()
	if err != nil {
		return err
	}
	defer conn.Close()
	hints := map[string]dbus.Variant{
		"suppress-sound": dbus.MakeVariant(true),
		"urgency":        dbus.MakeVariant(byte(0)),
	}
	var id uint32
	return conn.Object("org.freedesktop.Notifications", "/org/freedesktop/Notifications").Call(
		"org.freedesktop.Notifications.Notify", 0, "obituary", uint32(0), "obituary", title, text, []string{}, hints, int32(5000),
	).Store(&id)
}

func deliverNotification(n app.Notification) error {
	return showBalloon(n.Title, n.Body)
}
