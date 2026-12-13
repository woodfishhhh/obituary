package watch_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/auto"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/explorer"
	"github.com/woodfishhhh/obituary/internal/testenv"
	"github.com/woodfishhhh/obituary/internal/watch"
)

func TestReconcileSteadyStateZeroWrite(t *testing.T) {
	svc, dir := fixture(t)
	var targets []string
	for i := range 128 {
		path := filepath.Join(dir, fmt.Sprintf("steady-%03d.txt", i))
		write(t, path)
		targets = append(targets, path)
	}
	if _, err := svc.SetWatchApproved(dir, "7d", ledger.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	statePath := filepath.Join(svc.Store.Home, "store.json")
	beforeStamp := svc.Store.StateStamp()
	beforeInfo, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	afterInfo, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if svc.Store.StateStamp() != beforeStamp || !afterInfo.ModTime().Equal(beforeInfo.ModTime()) {
		t.Fatalf("steady reconcile wrote: before=%+v after=%+v", beforeStamp, svc.Store.StateStamp())
	}
	p := svcMustPolicy(t, svc)
	locks := 0
	svc.Store = svc.Store.WithLockObserver(func(time.Duration) { locks++ })
	prepared, err := svc.PrepareWatchBatch(t.Context(), p, targets, nil)
	if err != nil || len(prepared.Ops) != 0 || prepared.Skipped != len(targets) {
		t.Fatalf("steady prepare: %+v %v", prepared, err)
	}
	if _, err := svc.RegisterWatchBatch(p, prepared.Ops, nil); err != nil {
		t.Fatal(err)
	}
	if locks != 0 {
		t.Fatalf("steady prepare/commit locked %d times", locks)
	}
}

func svcMustPolicy(t *testing.T, svc *lifecycle.Service) ledger.WatchPolicy {
	t.Helper()
	st, err := svc.Store.Read()
	if err != nil || len(st.Watches) != 1 {
		t.Fatalf("policy: %+v %v", st.Watches, err)
	}
	return st.Watches[0]
}

func TestReconcileGitMetadataPruned(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a real Git repository")
	}
	for _, gitDir := range []bool{true, false} {
		t.Run(fmt.Sprint(gitDir), func(t *testing.T) {
			svc, dir := fixture(t)
			svc.Owner = func(string) (string, bool, error) { return "", false, nil }
			write(t, filepath.Join(dir, "keep.txt"))
			gitPath := filepath.Join(dir, ".git")
			if gitDir {
				write(t, filepath.Join(gitPath, "nested", "hidden.txt"))
			} else {
				write(t, gitPath)
			}
			if _, err := svc.SetWatchApproved(dir, "7d", ledger.WatchFirstSeen); err != nil {
				t.Fatal(err)
			}
			if err := watch.Reconcile(svc); err != nil {
				t.Fatal(err)
			}
			st, err := svc.Store.Read()
			if err != nil || len(st.Items) != 1 || filepath.Base(st.Items[0].Path) != "keep.txt" {
				t.Fatalf("Git metadata entered targets: %+v %v", st.Items, err)
			}
		})
	}
}

func TestReconcileGitMetadataPrunedDuringDrill(t *testing.T) {
	svc, dir := fixture(t)
	svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	write(t, filepath.Join(dir, "parent", "keep.txt"))
	write(t, filepath.Join(dir, "parent", ".git", "objects", "hidden.txt"))
	write(t, filepath.Join(dir, "parent", "protected", "secret.txt"))
	write(t, filepath.Join(dir, "sibling", ".git"))
	p, err := svc.SetWatchApprovedWithFilters(dir, "7d", ledger.WatchFirstSeen, ledger.WatchFilters{IgnoreDirs: []string{"parent/protected"}})
	if err != nil {
		t.Fatal(err)
	}
	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || res.Total != 2 {
		t.Fatalf("drill included Git metadata: %+v", res)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Items) != 1 || filepath.Base(st.Items[0].Path) != "keep.txt" {
		t.Fatalf("drill policy=%+v result=%+v items=%+v err=%v", p, res, st.Items, err)
	}
}

func TestReconcileIgnoreDirsBatchedWithdrawalKeepsSiblings(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a real Git repository")
	}
	svc, dir := fixture(t)
	write(t, filepath.Join(dir, "parent", "protected", "keep.txt"))
	write(t, filepath.Join(dir, "parent", "sibling.txt"))
	if _, err := svc.SetWatchApproved(dir, "7d", ledger.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Items) != 1 || filepath.Base(st.Items[0].Path) != "parent" {
		t.Fatalf("initial parent registration: %+v %v", st.Items, err)
	}
	p, err := svc.UpdateWatchFilters(st.Watches[0].ID, ledger.WatchFilters{IgnoreDirs: []string{"parent/protected"}})
	if err != nil {
		t.Fatal(err)
	}
	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled {
		t.Fatalf("batched withdrawal canceled: %+v", res)
	}
	st, err = svc.Store.Read()
	if err != nil || len(st.Items) != 1 || filepath.Base(st.Items[0].Path) != "sibling.txt" {
		t.Fatalf("batched withdrawal lost sibling: %+v %v", st.Items, err)
	}
	events, err := svc.Store.History(20)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, event := range events {
		if event.Action == lifecycle.ActionCanceled && filepath.Base(event.Path) == "parent" && strings.Contains(event.Detail, "ignore-dir") {
			found = true
		}
	}
	if !found {
		t.Fatal("batched withdrawal omitted its cancellation audit")
	}
}

func TestReconcileIgnoreDirsSteadyStateZeroLockAndZeroWrite(t *testing.T) {
	svc, dir := fixture(t)
	write(t, filepath.Join(dir, "parent", "protected", "keep.txt"))
	write(t, filepath.Join(dir, "parent", "sibling.txt"))
	write(t, filepath.Join(dir, "parent", "sub", "child.txt"))
	write(t, filepath.Join(dir, "ignored", "secret.txt"))
	write(t, filepath.Join(dir, "top.txt"))
	p, err := svc.SetWatchApproved(dir, "7d", ledger.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	assertTrackedRelPaths(t, svc, dir, []string{"ignored", "parent", "top.txt"})
	p, err = svc.UpdateWatchFilters(p.ID, ledger.WatchFilters{IgnoreDirs: []string{"parent/protected", "ignored"}})
	if err != nil {
		t.Fatal(err)
	}
	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || res.WarningCount != 0 {
		t.Fatalf("withdrawal reconcile failed: %+v", res)
	}
	assertTrackedRelPaths(t, svc, dir, []string{"parent/sibling.txt", "parent/sub", "top.txt"})

	statePath := filepath.Join(svc.Store.Home, "store.json")
	beforeStamp := svc.Store.StateStamp()
	beforeInfo, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	locks := 0
	svc.Store = svc.Store.WithLockObserver(func(time.Duration) { locks++ })
	res = watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || res.WarningCount != 0 {
		t.Fatalf("steady ReconcilePolicy failed: %+v", res)
	}
	if locks != 0 {
		t.Fatalf("steady ReconcilePolicy with IgnoreDirs acquired store.lock %d times", locks)
	}
	afterInfo, err := os.Stat(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if svc.Store.StateStamp() != beforeStamp || !afterInfo.ModTime().Equal(beforeInfo.ModTime()) {
		t.Fatalf("steady ReconcilePolicy wrote ledger: before=%+v after=%+v", beforeStamp, svc.Store.StateStamp())
	}
}

func assertTrackedRelPaths(t *testing.T, svc *lifecycle.Service, root string, want []string) {
	t.Helper()
	st, err := svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	got := make(map[string]bool, len(st.Items))
	for _, it := range st.Items {
		rel, err := filepath.Rel(root, it.Path)
		if err != nil {
			t.Fatal(err)
		}
		got[filepath.ToSlash(rel)] = true
	}
	if len(got) != len(want) {
		t.Fatalf("tracked items mismatch: got=%v want=%v", got, want)
	}
	for _, path := range want {
		if !got[path] {
			t.Fatalf("missing tracked item %q in %v", path, got)
		}
	}
}

func TestReconcileTopLevelAndOfflineArrivals(t *testing.T) {
	svc, dir := fixture(t)
	write(t, filepath.Join(dir, "one.txt"))
	write(t, filepath.Join(dir, "tree", "nested.txt"))
	if _, err := svc.SetWatch(dir, "30d", ledger.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	approvePolicies(t, svc)
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Items) != 2 {
		t.Fatalf("top-level scan: %+v %v", st.Items, err)
	}
	for _, it := range st.Items {
		if filepath.Dir(it.Path) != dir {
			t.Fatalf("registered a descendant: %+v", it)
		}
	}
	write(t, filepath.Join(dir, "offline.txt"))
	reopened := *svc
	if err := watch.Reconcile(&reopened); err != nil {
		t.Fatal(err)
	}
	current, err := reopened.Store.Read()
	if err != nil || len(current.Items) != 3 {
		t.Fatalf("offline arrival: %+v %v", current.Items, err)
	}
	if !current.Items[0].ExpiresAt.Equal(st.Items[0].ExpiresAt) {
		t.Fatal("catch-up reset an existing expiry")
	}
}

func TestReconcileFirstSeenStartsAfterDownload(t *testing.T) {
	svc, dir := fixture(t)
	now := time.Now().UTC()
	svc.Now = func() time.Time { return now }
	part := filepath.Join(dir, "file.crdownload")
	write(t, part)
	old := now.Add(-365 * 24 * time.Hour)
	if err := os.Chtimes(part, old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetWatch(dir, "2h", ledger.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	approvePolicies(t, svc)
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Items) != 0 {
		t.Fatal(st.Items, err)
	}
	now = now.Add(time.Hour)
	if err := os.Rename(part, filepath.Join(dir, "file.zip")); err != nil {
		t.Fatal(err)
	}
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	st, err = svc.Store.Read()
	if err != nil || len(st.Items) != 1 || !st.Items[0].CreatedAt.Equal(now) || !st.Items[0].ExpiresAt.Equal(now.Add(2*time.Hour)) {
		t.Fatal(st.Items, err)
	}
}

func TestReconcileSkipsLabelInfrastructure(t *testing.T) {
	testenv.WindowsOnly(t, "Explorer label projection is Windows-only")
	svc, dir := fixture(t)
	write(t, filepath.Join(dir, "report.log"))
	if _, err := svc.SetWatch(dir, "2d", ledger.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	approvePolicies(t, svc)
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	if err := explorer.Sync(svc, explorer.Options{Enabled: true}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, ".OBIT-LABELS-active.TMP"))
	write(t, filepath.Join(dir, "second.log"))
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Items) != 2 {
		t.Fatalf("watch registered label infrastructure: %+v %v", st.Items, err)
	}
	if err := explorer.Sync(svc, explorer.Options{Enabled: true}); err != nil {
		t.Fatalf("label infrastructure blocked next sync: %v", err)
	}
}

func TestReconcileGitConsentTrackedChildrenAndLaterTracking(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a real Git repository or child process")
	}
	svc, dir := fixture(t)
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	git("init", "-q")
	write(t, filepath.Join(dir, "tracked.txt"))
	write(t, filepath.Join(dir, "mixed", "tracked.txt"))
	write(t, filepath.Join(dir, "scratch.txt"))
	git("add", "tracked.txt", "mixed/tracked.txt")
	p, err := svc.SetWatch(dir, "1h", ledger.WatchFirstSeen)
	if err != nil || p.Consent != "pending" {
		t.Fatalf("first Git policy needs consent: %+v %v", p, err)
	}
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Items) != 0 || len(st.Proposals) != 1 {
		t.Fatalf("before consent: %+v %v", st, err)
	}
	results, err := (&auto.Engine{Svc: svc}).Approve([]string{fmt.Sprint(st.Proposals[0].ID)})
	if err != nil || results[0].Error != "" {
		t.Fatalf("approve: %+v %v", results, err)
	}
	if err := watch.Reconcile(svc); err != nil {
		t.Fatal(err)
	}
	st, err = svc.Store.Read()
	if err != nil || len(st.Items) != 1 || filepath.Base(st.Items[0].Path) != "scratch.txt" {
		t.Fatalf("tracked files or containing directory registered: %+v %v", st.Items, err)
	}
	git("add", "scratch.txt")
	expiry := st.Items[0].ExpiresAt
	svc.Now = func() time.Time { return expiry.Add(time.Second) }
	outcomes, err := svc.Sweep(false)
	want := ledger.ActionRefused
	if runtime.GOOS != "windows" {
		want = ledger.ActionRetry // The post-expiry quiet window starts before the final Git check.
	}
	if err != nil || len(outcomes) != 1 || outcomes[0].Action != want {
		t.Fatalf("later Git tracking was not protected: %+v %v", outcomes, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "scratch.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestReconcileReplacedDirectoryNeedsNewPolicy(t *testing.T) {
	svc, dir := fixture(t)
	if _, err := svc.SetWatch(dir, "30d", ledger.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	approvePolicies(t, svc)
	if err := os.Rename(dir, dir+"-old"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dir, "replacement.txt"))
	if err := watch.Reconcile(svc); err == nil {
		t.Fatal("replacement directory inherited the old policy")
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Items) != 0 {
		t.Fatalf("replacement registered: %+v %v", st.Items, err)
	}
}

func TestReconcilePolicyCancellationAndProgress(t *testing.T) {
	svc, dir := fixture(t)
	for i := range 40 {
		write(t, filepath.Join(dir, fmt.Sprintf("f-%02d.txt", i)))
	}
	p, err := svc.SetWatchApproved(dir, "14d", ledger.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	progressCalls := 0
	res := watch.ReconcilePolicy(ctx, svc, p, func(prog watch.ReconcileProgress) {
		progressCalls++
		if prog.Scanned > 0 {
			cancel()
		}
	})
	if !res.Canceled || res.Total != 40 || res.Scanned >= 40 || progressCalls < 2 {
		t.Fatalf("expected early cancellation with progress, got res=%+v calls=%d", res, progressCalls)
	}
}

func TestReconcilePolicyGracefullySummarizesWalkLimitErrors(t *testing.T) {
	svc, dir := fixture(t)
	svc.Guard.WalkLimit = 8
	write(t, filepath.Join(dir, "keep-me-tracked.txt"))
	for i := range 20 {
		write(t, filepath.Join(dir, "huge-subdir", fmt.Sprintf("nested-%02d.txt", i)))
	}
	p, err := svc.SetWatchApproved(dir, "14d", ledger.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	if res.Canceled || res.Total != 2 || res.Scanned != 2 || res.WarningCount != 1 || res.SampleError == "" {
		t.Fatalf("unexpected degraded summary: %+v", res)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Items) != 1 || filepath.Base(st.Items[0].Path) != "keep-me-tracked.txt" {
		t.Fatalf("sibling file should still register cleanly: %+v %v", st.Items, err)
	}
}

func TestReconcileAndReconcilePolicyBatchAfterChange(t *testing.T) {
	t.Run("Reconcile", func(t *testing.T) {
		svc, dir := fixture(t)
		for i := range 5 {
			write(t, filepath.Join(dir, fmt.Sprintf("item-%d.txt", i)))
		}
		if _, err := svc.SetWatchApproved(dir, "7d", ledger.WatchFirstSeen); err != nil {
			t.Fatal(err)
		}
		calls := 0
		svc.AfterChange = func(*lifecycle.Service) { calls++ }
		if err := watch.Reconcile(svc); err != nil {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Fatalf("expected Reconcile to aggregate 5 files into 1 AfterChange call, got %d", calls)
		}
		// Second unchanged scan must stay silent.
		if err := watch.Reconcile(svc); err != nil {
			t.Fatal(err)
		}
		if calls != 1 {
			t.Fatalf("unchanged Reconcile unexpectedly triggered AfterChange: %d", calls)
		}
	})

	t.Run("ReconcilePolicy", func(t *testing.T) {
		svc, dir := fixture(t)
		for i := range 5 {
			write(t, filepath.Join(dir, fmt.Sprintf("p-%d.txt", i)))
		}
		p, err := svc.SetWatchApproved(dir, "7d", ledger.WatchFirstSeen)
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		svc.AfterChange = func(*lifecycle.Service) { calls++ }
		res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
		if res.Canceled || res.Scanned != 5 || calls != 1 {
			t.Fatalf("expected 1 batched AfterChange for 5 files, res=%+v calls=%d", res, calls)
		}
		// Unchanged rerun stays silent.
		res = watch.ReconcilePolicy(t.Context(), svc, p, nil)
		if res.Canceled || calls != 1 {
			t.Fatalf("unchanged ReconcilePolicy triggered AfterChange: res=%+v calls=%d", res, calls)
		}
		// Canceled mid-scan does not invoke AfterChange (need >16 files for mid-scan progress tick).
		for i := range 20 {
			write(t, filepath.Join(dir, fmt.Sprintf("late-%02d.txt", i)))
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		res = watch.ReconcilePolicy(ctx, svc, p, func(prog watch.ReconcileProgress) {
			if prog.Scanned > 0 {
				cancel()
			}
		})
		if !res.Canceled || calls != 1 {
			t.Fatalf("canceled ReconcilePolicy triggered AfterChange: res=%+v calls=%d", res, calls)
		}
	})
}

func TestReconcilePolicyPartialBatchFailureKeepsTrackedCount(t *testing.T) {
	svc, dir := fixture(t)
	svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	svc.OwnerBatch = func(_ context.Context, paths []string) []lifecycle.Ownership {
		return make([]lifecycle.Ownership, len(paths))
	}
	p, err := svc.SetWatchApprovedWithConfig(dir, "7d", ledger.WatchFirstSeen, nil, &ledger.WatchScopeConfig{
		Scope: ledger.WatchScopeRecursive, MaxDepth: 4, MaxItems: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 70 {
		write(t, filepath.Join(dir, "sub", fmt.Sprintf("f-%03d.txt", i)))
	}
	// Replace audit.jsonl with a directory so chunk 1 commits store.json (64 items)
	// and then RecordCommitted fails, returning a partial commit + non-cancel error.
	auditPath := filepath.Join(svc.Store.Home, "audit.jsonl")
	_ = os.Remove(auditPath)
	if err := os.MkdirAll(auditPath, 0o700); err != nil {
		t.Fatal(err)
	}
	res := watch.ReconcilePolicy(t.Context(), svc, p, nil)
	st, err := svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if res.Canceled || res.WarningCount == 0 {
		t.Fatalf("expected non-canceled warning on partial commit error: %+v", res)
	}
	if len(st.Items) == 0 || len(st.Items) > lifecycle.WatchBatchCommitSize {
		t.Fatalf("expected partial first chunk (1..%d items) committed, got %d", lifecycle.WatchBatchCommitSize, len(st.Items))
	}
	if res.TrackedCount != len(st.Items) {
		t.Fatalf("partial batch failure overwrote TrackedCount=%d, want %d: %+v", res.TrackedCount, len(st.Items), res)
	}
}
