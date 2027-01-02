//go:build darwin && desktop

package tray

import (
	"context"
	_ "embed"
	"log"
	"os/exec"
	"path/filepath"
	"strings"

	"fyne.io/systray"
)

// Embedded PNG icon used as a template for the macOS menu bar.
//
//go:embed obituary.png
var icon []byte

const (
	localizeSetsPaused = false
	refreshAfterPause  = true
	trayReadyTimeout   = 0
)

func watcherAvailable() bool                  { return true }
func setTrayIcon()                            { systray.SetTemplateIcon(icon, icon) }
func setTrayTooltip(tip string)               { systray.SetTooltip(tip) }
func setTrayTitle(title string)               { systray.SetTitle(title) }
func prepareTrayRun() (func(), chan struct{}) { return func() {}, nil }
func recordTrayMainThread()                   {}
func waitForTrayHost(_ context.Context, stopRequested func() bool, _ *log.Logger) error {
	if stopRequested != nil && stopRequested() {
		return errTrayHostStopped
	}
	return nil
}
func abortUnreadyTray(<-chan struct{})                     {}
func trayLoopCancel(context.CancelFunc) context.CancelFunc { return nil }

func onTrayReady(ctx context.Context, cancel context.CancelFunc, m *menu, _ *log.Logger) {
	initDarwinNotifications(m.triggerNotificationPage)
	// systray drops clicks with no receiver. Quit must work during a menu refresh.
	go func() {
		defer setDarwinNotificationClickHandler(nil)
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
	return filepath.Join(darwinAppGUIDir(daemon), "obit-gui")
}

func startGUI(path string, args ...string) error {
	cmd := exec.Command(path, args...)
	if bundle, ok := strings.CutSuffix(path, "/Contents/MacOS/obit-gui"); ok && filepath.Ext(bundle) == ".app" {
		// Let the GUI route by ledger; Launch Services otherwise reuses any running bundle.
		openArgs := []string{"-n", bundle}
		if len(args) > 0 {
			openArgs = append(openArgs, "--args")
			openArgs = append(openArgs, args...)
		}
		cmd = exec.Command("/usr/bin/open", openArgs...)
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	return cmd.Process.Release()
}

func directoryCommand(path string) (*exec.Cmd, error) {
	return exec.Command("/usr/bin/open", path), nil
}
