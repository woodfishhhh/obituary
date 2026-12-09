package tray

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
	"unsafe"

	"github.com/fsnotify/fsnotify"
	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/desktop"
	"golang.org/x/sys/windows"
)

// fyne.io/systray has no visibility API. NIF_STATE changes only visibility of
// its current-process icon (the pinned library's window class and ID).
// The native message loop and resident retain their lifetime independently.
type iconState struct {
	Size                uint32
	Window              windows.Handle
	ID, Flags, Callback uint32
	Icon                windows.Handle
	Tip                 [128]uint16
	State, Mask         uint32
	Info                [256]uint16
	TimeoutOrVersion    uint32
	InfoTitle           [64]uint16
	InfoFlags           uint32
	GUID                windows.GUID
	BalloonIcon         windows.Handle
}

func setVisible(enabled bool) error {
	data := iconState{Flags: 8, Mask: 1} // NIF_STATE, NIS_HIDDEN
	if !enabled {
		data.State = 1
	}
	return modifyIcon(data)
}

// showBalloon reports a menu action's result from the icon. Windows 10 and 11
// show it as a toast, which needs no registered AppUserModelID this way: the
// header carries obitd.exe's FileDescription and icon (scripts/winres), and
// NIIF_USER with no balloon icon puts the tray's own icon in the body.
func balloonIconData(title, text string) iconState {
	data := iconState{Flags: 0x10, InfoFlags: 0x34} // NIF_INFO; NIIF_USER | NIIF_NOSOUND | NIIF_LARGE_ICON
	copy(data.InfoTitle[:len(data.InfoTitle)-1], utf16.Encode([]rune(title)))
	copy(data.Info[:len(data.Info)-1], utf16.Encode([]rune(text)))
	return data
}

func showBalloon(title, text string) error {
	return modifyIcon(balloonIconData(title, text))
}

func modifyIcon(data iconState) error {
	hwnd, err := desktop.OwnWindow("SystrayClass")
	if err != nil {
		return err
	}
	data.Window, data.ID = hwnd, 100
	data.Size = uint32(unsafe.Sizeof(data))
	return shellNotifyIcon(nimModify, &data)
}

func logTrayf(logger *log.Logger, format string, args ...any) {
	if logger != nil {
		logger.Printf(format, args...)
	}
}

// startConfigWatcher registers the fsnotify watcher synchronously before
// returning so callers can read initial state without missing concurrent edits.
func startConfigWatcher(ctx context.Context, path string, onChange func(), logger *log.Logger) func() {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		logTrayf(logger, "tray visibility: %v", err)
		return func() {}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		logTrayf(logger, "tray visibility: %v", err)
	} else if err := w.Add(filepath.Dir(path)); err != nil {
		logTrayf(logger, "tray visibility: %v", err)
	}
	done := make(chan struct{})
	go pumpConfigWatcher(ctx, w, path, onChange, logger, done)
	return func() { <-done }
}

func pumpConfigWatcher(ctx context.Context, w *fsnotify.Watcher, path string, onChange func(), logger *log.Logger, done chan struct{}) {
	defer close(done)
	defer w.Close()
	base := filepath.Base(path)
	for {
		select {
		case <-ctx.Done():
			return
		case event := <-w.Events:
			if ctx.Err() != nil {
				return
			}
			if strings.EqualFold(filepath.Base(event.Name), base) {
				onChange()
			}
		case err := <-w.Errors:
			if ctx.Err() != nil {
				return
			}
			logTrayf(logger, "tray visibility: %v", err)
			onChange() // events may have been lost
		}
	}
}

// watchVisibility applies [ui] tray now and whenever the file at path
// changes. The OS reports the change, so an idle tray reads nothing.
func watchVisibility(ctx context.Context, path string, load func() (bool, error), apply func(bool) error, logger *log.Logger) {
	refresh := func() {
		enabled, err := load()
		if err == nil {
			err = apply(enabled)
		}
		if err != nil {
			logTrayf(logger, "tray visibility: %v", err)
		}
	}
	wait := startConfigWatcher(ctx, path, refresh, logger)
	refresh()
	wait()
}

func loadTrayVisibility() (bool, error) {
	cfg, err := config.Load()
	return cfg.UI.Tray, err
}

func startTrayConfigWatcher(ctx context.Context, onChange func(), logger *log.Logger) func() {
	path, err := config.Path()
	if err != nil {
		logTrayf(logger, "tray visibility: %v", err)
		return func() {}
	}
	return startConfigWatcher(ctx, path, onChange, logger)
}
