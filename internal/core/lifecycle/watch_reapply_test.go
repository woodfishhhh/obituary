package lifecycle_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/auto"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/watch"
)

func TestWatchReapplyShortenAndExtendFirstSeen(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = auto.Owner
	f.clock = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	dir := filepath.Dir(f.file("downloads/auto.txt"))
	extendedPath := f.file("downloads/extended.txt")
	markedPath := f.file("downloads/marked.txt")
	manualBeforePath := f.file("downloads/manual-before.txt")
	f.add(manualBeforePath, 30*24*time.Hour)

	p, err := f.svc.SetWatchApproved(dir, "2w", core.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	extRows, err := f.svc.Extend([]string{extendedPath}, 10*24*time.Hour)
	if err != nil || core.Failed(extRows) {
		t.Fatalf("extend: %+v %v", extRows, err)
	}
	markRows, err := f.svc.Add([]string{markedPath}, core.AddOptions{ExpiresAt: f.clock.Add(5 * 24 * time.Hour)})
	if err != nil || core.Failed(markRows) {
		t.Fatalf("mark: %+v %v", markRows, err)
	}
	autoPath := filepath.Join(dir, "auto.txt")
	start := f.clock

	// Default ApplyToExisting=false leaves all existing items unchanged.
	f.clock = f.clock.Add(2 * 24 * time.Hour) // 2026-12-10
	if _, res, err := f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{Lifespan: "1w", Age: core.WatchFirstSeen}); err != nil || res.RecalculatedCount != 0 {
		t.Fatalf("default update should not reapply: res=%+v err=%v", res, err)
	}
	if got := findItemByPath(t, f, autoPath).ExpiresAt; !got.Equal(start.Add(14 * 24 * time.Hour)) {
		t.Fatalf("default update changed auto item expiry: got %v want %v", got, start.Add(14*24*time.Hour))
	}

	// Preview reports 1 affected/shortened, 0 immediate, 2 custom skipped (extended + marked).
	preview, err := f.svc.PreviewWatchReapply(p.ID, "1w", core.WatchFirstSeen)
	if err != nil || preview.AffectedCount != 1 || preview.ShortenedCount != 1 || preview.ImmediateCount != 0 || preview.SkippedCustomCount != 2 || preview.SkippedErrorCount != 0 {
		t.Fatalf("unexpected preview: %+v err=%v", preview, err)
	}

	// RequireShortenConfirm blocks unconfirmed shortening atomically.
	if _, _, err := f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{
		Lifespan:              "1w",
		Age:                   core.WatchFirstSeen,
		ApplyToExisting:       true,
		RequireShortenConfirm: true,
	}); !errors.Is(err, core.ErrWatchReapplyConfirmRequired) {
		t.Fatalf("expected ErrWatchReapplyConfirmRequired, got %v", err)
	}

	// Confirmed reapply shortens auto.txt from 12-22 to 12-15, preserves custom items, and triggers AfterChange.
	changes := 0
	f.svc.AfterChange = func(*core.Service) { changes++ }
	_, res, err := f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{
		Lifespan:        "1w",
		Age:             core.WatchFirstSeen,
		ApplyToExisting: true,
	})
	if err != nil || res.RecalculatedCount != 1 || res.ShortenedCount != 1 || res.SkippedCustomCount != 2 || changes != 1 {
		t.Fatalf("reapply shorten: res=%+v changes=%d err=%v", res, changes, err)
	}
	assertItemExpiry(t, f, autoPath, start.Add(7*24*time.Hour))
	assertItemExpiry(t, f, extendedPath, extRows[0].Item.ExpiresAt)
	assertItemExpiry(t, f, markedPath, markRows[0].Item.ExpiresAt)
	assertItemExpiry(t, f, manualBeforePath, start.Add(30*24*time.Hour))

	// Extend 1w -> 2w recalculates auto.txt back to 12-22 with 0 shortened and still preserves custom items.
	_, extRes, err := f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{
		Lifespan:        "2w",
		Age:             core.WatchFirstSeen,
		ApplyToExisting: true,
	})
	if err != nil || extRes.RecalculatedCount != 1 || extRes.ShortenedCount != 0 || extRes.SkippedCustomCount != 2 {
		t.Fatalf("reapply extend: res=%+v err=%v", extRes, err)
	}
	assertItemExpiry(t, f, autoPath, start.Add(14*24*time.Hour))
	assertItemExpiry(t, f, extendedPath, extRows[0].Item.ExpiresAt)
}

func TestWatchReapplyAgeBasisSwitching(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = auto.Owner
	path := f.file("downloads/old.txt")
	dir := filepath.Dir(path)
	mtime := f.clock.Add(-3 * 24 * time.Hour)
	if err := os.Chtimes(path, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	p, err := f.svc.SetWatchApproved(dir, "14d", core.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	createdAt := findItemByPath(t, f, path).CreatedAt

	// Switch first-seen -> modified: deadline moves from createdAt+14d to mtime+7d.
	_, res, err := f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{
		Lifespan:        "7d",
		Age:             core.WatchModified,
		ApplyToExisting: true,
	})
	if err != nil || res.RecalculatedCount != 1 || res.ShortenedCount != 1 {
		t.Fatalf("first-seen -> modified: res=%+v err=%v", res, err)
	}
	it := findItemByPath(t, f, path)
	if it.Watch.Age != core.WatchModified || !it.ExpiresAt.Equal(mtime.Add(7*24*time.Hour)) {
		t.Fatalf("modified expiry mismatch: %+v %+v", it, it.Watch)
	}

	// Switch modified -> first-seen: deadline moves to createdAt+14d.
	_, res, err = f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{
		Lifespan:        "14d",
		Age:             core.WatchFirstSeen,
		ApplyToExisting: true,
	})
	if err != nil || res.RecalculatedCount != 1 || res.ShortenedCount != 0 {
		t.Fatalf("modified -> first-seen: res=%+v err=%v", res, err)
	}
	it = findItemByPath(t, f, path)
	if it.Watch.Age != core.WatchFirstSeen || !it.ExpiresAt.Equal(createdAt.Add(14*24*time.Hour)) {
		t.Fatalf("first-seen expiry mismatch: %+v %+v", it, it.Watch)
	}
}

func TestWatchReapplyShortenedPastExpiryEnforcesQuietBuffer(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = auto.Owner
	if runtime.GOOS != "windows" {
		f.svc.FS = watchFileProbeFS{f.svc.FS, func(core.Identity) error { return nil }}
	}
	path := f.file("downloads/aging.txt")
	dir := filepath.Dir(path)
	p, err := f.svc.SetWatchApproved(dir, "14d", core.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}

	// Advance 10 days so StableSince is long past the 10-minute window.
	f.clock = f.clock.Add(10 * 24 * time.Hour)
	reapplyAt := f.clock
	_, res, err := f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{
		Lifespan:        "7d",
		Age:             core.WatchFirstSeen,
		ApplyToExisting: true,
	})
	if err != nil || res.RecalculatedCount != 1 || res.ShortenedCount != 1 || res.ImmediateCount != 1 {
		t.Fatalf("reapply past expiry: res=%+v err=%v", res, err)
	}
	it := findItemByPath(t, f, path)
	if it.Watch == nil || it.Watch.StableSince.Before(reapplyAt) {
		t.Fatalf("StableSince not reset on shorten: %+v (reapplyAt=%v)", it.Watch, reapplyAt)
	}

	// Sweep immediately and 9 minutes later must NOT bury the file.
	for _, delta := range []time.Duration{0, 9 * time.Minute} {
		out := f.sweepAt(delta)
		if !exists(path) || len(f.burials()) != 0 {
			t.Fatalf("file buried before quiet buffer elapsed (delta=%v): %+v", delta, out)
		}
	}

	// After the 10-minute buffer elapses, sweep buries into the recoverable graveyard.
	out := f.sweepAt(2 * time.Minute) // total 11m after reapplyAt
	if len(out) != 1 || out[0].Action != core.ActionBuried || exists(path) || len(f.burials()) != 1 {
		t.Fatalf("file did not bury cleanly after quiet buffer: out=%+v burials=%+v", out, f.burials())
	}
}

func TestWatchReapplyDirectoryDropsStaleProposalAndStillRequiresApproval(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = auto.Owner
	nested := f.file("downloads/bundle/file.bin")
	bundleDir := filepath.Dir(nested)
	watchDir := filepath.Dir(bundleDir)
	p, err := f.svc.SetWatchApproved(watchDir, "1h", core.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}

	// Expire directory -> generates ProposalWatchBurial #1.
	f.sweepAt(2 * time.Hour)
	firstProp := expiredWatchProposal(t, f)

	// Extend 1h -> 24h with ApplyToExisting -> old ProposalWatchBurial must be dropped.
	_, res, err := f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{
		Lifespan:        "24h",
		Age:             core.WatchFirstSeen,
		ApplyToExisting: true,
	})
	if err != nil || res.RecalculatedCount != 1 {
		t.Fatalf("extend dir policy: res=%+v err=%v", res, err)
	}
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Proposals) != 0 {
		t.Fatalf("stale ProposalWatchBurial remained after extend: %+v %v", st.Proposals, err)
	}

	// Shorten 24h -> 1h (now expired again) -> must NOT silently bury; next sweep creates fresh proposal with new ItemRev.
	_, res, err = f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{
		Lifespan:        "1h",
		Age:             core.WatchFirstSeen,
		ApplyToExisting: true,
	})
	if err != nil || res.RecalculatedCount != 1 || res.ImmediateCount != 1 {
		t.Fatalf("shorten dir policy: res=%+v err=%v", res, err)
	}
	f.sweepAt(core.WatchStableWindow + time.Minute)
	if !exists(bundleDir) || len(f.burials()) != 0 {
		t.Fatal("directory was silently buried instead of requiring approval")
	}
	secondProp := expiredWatchProposal(t, f)
	if secondProp.WatchBurial.ItemRev <= firstProp.WatchBurial.ItemRev {
		t.Fatalf("expected refreshed proposal rev > %d, got %+v", firstProp.WatchBurial.ItemRev, secondProp.WatchBurial)
	}
}

func TestWatchReapplyModifiedSkipsOversizedDirectorySafely(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = auto.Owner
	watchDir := filepath.Join(f.dir, "downloads")
	hugeDir := filepath.Join(watchDir, "huge")
	smallPath := f.file("downloads/small.txt")
	if err := os.MkdirAll(hugeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	// Create 4097 files inside hugeDir so observeWatchChild hits the 4096-object cap.
	for i := range 4097 {
		name := filepath.Join(hugeDir, fmt.Sprintf("f%04d", i))
		if err := os.WriteFile(name, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := f.svc.SetWatchApproved(watchDir, "14d", core.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	origHugeExpiry := findItemByPath(t, f, hugeDir).ExpiresAt

	preview, err := f.svc.PreviewWatchReapply(p.ID, "7d", core.WatchModified)
	if err != nil || preview.AffectedCount != 1 || preview.SkippedErrorCount != 1 {
		t.Fatalf("preview oversized dir: %+v err=%v", preview, err)
	}

	_, res, err := f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{
		Lifespan:        "7d",
		Age:             core.WatchModified,
		ApplyToExisting: true,
	})
	if err != nil || res.RecalculatedCount != 1 || res.SkippedErrorCount != 1 {
		t.Fatalf("reapply oversized dir: res=%+v err=%v", res, err)
	}
	// hugeDir retains its exact original deadline and is never marked immediately expired.
	assertItemExpiry(t, f, hugeDir, origHugeExpiry)
	if findItemByPath(t, f, smallPath).Watch.Age != core.WatchModified {
		t.Fatalf("small file did not switch to modified")
	}
}

func TestWatchReapplyPropertyInvariants(t *testing.T) {
	rng := rand.New(rand.NewPCG(0x525a11e9, 0x36c0de01))
	spans := []string{"1h", "12h", "1d", "7d", "14d", "30d"}
	ages := []string{core.WatchFirstSeen, core.WatchModified}
	for trial := range 16 {
		runWatchReapplyPropertyTrial(t, rng, trial, spans, ages)
	}
}

func runWatchReapplyPropertyTrial(t *testing.T, rng *rand.Rand, trial int, spans, ages []string) {
	t.Helper()
	f := newFixture(t)
	f.svc.Owner = auto.Owner
	if runtime.GOOS != "windows" {
		f.svc.FS = watchFileProbeFS{f.svc.FS, func(core.Identity) error { return nil }}
	}
	watchDir := filepath.Join(f.dir, "downloads")
	if err := os.MkdirAll(watchDir, 0o755); err != nil {
		t.Fatal(err)
	}
	oldSpan := spans[rng.IntN(len(spans))]
	oldAge := ages[rng.IntN(len(ages))]
	newSpan := spans[rng.IntN(len(spans))]
	newAge := ages[rng.IntN(len(ages))]
	p, err := f.svc.SetWatchApproved(watchDir, oldSpan, oldAge)
	if err != nil {
		t.Fatal(err)
	}
	autoPaths, customExp, dirPaths := seedWatchPropertyItems(t, f, rng, watchDir)
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	applyRandomCustomizations(t, f, rng, customExp)
	seedStaleDirProposals(t, f, dirPaths, p.ID)

	// Snapshot before default ApplyToExisting=false update.
	f.clock = f.clock.Add(time.Duration(1+rng.IntN(200)) * time.Hour)
	beforeDefault := snapshotItemExpiries(f)
	if _, res, err := f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{Lifespan: newSpan, Age: newAge}); err != nil || res.RecalculatedCount != 0 {
		t.Fatalf("trial %d default update: res=%+v err=%v", trial, res, err)
	}
	for id, want := range beforeDefault {
		if got := findItemByID(t, f, id).ExpiresAt; !got.Equal(want) {
			t.Fatalf("trial %d ApplyToExisting=false mutated item #%d: got %v want %v", trial, id, got, want)
		}
	}

	// Now apply with ApplyToExisting=true and verify all 4 safety invariants.
	reapplyNow := f.clock
	_, _, err = f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{
		Lifespan:        newSpan,
		Age:             newAge,
		ApplyToExisting: true,
	})
	if err != nil {
		t.Fatalf("trial %d reapply: %v", trial, err)
	}
	verifyWatchReapplyPropertyPostconditions(t, f, trial, reapplyNow, beforeDefault, autoPaths, customExp, dirPaths)
}

func seedWatchPropertyItems(t *testing.T, f *fixture, rng *rand.Rand, watchDir string) ([]string, map[string]time.Time, []string) {
	t.Helper()
	var autoPaths, dirPaths []string
	customExp := make(map[string]time.Time)
	count := 3 + rng.IntN(5)
	for i := range count {
		kind := rng.IntN(4)
		var target string
		switch kind {
		case 0: // regular auto watch file
			target = f.file(fmt.Sprintf("downloads/auto-%d.txt", i))
			autoPaths = append(autoPaths, target)
		case 1: // watch file that will be manually customized after reconcile
			target = f.file(fmt.Sprintf("downloads/custom-%d.txt", i))
			customExp[target] = time.Time{}
		case 2: // watch directory
			nested := f.file(fmt.Sprintf("downloads/dir-%d/inner.txt", i))
			target = filepath.Dir(nested)
			dirPaths = append(dirPaths, target)
			autoPaths = append(autoPaths, target)
		default: // pre-existing manual non-watch item
			target = f.file(fmt.Sprintf("downloads/manual-%d.txt", i))
			added := f.add(target, time.Duration(10+rng.IntN(30))*24*time.Hour)
			customExp[target] = added.ExpiresAt
			continue
		}
		mtime := f.clock.Add(-time.Duration(rng.IntN(480)) * time.Hour)
		_ = os.Chtimes(target, mtime, mtime)
	}
	return autoPaths, customExp, dirPaths
}

func applyRandomCustomizations(t *testing.T, f *fixture, rng *rand.Rand, customExp map[string]time.Time) {
	t.Helper()
	for path, existing := range customExp {
		if !existing.IsZero() {
			continue
		}
		if rng.IntN(2) == 0 {
			rows, err := f.svc.Extend([]string{path}, time.Duration(1+rng.IntN(30))*24*time.Hour)
			if err != nil || core.Failed(rows) {
				t.Fatalf("extend %s: %+v %v", path, rows, err)
			}
			customExp[path] = rows[0].Item.ExpiresAt
		} else {
			want := f.clock.Add(time.Duration(1+rng.IntN(500)) * time.Hour)
			rows, err := f.svc.Add([]string{path}, core.AddOptions{ExpiresAt: want})
			if err != nil || core.Failed(rows) {
				t.Fatalf("mark %s: %+v %v", path, rows, err)
			}
			customExp[path] = rows[0].Item.ExpiresAt
		}
	}
}

func seedStaleDirProposals(t *testing.T, f *fixture, dirPaths []string, watchID int64) {
	t.Helper()
	if len(dirPaths) == 0 {
		return
	}
	err := f.svc.Store.UpdateHot(func(st *core.State) error {
		for _, dir := range dirPaths {
			for _, it := range st.Items {
				if it.Path == dir && it.IsDir && it.Identity != nil {
					st.Proposals = append(st.Proposals, core.Proposal{
						ID:      st.NextID,
						Kind:    core.ProposalWatchBurial,
						WatchID: watchID,
						WatchBurial: &core.WatchBurialReview{
							ItemID:   it.ID,
							ItemRev:  it.Rev,
							Identity: *it.Identity,
						},
					})
					st.NextID++
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func verifyWatchReapplyPropertyPostconditions(t *testing.T, f *fixture, trial int, reapplyNow time.Time, before map[int64]time.Time, autoPaths []string, customExp map[string]time.Time, dirPaths []string) {
	t.Helper()
	// (b) Custom and non-watch items 100% keep their exact original ExpiresAt.
	for path, want := range customExp {
		if got := findItemByPath(t, f, path).ExpiresAt; !got.Equal(want) {
			t.Fatalf("trial %d custom item %s changed: got %v want %v", trial, path, got, want)
		}
	}
	// (c) Any shortened or near-due item has StableSince >= reapplyNow.
	window := core.WatchStableWindow
	recalcDirs := map[int64]bool{}
	for _, path := range autoPaths {
		it := findItemByPath(t, f, path)
		oldExp := before[it.ID]
		shortened := it.ExpiresAt.Before(oldExp)
		nearDue := !it.ExpiresAt.After(reapplyNow.Add(window))
		if (shortened || nearDue) && !it.ExpiresAt.Equal(oldExp) {
			if it.Watch == nil || it.Watch.StableSince.Before(reapplyNow) {
				t.Fatalf("trial %d shortened/near-due item %s missing quiet buffer: StableSince=%v reapplyNow=%v", trial, path, it.Watch, reapplyNow)
			}
		}
		if it.IsDir && !it.ExpiresAt.Equal(oldExp) {
			recalcDirs[it.ID] = true
		}
	}
	// (d) Recalculated directories have no stale ProposalWatchBurial remaining.
	st, err := f.svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	for _, prop := range st.Proposals {
		if prop.Kind == core.ProposalWatchBurial && prop.WatchBurial != nil && recalcDirs[prop.WatchBurial.ItemID] {
			t.Fatalf("trial %d recalculated dir #%d retained stale ProposalWatchBurial: %+v", trial, prop.WatchBurial.ItemID, prop)
		}
	}
	// (c-live) Immediate sweep at reapplyNow must NEVER silently bury any newly shortened file!
	_ = dirPaths
	out := f.sweepAt(0)
	for _, o := range out {
		if o.Action == core.ActionBuried {
			if oldExp, ok := before[o.Item.ID]; ok && o.Item.ExpiresAt.Before(oldExp) {
				t.Fatalf("trial %d shortened item #%d was buried immediately without quiet buffer: %+v", trial, o.Item.ID, o)
			}
		}
	}
}

func snapshotItemExpiries(f *fixture) map[int64]time.Time {
	m := make(map[int64]time.Time)
	for _, it := range f.items() {
		m[it.ID] = it.ExpiresAt
	}
	return m
}

func findItemByPath(t *testing.T, f *fixture, path string) ledger.Item {
	t.Helper()
	for _, it := range f.items() {
		if samePath(it.Path, path) {
			return it
		}
	}
	t.Fatalf("item not found for path %s", path)
	return ledger.Item{}
}

func findItemByID(t *testing.T, f *fixture, id int64) ledger.Item {
	t.Helper()
	for _, it := range f.items() {
		if it.ID == id {
			return it
		}
	}
	t.Fatalf("item #%d not found", id)
	return ledger.Item{}
}

func assertItemExpiry(t *testing.T, f *fixture, path string, want time.Time) {
	t.Helper()
	got := findItemByPath(t, f, path).ExpiresAt
	if !got.Equal(want) {
		t.Fatalf("%s expiry = %v, want %v", path, got, want)
	}
}

func TestWatchReapplyIgnoreDirsCrossFeatureSynergy(t *testing.T) {
	t.Run("preview_and_approve_exclude_ignored_dirs", func(t *testing.T) {
		f := newFixture(t)
		f.svc.Owner = auto.Owner
		autoPath := f.file("downloads/auto.txt")
		keepNested := f.file("downloads/keep/secret.bin")
		keepDir := filepath.Dir(keepNested)
		watchDir := filepath.Dir(autoPath)

		if _, err := f.svc.SetWatchApproved(watchDir, "14d", core.WatchFirstSeen); err != nil {
			t.Fatal(err)
		}
		if err := watch.Reconcile(f.svc); err != nil {
			t.Fatal(err)
		}
		// Change lifespan to 7d + add IgnoreDirs ["/keep"] + ApplyToExisting=true (pending).
		ignoreDirs := []string{"/keep"}
		pending, err := f.svc.SetWatchWithFilterPatchAndOptions(watchDir, "7d", core.WatchFirstSeen, core.WatchFilterPatch{IgnoreDirs: &ignoreDirs}, true)
		if err != nil || pending.Consent != "pending" {
			t.Fatalf("SetWatchWithFilterPatchAndOptions: %+v %v", pending, err)
		}
		// Preview MUST exclude /keep and count only auto.txt.
		preview, err := f.svc.PreviewWatchReapply(pending.ID, "7d", core.WatchFirstSeen)
		if err != nil || preview.AffectedCount != 1 || preview.ShortenedCount != 1 || preview.SkippedErrorCount != 0 {
			t.Fatalf("PreviewWatchReapply counted ignored dir: %+v err=%v", preview, err)
		}
		st, err := f.svc.Store.Read()
		if err != nil || len(st.Proposals) != 1 {
			t.Fatalf("proposals: %+v %v", st.Proposals, err)
		}
		// ApproveWatchWithResult MUST recalculate only auto.txt and prune /keep BEFORE AfterChange.
		afterItems := -1
		f.svc.AfterChange = func(svc *core.Service) {
			if cur, readErr := svc.Store.ReadHot(); readErr == nil {
				afterItems = len(cur.Items)
			}
		}
		res, err := f.svc.ApproveWatchWithResult(st.Proposals[0])
		if err != nil || res.RecalculatedCount != 1 || res.ShortenedCount != 1 {
			t.Fatalf("ApproveWatchWithResult counted ignored dir: res=%+v err=%v", res, err)
		}
		if afterItems != 1 {
			t.Fatalf("AfterChange observed unpruned state: items=%d want 1", afterItems)
		}
		if len(f.items()) != 1 || !samePath(f.items()[0].Path, autoPath) || !exists(keepDir) {
			t.Fatalf("unexpected remaining items: %+v", f.items())
		}
	})

	t.Run("existing_dynamic_ignore_dir_without_filter_edit_and_reapply_existing", func(t *testing.T) {
		f := newFixture(t)
		f.svc.Owner = auto.Owner
		autoPath := f.file("downloads/auto.txt")
		fooNested := f.file("downloads/foo/work.txt")
		fooDir := filepath.Dir(fooNested)
		watchDir := filepath.Dir(autoPath)

		p, err := f.svc.SetWatchApprovedWithFilters(watchDir, "14d", core.WatchFirstSeen, core.WatchFilters{
			IgnoreDirs: []string{"**/vendor"},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := watch.Reconcile(f.svc); err != nil {
			t.Fatal(err)
		}
		// New vendor/ appears inside already-tracked foo/ before next Reconcile.
		f.file("downloads/foo/vendor/lib.go")
		origFooExpiry := findItemByPath(t, f, fooDir).ExpiresAt

		// Update timing ONLY (Filters == nil) with ApplyToExisting=true: foo/ MUST NOT be shortened.
		_, res, err := f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{
			Lifespan:        "7d",
			Age:             core.WatchFirstSeen,
			ApplyToExisting: true,
		})
		if err != nil || res.RecalculatedCount != 1 || res.ShortenedCount != 1 {
			t.Fatalf("dynamic ignore-dir !hasFilters reapply: res=%+v err=%v", res, err)
		}
		if len(f.items()) != 1 || !samePath(f.items()[0].Path, autoPath) {
			t.Fatalf("foo/ ancestor was not pruned after dynamic ignore-dir detection: %+v (origFooExpiry=%v)", f.items(), origFooExpiry)
		}

		// Also verify ReapplyWatchExisting excludes dynamic IgnoreDirs on a fresh tracked dir.
		// Reconcile drills into foo/ (registering sibling foo/work.txt) and registers bar/.
		barNested := f.file("downloads/bar/work.txt")
		barDir := filepath.Dir(barNested)
		if err := watch.Reconcile(f.svc); err != nil {
			t.Fatal(err)
		}
		f.file("downloads/bar/vendor/dep.go")
		if _, err := f.svc.UpdateWatch(p.ID, "3d", core.WatchFirstSeen); err != nil {
			t.Fatal(err)
		}
		reRes, err := f.svc.ReapplyWatchExisting(p.ID)
		if err != nil || reRes.RecalculatedCount != 2 {
			t.Fatalf("ReapplyWatchExisting expected 2 (auto.txt + foo/work.txt), excluding %s: res=%+v err=%v", barDir, reRes, err)
		}
		for _, it := range f.items() {
			if samePath(it.Path, barDir) {
				t.Fatalf("ReapplyWatchExisting left dynamic ignored ancestor %s: %+v", barDir, f.items())
			}
		}
	})

	t.Run("probe_walk_limit_error_fails_closed", func(t *testing.T) {
		core.SetWatchIgnoreWalkLimit(t, 2)
		f := newFixture(t)
		f.svc.Owner = auto.Owner
		autoPath := f.file("downloads/auto.txt")
		f.file("downloads/deep/a/1.txt")
		f.file("downloads/deep/b/2.txt")
		f.file("downloads/deep/c/3.txt")
		deepDir := filepath.Join(filepath.Dir(autoPath), "deep")
		watchDir := filepath.Dir(autoPath)

		p, err := f.svc.SetWatchApproved(watchDir, "14d", core.WatchFirstSeen)
		if err != nil {
			t.Fatal(err)
		}
		if err := watch.Reconcile(f.svc); err != nil {
			t.Fatal(err)
		}
		// Attach dynamic IgnoreDirs rule "**/vendor" to policy without pruning yet via pending update.
		ignoreDirs := []string{"**/vendor"}
		if _, err := f.svc.SetWatchWithFilterPatchAndOptions(watchDir, "7d", core.WatchFirstSeen, core.WatchFilterPatch{IgnoreDirs: &ignoreDirs}, true); err != nil {
			t.Fatal(err)
		}
		// Preview MUST fail closed on deep/ (walk limit exceeded -> SkippedErrorCount == 1, AffectedCount == 1 for auto.txt).
		preview, err := f.svc.PreviewWatchReapply(p.ID, "7d", core.WatchFirstSeen)
		if err != nil || preview.AffectedCount != 1 || preview.SkippedErrorCount != 1 {
			t.Fatalf("PreviewWatchReapply did not fail closed on probe error: %+v err=%v", preview, err)
		}
		// Approving MUST skip deep/ from recalculation and withdraw it fail-closed via prune.
		st, _ := f.svc.Store.Read()
		res, err := f.svc.ApproveWatchWithResult(st.Proposals[0])
		if err != nil || res.RecalculatedCount != 1 || res.SkippedErrorCount != 1 {
			t.Fatalf("ApproveWatchWithResult did not fail closed on probe error: res=%+v err=%v", res, err)
		}
		if len(f.items()) != 1 || !samePath(f.items()[0].Path, autoPath) || !exists(deepDir) {
			t.Fatalf("probe error directory was not withdrawn fail-closed: items=%+v", f.items())
		}
	})
}

func TestWatchReapplyPendingPreservesApplyToExistingAndPrunesBeforeNotify(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = auto.Owner
	autoPath := f.file("downloads/auto.txt")
	keepNested := f.file("downloads/keep/secret.bin")
	_ = keepNested
	watchDir := filepath.Dir(autoPath)

	p, err := f.svc.SetWatchApprovedWithFilters(watchDir, "14d", core.WatchFirstSeen, core.WatchFilters{
		IgnoreExts: []string{".pdf"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	origAutoExpiry := findItemByPath(t, f, autoPath).ExpiresAt

	// P2-1: Widening filter with ExplicitConfirm=false and ApplyToExisting=true moves to pending
	// AND preserves WatchReview.ApplyToExisting == true so approving later recalculates auto.txt.
	empty := core.WatchFilters{}
	pending, res, err := f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{
		Lifespan:        "7d",
		Age:             core.WatchFirstSeen,
		Filters:         &empty,
		ExplicitConfirm: false,
		ApplyToExisting: true,
	})
	if err != nil || pending.Consent != "pending" || res.RecalculatedCount != 0 {
		t.Fatalf("widening pending update: policy=%+v res=%+v err=%v", pending, res, err)
	}
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 || st.Proposals[0].WatchReview == nil || !st.Proposals[0].WatchReview.ApplyToExisting {
		t.Fatalf("pending proposal lost ApplyToExisting: %+v %v", st.Proposals, err)
	}
	assertItemExpiry(t, f, autoPath, origAutoExpiry)

	// Approve pending proposal -> auto.txt is recalculated to 7d.
	appRes, err := f.svc.ApproveWatchWithResult(st.Proposals[0])
	if err != nil || appRes.RecalculatedCount != 2 {
		t.Fatalf("ApproveWatchWithResult after pending widening: res=%+v err=%v", appRes, err)
	}
	if !findItemByPath(t, f, autoPath).ExpiresAt.Before(origAutoExpiry) {
		t.Fatalf("auto.txt was not recalculated after approving preserved ApplyToExisting")
	}

	// P2-2: Simultaneous ApplyToExisting + new IgnoreDirs ["/keep"] prunes /keep BEFORE AfterChange fires.
	observedItemsInNotify := -1
	notifyCount := 0
	f.svc.AfterChange = func(svc *core.Service) {
		notifyCount++
		if cur, readErr := svc.Store.ReadHot(); readErr == nil {
			observedItemsInNotify = len(cur.Items)
		}
	}
	filters := core.WatchFilters{IgnoreDirs: []string{"/keep"}}
	_, updRes, err := f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{
		Lifespan:        "3d",
		Age:             core.WatchFirstSeen,
		Filters:         &filters,
		ApplyToExisting: true,
	})
	if err != nil || updRes.RecalculatedCount != 1 || notifyCount != 1 || observedItemsInNotify != 1 {
		t.Fatalf("P2-2 prune-before-notify failed: res=%+v notifyCount=%d observedItems=%d err=%v", updRes, notifyCount, observedItemsInNotify, err)
	}
}
