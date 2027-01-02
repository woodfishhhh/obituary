package lifecycle_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

func emptyDirLifecycleFixture(t *testing.T) (*fixture, string, core.WatchPolicy) {
	t.Helper()
	f := newFixture(t)
	f.svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	f.svc.OwnerBatch = func(_ context.Context, paths []string) []core.Ownership {
		out := make([]core.Ownership, len(paths))
		now := time.Now()
		for i := range out {
			out[i].CheckedAt = now
		}
		return out
	}
	f.svc.PrepareOwners = nil
	root := filepath.Join(f.dir, "watched")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	p, err := f.svc.SetWatchApprovedWithConfig(root, "1h", core.WatchFirstSeen, nil, &core.WatchScopeConfig{
		Scope: core.WatchScopeRecursive, CleanEmptyDirs: true, MaxDepth: 8, MaxItems: 200,
	})
	if err != nil {
		t.Fatal(err)
	}
	return f, root, p
}

func TestWatchCleanEmptyDirsConsentGate(t *testing.T) {
	f, root, _ := emptyDirLifecycleFixture(t)
	// Disabling CleanEmptyDirs tightens scope (stays approved) and withdraws tracked empty dirs.
	empty := filepath.Join(root, "e1")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	watches, err := f.svc.Watches()
	if err != nil || len(watches) != 1 {
		t.Fatalf("watches: %+v %v", watches, err)
	}
	if err := f.svc.RegisterWatchChild(watches[0], empty); err != nil {
		t.Fatalf("register empty dir: %v", err)
	}
	off := false
	tightened, err := f.svc.SetWatchWithConfig(root, "1h", core.WatchFirstSeen, core.WatchSetOptions{
		Scope: &core.WatchScopePatch{CleanEmptyDirs: &off},
	})
	if err != nil || tightened.Consent != core.ConsentApproved || tightened.CleanEmptyDirs {
		t.Fatalf("disabling CleanEmptyDirs should stay approved: %+v %v", tightened, err)
	}
	st, err := f.svc.Store.ReadHot()
	if err != nil || len(st.Items) != 0 {
		t.Fatalf("disabling CleanEmptyDirs should prune tracked empty dirs: %+v %v", st.Items, err)
	}
	// Re-enabling CleanEmptyDirs widens scope and must require explicit approval.
	on := true
	widened, err := f.svc.SetWatchWithConfig(root, "1h", core.WatchFirstSeen, core.WatchSetOptions{
		Scope: &core.WatchScopePatch{CleanEmptyDirs: &on},
	})
	if err != nil || widened.Consent != "pending" || !widened.CleanEmptyDirs {
		t.Fatalf("enabling CleanEmptyDirs must require pending approval: %+v %v", widened, err)
	}
}

func TestEmptyDirDirectRegisterRejectsDesktopIniAndSubdir(t *testing.T) {
	f, root, p := emptyDirLifecycleFixture(t)
	iconDir := filepath.Join(root, "custom-icon")
	if err := os.MkdirAll(iconDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(iconDir, "desktop.ini"), []byte("[.ShellClassInfo]"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RegisterWatchChild(p, iconDir); err == nil {
		t.Fatal("RegisterWatchChild accepted directory containing desktop.ini")
	}
	if runtime.GOOS != "windows" {
		macIconDir := filepath.Join(root, "mac-custom-icon")
		if err := os.MkdirAll(macIconDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(macIconDir, "Icon\r"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.RegisterWatchChild(p, macIconDir); err == nil {
			t.Fatal("RegisterWatchChild accepted directory containing macOS Icon\\r")
		}
	}
	parent := filepath.Join(root, "parent-with-child")
	if err := os.MkdirAll(filepath.Join(parent, "empty-child"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RegisterWatchChild(p, parent); err == nil {
		t.Fatal("RegisterWatchChild accepted non-leaf directory containing empty child subdir")
	}
}

func TestEmptyDirApprovalRecheckWithdrawsRepopulated(t *testing.T) {
	f, root, p := emptyDirLifecycleFixture(t)
	dirKeep := filepath.Join(root, "repopulated")
	dirBury := filepath.Join(root, "still-empty")
	if err := os.MkdirAll(dirKeep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirBury, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RegisterWatchChild(p, dirKeep); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RegisterWatchChild(p, dirBury); err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(2 * time.Hour)
	if _, err := f.svc.Sweep(false); err != nil {
		t.Fatal(err)
	}
	st, err := f.svc.Store.ReadHot()
	if err != nil || len(st.Proposals) != 1 || st.Proposals[0].Kind != core.ProposalWatchBurial {
		t.Fatalf("expected 1 aggregated watch-burial proposal: %+v %v", st.Proposals, err)
	}
	prop := st.Proposals[0]
	if len(prop.WatchBurial.Entries) != 2 || !prop.WatchBurial.Entries[0].EmptyDir || !prop.WatchBurial.Entries[1].EmptyDir {
		t.Fatalf("expected 2 EmptyDir entries: %+v", prop.WatchBurial)
	}

	// Right before approval, user drops a real file into dirKeep!
	important := filepath.Join(dirKeep, "user-file.txt")
	if err := os.WriteFile(important, []byte("precious"), 0o600); err != nil {
		t.Fatal(err)
	}

	res, err := f.svc.ApproveWatchBurialBatch(prop)
	if err != nil {
		t.Fatalf("approve watch burial batch: %v", err)
	}
	// dirKeep must survive untouched on disk with its file intact!
	if data, err := os.ReadFile(important); err != nil || string(data) != "precious" {
		t.Fatalf("repopulated directory was damaged or buried! err=%v data=%q", err, data)
	}
	// dirBury must be buried cleanly.
	if _, err := os.Stat(dirBury); !os.IsNotExist(err) {
		t.Fatalf("still-empty directory should have been buried: %v", err)
	}
	stFull, err := f.svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(stFull.Items) != 0 || len(stFull.Proposals) != 0 || len(stFull.Burials) != 1 {
		t.Fatalf("expected repopulated withdrawn + 1 buried, got items=%d proposals=%d burials=%d res=%+v",
			len(stFull.Items), len(stFull.Proposals), len(stFull.Burials), res)
	}
	if stFull.Burials[0].WatchRootID == nil || *stFull.Burials[0].WatchRootID != p.Identity.Normalized() {
		t.Fatalf("expected WatchRootID=%+v on recursive burial, got %+v", p.Identity, stFull.Burials[0].WatchRootID)
	}
	events, err := f.svc.Store.History(20)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(events, func(ev ledger.Event) bool {
		return ev.Action == core.ActionCanceled && ev.Detail == core.WatchEmptyDirRepopulatedReason
	}) {
		t.Fatalf("missing empty-dir-repopulated audit event: %+v", events)
	}
}

func TestEmptyDirBatchCommits32InSingleColdSnapshot(t *testing.T) {
	f, root, p := emptyDirLifecycleFixture(t)
	const count = 32
	targets := make([]string, count)
	for i := range count {
		d := filepath.Join(root, fmt.Sprintf("empty-%02d", i))
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		targets[i] = d
	}
	prep, err := f.svc.PrepareWatchBatch(t.Context(), p, targets, nil)
	if err != nil || len(prep.Ops) != count {
		t.Fatalf("prepare 32 empty dirs: ops=%d errs=%+v err=%v", len(prep.Ops), prep.Errors, err)
	}
	if _, err := f.svc.RegisterWatchBatch(p, prep.Ops, nil); err != nil {
		t.Fatalf("register 32 empty dirs: %v", err)
	}
	f.clock = f.clock.Add(2 * time.Hour)
	if _, err := f.svc.Sweep(false); err != nil {
		t.Fatal(err)
	}
	st, err := f.svc.Store.ReadHot()
	if err != nil || len(st.Proposals) != 1 || len(st.Proposals[0].WatchBurial.Entries) != count {
		t.Fatalf("expected 1 aggregated proposal with %d entries: %+v %v", count, st.Proposals, err)
	}
	beforeSnaps := countGraveyardSnapshots(t, f.svc.Store.Home)
	res, err := f.svc.ApproveWatchBurialBatch(st.Proposals[0])
	if err != nil {
		t.Fatalf("approve 32 empty dirs: %v", err)
	}
	buried := 0
	for _, r := range res.Results {
		if r.Action == core.ActionBuried {
			buried++
		}
	}
	if buried != count {
		t.Fatalf("expected %d buried, got %d (%+v)", count, buried, res.Results)
	}
	// ApproveWatchBurialBatch commits all 32 empty dirs in 1 UpdateGraveyard + at most 1 size-update generation.
	afterSnaps := countGraveyardSnapshots(t, f.svc.Store.Home)
	if delta := afterSnaps - beforeSnaps; delta > 2 {
		t.Fatalf("expected batched cold snapshot (<= 2 generations including size update), got delta=%d (before=%d after=%d)", delta, beforeSnaps, afterSnaps)
	}
	full, err := f.svc.Store.Read()
	if err != nil || len(full.Burials) != count {
		t.Fatalf("expected %d burials, got %d %v", count, len(full.Burials), err)
	}
	for _, b := range full.Burials {
		if b.WatchRootID == nil || *b.WatchRootID != p.Identity.Normalized() {
			t.Fatalf("burial #%d missing WatchRootID: %+v", b.ID, b)
		}
	}
}

func TestBatchResurrectTopologicalOrderPreservesSlots(t *testing.T) {
	f, root, p := emptyDirLifecycleFixture(t)
	f.svc.WatchFileProposals = true
	sub := filepath.Join(root, "sub", "a", "b")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(sub, "foo.txt")
	if err := os.WriteFile(filePath, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	origDirID, err := f.svc.FS.Identify(sub)
	if err != nil {
		t.Fatal(err)
	}
	// 1. Register and bury file first.
	if err := f.svc.RegisterWatchChild(p, filePath); err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(2 * time.Hour)
	if _, err := f.svc.Sweep(false); err != nil {
		t.Fatal(err)
	}
	// On POSIX, watch files may wait in proposal; approve if proposed.
	approvePendingWatchBurials(t, f.svc)

	// 2. Now sub is empty: register and bury empty dir sub.
	if err := f.svc.RegisterWatchChild(p, sub); err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(2 * time.Hour)
	if _, err := f.svc.Sweep(false); err != nil {
		t.Fatal(err)
	}
	approvePendingWatchBurials(t, f.svc)

	st, err := f.svc.Store.Read()
	if err != nil || len(st.Burials) != 2 {
		t.Fatalf("expected 2 burials (file + dir), got %+v %v", st.Burials, err)
	}
	var fileID, dirID int64
	for _, b := range st.Burials {
		if b.IsDir {
			dirID = b.ID
		} else {
			fileID = b.ID
		}
	}
	// Pass file BEFORE dir intentionally! Topological sort must resurrect dir first
	// (restoring original inode) and return results in caller's exact [fileID, dirID] slots.
	refs := []string{fmt.Sprintf("#%d", fileID), fmt.Sprintf("#%d", dirID)}
	results, err := f.svc.Resurrect(refs)
	if err != nil {
		t.Fatalf("batch resurrect: %v", err)
	}
	if len(results) != 2 || results[0].Ref != refs[0] || results[1].Ref != refs[1] {
		t.Fatalf("results did not preserve caller ref slots: %+v", results)
	}
	if results[0].Action != core.ActionResurrected || results[1].Action != core.ActionResurrected {
		t.Fatalf("expected both resurrected: %+v", results)
	}
	if !strings.EqualFold(filepath.Clean(results[0].Path), filepath.Clean(filePath)) ||
		!strings.EqualFold(filepath.Clean(results[1].Path), filepath.Clean(sub)) {
		t.Fatalf("expected zero collision renames: %+v", results)
	}
	gotDirID, err := f.svc.FS.Identify(sub)
	if err != nil || gotDirID != origDirID {
		t.Fatalf("parent dir did not regain original inode (topological sort failed): got=%+v want=%+v err=%v", gotDirID, origDirID, err)
	}
}

func TestResurrectEmptyDirCollisionMergesOrPreservesResurrected(t *testing.T) {
	f, root, p := emptyDirLifecycleFixture(t)

	// Case 1: Empty watch grave (containing only .DS_Store) collides with existing ordinary dir -> merge shell.
	d1 := filepath.Join(root, "merge-me")
	if err := os.MkdirAll(d1, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d1, ".DS_Store"), []byte("meta"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RegisterWatchChild(p, d1); err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(2 * time.Hour)
	if _, err := f.svc.Sweep(false); err != nil {
		t.Fatal(err)
	}
	approvePendingWatchBurials(t, f.svc)
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Burials) != 1 {
		t.Fatalf("expected 1 empty dir burial: %+v %v", st.Burials, err)
	}
	b1 := st.Burials[0]
	// Recreate d1 on disk (simulating a previously resurrected child file recreating parent).
	if err := os.MkdirAll(d1, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(d1, "existing.txt"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.Resurrect([]string{fmt.Sprintf("#%d", b1.ID)})
	if err != nil || len(res) != 1 || res[0].Action != core.ActionResurrected || res[0].Detail != core.EmptyGraveMergedDetail {
		t.Fatalf("expected empty grave merge, got res=%+v err=%v", res, err)
	}
	// No "(resurrected)" ghost folder should exist, and existing.txt is untouched.
	if _, err := os.Stat(filepath.Join(root, "merge-me (resurrected)")); !os.IsNotExist(err) {
		t.Fatalf("unexpected ghost (resurrected) directory created")
	}
	if _, err := os.Stat(filepath.Dir(b1.Grave)); !os.IsNotExist(err) {
		t.Fatalf("empty grave shell was not cleaned up: %s", b1.Grave)
	}
	events, err := f.svc.Store.History(20)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(events, func(ev ledger.Event) bool {
		return ev.Action == core.ActionResurrected && ev.Detail == core.EmptyGraveMergedDetail
	}) {
		t.Fatalf("missing merge audit event: %+v", events)
	}

	// Case 2: Target path is an ordinary FILE (not dir) -> must NOT merge, must use "(resurrected)" zero-overwrite!
	d2 := filepath.Join(root, "file-collision")
	if err := os.MkdirAll(d2, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RegisterWatchChild(p, d2); err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(2 * time.Hour)
	if _, err := f.svc.Sweep(false); err != nil {
		t.Fatal(err)
	}
	approvePendingWatchBurials(t, f.svc)
	st, err = f.svc.Store.Read()
	if err != nil || len(st.Burials) != 1 {
		t.Fatalf("expected 1 burial for case 2: %+v %v", st.Burials, err)
	}
	if err := os.WriteFile(d2, []byte("not-a-dir"), 0o600); err != nil {
		t.Fatal(err)
	}
	res2, err := f.svc.Resurrect([]string{fmt.Sprintf("#%d", st.Burials[0].ID)})
	if err != nil || len(res2) != 1 || res2[0].Action != core.ActionResurrected || res2[0].Detail == core.EmptyGraveMergedDetail {
		t.Fatalf("file collision must not merge: %+v err=%v", res2, err)
	}
	if !strings.Contains(res2[0].Path, "(resurrected)") {
		t.Fatalf("expected (resurrected) suffix on file collision, got %q", res2[0].Path)
	}
	if data, err := os.ReadFile(d2); err != nil || string(data) != "not-a-dir" {
		t.Fatalf("existing file at collision path was damaged: %q %v", data, err)
	}
}

func approvePendingWatchBurials(t *testing.T, svc *core.Service) {
	t.Helper()
	st, err := svc.Store.ReadHot()
	if err != nil {
		t.Fatal(err)
	}
	for _, prop := range st.Proposals {
		if prop.Kind == core.ProposalWatchBurial {
			if _, err := svc.ApproveWatchBurialBatch(prop); err != nil {
				t.Fatalf("approve watch burial #%d: %v", prop.ID, err)
			}
		}
	}
}

func countGraveyardSnapshots(t *testing.T, home string) int {
	t.Helper()
	entries, err := os.ReadDir(home)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "graveyard.") && strings.HasSuffix(e.Name(), ".json") {
			n++
		}
	}
	return n
}
