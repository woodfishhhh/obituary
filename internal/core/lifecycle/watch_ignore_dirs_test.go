package lifecycle_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/watch"
)

func TestWatchIgnoreDirsMultiLevelDrillDownAndSiblingCleanup(t *testing.T) {
	f, _, policy := watchFixture(t, "ios-sdk/old.bin", core.WatchFirstSeen)
	f.file("downloads/android/sdk-other/old.bin")
	f.file("downloads/android/ndk/temp/old.bin")
	f.file("downloads/android/ndk/deps/important.jar")
	f.file("downloads/android/ndk/note.txt")

	updated, err := f.svc.UpdateWatchFilters(policy.ID, core.WatchFilters{
		IgnoreDirs: []string{"android/ndk/deps"},
	})
	if err != nil || updated.Consent != core.ConsentApproved {
		t.Fatalf("UpdateWatchFilters tightening: %+v %v", updated, err)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}

	// Verify exact registered units:
	// - ios-sdk (single top-level dir unit, NOT expanded)
	// - android/sdk-other (drilled-down sibling dir unit)
	// - android/ndk/temp (drilled-down sibling dir unit)
	// - android/ndk/note.txt (drilled-down sibling file)
	// Never registered: android, android/ndk, android/ndk/deps, or anything inside deps.
	root := filepath.Join(f.dir, "downloads")
	want := []string{
		filepath.Join(root, "android", "ndk", "note.txt"),
		filepath.Join(root, "android", "ndk", "temp"),
		filepath.Join(root, "android", "sdk-other"),
		filepath.Join(root, "ios-sdk"),
	}
	got := make([]string, 0, len(f.items()))
	for _, it := range f.items() {
		got = append(got, it.Path)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("registered units mismatch:\n got=%v\nwant=%v", got, want)
	}

	// Non-drill-down deep path must still be rejected by RegisterWatchChild.
	deepOutsideDrill := filepath.Join(root, "ios-sdk", "old.bin")
	if err := f.svc.RegisterWatchChild(updated, deepOutsideDrill); err == nil {
		t.Fatal("expected non-drill-down deep file under ios-sdk to be rejected")
	}

	// Protected directory and files inside it must be rejected directly too.
	depsDir := filepath.Join(root, "android", "ndk", "deps")
	if err := f.svc.RegisterWatchChild(updated, depsDir); err == nil {
		t.Fatal("expected protected deps directory to be rejected")
	}
	if err := f.svc.RegisterWatchChild(updated, filepath.Join(depsDir, "important.jar")); err == nil {
		t.Fatal("expected file inside protected deps directory to be rejected")
	}

	// Sweep after expiry: note.txt auto-buries (or proposes on POSIX), dirs propose;
	// protected deps/ and its ancestors stay completely untouched.
	out := f.sweepAt(2 * time.Hour)
	if len(out) == 0 {
		t.Fatal("expected sweep outcomes for due sibling entries")
	}
	if !exists(filepath.Join(depsDir, "important.jar")) {
		t.Fatal("protected deps content was moved during sweep")
	}
}

func TestWatchIgnoreDirsWildcardSkipDirPruningAndFailClosed(t *testing.T) {
	f, _, policy := watchFixture(t, "proj-b/cache.bin", core.WatchFirstSeen)
	f.file("downloads/proj-a/sub/temp.txt")
	// Put 50 files inside protected vendor/ to prove SkipDir never enters it.
	for i := range 50 {
		f.file(fmt.Sprintf("downloads/proj-a/sub/vendor/dep-%02d.lib", i))
	}
	// Put 30 files inside crowded/ (no vendor/) to prove walkLimit fails closed.
	for i := range 30 {
		f.file(fmt.Sprintf("downloads/crowded/item-%02d.tmp", i))
	}

	core.SetWatchIgnoreWalkLimit(t, 15)

	if _, err := f.svc.UpdateWatchFilters(policy.ID, core.WatchFilters{
		IgnoreDirs: []string{"**/vendor"},
	}); err != nil {
		t.Fatalf("UpdateWatchFilters: %v", err)
	}
	// Reconcile returns a warning for crowded/ (walk limit exceeded) while
	// still registering valid siblings and pruning vendor/.
	_ = watch.Reconcile(f.svc)

	root := filepath.Join(f.dir, "downloads")
	got := make([]string, 0, len(f.items()))
	for _, it := range f.items() {
		got = append(got, it.Path)
	}
	slices.Sort(got)
	want := []string{
		filepath.Join(root, "proj-a", "sub", "temp.txt"),
		filepath.Join(root, "proj-b"),
	}
	if !slices.Equal(got, want) {
		t.Fatalf("wildcard drill-down units mismatch:\n got=%v\nwant=%v", got, want)
	}

	// WatchIgnoreDirSkips must report crowded/ with a clear fail-closed reason.
	skips, err := core.WatchIgnoreDirSkips(context.Background(), root, []string{"**/vendor"})
	if err != nil {
		t.Fatalf("WatchIgnoreDirSkips: %v", err)
	}
	if len(skips) != 1 || filepath.Clean(skips[0].Path) != filepath.Clean(filepath.Join(root, "crowded")) {
		t.Fatalf("expected crowded/ in WatchIgnoreDirSkips, got %+v", skips)
	}
}

func TestWatchIgnoreDirsTOCTOUBlockedAtSweepAndApproval(t *testing.T) {
	f, _, policy := watchFixture(t, "sdk-v3/temp.bin", core.WatchFirstSeen)
	if _, err := f.svc.UpdateWatchFilters(policy.ID, core.WatchFilters{
		IgnoreDirs: []string{"deps"},
	}); err != nil {
		t.Fatalf("UpdateWatchFilters: %v", err)
	}
	// Initially sdk-v3/ has NO deps/, so it is registered as a whole-dir unit.
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	if len(f.items()) != 1 || filepath.Base(f.items()[0].Path) != "sdk-v3" {
		t.Fatalf("expected sdk-v3 registered initially, got %+v", f.items())
	}

	// Expire sdk-v3 -> generates a pending ProposalWatchBurial.
	out := f.sweepAt(2 * time.Hour)
	if len(out) != 1 || out[0].Action != core.ActionProposed {
		t.Fatalf("expected proposal for sdk-v3, got %+v", out)
	}
	p := expiredWatchProposal(t, f)

	// TOCTOU: after proposal was created, deps/ appears inside sdk-v3/!
	depsFile := f.file("downloads/sdk-v3/deps/critical.so")

	// Approving the pending burial proposal MUST be blocked by checkWatchScope,
	// leave sdk-v3/ and deps/ untouched, and withdraw the stale item & proposal!
	claimed, release, err := f.svc.ClaimProposal(fmt.Sprint(p.ID))
	if err != nil {
		t.Fatalf("ClaimProposal: %v", err)
	}
	defer release()
	res, err := f.svc.ApproveWatchBurial(claimed)
	if err != nil {
		t.Fatalf("ApproveWatchBurial unexpected ledger err: %v", err)
	}
	if res.Action != core.ActionRefused {
		t.Fatalf("TOCTOU approval must be refused, got %+v", res)
	}
	if !exists(depsFile) || len(f.burials()) != 0 {
		t.Fatalf("TOCTOU moved protected directory! exists=%v burials=%d", exists(depsFile), len(f.burials()))
	}
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Items) != 0 || len(st.Proposals) != 0 {
		t.Fatalf("TOCTOU refusal must withdraw stale item & proposal: items=%+v proposals=%+v err=%v", st.Items, st.Proposals, err)
	}

	// Subsequent Reconcile drills down into sdk-v3/ and registers only temp.bin.
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatalf("post-TOCTOU Reconcile: %v", err)
	}
	if len(f.items()) != 1 || filepath.Base(f.items()[0].Path) != "temp.bin" {
		t.Fatalf("expected only temp.bin registered after drill-down, got %+v", f.items())
	}
}

func TestWatchIgnoreDirsRetroactiveWithdrawalOfExistingItemAndProposal(t *testing.T) {
	f, _, policy := watchFixture(t, "android/ndk/deps/lib.jar", core.WatchFirstSeen)
	f.file("downloads/android/sdk-other/tmp.bin")
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	// Expire android/ so it has BOTH an active Item and a pending ProposalWatchBurial.
	out := f.sweepAt(2 * time.Hour)
	if len(out) != 1 || out[0].Action != core.ActionProposed {
		t.Fatalf("expected proposal for android/, got %+v", out)
	}

	// Adding IgnoreDirs tightens the policy -> stays approved AND immediately
	// withdraws the stale android/ Item and its ProposalWatchBurial.
	updated, err := f.svc.UpdateWatchFilters(policy.ID, core.WatchFilters{
		IgnoreDirs: []string{"android/ndk/deps"},
	})
	if err != nil || updated.Consent != core.ConsentApproved {
		t.Fatalf("UpdateWatchFilters: %+v %v", updated, err)
	}
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Items) != 0 || len(st.Proposals) != 0 {
		t.Fatalf("adding IgnoreDirs must immediately withdraw stale item & proposal: items=%+v proposals=%+v err=%v", st.Items, st.Proposals, err)
	}
}

func TestApproveWatchWithIgnoreDirsWithdrawsStaleItems(t *testing.T) {
	f, _, _ := watchFixture(t, "android/ndk/deps/lib.jar", core.WatchFirstSeen)
	f.file("downloads/android/sdk-other/tmp.bin")
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	out := f.sweepAt(2 * time.Hour)
	if len(out) != 1 || out[0].Action != core.ActionProposed {
		t.Fatalf("expected proposal for android/, got %+v", out)
	}

	// Change lifespan (forces policy back to pending) while also adding IgnoreDirs.
	root := filepath.Join(f.dir, "downloads")
	pending, err := f.svc.SetWatchWithFilters(root, "2h", core.WatchFirstSeen, core.WatchFilters{
		IgnoreDirs: []string{"android/ndk/deps"},
	})
	if err != nil || pending.Consent != "pending" {
		t.Fatalf("SetWatchWithFilters expected pending policy: %+v %v", pending, err)
	}
	st, err := f.svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	var watchProp core.Proposal
	for _, p := range st.Proposals {
		if p.Kind == core.ProposalWatch && p.WatchID == pending.ID {
			watchProp = p
		}
	}
	if watchProp.ID == 0 {
		t.Fatalf("missing pending watch-policy proposal: %+v", st.Proposals)
	}
	claimed, release, err := f.svc.ClaimProposal(fmt.Sprint(watchProp.ID))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := f.svc.ApproveWatch(claimed); err != nil {
		t.Fatalf("ApproveWatch: %v", err)
	}
	// Stale android/ Item and its ProposalWatchBurial must be withdrawn immediately
	// upon ApproveWatch without waiting for a separate Reconcile.
	st, err = f.svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Items) != 0 {
		t.Fatalf("ApproveWatch left stale items matching new IgnoreDirs: %+v", st.Items)
	}
	for _, p := range st.Proposals {
		if p.Kind == core.ProposalWatchBurial {
			t.Fatalf("ApproveWatch left stale ProposalWatchBurial: %+v", p)
		}
	}
}

func TestWatchIgnoreDirsDoesNotBlockExplicitManualBury(t *testing.T) {
	f, _, policy := watchFixture(t, "android/ndk/deps/lib.jar", core.WatchFirstSeen)
	if _, err := f.svc.UpdateWatchFilters(policy.ID, core.WatchFilters{
		IgnoreDirs: []string{"android/ndk/deps"},
	}); err != nil {
		t.Fatalf("UpdateWatchFilters: %v", err)
	}
	depsDir := filepath.Join(f.dir, "downloads", "android", "ndk", "deps")
	rows, err := f.svc.Bury([]string{depsDir}, false, "explicit user bury")
	if err != nil || core.GraveFailed(rows) || exists(depsDir) || len(f.burials()) != 1 {
		t.Fatalf("explicit manual bury must not be blocked by IgnoreDirs: rows=%+v err=%v", rows, err)
	}
}

func TestWatchIgnoreDirsResolveAndRejectSymlinkOrOutside(t *testing.T) {
	f, _, policy := watchFixture(t, "android/ndk/deps/lib.jar", core.WatchFirstSeen)
	f.file("downloads/top-keep/a.txt")
	outside := filepath.Join(f.dir, "outside-dir")
	if err := os.MkdirAll(outside, 0o700); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(f.dir, "downloads")

	// Multi-level nested folder -> relative path without leading slash.
	got, err := f.svc.ResolveWatchIgnoreDir(policy, filepath.Join(root, "android", "ndk", "deps"))
	if err != nil || got != "android/ndk/deps" {
		t.Fatalf("nested ResolveWatchIgnoreDir = (%q, %v), want (android/ndk/deps, nil)", got, err)
	}
	// Direct top-level child -> anchored with leading "/".
	got, err = f.svc.ResolveWatchIgnoreDir(policy, filepath.Join(root, "top-keep"))
	if err != nil || got != "/top-keep" {
		t.Fatalf("top-level ResolveWatchIgnoreDir = (%q, %v), want (/top-keep, nil)", got, err)
	}
	// Policy root itself and outside dir must be rejected.
	if _, err := f.svc.ResolveWatchIgnoreDir(policy, root); err == nil {
		t.Fatal("ResolveWatchIgnoreDir accepted watched root itself")
	}
	if _, err := f.svc.ResolveWatchIgnoreDir(policy, outside); err == nil {
		t.Fatal("ResolveWatchIgnoreDir accepted directory outside watched folder")
	}
	// Symlink inside watched folder pointing outside must be rejected.
	linkPath := filepath.Join(root, "android", "escape-link")
	if err := os.Symlink(outside, linkPath); err == nil {
		if _, err := f.svc.ResolveWatchIgnoreDir(policy, linkPath); err == nil {
			t.Fatal("ResolveWatchIgnoreDir accepted symlink escaping watched folder")
		}
		if err := f.svc.RegisterWatchChild(policy, linkPath); err == nil {
			t.Fatal("RegisterWatchChild accepted symlink inside drill-down ancestor")
		}
	}
}

func TestWatchIgnoreDirsDrillDownPropertyInvariant(t *testing.T) {
	rng := rand.New(rand.NewPCG(524, 35))
	patternsList := [][]string{
		{"a/b/keep"},
		{"keep"},
		{"**/keep"},
		{"a/*/keep"},
		{"/keep", "x/y/keep"},
	}
	for caseIdx, patterns := range patternsList {
		t.Run(fmt.Sprintf("case-%d", caseIdx), func(t *testing.T) {
			f, _, policy := watchFixture(t, "seed.tmp", core.WatchFirstSeen)
			root := filepath.Join(f.dir, "downloads")
			names := []string{"a", "b", "x", "y", "keep", "tmp", "sib"}
			var allFiles []string
			for i := range 18 {
				depth := 1 + rng.IntN(3)
				parts := make([]string, depth)
				for d := range depth {
					parts[d] = names[rng.IntN(len(names))]
				}
				rel := strings.Join(parts, "/") + fmt.Sprintf("/f%d.dat", i)
				f.file("downloads/" + rel)
				allFiles = append(allFiles, rel)
			}
			if _, err := f.svc.UpdateWatchFilters(policy.ID, core.WatchFilters{IgnoreDirs: patterns}); err != nil {
				t.Fatalf("UpdateWatchFilters(%v): %v", patterns, err)
			}
			if err := watch.Reconcile(f.svc); err != nil {
				t.Fatalf("Reconcile(%v): %v", patterns, err)
			}
			matcher, err := ledger.CompileWatchIgnoreDirs(patterns)
			if err != nil {
				t.Fatal(err)
			}
			items := f.items()
			// Invariant 1: No registered unit matches IgnoreDirs or contains a protected file.
			for _, it := range items {
				rel, err := filepath.Rel(root, it.Path)
				if err != nil {
					t.Fatal(err)
				}
				slash := filepath.ToSlash(rel)
				if _, ok := matcher.MatchesPath(slash, it.IsDir); ok {
					t.Fatalf("INV-IGNORE-1 violated: registered protected path %q (patterns=%v)", slash, patterns)
				}
				if it.IsDir {
					for _, fileRel := range allFiles {
						if strings.HasPrefix(fileRel, slash+"/") {
							if _, prot := matcher.MatchesPath(fileRel, false); prot {
								t.Fatalf("INV-IGNORE-1 violated: registered dir unit %q contains protected file %q (patterns=%v)", slash, fileRel, patterns)
							}
						}
					}
				}
			}
			// Invariant 2: Every non-protected file is covered by some registered unit.
			for _, fileRel := range allFiles {
				if _, prot := matcher.MatchesPath(fileRel, false); prot {
					continue
				}
				covered := false
				for _, it := range items {
					rel, _ := filepath.Rel(root, it.Path)
					slash := filepath.ToSlash(rel)
					if fileRel == slash || (it.IsDir && strings.HasPrefix(fileRel, slash+"/")) {
						covered = true
						break
					}
				}
				if !covered {
					t.Fatalf("INV-IGNORE-3 violated: non-protected file %q not covered by any registered unit (patterns=%v)", fileRel, patterns)
				}
			}
		})
	}
}
