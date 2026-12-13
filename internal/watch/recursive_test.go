package watch_test

import (
	"context"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/watch"
)

func recursiveFixture(t *testing.T, filters ledger.WatchFilters, depth, items int) (*lifecycle.Service, string, ledger.WatchPolicy) {
	t.Helper()
	svc, dir := fixture(t)
	svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	svc.OwnerBatch = func(_ context.Context, paths []string) []lifecycle.Ownership {
		return make([]lifecycle.Ownership, len(paths))
	}
	svc.PrepareOwners = nil
	p, err := svc.SetWatchApprovedWithConfig(dir, "7d", ledger.WatchFirstSeen, &filters, &ledger.WatchScopeConfig{
		Scope: ledger.WatchScopeRecursive, MaxDepth: depth, MaxItems: items,
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc, dir, p
}

func TestRecursiveDiscoveryHardPrunesNestedGit(t *testing.T) {
	for _, pointer := range []bool{false, true} {
		t.Run(fmt.Sprint(pointer), func(t *testing.T) {
			svc, dir, p := recursiveFixture(t, ledger.WatchFilters{}, 5, 50)
			svc.Owner = func(string) (string, bool, error) { return "", false, nil }
			write(t, filepath.Join(dir, "repo", "keep.txt"))
			if err := svc.RegisterWatchChild(p, filepath.Join(dir, "repo", "keep.txt")); err != nil {
				t.Fatalf("direct recursive registration: %v", err)
			}
			if pointer {
				write(t, filepath.Join(dir, "repo", ".git"))
			} else {
				write(t, filepath.Join(dir, "repo", ".git", "objects", "hidden.txt"))
			}
			write(t, filepath.Join(dir, "repo", "sibling.txt"))
			write(t, filepath.Join(dir, "keep.txt"))
			res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
			if res.Canceled || res.WarningCount != 0 {
				t.Fatalf("recursive scan: %+v", res)
			}
			assertTrackedRelPaths(t, svc, dir, []string{"keep.txt", "repo/keep.txt"})
			st, err := svc.Store.Read()
			if err != nil || len(st.Items) != 2 {
				t.Fatalf("nested Git subtree entered targets: %+v %v", st.Items, err)
			}
			for _, it := range st.Items {
				if it.Path != filepath.Join(dir, "repo", "keep.txt") && it.Path != filepath.Join(dir, "keep.txt") {
					t.Fatalf("unexpected tracked path: %+v", it)
				}
			}
		})
	}
}

func TestRecursiveDiscoveryWindowsJunctionNeverFollowed(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("NTFS junction")
	}
	svc, dir, p := recursiveFixture(t, ledger.WatchFilters{}, 6, 50)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "escape.txt"))
	write(t, filepath.Join(dir, "nested", "keep.txt"))
	link := filepath.Join(dir, "junction")
	if output, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J: %v %s", err, output)
	}
	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || res.WarningCount != 0 {
		t.Fatalf("junction scan: %+v", res)
	}
	assertTrackedRelPaths(t, svc, dir, []string{"nested/keep.txt"})
}

func TestRecursiveDiscoveryNeverFollowsLinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation may require Developer Mode; covered by junction case")
	}
	svc, dir, p := recursiveFixture(t, ledger.WatchFilters{}, 6, 50)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "escape.txt"))
	write(t, filepath.Join(dir, "nested", "keep.txt"))
	write(t, filepath.Join(dir, "link-file.txt"))
	if err := os.Remove(filepath.Join(dir, "link-file.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "nested", "keep.txt"), filepath.Join(dir, "link-file.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "link-dir")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, filepath.Join(dir, "nested", "loop")); err != nil {
		t.Fatal(err)
	}
	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || res.WarningCount != 0 {
		t.Fatalf("recursive link scan: %+v", res)
	}
	assertTrackedRelPaths(t, svc, dir, []string{"nested/keep.txt"})
}

func TestRecursiveDiscoveryDepthGuardrail(t *testing.T) {
	for _, depth := range []int{3, 8} {
		t.Run(fmt.Sprint(depth), func(t *testing.T) {
			svc, dir, p := recursiveFixture(t, ledger.WatchFilters{}, depth, 50)
			var want []string
			for level := 1; level <= depth; level++ {
				rel := fmt.Sprintf("level-%d.txt", level)
				if level > 1 {
					rel = strings.Repeat("d/", level-1) + rel
				}
				write(t, filepath.Join(dir, filepath.FromSlash(rel)))
				want = append(want, rel)
			}
			write(t, filepath.Join(dir, filepath.FromSlash(strings.Repeat("d/", depth)+"too-deep.txt")))
			res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
			if res.Canceled || res.WarningCount != 0 || res.DepthTruncatedCount == 0 || res.TrackedCount != depth {
				t.Fatalf("depth %d result: %+v", depth, res)
			}
			assertTrackedRelPaths(t, svc, dir, want)
		})
	}
}

func TestRecursiveDiscoverySlidingWindowAdmitsNextOldest(t *testing.T) {
	svc, dir, p := recursiveFixture(t, ledger.WatchFilters{}, 3, 5)
	base := time.Now().Add(-24 * time.Hour)
	paths := make([]string, 12)
	for i := range paths {
		paths[i] = filepath.Join(dir, fmt.Sprintf("file-%02d.txt", i))
		write(t, paths[i])
		stamp := base.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(paths[i], stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || !res.Truncated || res.TrackedCount != 5 || res.Cap != 5 {
		t.Fatalf("first recursive scan: %+v", res)
	}
	got, want := trackedRelPaths(t, svc, dir), []string{"file-00.txt", "file-01.txt", "file-02.txt", "file-03.txt", "file-04.txt"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("oldest batch mismatch: got=%v want=%v", got, want)
	}
	if st, err := svc.Store.Read(); err != nil || len(st.Items) != 5 {
		t.Fatalf("oldest batch not committed: %+v %v", st.Items, err)
	}
	st, err := svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range st.Items {
		if it.Identity == nil || it.Source != "watch" || it.WatchID != p.ID {
			t.Fatalf("invalid registered item: %+v", it)
		}
	}
	for _, path := range paths[:2] {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.SettleVanished(); err != nil {
		t.Fatal(err)
	}
	res = watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || !res.Truncated || res.TrackedCount != 5 || res.Cap != 5 {
		t.Fatalf("second recursive scan: %+v", res)
	}
	assertTrackedRelPaths(t, svc, dir, []string{"file-02.txt", "file-03.txt", "file-04.txt", "file-05.txt", "file-06.txt"})
	st, err = svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range st.Items {
		if it.Path != filepath.Join(dir, filepath.Base(it.Path)) {
			t.Fatalf("unexpected recursive item: %+v", it)
		}
	}
}

func TestRecursiveDiscoveryWalkLimitCommitsOldestBatch(t *testing.T) {
	watch.SetMaxRecursiveWalkEntries(t, 4)
	svc, dir, p := recursiveFixture(t, ledger.WatchFilters{}, 3, 20)
	base := time.Now().Add(-time.Hour)
	for i := range 8 {
		path := filepath.Join(dir, fmt.Sprintf("file-%02d.txt", i))
		write(t, path)
		stamp := base.Add(time.Duration(i) * time.Minute)
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || !res.Truncated || res.WarningCount != 0 || res.TrackedCount != 4 || res.Cap != 20 {
		t.Fatalf("walk-limited scan: %+v", res)
	}
	assertTrackedRelPaths(t, svc, dir, []string{"file-00.txt", "file-01.txt", "file-02.txt", "file-03.txt"})
	if st, err := svc.Store.Read(); err != nil || len(st.Items) != 4 {
		t.Fatalf("walk-limited batch not committed: %+v %v", st.Items, err)
	}
}

func TestRecursiveDiscoveryFiltersDoNotStealCapSlots(t *testing.T) {
	svc, dir, p := recursiveFixture(t, ledger.WatchFilters{
		IgnoreDirs: []string{"private"}, OnlyExts: []string{".txt"}, MinSizeBytes: 4, MaxSizeBytes: 32,
	}, 4, 3)
	write(t, filepath.Join(dir, "private", "hidden.txt"))
	write(t, filepath.Join(dir, "nested", "match.txt"))
	write(t, filepath.Join(dir, "nested", "tiny.txt"))
	if err := os.WriteFile(filepath.Join(dir, "nested", "tiny.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "nested", "huge.txt"))
	if err := os.WriteFile(filepath.Join(dir, "nested", "huge.txt"), []byte(strings.Repeat("x", 33)), 0o600); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "nested", "wrong.bin"))
	for _, name := range []string{"second.txt", "third.txt", "fourth.txt"} {
		write(t, filepath.Join(dir, "other", name))
	}
	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || res.WarningCount != 0 || !res.Truncated || res.TrackedCount != 3 {
		t.Fatalf("filtered recursive scan: %+v", res)
	}
	assertTrackedRelPaths(t, svc, dir, []string{"nested/match.txt", "other/second.txt", "other/third.txt"})
}

func TestRecursiveDiscoverySteadyStateZeroWrite(t *testing.T) {
	svc, dir, p := recursiveFixture(t, ledger.WatchFilters{}, 5, 50)
	write(t, filepath.Join(dir, "nested", "keep.txt"))
	if res := watch.ReconcilePolicy(t.Context(), svc, p, nil); res.Canceled {
		t.Fatalf("initial recursive scan: %+v", res)
	}
	statePath := filepath.Join(svc.Store.Home, "store.json")
	before, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || res.WarningCount != 0 || res.TrackedCount != 1 {
		t.Fatalf("steady recursive scan: %+v", res)
	}
	after, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	afterInfo, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) || !info.ModTime().Equal(afterInfo.ModTime()) {
		t.Fatal("unchanged recursive scan rewrote store.json")
	}
}

func trackedRelPaths(t *testing.T, svc *lifecycle.Service, root string) []string {
	t.Helper()
	st, err := svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	paths := make([]string, 0, len(st.Items))
	for _, it := range st.Items {
		rel, err := filepath.Rel(root, it.Path)
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, filepath.ToSlash(rel))
	}
	return paths
}

func TestRecursiveDiscoveryCancellationReturnsContextError(t *testing.T) {
	svc, dir, p := recursiveFixture(t, ledger.WatchFilters{}, 4, 20)
	write(t, filepath.Join(dir, "nested", "keep.txt"))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	res := watch.ReconcilePolicy(ctx, svc, p, nil)
	if !res.Canceled {
		t.Fatalf("canceled recursive scan: %+v", res)
	}
}

func TestRecursiveDiscoveryExtendedLengthRoot(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows extended-length paths")
	}
	svc, dir, p := recursiveFixture(t, ledger.WatchFilters{}, 4, 20)
	write(t, filepath.Join(dir, "nested", "keep.txt"))
	extended := `\\?\` + strings.TrimPrefix(filepath.Clean(dir), `\\`)
	root, err := svc.WatchPath(ledger.WatchPolicy{Path: extended, Identity: p.Identity})
	if err != nil {
		t.Fatalf("extended watch root: %v", err)
	}
	if root != dir {
		t.Fatalf("extended root changed spelling: %q != %q", root, dir)
	}
	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || res.WarningCount != 0 {
		t.Fatalf("extended root scan: %+v", res)
	}
	assertTrackedRelPaths(t, svc, dir, []string{"nested/keep.txt"})
}

func TestRecursiveDiscoveryInvariantCapDepthAndFileOnly(t *testing.T) {
	for seed := range 12 {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			svc, dir, p := recursiveFixture(t, ledger.WatchFilters{}, 4, 7)
			for i := range 25 {
				rel := fmt.Sprintf("d%d/s%d/file-%02d.txt", i%3, i%2, i)
				write(t, filepath.Join(dir, filepath.FromSlash(rel)))
			}
			res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
			st, err := svc.Store.Read()
			if err != nil || res.Canceled || len(st.Items) != 7 || res.TrackedCount != 7 || res.Cap != 7 {
				t.Fatalf("invariant seed %d: res=%+v items=%+v err=%v", seed, res, st.Items, err)
			}
			for _, it := range st.Items {
				rel, err := filepath.Rel(dir, it.Path)
				if err != nil || it.IsDir || strings.Count(filepath.ToSlash(rel), "/")+1 > 4 {
					t.Fatalf("invalid recursive item seed %d: %+v rel=%q err=%v", seed, it, rel, err)
				}
			}
		})
	}
}

func TestRecursiveDiscoveryUnderAncestorPolicyAndTempDownloadsDoNotStealCap(t *testing.T) {
	svc, outerDir := fixture(t)
	if _, err := svc.SetWatchApproved(outerDir, "30d", ledger.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	innerDir := filepath.Join(outerDir, "cache")
	if err := os.MkdirAll(innerDir, 0o700); err != nil {
		t.Fatal(err)
	}
	inner, err := svc.SetWatchApprovedWithConfig(innerDir, "7d", ledger.WatchFirstSeen, nil, &ledger.WatchScopeConfig{
		Scope: ledger.WatchScopeRecursive, MaxDepth: 4, MaxItems: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	baseTime := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	tempOld := filepath.Join(innerDir, "sub", "downloading.crdownload")
	write(t, tempOld)
	if err := os.Chtimes(tempOld, baseTime, baseTime); err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"a.txt", "b.txt", "c.txt"} {
		p := filepath.Join(innerDir, "sub", name)
		write(t, p)
		mt := baseTime.Add(time.Duration(i+1) * time.Hour)
		if err := os.Chtimes(p, mt, mt); err != nil {
			t.Fatal(err)
		}
	}
	res := watch.ReconcilePolicy(t.Context(), svc, inner, nil)
	if res.Canceled || res.WarningCount != 0 || !res.Truncated || res.TrackedCount != 2 || res.Cap != 2 {
		t.Fatalf("inner recursive scan under ancestor policy: %+v", res)
	}
	assertTrackedRelPaths(t, svc, innerDir, []string{"sub/a.txt", "sub/b.txt"})
}

func TestRecursiveDiscoveryGraveyardIsolationAndExtendedPath(t *testing.T) {
	svc, dir, p := recursiveFixture(t, ledger.WatchFilters{}, 6, 2)
	oldStamp := time.Now().Add(-72 * time.Hour)
	// Place graveyard-named and nested-home directories with older mtimes than real files.
	nestedHome := filepath.Join(dir, "custom-home")
	if err := os.MkdirAll(filepath.Join(nestedHome, "graveyard", "1-grave"), 0o700); err != nil {
		t.Fatal(err)
	}
	graveFiles := []string{
		filepath.Join(dir, ".obituary", "graveyard", "key", "1-a", "buried.txt"),
		filepath.Join(dir, "sub", ".OBITUARY", "buried2.txt"),
		filepath.Join(nestedHome, "graveyard", "1-grave", "buried3.txt"),
	}
	for _, f := range graveFiles {
		write(t, f)
		if err := os.Chtimes(f, oldStamp, oldStamp); err != nil {
			t.Fatal(err)
		}
	}
	// Copy ledger into nestedHome and point Store.Home there (with \\?\ prefix on Windows)
	// to prove graveyard/OBIT_HOME isolation even under extended-length & mixed-case paths.
	oldHome := svc.Store.Home
	entries, err := os.ReadDir(oldHome)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(oldHome, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(nestedHome, entry.Name()), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if runtime.GOOS == "windows" {
		svc.Store.Home = `\\?\` + strings.ToUpper(nestedHome)
	} else {
		svc.Store.Home = nestedHome
	}
	wantFiles := []string{filepath.Join(dir, "real", "a.txt"), filepath.Join(dir, "real", "b.txt")}
	for _, f := range wantFiles {
		write(t, f)
	}
	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || res.WarningCount != 0 || res.TrackedCount != 2 || res.Truncated {
		t.Fatalf("graveyard isolation scan: %+v", res)
	}
	assertTrackedRelPaths(t, svc, dir, []string{"real/a.txt", "real/b.txt"})
}

func TestRecursiveDiscoveryExemptByIdentityNotPath(t *testing.T) {
	svc, dir, p := recursiveFixture(t, ledger.WatchFilters{}, 4, 20)
	target := filepath.Join(dir, "nested", "report.txt")
	write(t, target)
	if res := watch.ReconcilePolicy(t.Context(), svc, p, nil); res.Canceled || res.TrackedCount != 1 {
		t.Fatalf("initial scan: %+v", res)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Items) != 1 {
		t.Fatalf("initial items: %+v %v", st.Items, err)
	}
	if _, err := svc.Cancel([]string{fmt.Sprint(st.Items[0].ID)}); err != nil {
		t.Fatal(err)
	}
	// Replace the spared file with a brand new file at the exact same path (new identity).
	moved := filepath.Join(dir, "nested", "spared-moved.txt")
	if err := os.Rename(target, moved); err != nil {
		t.Fatal(err)
	}
	write(t, target)
	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || res.WarningCount != 0 || res.TrackedCount != 1 {
		t.Fatalf("rescan after replacement: %+v", res)
	}
	// New file at target must be tracked; moved spared file must remain exempt.
	assertTrackedRelPaths(t, svc, dir, []string{"nested/report.txt"})
}

func TestRecursiveDiscoveryTrackedCountReflectsActualCommit(t *testing.T) {
	svc, dir, p := recursiveFixture(t, ledger.WatchFilters{}, 4, 5)
	svc.Owner = func(string) (string, bool, error) { return dir, true, nil }
	svc.OwnerBatch = func(_ context.Context, paths []string) []lifecycle.Ownership {
		out := make([]lifecycle.Ownership, len(paths))
		for i := range out {
			out[i] = lifecycle.Ownership{Root: dir, Tracked: true}
		}
		return out
	}
	for i := range 3 {
		write(t, filepath.Join(dir, "sub", fmt.Sprintf("tracked-%d.txt", i)))
	}
	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || res.TrackedCount != 0 {
		t.Fatalf("all-rejected recursive scan reported TrackedCount=%d, want 0: %+v", res.TrackedCount, res)
	}
}

func TestRecursiveDiscoveryPropertyInvariants(t *testing.T) {
	if testing.Short() {
		t.Skip("property suite builds multi-seed trees")
	}
	baseTime := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	for seed := uint64(1); seed <= 12; seed++ {
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			rng := rand.New(rand.NewPCG(seed, seed*31+7))
			maxDepth := 1 + rng.IntN(8)
			maxItems := 1 + rng.IntN(12)
			filters := ledger.WatchFilters{IgnoreDirs: []string{"protected"}}
			if seed%2 == 0 {
				filters.OnlyExts = []string{".txt"}
			}
			svc, dir, p := recursiveFixture(t, filters, maxDepth, maxItems)
			outside := t.TempDir()
			write(t, filepath.Join(outside, "escaped.txt"))
			if runtime.GOOS == "windows" {
				link := filepath.Join(dir, "junc")
				if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, outside).CombinedOutput(); err != nil {
					t.Fatalf("mklink /J: %v %s", err, out)
				}
			} else {
				if err := os.Symlink(outside, filepath.Join(dir, "sym")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(dir, filepath.Join(dir, "cycle")); err != nil {
					t.Fatal(err)
				}
			}
			// Plant forbidden subtrees with very old mtimes.
			oldTime := baseTime.Add(-24 * time.Hour)
			for _, bad := range []string{
				filepath.Join(dir, "repo", ".git", "HEAD"),
				filepath.Join(dir, "repo", "src.txt"),
				filepath.Join(dir, "worktree", ".git"),
				filepath.Join(dir, "worktree", "wt.txt"),
				filepath.Join(dir, ".obituary", "graveyard", "g.txt"),
				filepath.Join(dir, "protected", "keep.txt"),
			} {
				write(t, bad)
				_ = os.Chtimes(bad, oldTime, oldTime)
			}
			// Generate random files at depths 1..10 with distinct mtimes.
			eligible := make(map[string]int64)
			for i := range 30 {
				depth := 1 + rng.IntN(10)
				parts := make([]string, depth)
				for d := 0; d < depth-1; d++ {
					parts[d] = fmt.Sprintf("d%d", rng.IntN(2))
				}
				ext := ".txt"
				if rng.IntN(3) == 0 {
					ext = ".bin"
				}
				parts[depth-1] = fmt.Sprintf("f%02d%s", i, ext)
				rel := strings.Join(parts, "/")
				abs := filepath.Join(dir, filepath.FromSlash(rel))
				write(t, abs)
				mt := baseTime.Add(time.Duration(i) * time.Minute)
				if err := os.Chtimes(abs, mt, mt); err != nil {
					t.Fatal(err)
				}
				if depth <= maxDepth && (len(filters.OnlyExts) == 0 || ext == ".txt") {
					eligible[rel] = mt.UnixNano()
				}
			}
			res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
			if res.Canceled || res.WarningCount != 0 {
				t.Fatalf("seed %d scan failed: %+v", seed, res)
			}
			st, err := svc.Store.Read()
			if err != nil {
				t.Fatal(err)
			}
			if len(st.Items) > maxItems || res.TrackedCount != len(st.Items) {
				t.Fatalf("seed %d cap/count invariant broken: items=%d tracked=%d cap=%d", seed, len(st.Items), res.TrackedCount, maxItems)
			}
			wantCount := min(len(eligible), maxItems)
			if len(st.Items) != wantCount {
				t.Fatalf("seed %d tracked=%d want=%d (eligible=%d cap=%d)", seed, len(st.Items), wantCount, len(eligible), maxItems)
			}
			trackedMtimes := make(map[string]int64, len(st.Items))
			var maxTrackedMtime int64
			for _, it := range st.Items {
				if it.IsDir {
					t.Fatalf("seed %d tracked a directory: %+v", seed, it)
				}
				rel, err := filepath.Rel(dir, it.Path)
				if err != nil {
					t.Fatalf("seed %d item escaped root: %+v", seed, it)
				}
				slash := filepath.ToSlash(rel)
				mt, ok := eligible[slash]
				if !ok {
					t.Fatalf("seed %d tracked ineligible/forbidden file %q", seed, slash)
				}
				trackedMtimes[slash] = mt
				if mt > maxTrackedMtime {
					maxTrackedMtime = mt
				}
			}
			// Sliding window oldest-mtime property: no untracked eligible file may be strictly older than a tracked file.
			for rel, mt := range eligible {
				if _, ok := trackedMtimes[rel]; !ok && mt < maxTrackedMtime {
					t.Fatalf("seed %d sliding window skipped older eligible file %q (%d < %d)", seed, rel, mt, maxTrackedMtime)
				}
			}
		})
	}
}

func TestRecursiveReconcileConcurrentMutations(t *testing.T) {
	if testing.Short() {
		t.Skip("concurrent mutation test runs parallel filesystem workers")
	}
	svc, dir, p := recursiveFixture(t, ledger.WatchFilters{}, 4, 8)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := range 30 {
			path := filepath.Join(dir, fmt.Sprintf("g%d", i%3), fmt.Sprintf("f-%02d.txt", i))
			_ = os.MkdirAll(filepath.Dir(path), 0o700)
			_ = os.WriteFile(path, []byte(fmt.Sprintf("v-%d", i)), 0o600)
			if i%4 == 0 {
				_ = os.Remove(filepath.Join(dir, fmt.Sprintf("g%d", i%3), fmt.Sprintf("f-%02d.txt", max(0, i-4))))
			}
		}
	}()
	go func() {
		defer wg.Done()
		for range 8 {
			res := watch.ReconcilePolicy(ctx, svc, p, nil)
			if res.TrackedCount > 8 {
				t.Errorf("concurrent scan exceeded cap: %+v", res)
			}
		}
	}()
	wg.Wait()

	final := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	st, err := svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if final.Canceled || len(st.Items) > 8 || final.TrackedCount != len(st.Items) {
		t.Fatalf("post-concurrency convergence broken: res=%+v items=%d", final, len(st.Items))
	}
}
