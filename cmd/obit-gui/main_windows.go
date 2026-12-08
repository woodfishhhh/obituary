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
	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/desktop"
	"github.com/woodfishhhh/obituary/internal/gui"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/userdirs"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

func windowPath(path string) (string, error) { return winfs.Resolve(path) }

func startTrayAsync(ctx context.Context) {
	go func() {
		if ctx.Err() != nil {
			return
		}
		home, err := userdirs.Data()
		if err != nil {
			fmt.Fprintln(os.Stderr, "start tray:", err)
			return
		}
		if ctx.Err() != nil {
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
	wirePickers(api, &mu, &window)
	gui.SetTaskbarSetter(api, desktop.SetTaskbar)
	return &options.App{
		Windows: &windowsoptions.Options{WindowClassName: desktop.WindowClass},
		// Keep DisableWebViewDrop false on Windows: WebView2 resolves native file
		// paths through DOM drop events, and Wails' JS drop handler prevents
		// navigation while preserving internal Calendar card drag-and-drop.
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: true},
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
				startTrayAsync(ctx)
			}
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
