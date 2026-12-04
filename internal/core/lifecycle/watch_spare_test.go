package lifecycle_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/auto"
	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/watch"
)

func TestSparePathsCancelsTrackedAndProtectsUntrackedWatchChild(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = auto.Owner

	// 1. Tracked file in watched folder -> canceled & exempted.
	tracked := f.file("downloads/tracked.txt")
	untrackedInWatch := f.file("downloads/fresh-important.txt")
	untrackedOutside := f.file("other/plain.txt")
	dir := filepath.Dir(tracked)

	p, err := f.svc.SetWatch(dir, "1h", core.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	approveWatch(t, f.svc)
	if err := f.svc.RegisterWatchChild(p, tracked); err != nil {
		t.Fatal(err)
	}
	if len(f.items()) != 1 {
		t.Fatalf("expected 1 tracked item, got %d", len(f.items()))
	}

	// Spare tracked, untracked-in-watch, and untracked-outside together -> zero errors.
	rows, err := f.svc.SparePaths([]string{tracked, untrackedInWatch, untrackedOutside})
	if err != nil || core.Failed(rows) {
		t.Fatalf("SparePaths failed: %+v %v", rows, err)
	}
	if rows[0].Action != core.ActionCanceled || rows[1].Action != core.ActionSkipped || rows[2].Action != core.ActionSkipped {
		t.Fatalf("unexpected SparePaths actions: %+v", rows)
	}
	if len(f.items()) != 0 {
		t.Fatalf("tracked item remained after SparePaths: %+v", f.items())
	}

	// Reconcile must NOT re-register either spared file in the watched folder!
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	if len(f.items()) != 0 {
		t.Fatalf("spared watch files were re-registered: %+v", f.items())
	}

	// Missing path still reports an error.
	missing := filepath.Join(f.dir, "does-not-exist.txt")
	missRows, err := f.svc.SparePaths([]string{missing})
	if err != nil || !core.Failed(missRows) {
		t.Fatalf("expected error for missing path: %+v %v", missRows, err)
	}
	_ = time.Second
}
