//go:build linux && desktop

package main

import (
	"context"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/gui"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

func windowPath(path string) (string, error) { return winfs.Resolve(path) }

func platformOptions(api *gui.API, onboarding *Onboarding, width, height int, _ bool) *options.App {
	var mu sync.Mutex
	var window context.Context
	wirePickers(api, &mu, &window)
	return &options.App{
		Linux: &linux.Options{ProgramName: "obituary"},
		// Keep DisableWebViewDrop false on Linux: GTK unsets drag destinations
		// when disabled, which prevents native drag-data-received callbacks.
		DragAndDrop: &options.DragAndDrop{EnableFileDrop: true},
		Title:       config.UILanguage().Text(i18n.AppName), Width: width, Height: height, MinWidth: 600, MinHeight: 400,
		AssetServer: &assetserver.Options{Assets: assets}, Bind: bindObjects(api, onboarding),
		HideWindowOnClose: false,
		OnStartup: func(ctx context.Context) {
			mu.Lock()
			window = ctx
			mu.Unlock()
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
