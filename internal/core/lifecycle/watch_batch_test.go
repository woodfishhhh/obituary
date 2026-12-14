package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

type batchFixture struct {
	t     *testing.T
	dir   string
	svc   *Service
	fs    *batchTestFS
	clock time.Time
}

type batchTestFS struct {
	winfs.FS
}

func newBatchFixture(t *testing.T) *batchFixture {
	t.Helper()
	root := t.TempDir()
	f := &batchFixture{t: t, dir: filepath.Join(root, "downloads"), fs: &batchTestFS{},
		clock: time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)}
	if err := os.MkdirAll(f.dir, 0o700); err != nil {
		t.Fatal(err)
	}
	f.svc = &Service{Store: Store{Home: filepath.Join(root, "home")}, FS: f.fs, Now: func() time.Time { return f.clock }}
	return f
}

func (f *batchFixture) file(name string) string {
	f.t.Helper()
	path := filepath.Join(f.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(name), 0o600); err != nil {
		f.t.Fatal(err)
	}
	return path
}

func (f *batchFixture) policy(t *testing.T) WatchPolicy {
	t.Helper()
	f.svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	p, err := f.svc.SetWatchApproved(f.dir, "1h", WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	f.svc.OwnerBatch = nil
	return p
}

func (f *batchFixture) items(t *testing.T) []Item {
	t.Helper()
	st, err := f.svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	return st.Items
}

func setWatchBatchLockBudget(t *testing.T, budget time.Duration) {
	t.Helper()
	previous := watchBatchLockBudget
	watchBatchLockBudget = budget
	t.Cleanup(func() { watchBatchLockBudget = previous })
}

func runBatchGit(dir string, args ...string) ([]byte, error) {
	return exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
}

func TestWatchBatchEquivalentToRegisterWatchChild(t *testing.T) {
	for seed := range uint64(12) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			rng := rand.New(rand.NewPCG(seed, seed+1))
			f := newBatchFixture(t)
			p := f.policy(t)
			var targets []string
			for i := range 48 {
				name := fmt.Sprintf("item-%02d.txt", i)
				var path string
				switch rng.IntN(7) {
				case 0:
					path = f.file(name + ".crdownload")
				case 1:
					path = f.file(name + ".tmp")
				case 2:
					path = f.file("manual-" + name)
					if _, err := f.svc.Add([]string{path}, AddOptions{ExpiresAt: f.clock.Add(time.Hour)}); err != nil {
						t.Fatal(err)
					}
				case 3:
					path = filepath.Join(f.dir, name)
					if err := os.MkdirAll(path, 0o700); err != nil {
						t.Fatal(err)
					}
				default:
					path = f.file(name)
				}
				targets = append(targets, path)
			}
			spared := f.file("spared.txt")
			if _, err := f.svc.Add([]string{spared}, AddOptions{ExpiresAt: f.clock.Add(time.Hour)}); err != nil {
				t.Fatal(err)
			}
			if _, err := f.svc.Cancel([]string{spared}); err != nil {
				t.Fatal(err)
			}
			targets = append(targets, spared)
			batchEquivalentFixture(t, rng, f, p, targets)
			f.clock = f.clock.Add(time.Minute)
			targets = nil
			for i := range 12 {
				targets = append(targets, f.file(fmt.Sprintf("late-%02d.txt", i)))
			}
			batchEquivalentFixture(t, rng, f, p, targets)
		})
	}
}

func batchEquivalentFixture(t *testing.T, rng *rand.Rand, f *batchFixture, p WatchPolicy, targets []string) {
	t.Helper()
	f.clock = f.clock.Add(time.Minute)
	for i, target := range targets {
		info, err := os.Stat(target)
		if err != nil {
			t.Fatal(err)
		}
		if i%5 == 0 && rng.IntN(3) == 0 && info.Mode().IsRegular() {
			if err := os.WriteFile(target, []byte("changed"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	legacy, err := batchRegisterCopies(t, f, p, targets)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, targets, nil)
	if err != nil {
		t.Fatal(err)
	}
	committed, err := f.svc.RegisterWatchBatch(p, prepared.Ops, nil)
	if err != nil {
		t.Fatal(err)
	}
	if committed.Added+committed.Refreshed+committed.Withdrawn+committed.Skipped+len(committed.Errors)+len(prepared.Errors)+prepared.Skipped != len(targets) {
		t.Fatalf("lost operations: prepared=%+v committed=%+v targets=%d", prepared, committed, len(targets))
	}
	compareBatchItems(t, legacy, f.items(t))
	f.clock = f.clock.Add(time.Minute)
	unchanged, err := f.svc.PrepareWatchBatch(t.Context(), p, targets, nil)
	if err != nil || len(unchanged.Ops) != 0 {
		t.Fatalf("second scan was not zero-write: %+v %v", unchanged, err)
	}
}

func batchRegisterCopies(t *testing.T, f *batchFixture, p WatchPolicy, targets []string) ([]Item, error) {
	t.Helper()
	copySvc := *f.svc
	copySvc.Store.Home = t.TempDir()
	baseline, err := f.svc.Store.Read()
	copySvc.Now = func() time.Time { return f.clock }
	if err != nil {
		return nil, err
	}
	if err := copySvc.Store.Update(func(st *State) error {
		st.Watches = append(st.Watches, p)
		st.WatchExemptions = append(st.WatchExemptions, stExemptions(baseline, p.ID)...)
		st.AutoExemptions = append(st.AutoExemptions, baseline.AutoExemptions...)
		st.Items = append(st.Items, baseline.Items...)
		st.NextID = baseline.NextID
		return nil
	}); err != nil {
		return nil, err
	}
	for _, path := range targets {
		if err := copySvc.RegisterWatchChild(p, path); err != nil {
			var refused *guard.RefusedError
			if !errors.As(err, &refused) {
				return nil, err
			}
		}
	}
	current, err := copySvc.Store.Read()
	return current.Items, err
}

func stExemptions(st State, policyID int64) []WatchExemption {
	var out []WatchExemption
	for _, e := range st.WatchExemptions {
		if e.WatchID == policyID {
			out = append(out, e)
		}
	}
	return out
}

func compareBatchItems(t *testing.T, want, got []Item) {
	t.Helper()
	if len(want) != len(got) {
		t.Fatalf("item count differs: want=%d got=%d\nwant=%+v\ngot=%+v", len(want), len(got), want, got)
	}
	key := func(it Item) string {
		return fmt.Sprintf("%s|%v|%d|%s|%d", strings.ToLower(filepath.Clean(it.Path)), it.IsDir, it.WatchID, it.ExpiresAt.UTC().Format(time.RFC3339Nano), it.Rev)
	}
	wantKeys := make([]string, len(want))
	for i, it := range want {
		wantKeys[i] = key(it)
	}
	gotKeys := make([]string, len(got))
	for i, it := range got {
		gotKeys[i] = key(it)
	}
	slices.Sort(wantKeys)
	slices.Sort(gotKeys)
	if !slices.Equal(wantKeys, gotKeys) {
		t.Fatalf("batch differs from single registration:\nwant=%q\ngot =%q", wantKeys, gotKeys)
	}
}

func TestWatchBatchZeroWriteOnSteadyState(t *testing.T) {
	f := newBatchFixture(t)
	p := f.policy(t)
	var targets []string
	for i := range 128 {
		targets = append(targets, f.file(fmt.Sprintf("f-%03d.txt", i)))
	}
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, targets, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RegisterWatchBatch(p, prepared.Ops, nil); err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(f.svc.Store.Home, "store.json")
	beforeStamp := f.svc.Store.StateStamp()
	beforeInfo, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	observedLocks := 0
	f.svc.Store = f.svc.Store.WithLockObserver(func(time.Duration) { observedLocks++ })
	prepared, err = f.svc.PrepareWatchBatch(t.Context(), p, targets, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared.Ops) != 0 || prepared.Skipped != 128 {
		t.Fatalf("steady state prepared changes: %+v", prepared)
	}
	if _, err := f.svc.RegisterWatchBatch(p, prepared.Ops, nil); err != nil {
		t.Fatal(err)
	}
	afterInfo, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if observedLocks != 0 || f.svc.Store.StateStamp() != beforeStamp || !afterInfo.ModTime().Equal(beforeInfo.ModTime()) {
		t.Fatalf("steady state wrote or locked: locks=%d before=%+v after=%+v", observedLocks, beforeStamp, f.svc.Store.StateStamp())
	}
}

func TestWatchBatchChunksAndLockBudget(t *testing.T) {
	for _, budget := range []time.Duration{time.Nanosecond, time.Hour} {
		t.Run(budget.String(), func(t *testing.T) {
			f := newBatchFixture(t)
			p := f.policy(t)
			var targets []string
			for i := range 150 {
				targets = append(targets, f.file(fmt.Sprintf("f-%03d.txt", i)))
			}
			prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, targets, nil)
			if err != nil {
				t.Fatal(err)
			}
			setWatchBatchLockBudget(t, budget)
			chunks, lastDone := 0, 0
			res, err := f.svc.RegisterWatchBatch(p, prepared.Ops, func(done int) {
				chunks++
				if done <= lastDone {
					t.Errorf("non-monotonic progress: prev=%d done=%d", lastDone, done)
				}
				lastDone = done
			})
			if err != nil || res.Added != 150 || len(res.Errors) != 0 || lastDone != 150 {
				t.Fatalf("batch lost entries: %+v done=%d %v", res, lastDone, err)
			}
			items := f.items(t)
			if len(items) != 150 || chunks < 3 {
				t.Fatalf("items=%d chunks=%d", len(items), chunks)
			}
			ids := make(map[int64]bool, len(items))
			for _, it := range items {
				if ids[it.ID] {
					t.Fatalf("duplicate ID %d", it.ID)
				}
				ids[it.ID] = true
			}
		})
	}
}

func TestWatchBatchTOCTOUAndStalePolicy(t *testing.T) {
	f := newBatchFixture(t)
	p := f.policy(t)
	path := f.file("original.txt")
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, []string{path}, nil)
	if err != nil || len(prepared.Ops) != 1 {
		t.Fatalf("prepare: %+v %v", prepared, err)
	}
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("replacement"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.RegisterWatchBatch(p, prepared.Ops, nil)
	if err != nil || len(res.Errors) != 1 || !errors.Is(res.Errors[0].Err, ErrUnsafe) || len(f.items(t)) != 0 {
		t.Fatalf("TOCTOU accepted replacement: %+v %v", res, err)
	}
	if err := os.Rename(path+".old", path); err != nil {
		t.Fatal(err)
	}
	prepared, err = f.svc.PrepareWatchBatch(t.Context(), p, []string{path}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.UpdateWatch(p.ID, "2h", WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	res, err = f.svc.RegisterWatchBatch(p, prepared.Ops, nil)
	if err != nil || !res.Stale || len(f.items(t)) != 0 {
		t.Fatalf("stale policy wrote zombie entries: %+v %v", res, err)
	}
	prepared, err = f.svc.PrepareWatchBatch(t.Context(), p, []string{path}, nil)
	if err != nil || !prepared.Stale {
		t.Fatalf("prepare accepted stale policy: %+v %v", prepared, err)
	}
}

func TestWatchBatchConcurrentThousandAndHookLock(t *testing.T) {
	if testing.Short() {
		t.Skip("concurrency stress with 1000 files")
	}
	f := newBatchFixture(t)
	p := f.policy(t)
	var targets []string
	for i := range 1000 {
		targets = append(targets, f.file(fmt.Sprintf("f-%04d.txt", i)))
	}
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, targets, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.RegisterWatchBatch(p, prepared.Ops, nil); err != nil {
		t.Fatal(err)
	}
	extra := f.file("late.txt")
	prepared, err = f.svc.PrepareWatchBatch(t.Context(), p, []string{extra}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 3)
	wg.Add(3)
	go func() {
		defer wg.Done()
		prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, targets, nil)
		if err == nil {
			_, err = f.svc.RegisterWatchBatch(p, prepared.Ops, nil)
		}
		errs <- err
	}()
	go func() {
		defer wg.Done()
		_, err := f.svc.RegisterWatchBatch(p, prepared.Ops, nil)
		errs <- err
	}()
	go func() {
		defer wg.Done()
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		errs <- f.svc.Store.WithContext(ctx).WithLock("store.lock", true, func() error { return nil })
	}()
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if got := len(f.items(t)); got != 1001 {
		t.Fatalf("concurrent registration produced %d items", got)
	}
}

func TestWatchBatchPrepareWithdrawAndOwnerBatch(t *testing.T) {
	f := newBatchFixture(t)
	p := f.policy(t)
	dir := filepath.Join(p.Path, "ignored")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	op, ok, err := f.svc.PrepareWithdrawOp(p, dir, "ignored")
	if err != nil || !ok || op.Kind != WatchOpWithdraw || op.Path != dir {
		t.Fatalf("withdraw: %+v %v %v", op, ok, err)
	}
	if _, ok, err := f.svc.PrepareWithdrawOp(p, dir+".missing", "ignored"); err != nil || ok {
		t.Fatalf("missing withdraw: %v %v", ok, err)
	}
	calls := 0
	f.svc.OwnerBatch = func(_ context.Context, paths []string) []Ownership {
		calls++
		out := make([]Ownership, len(paths))
		for i, path := range paths {
			out[i].Root, out[i].Tracked = "", strings.HasSuffix(path, "tracked")
		}
		return out
	}
	tracked := f.file("tracked")
	clean := f.file("clean")
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, []string{tracked, clean}, nil)
	if err != nil || calls != 1 || len(prepared.Ops) != 1 || prepared.Ops[0].Path != clean || len(prepared.Errors) != 1 {
		t.Fatalf("owner batch: %+v %v calls=%d", prepared, err, calls)
	}
	var refused *RefusedError
	if !errors.As(prepared.Errors[0].Err, &refused) {
		t.Fatalf("tracked owner answer not refused: %v", prepared.Errors[0].Err)
	}
}

func TestWatchBatchContextCancellation(t *testing.T) {
	f := newBatchFixture(t)
	p := f.policy(t)
	path := f.file("file")
	ctx, cancel := context.WithCancel(t.Context())
	prepared, err := f.svc.PrepareWatchBatch(ctx, p, []string{path}, nil)
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	bound := f.svc.WithContext(ctx)
	res, err := bound.RegisterWatchBatch(p, prepared.Ops, nil)
	if !errors.Is(err, context.Canceled) || res.Added != 0 || len(f.items(t)) != 0 {
		t.Fatalf("canceled batch committed: %+v %v", res, err)
	}
	if _, err := f.svc.PrepareWatchBatch(ctx, p, []string{path}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled prepare: %v", err)
	}
}

func TestWatchBatchEmptyDoesNotLock(t *testing.T) {
	f := newBatchFixture(t)
	locks := 0
	f.svc.Store = f.svc.Store.WithLockObserver(func(time.Duration) { locks++ })
	res, err := f.svc.RegisterWatchBatch(WatchPolicy{}, nil, nil)
	if err != nil || res.Added != 0 || res.Refreshed != 0 || res.Withdrawn != 0 || res.Skipped != 0 || res.Stale || len(res.Errors) != 0 || locks != 0 {
		t.Fatalf("empty batch: %+v %v locks=%d", res, err, locks)
	}
}

func realBatchOwner(path string) (string, bool, error) {
	cmd := exec.Command("git", "-C", filepath.Dir(path), "rev-parse", "--show-toplevel")
	root, err := cmd.CombinedOutput()
	if err != nil {
		return "", false, fmt.Errorf("rev-parse: %w output=%s", err, root)
	}
	return strings.TrimSpace(string(root)), strings.HasSuffix(path, "tracked.txt"), nil
}

func TestWatchBatchRealGitOwnership(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a real Git repository")
	}
	f := newBatchFixture(t)
	f.file("clean.txt")
	f.file("tracked.txt")
	if out, err := runBatchGit(f.dir, "init", "-q"); err != nil {
		t.Fatalf("git init: %s %v", out, err)
	}
	if out, err := runBatchGit(f.dir, "add", "tracked.txt"); err != nil {
		t.Fatalf("git add: %s %v", out, err)
	}
	f.svc.Owner = realBatchOwner
	p, err := f.svc.SetWatchApproved(f.dir, "1h", WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, []string{f.file("clean.txt"), f.file("tracked.txt")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared.Ops) != 1 || filepath.Base(prepared.Ops[0].Path) != "clean.txt" {
		t.Fatalf("real Git ownership: %+v", prepared)
	}
}

func TestWatchBatchRespectsAutoExemptionAndPersistsRefreshOnly(t *testing.T) {
	f := newBatchFixture(t)
	f.svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	spared := f.file("pre-spared.txt")
	if _, err := f.svc.Add([]string{spared}, AddOptions{ExpiresAt: f.clock.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Cancel([]string{spared}); err != nil {
		t.Fatal(err)
	}
	p, err := f.svc.SetWatchApproved(f.dir, "1h", WatchModified)
	if err != nil {
		t.Fatal(err)
	}
	active := f.file("active.txt")
	if err := os.Chtimes(active, f.clock, f.clock); err != nil {
		t.Fatal(err)
	}
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, []string{spared, active}, nil)
	if err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.RegisterWatchBatch(p, prepared.Ops, nil)
	if err != nil || res.Added != 1 || len(f.items(t)) != 1 || f.items(t)[0].Path != active {
		t.Fatalf("auto-exempt file leaked into watch: res=%+v items=%+v err=%v", res, f.items(t), err)
	}
	before := f.items(t)[0]
	f.clock = f.clock.Add(2 * time.Hour)
	if err := os.WriteFile(active, []byte("updated-body"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(active, f.clock, f.clock); err != nil {
		t.Fatal(err)
	}
	prepared, err = f.svc.PrepareWatchBatch(t.Context(), p, []string{active}, nil)
	if err != nil || len(prepared.Ops) != 1 || prepared.Ops[0].Kind != WatchOpRefresh {
		t.Fatalf("expected refresh-only batch: %+v %v", prepared, err)
	}
	res, err = f.svc.RegisterWatchBatch(p, prepared.Ops, nil)
	if err != nil || res.Refreshed != 1 {
		t.Fatalf("refresh-only commit: %+v %v", res, err)
	}
	after := f.items(t)[0]
	if after.Rev <= before.Rev || !after.ExpiresAt.After(before.ExpiresAt) {
		t.Fatalf("refresh-only batch did not persist: before=%+v after=%+v", before, after)
	}
}

func TestWatchBatchWithdrawParentDirThenAddChildDirSameChunk(t *testing.T) {
	f := newBatchFixture(t)
	f.svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	p, err := f.svc.SetWatchApprovedWithFilters(f.dir, "1h", WatchFirstSeen, WatchFilters{IgnoreDirs: []string{"keep"}})
	if err != nil {
		t.Fatal(err)
	}
	parent := filepath.Join(f.dir, "parent")
	sub := filepath.Join(parent, "sub")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	sibling := f.file(filepath.Join("parent", "sibling.txt"))

	prepParent, err := f.svc.PrepareWatchBatch(t.Context(), p, []string{parent}, nil)
	if err != nil || len(prepParent.Ops) != 1 {
		t.Fatalf("prepare parent: %+v %v", prepParent, err)
	}
	if res, err := f.svc.RegisterWatchBatch(p, prepParent.Ops, nil); err != nil || res.Added != 1 {
		t.Fatalf("register parent: %+v %v", res, err)
	}

	// A protected subdirectory arrives later, causing the next scan to withdraw
	// the parent directory and add its unprotected child directory in one chunk.
	if err := os.MkdirAll(filepath.Join(parent, "keep"), 0o700); err != nil {
		t.Fatal(err)
	}

	withdrawOp, ok, err := f.svc.PrepareWithdrawOp(p, parent, "contains folder matching ignore-dir \"keep\"")
	if err != nil || !ok {
		t.Fatalf("prepare withdraw: ok=%v err=%v", ok, err)
	}
	prepChildren, err := f.svc.PrepareWatchBatch(t.Context(), p, []string{sub, sibling}, nil)
	if err != nil || len(prepChildren.Ops) != 2 {
		t.Fatalf("prepare children: %+v %v", prepChildren, err)
	}

	ops := append([]WatchBatchOp{withdrawOp}, prepChildren.Ops...)
	res, err := f.svc.RegisterWatchBatch(p, ops, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Errors) != 0 || res.Withdrawn != 1 || res.Added != 2 {
		t.Fatalf("same-chunk withdraw+add: res=%+v", res)
	}
	items := f.items(t)
	if len(items) != 2 {
		t.Fatalf("expected 2 items, got %+v", items)
	}
	paths := []string{items[0].Path, items[1].Path}
	if !slices.Contains(paths, sub) || !slices.Contains(paths, sibling) {
		t.Fatalf("unexpected items after withdraw+add: %v", paths)
	}
}

func TestWatchBatchOwnerBatchShortResultFailsClosed(t *testing.T) {
	cases := []struct {
		name     string
		returned int
		wantOps  int
		wantErrs int
	}{
		{name: "partial", returned: 1, wantOps: 1, wantErrs: 2},
		{name: "nil", returned: 0, wantOps: 0, wantErrs: 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newBatchFixture(t)
			f.svc.OwnerBatch = func(_ context.Context, paths []string) []Ownership {
				if tc.returned == 0 {
					return nil
				}
				return make([]Ownership, tc.returned)
			}
			p, err := f.svc.SetWatchApproved(f.dir, "1h", WatchFirstSeen)
			if err != nil {
				t.Fatal(err)
			}
			targets := []string{f.file("a.txt"), f.file("b.txt"), f.file("c.txt")}
			prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, targets, nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(prepared.Ops) != tc.wantOps || len(prepared.Errors) != tc.wantErrs {
				t.Fatalf("short OwnerBatch (%s): ops=%d errs=%d (%+v)", tc.name, len(prepared.Ops), len(prepared.Errors), prepared.Errors)
			}
		})
	}
}

func TestWatchBatchStalePolicyDoesNotInvokeOnChunk(t *testing.T) {
	f := newBatchFixture(t)
	f.svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	p, err := f.svc.SetWatchApproved(f.dir, "1h", WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	targets := []string{f.file("a.txt"), f.file("b.txt")}
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, targets, nil)
	if err != nil || len(prepared.Ops) != 2 {
		t.Fatalf("prepare: %+v %v", prepared, err)
	}
	stale := p
	stale.Rev++
	var calls []int
	res, err := f.svc.RegisterWatchBatch(stale, prepared.Ops, func(done int) {
		calls = append(calls, done)
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Stale || len(calls) != 0 || res.Added != 0 || len(f.items(t)) != 0 {
		t.Fatalf("stale policy register: res=%+v calls=%v items=%d", res, calls, len(f.items(t)))
	}
}

func TestWatchBatchPrepareOwnersLazy(t *testing.T) {
	f := newBatchFixture(t)
	var calls [][]string
	f.svc.PrepareOwners = func(_ context.Context, paths []string, _ map[string]string) OwnerBatchFunc {
		calls = append(calls, slices.Clone(paths))
		return func(_ context.Context, query []string) []Ownership {
			return make([]Ownership, len(query))
		}
	}
	p, err := f.svc.SetWatchApproved(f.dir, "1h", WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	tracked := make([]string, 10)
	for i := range tracked {
		tracked[i] = f.file(fmt.Sprintf("tracked-%02d.txt", i))
	}
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, tracked, nil)
	if err != nil || len(prepared.Ops) != 10 {
		t.Fatalf("initial prepare: %+v %v", prepared, err)
	}
	if res, err := f.svc.RegisterWatchBatch(p, prepared.Ops, nil); err != nil || res.Added != 10 {
		t.Fatalf("initial register: %+v %v", res, err)
	}

	calls = nil
	steady, err := f.svc.PrepareWatchBatch(t.Context(), p, tracked, nil)
	if err != nil || len(steady.Ops) != 0 || len(calls) != 0 {
		t.Fatalf("steady-state called PrepareOwners: ops=%d calls=%d err=%v", len(steady.Ops), len(calls), err)
	}

	stale := p
	stale.Rev++
	newA, newB := f.file("new-a.txt"), f.file("new-b.txt")
	staleRes, err := f.svc.PrepareWatchBatch(t.Context(), stale, []string{newA, newB}, nil)
	if err != nil || !staleRes.Stale || len(calls) != 0 {
		t.Fatalf("stale policy called PrepareOwners: stale=%v calls=%d err=%v", staleRes.Stale, len(calls), err)
	}

	mixed := append(slices.Clone(tracked), newA, newB)
	mixedRes, err := f.svc.PrepareWatchBatch(t.Context(), p, mixed, nil)
	if err != nil || len(mixedRes.Ops) != 2 {
		t.Fatalf("mixed prepare: %+v %v", mixedRes, err)
	}
	if len(calls) != 1 || len(calls[0]) != 2 || !slices.Contains(calls[0], newA) || !slices.Contains(calls[0], newB) {
		t.Fatalf("expected PrepareOwners called once with only 2 new paths, got %v", calls)
	}
}

func TestWatchBatchRecursiveCapAppliesAfterOwnerAndAutoExemptFilter(t *testing.T) {
	f := newBatchFixture(t)
	trackedSet := make(map[string]bool)
	f.svc.Owner = func(path string) (string, bool, error) { return "", trackedSet[filepath.Clean(path)], nil }
	f.svc.OwnerBatch = func(_ context.Context, paths []string) []Ownership {
		out := make([]Ownership, len(paths))
		for i, path := range paths {
			out[i] = Ownership{Tracked: trackedSet[filepath.Clean(path)]}
		}
		return out
	}
	p, err := f.svc.SetWatchApprovedWithConfig(f.dir, "1h", WatchFirstSeen, nil, &WatchScopeConfig{
		Scope: WatchScopeRecursive, MaxDepth: 4, MaxItems: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	tracked1 := f.file("sub/tracked-1.txt")
	tracked2 := f.file("sub/tracked-2.txt")
	trackedSet[filepath.Clean(tracked1)] = true
	trackedSet[filepath.Clean(tracked2)] = true

	exempt := f.file("sub/exempt.txt")
	if _, err := f.svc.Add([]string{exempt}, AddOptions{ExpiresAt: f.clock.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Cancel([]string{exempt}); err != nil {
		t.Fatal(err)
	}
	legal1 := f.file("sub/legal-1.txt")
	legal2 := f.file("sub/legal-2.txt")
	legal3 := f.file("sub/legal-3.txt")

	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, []string{tracked1, tracked2, exempt, legal1, legal2, legal3}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared.Ops) != 2 || prepared.CapTruncated != 1 {
		t.Fatalf("ineligible files consumed cap slots: ops=%+v capTruncated=%d errors=%+v", prepared.Ops, prepared.CapTruncated, prepared.Errors)
	}
	got := []string{prepared.Ops[0].Path, prepared.Ops[1].Path}
	if !slices.Equal(got, []string{legal1, legal2}) {
		t.Fatalf("prepared ops = %v; want [%s %s]", got, legal1, legal2)
	}
}

func TestWatchBatchPartialCommitErrorPreservesActiveCount(t *testing.T) {
	f := newBatchFixture(t)
	f.svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	p, err := f.svc.SetWatchApprovedWithConfig(f.dir, "1h", WatchFirstSeen, nil, &WatchScopeConfig{
		Scope: WatchScopeRecursive, MaxDepth: 4, MaxItems: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	var targets []string
	for i := range WatchBatchCommitSize + 6 {
		targets = append(targets, f.file(fmt.Sprintf("sub/item-%03d.txt", i)))
	}
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, targets, nil)
	if err != nil || len(prepared.Ops) != len(targets) {
		t.Fatalf("prepare: %+v %v", prepared, err)
	}
	setWatchBatchLockBudget(t, time.Hour)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	bound := f.svc.WithContext(ctx)
	res, err := bound.RegisterWatchBatch(p, prepared.Ops, func(done int) {
		if done >= WatchBatchCommitSize {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled after chunk 1, got %v", err)
	}
	if res.Added != WatchBatchCommitSize || !res.HasActiveCount || res.ActiveCount != WatchBatchCommitSize {
		t.Fatalf("partial batch lost ActiveCount: %+v", res)
	}
}

type locateCountingFS struct {
	winfs.FS
	locateCalls int
}

func (c *locateCountingFS) Locate(id Identity) (string, error) {
	c.locateCalls++
	return c.FS.Locate(id)
}

func TestPrepareWatchBatchCachesNestedPoliciesPerBatch(t *testing.T) {
	f := newBatchFixture(t)
	countingFS := &locateCountingFS{}
	f.svc.FS = countingFS
	f.svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	p, err := f.svc.SetWatchApprovedWithConfig(f.dir, "1h", WatchFirstSeen, nil, &WatchScopeConfig{
		Scope: WatchScopeRecursive, MaxDepth: 4, MaxItems: 50,
	})
	if err != nil {
		t.Fatal(err)
	}
	otherDir := filepath.Join(filepath.Dir(f.dir), "sibling-watch")
	if err := os.MkdirAll(otherDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SetWatchApproved(otherDir, "7d", WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	// Remove otherDir so Identify misses and resolveNestedWatchPolicies falls back to Locate.
	if err := os.Remove(otherDir); err != nil {
		t.Fatal(err)
	}
	var targets []string
	for i := range 20 {
		targets = append(targets, f.file(fmt.Sprintf("sub/f-%02d.txt", i)))
	}
	countingFS.locateCalls = 0
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, targets, nil)
	if err != nil || len(prepared.Ops) != 20 {
		t.Fatalf("prepare with cached nested policy: %+v %v", prepared, err)
	}
	if countingFS.locateCalls != 1 {
		t.Fatalf("expected Locate called once per batch for nested policies, got %d", countingFS.locateCalls)
	}
}

func TestWatchBatchSkipsExemptionAddedAfterPrepare(t *testing.T) {
	f := newBatchFixture(t)
	p := f.policy(t)
	path := f.file("spared-after-prepare.txt")
	if err := os.Chtimes(path, f.clock, f.clock); err != nil {
		t.Fatal(err)
	}
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, []string{path}, nil)
	if err != nil || len(prepared.Ops) != 1 || prepared.Ops[0].Kind != WatchOpAdd {
		t.Fatalf("prepare: %+v %v", prepared, err)
	}
	if _, err := f.svc.SparePaths([]string{path}); err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(time.Minute)
	if err := os.WriteFile(path, []byte("edited after spare"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, f.clock, f.clock); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.RegisterWatchBatch(p, prepared.Ops, nil)
	if err != nil || res.Added != 0 || res.Skipped != 1 || len(f.items(t)) != 0 {
		t.Fatalf("spared object registered after prepare: res=%+v items=%+v err=%v", res, f.items(t), err)
	}
}
