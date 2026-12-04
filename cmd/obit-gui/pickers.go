//go:build windows || ((linux || darwin) && desktop)

package main

import (
	"context"
	"fmt"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/woodfishhhh/obituary/internal/gui"
)

func wirePickers(api *gui.API, mu *sync.Mutex, window *context.Context) {
	current := func() (context.Context, error) {
		mu.Lock()
		ctx := *window
		mu.Unlock()
		if ctx == nil {
			return nil, fmt.Errorf("window is not ready")
		}
		return ctx, nil
	}
	gui.SetFolderPicker(api, func() (string, error) {
		ctx, err := current()
		if err != nil {
			return "", err
		}
		return runtime.OpenDirectoryDialog(ctx, runtime.OpenDialogOptions{})
	})
	gui.SetFilesPicker(api, func() ([]string, error) {
		ctx, err := current()
		if err != nil {
			return nil, err
		}
		return runtime.OpenMultipleFilesDialog(ctx, runtime.OpenDialogOptions{})
	})
}
