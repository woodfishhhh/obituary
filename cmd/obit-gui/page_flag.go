//go:build windows || ((linux || darwin) && desktop)

package main

import (
	"context"
	"flag"
	"strings"
	"sync"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/gui"
)

func registerPageFlag(flags *flag.FlagSet) *string {
	return flags.String("page", "", "open at a specific tab or view: upcoming, graveyard, decisions, settings, or radar")
}

func normalizePageFlag(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "upcoming", "graveyard", "decisions", "settings", "radar":
		return strings.ToLower(strings.TrimSpace(raw))
	default:
		return ""
	}
}

func parsePageFromArgs(args []string) string {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if val, ok := strings.CutPrefix(arg, "--page="); ok {
			return normalizePageFlag(val)
		}
		if val, ok := strings.CutPrefix(arg, "-page="); ok {
			return normalizePageFlag(val)
		}
		if (arg == "--page" || arg == "-page") && i+1 < len(args) {
			return normalizePageFlag(args[i+1])
		}
	}
	return ""
}

func onSecondInstance(mu *sync.Mutex, window *context.Context, api *gui.API, data options.SecondInstanceData) {
	mu.Lock()
	ctx := *window
	mu.Unlock()
	if page := parsePageFromArgs(data.Args); page != "" {
		api.SetInitialPage(page)
		if ctx != nil {
			runtime.EventsEmit(ctx, "obit:navigate", page)
		}
	}
	if ctx == nil {
		return
	}
	runtime.WindowShow(ctx)
	go app.ObserveUsage()
	runtime.WindowUnminimise(ctx)
	runtime.WindowSetAlwaysOnTop(ctx, true)
	runtime.WindowSetAlwaysOnTop(ctx, false)
}
