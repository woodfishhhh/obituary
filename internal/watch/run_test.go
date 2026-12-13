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

func TestRunRecursiveRootOnlyWatchAndCooldown(t *testing.T) {
	watch.SetRecursiveRescanCooldown(t, 1200*time.Millisecond)
	svc, dir := fixture(t)
	svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	svc.OwnerBatch = func(_ context.Context, paths []string) []lifecycle.Ownership {
		return make([]lifecycle.Ownership, len(paths))
	}
	initialPath := filepath.Join(dir, "nested", "initial.txt")
	write(t, initialPath)
	write(t, filepath.Join(dir, "ignored", "hidden.txt"))
	p, err := svc.SetWatchApprovedWithConfig(dir, "7d", ledger.WatchFirstSeen, &ledger.WatchFilters{IgnoreDirs: []string{"ignored"}}, &ledger.WatchScopeConfig{
		Scope: ledger.WatchScopeRecursive, MaxDepth: 5, MaxItems: 20,
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	events, errs := make(chan fsnotify.Event), make(chan error)
	added := make(chan string, 16)
	removed := make(chan string, 16)
	addFn := func(path string) error { added <- path; return nil }
	removeFn := func(path string) error { removed <- path; return nil }
	closeWatcher := func() error { close(events); close(errs); return nil }
	done := make(chan error, 1)
	go func() {
		done <- watch.RunWithSourceAndInterval(ctx, svc, time.Hour, addFn, removeFn, closeWatcher, events, errs)
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	waitItems(t, ctx, svc, 1)
	assertTrackedRelPaths(t, svc, dir, []string{"nested/initial.txt"})

	wantWatched := map[string]bool{filepath.Clean(svc.Store.Home): false, filepath.Clean(dir): false}
	deadline := time.After(3 * time.Second)
	for !wantWatched[filepath.Clean(svc.Store.Home)] || !wantWatched[filepath.Clean(dir)] {
		select {
		case path := <-added:
			clean := filepath.Clean(path)
			if _, ok := wantWatched[clean]; !ok {
				t.Fatalf("recursive policy watched unexpected descendant %q", clean)
			}
			wantWatched[clean] = true
		case <-deadline:
			t.Fatalf("recursive policy did not watch root only: %+v", wantWatched)
		}
	}

	// Event arriving inside cooldown is suppressed immediately, then picked up
	// by the trailing rescan timer once cooldown expires (even with a 1h ticker).
	rapidPath := filepath.Join(dir, "nested", "rapid.txt")
	write(t, rapidPath)
	events <- fsnotify.Event{Name: rapidPath, Op: fsnotify.Create}
	time.Sleep(550 * time.Millisecond)
	if st, err := svc.Store.Read(); err != nil || len(st.Items) != 1 {
		t.Fatalf("rapid folder event bypassed cooldown: %+v %v", st.Items, err)
	}
	// An unrelated ledger commit during cooldown must not drop the pending trailing timer.
	events <- fsnotify.Event{Name: filepath.Join(svc.Store.Home, "store.json"), Op: fsnotify.Write}
	waitItems(t, ctx, svc, 2)
	assertTrackedRelPaths(t, svc, dir, []string{"nested/initial.txt", "nested/rapid.txt"})

	// Policy revision update immediately bypasses cooldown.
	afterUpdatePath := filepath.Join(dir, "nested", "after-update.txt")
	write(t, afterUpdatePath)
	if _, err := svc.UpdateWatch(p.ID, "8d", ledger.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	events <- fsnotify.Event{Name: filepath.Join(svc.Store.Home, "store.json"), Op: fsnotify.Write}
	waitItems(t, ctx, svc, 3)
	assertTrackedRelPaths(t, svc, dir, []string{"nested/after-update.txt", "nested/initial.txt", "nested/rapid.txt"})

	if err := svc.RemoveWatch(dir); err != nil {
		t.Fatal(err)
	}
	events <- fsnotify.Event{Name: filepath.Join(svc.Store.Home, "store.json"), Op: fsnotify.Write}
	deadline = time.After(3 * time.Second)
	for {
		select {
		case path := <-removed:
			if filepath.Clean(path) == filepath.Clean(dir) {
				return
			}
		case <-deadline:
			t.Fatal("removed recursive policy kept root watch")
		}
	}
}

func TestRunRecursivePeriodicRefreshBypassesLongCooldown(t *testing.T) {
	watch.SetRecursiveRescanCooldown(t, time.Hour)
	svc, dir := fixture(t)
	svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	svc.OwnerBatch = func(_ context.Context, paths []string) []lifecycle.Ownership {
		return make([]lifecycle.Ownership, len(paths))
	}
	write(t, filepath.Join(dir, "nested", "initial.txt"))
	if _, err := svc.SetWatchApprovedWithConfig(dir, "7d", ledger.WatchFirstSeen, nil, &ledger.WatchScopeConfig{
		Scope: ledger.WatchScopeRecursive, MaxDepth: 5, MaxItems: 20,
	}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	events, errs := make(chan fsnotify.Event), make(chan error)
	addFn := func(string) error { return nil }
	removeFn := func(string) error { return nil }
	closeWatcher := func() error { close(events); close(errs); return nil }
	done := make(chan error, 1)
	go func() {
		done <- watch.RunWithSourceAndInterval(ctx, svc, 600*time.Millisecond, addFn, removeFn, closeWatcher, events, errs)
	}()
	defer func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	}()
	waitItems(t, ctx, svc, 1)

	periodicPath := filepath.Join(dir, "nested", "periodic.txt")
	write(t, periodicPath)
	events <- fsnotify.Event{Name: periodicPath, Op: fsnotify.Create}
	waitItems(t, ctx, svc, 2)
	assertTrackedRelPaths(t, svc, dir, []string{"nested/initial.txt", "nested/periodic.txt"})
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

func TestNextPendingCooldownFloorAndDowngradeClear(t *testing.T) {
	// Persistent Watches() failure when cooldown has elapsed must back off by at
	// least 1s instead of spinning at 1ms.
	if wait := watch.NextPendingCooldownFloorForTest(time.Hour); wait < time.Second {
		t.Fatalf("expected >= 1s backoff floor when Watches() fails, got %v", wait)
	}
	// Downgrading a policy from recursive to top-level must clear pendingRecursive.
	svc, dir := fixture(t)
	svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	p, err := svc.SetWatchApproved(dir, "7d", ledger.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	if !watch.RefreshDowngradeClearsPendingForTest(svc, p) {
		t.Fatal("downgrading policy to top-level did not clear pendingRecursive")
	}
}
