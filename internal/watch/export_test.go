package watch

import (
	"context"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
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
