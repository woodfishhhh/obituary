package watch_test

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
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/watch"
)

func emptyDirFixture(t *testing.T, filters ledger.WatchFilters, depth, items int, clock *time.Time) (*lifecycle.Service, string, ledger.WatchPolicy) {
	t.Helper()
	svc, dir := fixture(t)
	if clock != nil {
		svc.Now = func() time.Time { return *clock }
	}
	svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	svc.OwnerBatch = func(_ context.Context, paths []string) []lifecycle.Ownership {
		out := make([]lifecycle.Ownership, len(paths))
		now := time.Now()
		for i := range out {
			out[i].CheckedAt = now
		}
		return out
	}
	svc.PrepareOwners = nil
	p, err := svc.SetWatchApprovedWithConfig(dir, "24h", ledger.WatchFirstSeen, &filters, &ledger.WatchScopeConfig{
		Scope: ledger.WatchScopeRecursive, CleanEmptyDirs: true, MaxDepth: depth, MaxItems: items,
	})
	if err != nil {
		t.Fatal(err)
	}
	return svc, dir, p
}

func TestEmptyDirPredicateAllSixConditions(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	svc, dir, p := emptyDirFixture(t, ledger.WatchFilters{IgnoreDirs: []string{"protected/sub"}}, 6, 50, &now)

	// 1. Plain empty leaf -> tracked
	mustMkdir(t, filepath.Join(dir, "leaf-empty"))
	// 2. Leaf with valid .DS_Store & Thumbs.db (<= 1 MiB, Nlink == 1) -> tracked
	mustMkdir(t, filepath.Join(dir, "leaf-meta"))
	write(t, filepath.Join(dir, "leaf-meta", ".DS_Store"))
	write(t, filepath.Join(dir, "leaf-meta", "Thumbs.db"))
	// 3. Folder with desktop.ini (mixed case) -> MUST NOT be tracked
	mustMkdir(t, filepath.Join(dir, "custom-icon"))
	write(t, filepath.Join(dir, "custom-icon", "Desktop.INI"))
	// 4. Parent containing only an empty child dir -> parent MUST NOT be tracked, only child leaf
	mustMkdir(t, filepath.Join(dir, "nested", "leaf-child"))
	// 5. Folder with oversized disguised .DS_Store (> 1 MiB) -> MUST NOT be tracked
	mustMkdir(t, filepath.Join(dir, "huge-meta"))
	if err := os.WriteFile(filepath.Join(dir, "huge-meta", ".DS_Store"), make([]byte, lifecycle.WatchEmptyDirMetadataMaxBytes+1), 0o600); err != nil {
		t.Fatal(err)
	}
	// 6. Folder with hardlinked .DS_Store (Nlink > 1) -> MUST NOT be tracked
	mustMkdir(t, filepath.Join(dir, "hl-meta"))
	hlSrc := filepath.Join(dir, "hl-meta", ".DS_Store")
	write(t, hlSrc)
	hlOther := filepath.Join(t.TempDir(), "other-ds")
	if err := os.Link(hlSrc, hlOther); err != nil {
		t.Skipf("hard link unsupported on temp filesystem: %v", err)
	}
	// 7. IgnoreDirs match & IgnoreDirs ancestor -> MUST NOT be tracked
	mustMkdir(t, filepath.Join(dir, "protected", "sub"))
	// 8. Nested Git repository -> MUST NOT be tracked
	mustMkdir(t, filepath.Join(dir, "git-repo", ".git"))
	// 9. Another WatchPolicy root inside -> MUST NOT be tracked
	otherWatch := filepath.Join(dir, "other-watch")
	mustMkdir(t, otherWatch)
	if _, err := svc.SetWatchApproved(otherWatch, "7d", ledger.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}

	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || res.WarningCount != 0 {
		t.Fatalf("empty dir reconcile: %+v", res)
	}
	assertTrackedRelPaths(t, svc, dir, []string{"leaf-empty", "leaf-meta", "nested/leaf-child"})

	st, err := svc.Store.ReadHot()
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range st.Items {
		if !it.IsDir || !lifecycle.IsEmptyDirWatchItem(it) {
			t.Fatalf("expected EmptyDir item, got %+v", it)
		}
		if !it.Watch.EmptySince.Equal(now) || !it.ExpiresAt.Equal(now.Add(24*time.Hour)) {
			t.Fatalf("INV-17.3 EmptySince timing mismatch: %+v", it)
		}
	}
}

func TestEmptyDirRepopulationWithdrawsAndSingleStepBottomUp(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	svc, dir, p := emptyDirFixture(t, ledger.WatchFilters{}, 6, 50, &now)

	leaf := filepath.Join(dir, "parent", "leaf")
	mustMkdir(t, leaf)
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	assertTrackedRelPaths(t, svc, dir, []string{"parent/leaf"})

	// Steady-state scan must not bump Rev or rewrite store.json.
	beforeStamp := svc.Store.StateStamp()
	now = now.Add(2 * time.Hour)
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	if afterStamp := svc.Store.StateStamp(); beforeStamp.Valid && afterStamp != beforeStamp {
		t.Fatalf("steady-state empty dir scan rewrote store.json")
	}

	// Repopulating leaf with a file withdraws leaf (empty-dir-repopulated) and tracks the new file with zero overlap.
	doc := filepath.Join(leaf, "hello.txt")
	write(t, doc)
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	assertTrackedRelPaths(t, svc, dir, []string{"parent/leaf/hello.txt"})
	events, err := svc.Store.History(20)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(events, func(ev ledger.Event) bool {
		return ev.Action == lifecycle.ActionCanceled && ev.Detail == lifecycle.WatchEmptyDirRepopulatedReason
	}) {
		t.Fatalf("missing empty-dir-repopulated audit event: %+v", events)
	}

	// Expiring and burying hello.txt empties leaf cleanly, so leaf starts a fresh EmptySince.
	svc.WatchFileProposals = true
	now = now.Add(25 * time.Hour)
	if _, err := svc.Sweep(false); err != nil {
		t.Fatal(err)
	}
	stPending, err := svc.Store.ReadHot()
	if err != nil {
		t.Fatal(err)
	}
	for _, prop := range stPending.Proposals {
		if prop.Kind == ledger.ProposalWatchBurial {
			if _, err := svc.ApproveWatchBurialBatch(prop); err != nil {
				t.Fatalf("approve file burial: %v", err)
			}
		}
	}
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	assertTrackedRelPaths(t, svc, dir, []string{"parent/leaf"})

	// Advance past leaf lifespan -> proposal created -> approve -> ONLY leaf buried, NOT parent.
	now = now.Add(25 * time.Hour)
	if _, err := svc.Sweep(false); err != nil {
		t.Fatal(err)
	}
	st, err := svc.Store.ReadHot()
	if err != nil || len(st.Proposals) != 1 || st.Proposals[0].Kind != ledger.ProposalWatchBurial {
		t.Fatalf("expected watch-burial proposal for empty dir: %+v %v", st.Proposals, err)
	}
	if !st.Proposals[0].WatchBurial.EmptyDir {
		t.Fatalf("expected EmptyDir flag on proposal: %+v", st.Proposals[0].WatchBurial)
	}
	out, err := svc.ApproveWatchBurial(st.Proposals[0])
	if err != nil || out.Action != lifecycle.ActionBuried {
		t.Fatalf("approve empty dir burial: %+v %v", out, err)
	}
	// Parent must still exist untouched on disk after burying leaf.
	if _, err := os.Stat(filepath.Join(dir, "parent")); err != nil {
		t.Fatalf("parent directory must not be cascade-removed in same round: %v", err)
	}
	// Next scan discovers parent as a brand-new leaf starting EmptySince at now.
	now = now.Add(time.Hour)
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	assertTrackedRelPaths(t, svc, dir, []string{"parent"})
	st, err = svc.Store.ReadHot()
	if err != nil || len(st.Items) != 1 || !st.Items[0].Watch.EmptySince.Equal(now) {
		t.Fatalf("parent should start fresh EmptySince at %v, got %+v %v", now, st.Items, err)
	}
	_ = p
}

func TestEmptyDirInteractionWithOnlyExtsFilter(t *testing.T) {
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	svc, dir, _ := emptyDirFixture(t, ledger.WatchFilters{OnlyExts: []string{".log"}}, 6, 50, &now)

	// Directory with a non-matching real file (.txt) must NEVER be treated as empty!
	write(t, filepath.Join(dir, "has-real-file", "keep.txt"))
	// Truly empty leaf directory IS tracked when user explicitly enabled CleanEmptyDirs.
	mustMkdir(t, filepath.Join(dir, "truly-empty"))
	// Matching .log file inside a subdir IS tracked; its parent subdir is NOT tracked.
	write(t, filepath.Join(dir, "with-log", "cache.log"))

	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	assertTrackedRelPaths(t, svc, dir, []string{"truly-empty", "with-log/cache.log"})
}

// Property test (INV-17): randomized concurrent-like sequences of file/subdir/
// desktop.ini/.DS_Store mutations, scans, clock advances, sweeps, approvals and
// rejections must NEVER violate parent-child zero overlap or touch desktop.ini/non-empty dirs.
func TestPropertyEmptyDirStateMachine(t *testing.T) {
	for _, seed := range []uint64{0x1701, 0x1702, 0x1703} {
		t.Run(fmt.Sprintf("seed-%x", seed), func(t *testing.T) {
			rng := rand.New(rand.NewPCG(seed, seed^0xdeadbeef))
			now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
			svc, dir, _ := emptyDirFixture(t, ledger.WatchFilters{}, 5, 50, &now)
			svc.WatchStableWindow = time.Second

			// Create a permanent desktop.ini custom-icon folder and several dynamic slots.
			iconDir := filepath.Join(dir, "icon-folder")
			mustMkdir(t, iconDir)
			write(t, filepath.Join(iconDir, "desktop.ini"))

			slots := []string{"a", "a/b", "c", "c/d"}
			for _, s := range slots {
				mustMkdir(t, filepath.Join(dir, filepath.FromSlash(s)))
			}

			for step := range 40 {
				slot := slots[rng.IntN(len(slots))]
				slotAbs := filepath.Join(dir, filepath.FromSlash(slot))
				switch rng.IntN(7) {
				case 0: // ensure dir exists and add a real file
					mustMkdir(t, slotAbs)
					write(t, filepath.Join(slotAbs, fmt.Sprintf("f-%d.txt", rng.IntN(3))))
				case 1: // remove a real file if present
					_ = os.Remove(filepath.Join(slotAbs, fmt.Sprintf("f-%d.txt", rng.IntN(3))))
				case 2: // add .DS_Store
					if info, err := os.Stat(slotAbs); err == nil && info.IsDir() {
						write(t, filepath.Join(slotAbs, ".DS_Store"))
					}
				case 3: // recreate slot dir if buried
					mustMkdir(t, slotAbs)
				case 4: // advance clock & reconcile + sweep
					now = now.Add(12 * time.Hour)
					if err := watch.Reconcile(svc); err != nil {
						t.Fatalf("step %d reconcile: %v", step, err)
					}
					if _, err := svc.Sweep(false); err != nil {
						t.Fatalf("step %d sweep: %v", step, err)
					}
				case 5: // approve or reject pending watch-burial proposal
					st, err := svc.Store.ReadHot()
					if err != nil {
						t.Fatalf("step %d read: %v", step, err)
					}
					for _, prop := range st.Proposals {
						if prop.Kind != ledger.ProposalWatchBurial {
							continue
						}
						if rng.IntN(2) == 0 {
							if _, err := svc.ApproveWatchBurialBatch(prop); err != nil {
								t.Fatalf("step %d approve batch: %v", step, err)
							}
						} else {
							if _, err := svc.RejectReviewed([]string{fmt.Sprintf("#%d", prop.ID)}, []string{lifecycle.ProposalFingerprint(prop)}); err != nil {
								t.Fatalf("step %d reject: %v", step, err)
							}
						}
					}
				case 6: // reconcile only
					if err := watch.Reconcile(svc); err != nil {
						t.Fatalf("step %d reconcile: %v", step, err)
					}
				}
				assertINV17(t, svc, dir, iconDir, step)
			}
		})
	}
}

func assertINV17(t *testing.T, svc *lifecycle.Service, root, iconDir string, step int) {
	t.Helper()
	// 1. Custom icon folder with desktop.ini must always exist and never be tracked or buried.
	if _, err := os.Stat(filepath.Join(iconDir, "desktop.ini")); err != nil {
		t.Fatalf("step %d: custom icon desktop.ini disappeared: %v", step, err)
	}
	st, err := svc.Store.Read()
	if err != nil {
		t.Fatalf("step %d: read ledger: %v", step, err)
	}
	// 2. Pairwise zero overlap across all active items (INV-17.1).
	for i := range st.Items {
		if strings.EqualFold(filepath.Clean(st.Items[i].Path), filepath.Clean(iconDir)) {
			t.Fatalf("step %d: desktop.ini folder was tracked: %+v", step, st.Items[i])
		}
		for j := i + 1; j < len(st.Items); j++ {
			a := filepath.Clean(st.Items[i].Path)
			b := filepath.Clean(st.Items[j].Path)
			if sameOrInside(a, b) || sameOrInside(b, a) {
				t.Fatalf("step %d: INV-17.1 parent-child overlap detected: %q vs %q", step, a, b)
			}
		}
	}
	// 3. No burial ever buried iconDir.
	for _, b := range st.Burials {
		if strings.EqualFold(filepath.Clean(b.Path), filepath.Clean(iconDir)) {
			t.Fatalf("step %d: desktop.ini folder was buried: %+v", step, b)
		}
	}
	_ = root
}

func sameOrInside(child, parent string) bool {
	rel, err := filepath.Rel(strings.ToLower(parent), strings.ToLower(child))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}
