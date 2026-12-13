package gui

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/rules"
	"github.com/woodfishhhh/obituary/internal/watch"
)

func buildLargeWatchTree(t *testing.T, dir string, topDirs, nestedPerDir, topFiles int) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := range topFiles {
		write(t, filepath.Join(dir, fmt.Sprintf("root-file-%03d.txt", i)), "payload")
	}
	for d := range topDirs {
		leaf := filepath.Join(dir, fmt.Sprintf("sub-%03d", d), "lvl1", "lvl2", "lvl3")
		if err := os.MkdirAll(leaf, 0o700); err != nil {
			t.Fatal(err)
		}
		for f := range nestedPerDir {
			p := filepath.Join(leaf, fmt.Sprintf("nested-%03d.dat", f))
			if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestWatchAddNonBlockingLargeDirectory(t *testing.T) {
	a, root := fixture(t)
	bigDir := filepath.Join(root, "large-folder")
	// 50 deep subdirectories x 40 nested files (2,000 nested files) + 20 top-level files.
	buildLargeWatchTree(t, bigDir, 50, 40, 20)

	start := time.Now()
	reply, err := a.SetWatchApproved(bigDir, "14d", ledger.WatchFirstSeen)
	addElapsed := time.Since(start)
	if err != nil || reply.Error != "" || !ledger.ExplicitlyApproved(reply.Policy) {
		t.Fatalf("SetWatchApproved failed: %+v %v", reply, err)
	}
	if reply.Scan == nil || reply.Scan.State != WatchScanScanning {
		t.Fatalf("expected immediate scanning status, got %+v", reply.Scan)
	}
	// Querying Summary/Settings/Watches concurrently must never block on the scan.
	queryStart := time.Now()
	if _, err := a.Summary(); err != nil {
		t.Fatalf("Summary during active scan: %v", err)
	}
	if _, err := a.Watches(); err != nil {
		t.Fatalf("Watches during active scan: %v", err)
	}
	queryElapsed := time.Since(queryStart)

	waitWatchScans(t, a)
	totalElapsed := time.Since(start)

	t.Logf("large-dir metrics (2020 files, 70 top-level): SetWatchApproved=%v, concurrentQueries=%v, fullBackgroundScan=%v", addElapsed, queryElapsed, totalElapsed)
	if addElapsed >= totalElapsed && totalElapsed > 50*time.Millisecond {
		t.Fatalf("SetWatchApproved appeared to block on background scan: add=%v total=%v", addElapsed, totalElapsed)
	}
	if addElapsed > 500*time.Millisecond {
		t.Fatalf("SetWatchApproved took too long (%v); expected non-blocking response", addElapsed)
	}

	watches, err := a.Watches()
	if err != nil || len(watches.Policies) != 1 || len(watches.Scans) != 1 || watches.Scans[0].State != WatchScanReady {
		t.Fatalf("expected ready scan status after convergence, got %+v %v", watches, err)
	}
	up, err := a.Upcoming("")
	if err != nil || len(up.Items) != 70 {
		t.Fatalf("expected all 70 top-level children registered after convergence, got %d %v", len(up.Items), err)
	}
}

func TestWatchAddIdempotentNoDuplicateGoroutine(t *testing.T) {
	a, root := fixture(t)
	folder := filepath.Join(root, "burst")
	write(t, filepath.Join(folder, "a.txt"), "hello")

	var starts atomic.Int32
	entered := make(chan struct{})
	release := make(chan struct{})
	a.watchScans.reconcile = func(ctx context.Context, svc *lifecycle.Service, p ledger.WatchPolicy, onProgress func(watch.ReconcileProgress)) watch.ReconcilePolicyResult {
		if starts.Add(1) == 1 {
			close(entered)
		}
		select {
		case <-release:
		case <-ctx.Done():
			return watch.ReconcilePolicyResult{Canceled: true}
		}
		return watch.ReconcilePolicy(ctx, svc, p, onProgress)
	}

	const calls = 12
	var wg sync.WaitGroup
	replies := make([]WatchReply, calls)
	errs := make([]error, calls)
	for i := range calls {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			replies[idx], errs[idx] = a.SetWatchApproved(folder, "14d", ledger.WatchFirstSeen)
		}(i)
	}
	wg.Wait()
	<-entered

	unchangedCount := 0
	policyID := replies[0].Policy.ID
	for i := range calls {
		if errs[i] != nil || replies[i].Error != "" {
			t.Fatalf("call %d failed: %+v %v", i, replies[i], errs[i])
		}
		if replies[i].Policy.ID != policyID {
			t.Fatalf("duplicate policy ID created: want %d got %d", policyID, replies[i].Policy.ID)
		}
		if replies[i].Unchanged {
			unchangedCount++
		}
	}
	if unchangedCount != calls-1 {
		t.Fatalf("expected %d unchanged idempotent replies, got %d", calls-1, unchangedCount)
	}
	if got := starts.Load(); got != 1 {
		t.Fatalf("expected exactly 1 background scan goroutine, got %d", got)
	}

	// API.mu must stay free while the background scan is blocked.
	if sum, err := a.Summary(); err != nil || sum.TrackedCount != 0 {
		t.Fatalf("Summary blocked or unexpected while scan paused: %+v %v", sum, err)
	}

	close(release)
	waitWatchScans(t, a)

	watches, err := a.Watches()
	if err != nil || len(watches.Policies) != 1 || len(watches.Scans) != 1 || watches.Scans[0].State != WatchScanReady {
		t.Fatalf("unexpected final watches state: %+v %v", watches, err)
	}
	up, err := a.Upcoming("")
	if err != nil || len(up.Items) != 1 {
		t.Fatalf("expected exactly 1 registered child, got %+v %v", up.Items, err)
	}
}

func TestWatchRemoveCancelsInFlightScanNoResurrection(t *testing.T) {
	a, root := fixture(t)
	folder := filepath.Join(root, "cancel-me")
	write(t, filepath.Join(folder, "item.txt"), "payload")

	entered := make(chan struct{})
	canceled := make(chan struct{})
	a.watchScans.reconcile = func(ctx context.Context, svc *lifecycle.Service, p ledger.WatchPolicy, onProgress func(watch.ReconcileProgress)) watch.ReconcilePolicyResult {
		close(entered)
		<-ctx.Done()
		close(canceled)
		// Even if a buggy worker tried to register after removal, core rejects it.
		_ = svc.RegisterWatchChild(p, filepath.Join(folder, "item.txt"))
		return watch.ReconcilePolicyResult{Canceled: true}
	}

	reply, err := a.SetWatchApproved(folder, "7d", ledger.WatchFirstSeen)
	if err != nil || reply.Error != "" {
		t.Fatalf("SetWatchApproved: %+v %v", reply, err)
	}
	<-entered

	removed, err := a.RemoveWatch(folder)
	if err != nil || !removed.Changed {
		t.Fatalf("RemoveWatch: %+v %v", removed, err)
	}
	select {
	case <-canceled:
	case <-time.After(2 * time.Second):
		t.Fatal("RemoveWatch did not cancel in-flight scan context")
	}
	waitWatchScans(t, a)

	watches, err := a.Watches()
	if err != nil || len(watches.Policies) != 0 || len(watches.Scans) != 0 {
		t.Fatalf("removed policy or scan resurrected: %+v %v", watches, err)
	}
	up, err := a.Upcoming("")
	if err != nil || len(up.Items) != 0 {
		t.Fatalf("removed policy registered item after cancellation: %+v %v", up.Items, err)
	}
}

func TestWatchScanDegradedSummaryOnOversizedSubtree(t *testing.T) {
	a, root := fixture(t)
	a.deps.Service.Guard.WalkLimit = 8
	folder := filepath.Join(root, "degraded")
	write(t, filepath.Join(folder, "normal.txt"), "ok")
	for i := range 20 {
		write(t, filepath.Join(folder, "too-deep", fmt.Sprintf("f-%02d.txt", i)), "x")
	}

	reply, err := a.SetWatchApproved(folder, "14d", ledger.WatchFirstSeen)
	if err != nil || reply.Error != "" {
		t.Fatalf("SetWatchApproved must succeed immediately without surfacing scan error: %+v %v", reply, err)
	}
	waitWatchScans(t, a)

	watches, err := a.Watches()
	if err != nil || len(watches.Scans) != 1 {
		t.Fatalf("expected 1 scan summary, got %+v %v", watches, err)
	}
	sc := watches.Scans[0]
	if sc.State != WatchScanDegraded || sc.WarningCount != 1 || sc.SampleError == "" {
		t.Fatalf("expected degraded summary with 1 warning, got %+v", sc)
	}
	up, err := a.Upcoming("")
	if err != nil || len(up.Items) != 1 || filepath.Base(up.Items[0].Path) != "normal.txt" {
		t.Fatalf("expected normal sibling registered despite oversized subtree: %+v %v", up.Items, err)
	}
}

func TestWatchScanTruncationIsDegradedWithoutWarnings(t *testing.T) {
	a, root := fixture(t)
	folder := filepath.Join(root, "truncated")
	write(t, filepath.Join(folder, "item.txt"), "payload")
	a.watchScans.reconcile = func(context.Context, *lifecycle.Service, ledger.WatchPolicy, func(watch.ReconcileProgress)) watch.ReconcilePolicyResult {
		return watch.ReconcilePolicyResult{TrackedCount: 500, Cap: 500, Truncated: true, DepthTruncatedCount: 2}
	}

	reply, err := a.SetWatchApproved(folder, "14d", ledger.WatchFirstSeen)
	if err != nil || reply.Error != "" {
		t.Fatalf("SetWatchApproved: %+v %v", reply, err)
	}
	waitWatchScans(t, a)
	watches, err := a.Watches()
	if err != nil || len(watches.Scans) != 1 {
		t.Fatalf("Watches: %+v %v", watches, err)
	}
	sc := watches.Scans[0]
	if sc.State != WatchScanDegraded || sc.WarningCount != 0 {
		t.Fatalf("truncated scan without warnings must be degraded: %+v", sc)
	}
	if sc.TrackedCount != 500 || sc.Cap != 500 || !sc.Truncated || sc.DepthTruncatedCount != 2 {
		t.Fatalf("scan omitted recursive guardrail metadata: %+v", sc)
	}
}

// TestWatchScannerPropertyConcurrentOperations exercises randomized concurrent
// add, duplicate add, update, filter update, remove, and read sequences across
// multiple seeds under -race, verifying non-duplication, no-resurrection, and
// clean cancellation invariants.
func TestWatchScannerPropertyConcurrentOperations(t *testing.T) {
	seeds := []uint64{101, 2026, 99991}
	for _, seed := range seeds {
		t.Run(fmt.Sprintf("seed-%d", seed), func(t *testing.T) {
			runWatchScannerPBTSeed(t, seed)
		})
	}
}

func runWatchScannerPBTSeed(t *testing.T, seed uint64) {
	t.Helper()
	a, root := fixture(t)
	a.deps.Service.Guard.WalkLimit = 12
	dirs := make([]string, 5)
	for i := range dirs {
		dirs[i] = filepath.Join(root, fmt.Sprintf("pool-%d", i))
		for j := range 4 {
			write(t, filepath.Join(dirs[i], fmt.Sprintf("file-%d.txt", j)), "data")
		}
		if i == 4 {
			for j := range 18 {
				write(t, filepath.Join(dirs[i], "oversized", fmt.Sprintf("n-%d.txt", j)), "x")
			}
		}
	}

	var activeMu sync.Mutex
	activeKeys := map[string]int{}
	var dupScanViolations atomic.Int32
	baseReconcile := watch.ReconcilePolicy
	a.watchScans.reconcile = func(ctx context.Context, svc *lifecycle.Service, p ledger.WatchPolicy, onProgress func(watch.ReconcileProgress)) watch.ReconcilePolicyResult {
		key := fmt.Sprintf("%d:%d", p.ID, p.Rev)
		activeMu.Lock()
		activeKeys[key]++
		if activeKeys[key] > 1 {
			dupScanViolations.Add(1)
		}
		activeMu.Unlock()
		defer func() {
			activeMu.Lock()
			activeKeys[key]--
			activeMu.Unlock()
		}()
		return baseReconcile(ctx, svc, p, onProgress)
	}

	var wg sync.WaitGroup
	for worker := range 5 {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()
			rng := rand.New(rand.NewPCG(seed, uint64(workerID+1)))
			lifespans := []string{"7d", "14d", "30d"}
			for range 16 {
				dir := dirs[rng.IntN(len(dirs))]
				span := lifespans[rng.IntN(len(lifespans))]
				switch rng.IntN(7) {
				case 0, 1:
					_, _ = a.SetWatchApproved(dir, span, ledger.WatchFirstSeen)
				case 2:
					_, _ = a.SetWatch(dir, span, ledger.WatchModified)
				case 3:
					if list, err := a.Watches(); err == nil && len(list.Policies) > 0 {
						p := list.Policies[rng.IntN(len(list.Policies))]
						_, _ = a.UpdateWatch(p.ID, span, ledger.WatchFirstSeen)
					}
				case 4:
					if list, err := a.Watches(); err == nil && len(list.Policies) > 0 {
						p := list.Policies[rng.IntN(len(list.Policies))]
						_, _ = a.UpdateWatchFilters(p.ID, WatchFilters{IgnoreExts: []string{".pdf"}}, false)
					}
				case 5:
					_, _ = a.RemoveWatch(dir)
				case 6:
					assertWatchInvariants(t, a)
				}
			}
		}(worker)
	}
	wg.Wait()
	waitWatchScans(t, a)
	assertWatchInvariants(t, a)

	if dup := dupScanViolations.Load(); dup != 0 {
		t.Fatalf("duplicate concurrent scan goroutines detected for same (ID, Rev): %d", dup)
	}

	// Remove every remaining policy and prove zero resurrection after quiescence.
	list, err := a.Watches()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range list.Policies {
		if _, err := a.RemoveWatch(p.Path); err != nil {
			t.Fatalf("final RemoveWatch(%s): %v", p.Path, err)
		}
	}
	waitWatchScans(t, a)
	finalList, err := a.Watches()
	if err != nil || len(finalList.Policies) != 0 || len(finalList.Scans) != 0 {
		t.Fatalf("expected empty watches/scans after removing all policies: %+v %v", finalList, err)
	}
	finalUp, err := a.Upcoming("")
	if err != nil || len(finalUp.Items) != 0 {
		t.Fatalf("expected zero watch items after removing all policies: %+v %v", finalUp.Items, err)
	}
	Close(a)
}

func assertWatchInvariants(t *testing.T, a *API) {
	t.Helper()
	list, err := a.Watches()
	if err != nil {
		t.Errorf("Watches failed: %v", err)
		return
	}
	seenPaths := make(map[string]int64, len(list.Policies))
	byID := make(map[int64]ledger.WatchPolicy, len(list.Policies))
	for _, p := range list.Policies {
		if prevID, dup := seenPaths[p.Path]; dup {
			t.Errorf("duplicate policy for path %s: #%d and #%d", p.Path, prevID, p.ID)
		}
		seenPaths[p.Path] = p.ID
		byID[p.ID] = p
	}
	for _, sc := range list.Scans {
		p, ok := byID[sc.PolicyID]
		if !ok {
			t.Errorf("orphan scan status for missing policy #%d: %+v", sc.PolicyID, sc)
			continue
		}
		if !ledger.ExplicitlyApproved(p) || p.Rev != sc.Rev {
			t.Errorf("scan status %+v out of sync with policy %+v", sc, p)
		}
	}
}

func TestWatchScanConcurrentWithForegroundRecheck(t *testing.T) {
	a, root := fixture(t)
	repo, watched, protected, qp := setupRepoQuotaProposal(t, a, root)

	reply, err := a.SetWatchApproved(watched, "14d", ledger.WatchFirstSeen)
	if err != nil || reply.Error != "" {
		t.Fatalf("SetWatchApproved: %+v %v", reply, err)
	}

	var wg sync.WaitGroup
	recheckErrs := make(chan error, 4)
	for range 3 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 20 {
				if err := a.deps.Service.Recheck(repo, protected, false); !errors.Is(err, lifecycle.ErrProtected) {
					recheckErrs <- fmt.Errorf("protected recheck = %w", err)
					return
				}
			}
		}()
	}
	purgeReply, purgeErr := a.PurgeQuotaProposal(ref(qp.ID), qp.Fingerprint)
	wg.Wait()
	close(recheckErrs)
	for rerr := range recheckErrs {
		t.Fatal(rerr)
	}
	if purgeErr != nil || purgeReply.Error != "" {
		t.Fatalf("PurgeQuotaProposal: %+v %v", purgeReply, purgeErr)
	}
	waitWatchScans(t, a)
	assertWatchScanProtectedSkipped(t, a, 24, "keep.txt")
}

func setupRepoQuotaProposal(t *testing.T, a *API, root string) (string, string, string, ReviewedProposal) {
	t.Helper()
	now := time.Now()
	a.deps.Service.Now = func() time.Time { return now }
	a.deps.Service.GraveyardMaxBytes = 4096
	repo := repository(t, root)
	rulesPath := filepath.Join(repo, rules.FileName)
	write(t, rulesPath, "!watched/keep.txt\n")
	if _, err := a.deps.Engine.Trust.Trust(rulesPath, ""); err != nil {
		t.Fatal(err)
	}
	watched := filepath.Join(repo, "watched")
	protected := filepath.Join(watched, "keep.txt")
	write(t, protected, "stay")
	for i := range 24 {
		write(t, filepath.Join(watched, fmt.Sprintf("item-%02d.txt", i)), "temp")
	}
	huge := filepath.Join(repo, "huge.bin")
	write(t, huge, strings.Repeat("x", 6000))
	if _, err := a.deps.Service.Add([]string{huge}, lifecycle.AddOptions{
		ExpiresAt: now.Add(time.Hour), Source: "rule", Project: repo,
	}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Hour)
	if _, err := a.deps.Service.Sweep(false); err != nil {
		t.Fatal(err)
	}
	rows, err := a.Proposals()
	if err != nil || len(rows.Proposals) != 1 {
		t.Fatalf("expected 1 quota proposal, got %+v %v", rows, err)
	}
	return repo, watched, protected, rows.Proposals[0]
}

func assertWatchScanProtectedSkipped(t *testing.T, a *API, wantCount int, protectedName string) {
	t.Helper()
	up, err := a.Upcoming("")
	if err != nil || len(up.Items) != wantCount {
		t.Fatalf("expected %d registered items (excluding %s), got %d %v", wantCount, protectedName, len(up.Items), err)
	}
	for _, it := range up.Items {
		if filepath.Base(it.Path) == protectedName {
			t.Fatalf("protected file %s must not be registered: %+v", protectedName, it)
		}
	}
}
