package watch_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/watch"
)

func TestRunDrainsEventsDuringAddAndClose(t *testing.T) {
	svc, _ := fixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(chan fsnotify.Event)
	errs := make(chan error)
	entered := make(chan struct{})
	release := make(chan struct{})
	add := func(string) error {
		close(entered)
		select {
		case events <- fsnotify.Event{Name: filepath.Join(svc.Store.Home, "store.json")}:
		case <-release:
		}
		return nil
	}
	closeWatcher := func() error {
		select {
		case events <- fsnotify.Event{}:
		case <-release:
		}
		close(events)
		close(errs)
		return nil
	}
	done := make(chan error, 1)
	go func() {
		done <- watch.RunWithSource(ctx, svc, add, func(string) error { return nil }, closeWatcher, events, errs)
	}()
	<-entered
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(250 * time.Millisecond):
		close(release)
		<-done
		t.Fatal("event reader and Add/Close wait on each other during cancellation")
	}
}

func TestRunDiscoversEventsAndPolicyChangesWithoutTick(t *testing.T) {
	if testing.Short() {
		t.Skip("too slow for testing.Short")
	}

	svc, dir := fixture(t)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	done := make(chan error, 1)
	errs := make(chan error, 32)
	go func() {
		done <- watch.Run(ctx, svc, time.Hour, func(err error) {
			select {
			case errs <- err:
			default:
			}
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if err != nil {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("watch did not stop after cancellation")
		}
	})
	if _, err := svc.SetWatch(dir, "30d", ledger.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	approvePolicies(t, svc)
	write(t, filepath.Join(dir, "ready.txt"))
	waitItems(t, ctx, svc, 1)
	write(t, filepath.Join(dir, "event.txt"))
	waitItems(t, ctx, svc, 2)
	// ReadDirectoryChangesW and policy changes, not the hour-long scan timer,
	// must discover this directory and then its next file.
	second := filepath.Join(filepath.Dir(dir), "second")
	write(t, filepath.Join(second, "existing.txt"))
	if _, err := svc.SetWatch(second, "1d", ledger.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	approvePolicies(t, svc)
	waitItems(t, ctx, svc, 3)
	write(t, filepath.Join(second, "event.txt"))
	waitItems(t, ctx, svc, 4)
	if err := svc.RemoveWatch(dir); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "after-removal.txt"))
	waitItems(t, ctx, svc, 2)
	select {
	case err := <-errs:
		t.Fatal(err)
	default:
	}
}

func waitItems(t *testing.T, ctx context.Context, svc *lifecycle.Service, count int) {
	t.Helper()
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	for {
		st, err := svc.Store.Read()
		if err != nil {
			t.Fatal(err)
		}
		if len(st.Items) == count {
			return
		}
		select {
		case <-ctx.Done():
			t.Fatalf("expected %d registrations, got %d: %v", count, len(st.Items), ctx.Err())
		case <-ticker.C:
		}
	}
}

// Agents commit the ledger constantly; those commits re-check the policies
// but never rescan the watched folders, which only their own events do.
func TestLedgerCommitsDoNotRescanFolders(t *testing.T) {
	svc, dir := fixture(t)
	if _, err := svc.SetWatch(dir, "30d", ledger.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	approvePolicies(t, svc)
	write(t, filepath.Join(dir, "early.txt"))
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	events, errs := make(chan fsnotify.Event), make(chan error)
	add := func(string) error { return nil }
	closeWatcher := func() error { close(events); close(errs); return nil }
	done := make(chan error, 1)
	go func() {
		done <- watch.RunWithSource(ctx, svc, add, func(string) error { return nil }, closeWatcher, events, errs)
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	waitItems(t, ctx, svc, 1) // the first scan is over
	late := filepath.Join(dir, "late.txt")
	write(t, late)
	for range 1000 {
		events <- fsnotify.Event{Name: filepath.Join(svc.Store.Home, "store.json"), Op: fsnotify.Write}
	}
	time.Sleep(time.Second)
	if st, err := svc.Store.Read(); err != nil || len(st.Items) != 1 {
		t.Fatalf("a ledger commit rescanned the folder: %v %+v", err, st.Items)
	}
	events <- fsnotify.Event{Name: late, Op: fsnotify.Create}
	waitItems(t, ctx, svc, 2)
}

func TestRunWatchesAndUnwatchesIgnoreDirAncestors(t *testing.T) {
	svc, dir := fixture(t)
	write(t, filepath.Join(dir, "android", "ndk", "deps", "keep.jar"))
	write(t, filepath.Join(dir, "android", "ndk", "temp.bin"))
	p, err := svc.SetWatchWithFilters(dir, "1d", ledger.WatchFirstSeen, ledger.WatchFilters{
		IgnoreDirs: []string{"android/ndk/deps"},
	})
	if err != nil {
		t.Fatal(err)
	}
	approvePolicies(t, svc)

	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	events, errs := make(chan fsnotify.Event), make(chan error)
	added := make(chan string, 16)
	removed := make(chan string, 16)
	addFn := func(path string) error { added <- path; return nil }
	removeFn := func(path string) error { removed <- path; return nil }
	closeWatcher := func() error { close(events); close(errs); return nil }
	done := make(chan error, 1)
	go func() {
		done <- watch.RunWithSource(ctx, svc, addFn, removeFn, closeWatcher, events, errs)
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()

	waitItems(t, ctx, svc, 1)
	wantWatched := map[string]bool{
		filepath.Clean(dir):                                  false,
		filepath.Clean(filepath.Join(dir, "android")):        false,
		filepath.Clean(filepath.Join(dir, "android", "ndk")): false,
	}
	deadline := time.After(3 * time.Second)
	for {
		allFound := true
		for _, ok := range wantWatched {
			if !ok {
				allFound = false
				break
			}
		}
		if allFound {
			break
		}
		select {
		case pth := <-added:
			clean := filepath.Clean(pth)
			if _, ok := wantWatched[clean]; ok {
				wantWatched[clean] = true
			}
		case <-deadline:
			t.Fatalf("expected root and drill-down ancestors to be watched: %+v", wantWatched)
		}
	}

	// Clearing IgnoreDirs (approved) + notifying ledger drops ancestor watches.
	if _, err := svc.UpdateWatchFiltersApproved(p.ID, ledger.WatchFilters{}); err != nil {
		t.Fatal(err)
	}
	events <- fsnotify.Event{Name: filepath.Join(svc.Store.Home, "store.json"), Op: fsnotify.Write}
	wantRemoved := map[string]bool{
		filepath.Clean(filepath.Join(dir, "android")):        false,
		filepath.Clean(filepath.Join(dir, "android", "ndk")): false,
	}
	deadline = time.After(5 * time.Second)
	for {
		allRemoved := true
		for _, ok := range wantRemoved {
			if !ok {
				allRemoved = false
				break
			}
		}
		if allRemoved {
			break
		}
		select {
		case pth := <-removed:
			clean := filepath.Clean(pth)
			if _, ok := wantRemoved[clean]; ok {
				wantRemoved[clean] = true
			}
		case <-deadline:
			t.Fatalf("expected drill-down ancestors to be unwatched after clearing IgnoreDirs: %+v", wantRemoved)
		}
	}
}
