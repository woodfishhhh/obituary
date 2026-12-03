//go:build windows

package main

import (
	"context"
	"fmt"
	"os"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	windowsoptions "github.com/wailsapp/wails/v2/pkg/options/windows"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/desktop"
	"github.com/woodfishhhh/obituary/internal/gui"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/userdirs"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

func windowPath(path string) (string, error) { return winfs.Resolve(path) }

func startTrayAsync() {
	go func() {
		home, err := userdirs.Data()
		if err != nil {
			fmt.Fprintln(os.Stderr, "start tray:", err)
			return
		}
		if err := app.Start(home); err != nil {
			fmt.Fprintln(os.Stderr, "start tray:", err)
		}
	}()
}

func platformOptions(api *gui.API, onboarding *Onboarding, width, height int, startTray bool) *options.App {
	var mu sync.Mutex
	var window context.Context
	gui.SetFolderPicker(api, func() (string, error) {
		mu.Lock()
		ctx := window
		mu.Unlock()
		if ctx == nil {
			return "", fmt.Errorf("window is not ready")
		}
		return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{})
	})
	gui.SetTaskbarSetter(api, desktop.SetTaskbar)
	return &options.App{
		Windows: &windowsoptions.Options{WindowClassName: desktop.WindowClass},
		OnDomReady: func(ctx context.Context) {
			cfg, err := config.Load()
			if err == nil {
				err = desktop.SetTaskbar(cfg.UI.Taskbar)
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
		},
		Title: config.UILanguage().Text(i18n.AppName), Width: width, Height: height, MinWidth: 600, MinHeight: 400,
		AssetServer: &assetserver.Options{Assets: assets}, Bind: bindObjects(api, onboarding),
		HideWindowOnClose: false,
		OnStartup: func(ctx context.Context) {
			mu.Lock()
			window = ctx
			mu.Unlock()
			if startTray {
				startTrayAsync()
			}
			app.ObserveUsage()
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			OnSecondInstanceLaunch: func(options.SecondInstanceData) {
				mu.Lock()
				defer mu.Unlock()
				if window == nil {
					return
				}
				runtime.WindowShow(window)
				go app.ObserveUsage()
				runtime.WindowUnminimise(window)
				runtime.WindowSetAlwaysOnTop(window, true)
				runtime.WindowSetAlwaysOnTop(window, false)
			},
		},
	}
}
