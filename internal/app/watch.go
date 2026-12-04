package app

import (
	"context"
	"log"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/userdirs"
	"github.com/woodfishhhh/obituary/internal/watch"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

// WatchFolders is the tray/resident integration point. Cancel ctx and wait for
// its return before closing the application; errors are reported without UI.
func WatchFolders(ctx context.Context, svc *lifecycle.Service, report func(error)) error {
	return watch.Run(ctx, svc, 5*time.Minute, report)
}

func startFolderWatch(svc *lifecycle.Service, logger *log.Logger) func() {
	ctx, cancel := context.WithCancel(svc.Store.Context())
	done := make(chan struct{})
	report := func(err error) { logger.Printf("watch: %v", err) }
	go func() {
		defer close(done)
		if err := WatchFolders(ctx, svc, report); err != nil {
			report(err)
		}
	}()
	return func() {
		cancel()
		<-done
	}
}

func appendUserWatchDirs(keep, watchAllowed, desktopDirs []string) ([]string, []string, []string) {
	if path, err := userdirs.Downloads(); err == nil && path != "" {
		keep = append(keep, path)
		watchAllowed = append(watchAllowed, path)
	}
	if path, err := userdirs.Desktop(); err == nil && path != "" {
		keep = append(keep, path)
		watchAllowed = append(watchAllowed, path)
		desktopDirs = append(desktopDirs, path)
	}
	if path, err := userdirs.Screenshots(); err == nil && path != "" {
		keep = append(keep, path)
		watchAllowed = append(watchAllowed, path)
	}
	return keep, watchAllowed, desktopDirs
}

func allowWatchContainers(g guard.Guard, watchAllowed, desktopDirs []string) guard.Guard {
	for _, path := range watchAllowed {
		g.WatchAllowed = append(g.WatchAllowed, path)
		if real, err := winfs.Canonical(path); err == nil {
			g.WatchAllowed = append(g.WatchAllowed, real)
		}
	}
	for _, path := range desktopDirs {
		g.DesktopDirs = append(g.DesktopDirs, path)
		if real, err := winfs.Canonical(path); err == nil {
			g.DesktopDirs = append(g.DesktopDirs, real)
		}
	}
	return g
}
