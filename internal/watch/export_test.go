package watch

import (
	"context"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	coreledger "github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

func RunWithSource(ctx context.Context, svc *lifecycle.Service, add, remove func(string) error, close func() error, events <-chan fsnotify.Event, errs <-chan error) error {
	return run(ctx, svc, time.Hour, nil, watchSource{add, remove, close, events, errs})
}

func SetMaxRecursiveWalkEntries(t *testing.T, n int) {
	t.Helper()
	previous := recursiveWalkLimit
	recursiveWalkLimit = n
	t.Cleanup(func() { recursiveWalkLimit = previous })
}

func RunWithSourceAndInterval(ctx context.Context, svc *lifecycle.Service, interval time.Duration, add, remove func(string) error, close func() error, events <-chan fsnotify.Event, errs <-chan error) error {
	return run(ctx, svc, interval, nil, watchSource{add, remove, close, events, errs})
}

func SetRecursiveRescanCooldown(t *testing.T, d time.Duration) {
	t.Helper()
	previous := recursiveRescanCooldown
	recursiveRescanCooldown = d
	t.Cleanup(func() { recursiveRescanCooldown = previous })
}

func RecursivePathKeyForTest(path string) string { return recursivePathKey(path) }

func NormalizeExtendedPathForTest(path string) string { return normalizeExtendedPath(path) }

func NextPendingCooldownFloorForTest(elapsed time.Duration) time.Duration {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	r := &resident{
		lastRecursiveScan: map[int64]time.Time{1: now.Add(-elapsed)},
		pendingRecursive:  map[int64]bool{1: true},
		now:               func() time.Time { return now },
	}
	return r.nextPendingCooldown()
}

func RefreshDowngradeClearsPendingForTest(svc *lifecycle.Service, p coreledger.WatchPolicy) bool {
	r := &resident{
		svc:               svc,
		watcher:           watchSource{Add: func(string) error { return nil }, Remove: func(string) error { return nil }, Close: func() error { return nil }},
		policies:          map[int64]coreledger.WatchPolicy{p.ID: {ID: p.ID, Path: p.Path, Scope: coreledger.WatchScopeRecursive}},
		lastRecursiveScan: map[int64]time.Time{p.ID: time.Now()},
		pendingRecursive:  map[int64]bool{p.ID: true},
		now:               time.Now,
	}
	r.refresh(false, false)
	return !r.pendingRecursive[p.ID]
}
