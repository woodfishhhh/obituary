//go:build darwin && desktop

package main

// #include <fcntl.h>
// #include <sys/param.h>
// static int windowPathForFD(int fd, char *buf) { return fcntl(fd, F_GETPATH, buf); }
import "C"

import (
	"context"
	"log"
	"os"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/gui"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/userdirs"
)

// EvalSymlinks alone preserves user-supplied case on a case-insensitive APFS volume.
func windowPath(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	var buf [C.MAXPATHLEN]C.char
	if rc, err := C.windowPathForFD(C.int(f.Fd()), &buf[0]); rc < 0 {
		return "", err
	}
	return C.GoString(&buf[0]), nil
}

func platformOptions(api *gui.API, onboarding *Onboarding, width, height int, _ bool) *options.App {
	var mu sync.Mutex
	var window context.Context
	wirePickers(api, &mu, &window)
	return &options.App{
		Mac: &mac.Options{TitleBar: mac.TitleBarDefault()},
		// Enable native file drops while keeping internal HTML5 Calendar drag-and-drop active.
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: true},
		Title:       config.UILanguage().Text(i18n.AppName), Width: width, Height: height, MinWidth: 600, MinHeight: 400,
		AssetServer: &assetserver.Options{Assets: assets}, Bind: bindObjects(api, onboarding),
		HideWindowOnClose: false,
		OnStartup: func(ctx context.Context) {
			mu.Lock()
			window = ctx
			mu.Unlock()
			go func() {
				if ctx.Err() != nil {
					return
				}
				home, err := userdirs.Data()
				if err == nil && ctx.Err() == nil {
					err = app.Start(home)
				}
				if err != nil {
					log.Printf("start menu bar: %v", err)
				}
			}()
			app.ObserveUsage()
		},
		OnShutdown: func(context.Context) {
			gui.Close(api)
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			OnSecondInstanceLaunch: func(data options.SecondInstanceData) {
				onSecondInstance(&mu, &window, api, data)
			},
		},
	}
}
