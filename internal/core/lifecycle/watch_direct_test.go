package lifecycle_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/auto"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/watch"
)

func TestSetWatchApprovedActivatesAtomicallyAndEnforcesGuard(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = auto.Owner
	downloads := filepath.Dir(f.file("Downloads/sample.zip"))
	f.svc.Guard.Keep = append(f.svc.Guard.Keep, f.dir, downloads)
	f.svc.Guard.WatchAllowed = append(f.svc.Guard.WatchAllowed, downloads)

	// Guard still refuses protected roots even on SetWatchApproved.
	if _, err := f.svc.SetWatchApproved(f.dir, "30d", core.WatchFirstSeen); err == nil {
		t.Fatal("SetWatchApproved bypassed Guard for protected root")
	}
	if _, err := f.svc.SetWatchApproved(f.svc.Store.Home, "30d", core.WatchFirstSeen); err == nil {
		t.Fatal("SetWatchApproved bypassed Guard for data home")
	}

	p, err := f.svc.SetWatchApproved(downloads, "30d", core.WatchFirstSeen)
	if err != nil {
		t.Fatalf("SetWatchApproved: %v", err)
	}
	if !ledger.ExplicitlyApproved(p) || p.Identity.FileID == "" && p.Identity.Serial == 0 {
		t.Fatalf("policy not explicitly approved with identity: %+v", p)
	}
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Proposals) != 0 || len(st.Watches) != 1 {
		t.Fatalf("unexpected pending proposals or watches: watches=%+v proposals=%+v err=%v", st.Watches, st.Proposals, err)
	}

	// Reconcile immediately registers children without any secondary approval.
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	if len(f.items()) != 1 {
		t.Fatalf("expected 1 child registered immediately, got %d", len(f.items()))
	}

	events, err := f.svc.Store.History(20)
	if err != nil {
		t.Fatal(err)
	}
	foundAudit := false
	for _, ev := range events {
		if ev.Action == "watch-approved" && ev.ID == p.ID && strings.Contains(ev.Detail, "explicit consent") {
			foundAudit = true
		}
	}
	if !foundAudit {
		t.Fatalf("missing explicit consent audit event: %+v", events)
	}
}

func TestUpdateWatchEditsInPlaceAndPreservesApprovalAndExclusions(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = auto.Owner
	dir := filepath.Dir(f.file("folder/item.txt"))

	p, err := f.svc.SetWatchApproved(dir, "30d", core.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	updated, err := f.svc.UpdateWatch(p.ID, "14d", core.WatchModified)
	if err != nil {
		t.Fatalf("UpdateWatch: %v", err)
	}
	if updated.ID != p.ID || updated.Lifespan != "14d" || updated.Age != core.WatchModified || !ledger.ExplicitlyApproved(updated) || updated.Rev != p.Rev+1 {
		t.Fatalf("unexpected updated policy: %+v", updated)
	}

	// Invalid duration or missing ID fails cleanly.
	if _, err := f.svc.UpdateWatch(p.ID, "notaduration", core.WatchFirstSeen); err == nil {
		t.Fatal("accepted invalid duration")
	}
	if _, err := f.svc.UpdateWatch(999999, "7d", core.WatchFirstSeen); err == nil {
		t.Fatal("accepted unknown policy ID")
	}
}
