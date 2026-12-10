package lifecycle_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/auto"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/testenv"
	"github.com/woodfishhhh/obituary/internal/watch"
)

func TestWatchRemovedPolicyDropsItsExemptions(t *testing.T) {
	if testing.Short() {
		t.Skip("folder policy evidence uses a real Git repository")
	}
	f, path, p := watchFixture(t, "keep.txt", core.WatchFirstSeen)
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	spareWatchFixture(t, f, path, false)
	if err := f.svc.RemoveWatchID(p.ID); err != nil {
		t.Fatal(err)
	}
	st, err := f.svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Watches) != 0 || len(st.WatchExemptions) != 0 {
		t.Fatalf("removed policy retained orphan exemptions: %+v", st.WatchExemptions)
	}
}

func TestWatchRemoveThroughOriginalParentAlias(t *testing.T) {
	if testing.Short() {
		t.Skip("junction fixture starts cmd.exe")
	}
	f := newFixture(t)
	real := filepath.Join(f.dir, "real")
	path := filepath.Dir(f.file("real/downloads/keep.txt"))
	alias := filepath.Join(f.dir, "alias")
	directoryLink(t, alias, real)
	input := filepath.Join(alias, "downloads")
	if _, err := f.svc.SetWatch(input, "1d", core.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RemoveWatch(input); err != nil {
		t.Fatalf("original parent alias could not remove policy: %v", err)
	}
	policies, err := f.svc.Watches()
	if err != nil || len(policies) != 0 || !exists(path) {
		t.Fatalf("alias removal: %+v %v", policies, err)
	}
}

func TestWatchRemoveMissingDirectoryByAliasOrID(t *testing.T) {
	for _, byID := range []bool{false, true} {
		t.Run(fmt.Sprint(byID), func(t *testing.T) {
			f := newFixture(t)
			dir := filepath.Dir(f.file("downloads/keep.txt"))
			p, err := f.svc.SetWatch(dir, "1d", core.WatchFirstSeen)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(dir, dir+"-moved"); err != nil {
				t.Fatal(err)
			}
			if byID {
				err = f.svc.RemoveWatchID(p.ID)
			} else {
				err = f.svc.RemoveWatch(dir)
			}
			if err != nil {
				t.Fatal(err)
			}
			policies, err := f.svc.Watches()
			if err != nil || len(policies) != 0 || !exists(dir+"-moved") {
				t.Fatalf("missing removal: %+v %v", policies, err)
			}
		})
	}
}

func TestWatchDistinctUnicodePolicies(t *testing.T) {
	testenv.RequireDistinctUnicodeNames(t)
	f := newFixture(t)
	var policies []core.WatchPolicy
	for _, name := range []string{"K", "K"} {
		dir := filepath.Dir(f.file(name + "/keep.txt"))
		p, err := f.svc.SetWatch(dir, "1d", core.WatchFirstSeen)
		if err != nil {
			t.Fatal(err)
		}
		policies = append(policies, p)
	}
	if policies[0].ID == policies[1].ID {
		t.Fatal("Unicode policies merged")
	}
	if err := f.svc.RemoveWatch(policies[1].Path); err != nil {
		t.Fatal(err)
	}
	remain, err := f.svc.Watches()
	if err != nil || len(remain) != 1 || remain[0].ID != policies[0].ID {
		t.Fatalf("Unicode removal changed sibling: %+v %v", remain, err)
	}
}

func assertLockFree(t *testing.T, home, name string) {
	t.Helper()
	release, ok, err := ledger.TryLockExclusive(filepath.Join(home, name))
	if err != nil {
		t.Fatalf("TryLockExclusive(%s): %v", name, err)
	}
	if !ok {
		t.Fatalf("AfterChange ran while %s was still held", name)
	}
	release()
}

func TestRemoveWatchAndRemoveWatchIDNotifyAfterChangeUnlocked(t *testing.T) {
	for _, byID := range []bool{false, true} {
		name := "RemoveWatch"
		if byID {
			name = "RemoveWatchID"
		}
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			f.svc.Owner = auto.Owner
			filePath := f.file("downloads/temp.txt")
			dir := filepath.Dir(filePath)
			p, err := f.svc.SetWatchApproved(dir, "1d", core.WatchFirstSeen)
			if err != nil {
				t.Fatal(err)
			}
			if err := watch.Reconcile(f.svc); err != nil {
				t.Fatal(err)
			}
			if len(f.items()) != 1 {
				t.Fatalf("expected 1 registered item, got %+v", f.items())
			}

			calls := 0
			f.svc.AfterChange = func(svc *core.Service) {
				calls++
				assertLockFree(t, svc.Store.Home, "store.lock")
				st, readErr := svc.Store.ReadHot()
				if readErr != nil || len(st.Watches) != 0 || len(st.Items) != 0 {
					t.Fatalf("AfterChange observed pre-removal state: watches=%+v items=%+v err=%v", st.Watches, st.Items, readErr)
				}
			}

			if byID {
				err = f.svc.RemoveWatchID(p.ID)
			} else {
				err = f.svc.RemoveWatch(dir)
			}
			if err != nil {
				t.Fatalf("%s failed: %v", name, err)
			}
			if calls != 1 {
				t.Fatalf("expected AfterChange once after %s, got %d", name, calls)
			}

			// Removing a non-existent policy must fail without triggering AfterChange.
			if byID {
				err = f.svc.RemoveWatchID(p.ID)
			} else {
				err = f.svc.RemoveWatch(dir)
			}
			if err == nil {
				t.Fatalf("expected error removing missing policy via %s", name)
			}
			if calls != 1 {
				t.Fatalf("failed %s unexpectedly triggered AfterChange: calls=%d", name, calls)
			}
		})
	}
}

func TestRemoveWatchDropsWatchBurialAndQuotaProposals(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = auto.Owner
	f.svc.GraveyardMaxBytes = 4096
	f.svc.OwnerBatch, f.svc.PrepareOwners = auto.OwnerBatch, auto.PrepareOwners

	dirFile := f.file("downloads/folder-item/note.txt")
	hugeFile := f.file("downloads/huge.bin")
	if err := os.WriteFile(hugeFile, []byte(strings.Repeat("x", 6000)), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, pth := range []string{dirFile, filepath.Dir(dirFile), hugeFile} {
		if err := os.Chtimes(pth, f.clock, f.clock); err != nil {
			t.Fatal(err)
		}
	}
	dir := filepath.Dir(hugeFile)
	p, err := f.svc.SetWatchApproved(dir, "1h", core.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	f.sweepAt(2 * time.Hour)

	st, err := f.svc.Store.ReadHot()
	if err != nil {
		t.Fatal(err)
	}
	hasBurial, hasQuota := false, false
	for _, prop := range st.Proposals {
		if prop.Kind == ledger.ProposalWatchBurial {
			hasBurial = true
		}
		if prop.Kind == ledger.ProposalGraveyardQuota {
			hasQuota = true
		}
	}
	if !hasBurial || !hasQuota {
		t.Fatalf("expected both watch-burial and graveyard-quota proposals before removal, got %+v", st.Proposals)
	}

	if err := f.svc.RemoveWatchID(p.ID); err != nil {
		t.Fatalf("RemoveWatchID: %v", err)
	}
	after, err := f.svc.Store.ReadHot()
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Watches) != 0 || len(after.Items) != 0 || len(after.Proposals) != 0 {
		t.Fatalf("RemoveWatchID left orphan state: watches=%+v items=%+v proposals=%+v", after.Watches, after.Items, after.Proposals)
	}
}

func TestRejectWatchBurialNotifiesAfterChangeUnlocked(t *testing.T) {
	f, _, _ := watchFixture(t, "tree/file.zip", core.WatchFirstSeen)
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	f.sweepAt(2 * time.Hour)
	st, err := f.svc.Store.ReadHot()
	if err != nil || len(st.Proposals) != 1 || st.Proposals[0].Kind != ledger.ProposalWatchBurial {
		t.Fatalf("expected 1 watch-burial proposal, got %+v %v", st.Proposals, err)
	}
	burialPropID := st.Proposals[0].ID

	// Add an unrelated pending watch proposal whose rejection does not mutate st.Items.
	otherDir := filepath.Dir(f.file("other/a.txt"))
	if _, err := f.svc.SetWatch(otherDir, "1d", core.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	st, err = f.svc.Store.ReadHot()
	if err != nil {
		t.Fatal(err)
	}
	var watchPropID int64
	for _, prop := range st.Proposals {
		if prop.Kind == ledger.ProposalWatch {
			watchPropID = prop.ID
		}
	}
	if watchPropID == 0 {
		t.Fatalf("missing pending ProposalWatch: %+v", st.Proposals)
	}

	calls := 0
	f.svc.AfterChange = func(svc *core.Service) {
		calls++
		assertLockFree(t, svc.Store.Home, "store.lock")
		assertLockFree(t, svc.Store.Home, "proposals.lock")
		cur, readErr := svc.Store.ReadHot()
		if readErr != nil || len(cur.Items) != 0 {
			t.Fatalf("AfterChange observed stale items after watch-burial reject: %+v %v", cur.Items, readErr)
		}
	}

	// Rejecting ProposalWatch does not mutate st.Items -> must not invoke AfterChange.
	rows, err := f.svc.Reject([]string{fmt.Sprint(watchPropID)})
	if err != nil || len(rows) != 1 || rows[0].Error != "" {
		t.Fatalf("reject watch proposal: %+v %v", rows, err)
	}
	if calls != 0 {
		t.Fatalf("non-item proposal rejection triggered AfterChange: %d", calls)
	}

	// Rejecting unknown ref must not invoke AfterChange.
	if _, err := f.svc.Reject([]string{"999999"}); err != nil {
		t.Fatalf("reject unknown: %v", err)
	}
	if calls != 0 {
		t.Fatalf("missing proposal rejection triggered AfterChange: %d", calls)
	}

	// Rejecting ProposalWatchBurial removes the item and triggers AfterChange once outside locks.
	rows, err = f.svc.Reject([]string{fmt.Sprint(burialPropID)})
	if err != nil || len(rows) != 1 || rows[0].Error != "" {
		t.Fatalf("reject watch-burial proposal: %+v %v", rows, err)
	}
	if calls != 1 {
		t.Fatalf("expected AfterChange once after rejecting watch-burial, got %d", calls)
	}
}

func TestWatchFilterPruneNotifiesAfterChangeUnlocked(t *testing.T) {
	cases := []struct {
		name  string
		apply func(svc *core.Service, dir string, policyID int64, ignoreDirs []string) error
	}{
		{
			name: "UpdateWatchFilters",
			apply: func(svc *core.Service, _ string, policyID int64, ignoreDirs []string) error {
				_, err := svc.UpdateWatchFilters(policyID, core.WatchFilters{IgnoreDirs: ignoreDirs})
				return err
			},
		},
		{
			name: "SetWatchWithFilters",
			apply: func(svc *core.Service, dir string, _ int64, ignoreDirs []string) error {
				_, err := svc.SetWatchWithFilters(dir, "1d", core.WatchFirstSeen, core.WatchFilters{IgnoreDirs: ignoreDirs})
				return err
			},
		},
		{
			name: "SetWatchApprovedWithFilters",
			apply: func(svc *core.Service, dir string, _ int64, ignoreDirs []string) error {
				_, err := svc.SetWatchApprovedWithFilters(dir, "1d", core.WatchFirstSeen, core.WatchFilters{IgnoreDirs: ignoreDirs})
				return err
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.svc.Owner = auto.Owner
			f.file("downloads/keep/important.txt")
			f.file("downloads/temp.txt")
			dir := filepath.Join(f.dir, "downloads")
			p, err := f.svc.SetWatchApproved(dir, "1d", core.WatchFirstSeen)
			if err != nil {
				t.Fatal(err)
			}
			if err := watch.Reconcile(f.svc); err != nil {
				t.Fatal(err)
			}
			if len(f.items()) != 2 {
				t.Fatalf("expected 2 tracked items before filter prune, got %+v", f.items())
			}

			calls := 0
			f.svc.AfterChange = func(svc *core.Service) {
				calls++
				assertLockFree(t, svc.Store.Home, "store.lock")
				st, readErr := svc.Store.ReadHot()
				if readErr != nil || len(st.Items) != 1 || filepath.Base(st.Items[0].Path) != "temp.txt" {
					t.Fatalf("AfterChange observed unpruned items: %+v %v", st.Items, readErr)
				}
			}

			// Adding a non-matching IgnoreDirs rule prunes nothing -> 0 notifications.
			if err := tc.apply(f.svc, dir, p.ID, []string{"nonexistent-dir"}); err != nil {
				t.Fatalf("%s (no-op): %v", tc.name, err)
			}
			if calls != 0 {
				t.Fatalf("%s triggered AfterChange without pruning any item: %d", tc.name, calls)
			}

			// Protecting /keep prunes the tracked /keep directory -> 1 notification outside lock.
			if err := tc.apply(f.svc, dir, p.ID, []string{"nonexistent-dir", "keep"}); err != nil {
				t.Fatalf("%s (prune): %v", tc.name, err)
			}
			if calls != 1 {
				t.Fatalf("%s expected AfterChange once on prune, got %d", tc.name, calls)
			}
		})
	}
}
