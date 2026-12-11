package gui

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/auto"
	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/testenv"
	"github.com/woodfishhhh/obituary/internal/watch"
)

func TestApproveAllProposalsMixedBatchSnapshotAndSingleRefresh(t *testing.T) {
	if testing.Short() {
		t.Skip("approval registers candidates in a real Git repository")
	}
	a, root := fixture(t)
	repo := repository(t, root)
	propose(t, a, repo, "first.log")

	watchDir := filepath.Join(root, "downloads")
	write(t, filepath.Join(watchDir, "item.txt"), "payload")
	if set, err := a.SetWatch(watchDir, "2d", ""); err != nil || set.Error != "" {
		t.Fatalf("SetWatch: %+v %v", set, err)
	}

	snap, err := a.Proposals()
	if err != nil || len(snap.Proposals) != 2 || snap.RetentionDays != 7 {
		t.Fatalf("snapshot proposals: %+v %v", snap, err)
	}

	// A concurrent proposal created after the snapshot must never be approved.
	otherRepo := repository(t, filepath.Join(root, "concurrent"))
	unseen := propose(t, a, otherRepo, "unseen.log")

	var refreshes atomic.Int32
	a.deps.Service.AfterChange = func(*lifecycle.Service) { refreshes.Add(1) }

	refs, fps := proposalSnapshotArgs(snap.Proposals)
	reply, err := a.ApproveAllProposals(refs, fps)
	waitWatchScans(t, a)
	if err != nil || reply.Error != "" || reply.ApprovedCount != 2 || reply.BuriedCount != 0 || reply.FailedCount != 0 || len(reply.Failures) != 0 {
		t.Fatalf("ApproveAllProposals: %+v %v", reply, err)
	}
	if refreshes.Load() < 1 {
		t.Fatalf("expected unified Explorer refresh callback, got %d", refreshes.Load())
	}

	st, err := a.deps.Service.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Proposals) != 1 || st.Proposals[0].ID != unseen.ID {
		t.Fatalf("concurrent unseen proposal must stay pending: %+v", st.Proposals)
	}
	if len(st.Watches) != 1 || !ledger.ExplicitlyApproved(st.Watches[0]) {
		t.Fatalf("watch policy should be approved: %+v", st.Watches)
	}
	if len(st.Items) < 1 {
		t.Fatalf("expected approved items to be tracked: %+v", st.Items)
	}
}

func TestApproveAllProposalsCoalescesExplorerRefreshOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("approval registers candidates in a real Git repository")
	}
	a, root := fixture(t)
	repo1 := repository(t, filepath.Join(root, "r1"))
	repo2 := repository(t, filepath.Join(root, "r2"))
	propose(t, a, repo1, "a.log")
	propose(t, a, repo2, "b.log")

	snap, err := a.Proposals()
	if err != nil || len(snap.Proposals) != 2 {
		t.Fatalf("snapshot: %+v %v", snap, err)
	}
	var refreshes atomic.Int32
	a.deps.Service.AfterChange = func(*lifecycle.Service) { refreshes.Add(1) }

	refs, fps := proposalSnapshotArgs(snap.Proposals)
	reply, err := a.ApproveAllProposals(refs, fps)
	if err != nil || reply.Error != "" || reply.ApprovedCount != 2 || reply.FailedCount != 0 {
		t.Fatalf("ApproveAllProposals: %+v %v", reply, err)
	}
	if got := refreshes.Load(); got != 1 {
		t.Fatalf("expected AfterChange once for whole batch, got %d", got)
	}
}

func TestApproveAllProposalsPartialFailureGuardAndQuotaRefusal(t *testing.T) {
	if testing.Short() {
		t.Skip("approval registers candidates in a real Git repository")
	}
	a, root := fixture(t)
	a.deps.Service.GraveyardMaxBytes = 4000

	// 1. Valid proposal that must commit and stay committed despite later failures.
	repoOK := repository(t, filepath.Join(root, "repo-ok"))
	pOK := propose(t, a, repoOK, "good.log")

	// 2. Proposal that drifts after snapshot -> must fail with proposal_changed.
	repoDrift := repository(t, filepath.Join(root, "repo-drift"))
	pDrift := propose(t, a, repoDrift, "before.log")

	// 3. Proposal targeting a Guard-protected directory -> must be refused.
	repoGuarded := repository(t, filepath.Join(root, "repo-guarded"))
	guardedSub := filepath.Join(repoGuarded, "protected-zone")
	guardedFile := filepath.Join(guardedSub, "secret.log")
	write(t, guardedFile, "keep")
	pGuarded, _, _, err := a.deps.Service.Propose(ledger.ProposalLeftovers, repoGuarded, "s1", []ledger.Candidate{{Path: guardedFile, Lifespan: "2d"}})
	if err != nil {
		t.Fatal(err)
	}
	a.deps.Service.Guard = guard.Guard{System: []string{guardedSub}}

	// 4. Oversized graveyard-quota proposal -> must never be batch-approved.
	huge := filepath.Join(root, "work", "huge.bin")
	write(t, huge, strings.Repeat("h", 6000))
	if _, err := a.deps.Service.Bury([]string{huge}, false, ""); err != nil {
		t.Fatal(err)
	}

	snap, err := a.Proposals()
	if err != nil || len(snap.Proposals) != 4 {
		t.Fatalf("expected 4 proposals in snapshot, got %+v %v", snap, err)
	}

	// Mutate pDrift after the user's snapshot was taken.
	propose(t, a, repoDrift, "unseen-drift.log")

	refs, fps := proposalSnapshotArgs(snap.Proposals)
	reply, err := a.ApproveAllProposals(refs, fps)
	if err != nil {
		t.Fatalf("ApproveAllProposals err: %v", err)
	}
	if reply.ApprovedCount != 1 || reply.FailedCount != 3 || len(reply.Failures) != 3 {
		t.Fatalf("expected 1 approved and 3 failed, got %+v", reply)
	}

	failedByRef := map[string]ProposalFailure{}
	for _, f := range reply.Failures {
		failedByRef[f.Ref] = f
	}
	if f, ok := failedByRef[ref(pDrift.ID)]; !ok || f.ErrorCode != lifecycle.ErrorCodeProposalChanged {
		t.Fatalf("drifted proposal should fail with proposal_changed: %+v", reply.Failures)
	}
	if f, ok := failedByRef[ref(pGuarded.ID)]; !ok || f.Error == "" {
		t.Fatalf("guarded proposal should fail cleanly: %+v", reply.Failures)
	}

	st, err := a.deps.Service.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Items) != 1 || filepath.Base(st.Items[0].Path) != "good.log" {
		t.Fatalf("only good.log should be committed, got %+v", st.Items)
	}
	if st.ProposalIndex(pOK.ID) >= 0 {
		t.Fatalf("approved proposal #%d should be resolved", pOK.ID)
	}
	if st.ProposalIndex(pDrift.ID) < 0 {
		t.Fatalf("drifted proposal #%d must remain pending", pDrift.ID)
	}
	if _, err := os.Stat(huge); err != nil {
		t.Fatalf("oversized quota file must stay untouched on disk: %v", err)
	}
	if _, err := os.Stat(guardedFile); err != nil {
		t.Fatalf("guarded file must stay untouched on disk: %v", err)
	}
}

func TestApproveAllProposalsWatchBurialRespectsIgnoreDirs(t *testing.T) {
	testenv.WindowsOnly(t, "GUI watch burial uses the Windows writer-exclusion capability")
	if testing.Short() {
		t.Skip("folder approval uses a real Git repository")
	}
	a, root := fixture(t)
	a.deps.Service.OwnerBatch, a.deps.Service.PrepareOwners = auto.OwnerBatch, auto.PrepareOwners
	repo := filepath.Join(root, "repo")
	testenv.InitRepo(t, repo)

	dl := filepath.Join(repo, "downloads")
	safeFile := filepath.Join(dl, "safe-dir", "old.txt")
	sdkFile := filepath.Join(dl, "sdk-dir", "temp.bin")
	write(t, safeFile, "old")
	write(t, sdkFile, "temp")

	now := time.Now()
	a.deps.Service.Now = func() time.Time { return now }

	policy, err := a.deps.Service.SetWatchApprovedWithFilters(dl, "1h", ledger.WatchFirstSeen, lifecycle.WatchFilters{
		IgnoreDirs: []string{"deps"},
	})
	if err != nil || !ledger.ExplicitlyApproved(policy) {
		t.Fatalf("SetWatchApprovedWithFilters: %+v %v", policy, err)
	}
	if err := watch.Reconcile(a.deps.Service); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Hour)
	if _, err := a.deps.Service.Sweep(false); err != nil {
		t.Fatal(err)
	}

	snap, err := a.Proposals()
	if err != nil || len(snap.Proposals) != 1 || len(snap.Proposals[0].WatchBurial.Entries) != 2 {
		t.Fatalf("expected one 2-entry watch-burial proposal, got %+v %v", snap, err)
	}

	// TOCTOU: protected IgnoreDirs folder appears inside sdk-dir after snapshot!
	protectedFile := filepath.Join(dl, "sdk-dir", "deps", "critical.so")
	write(t, protectedFile, "keep-me")

	refs, fps := proposalSnapshotArgs(snap.Proposals)
	reply, err := a.ApproveAllProposals(refs, fps)
	if err != nil {
		t.Fatalf("ApproveAllProposals err: %v", err)
	}
	if reply.ApprovedCount != 0 || reply.BuriedCount != 1 || reply.FailedCount != 1 || len(reply.Failures) != 1 {
		t.Fatalf("expected 1 buried and 1 blocked by IgnoreDirs, got %+v", reply)
	}
	if len(reply.Results) != 1 || len(reply.Results[0].Results) != 2 || reply.Results[0].Error == "" {
		t.Fatalf("partial outcomes must preserve the blocked entry: %+v", reply.Results)
	}
	if _, err := os.Stat(protectedFile); err != nil {
		t.Fatalf("IgnoreDirs protected file must stay untouched: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(safeFile)); !os.IsNotExist(err) {
		t.Fatalf("approved expired folder should be moved to graveyard, stat=%v", err)
	}
	st, err := a.deps.Service.Store.Read()
	if err != nil || len(st.Burials) != 1 {
		t.Fatalf("expected 1 burial in graveyard, got %+v %v", st.Burials, err)
	}
}

func TestApproveAllProposalsWatchBurialSeparatePolicies(t *testing.T) {
	testenv.WindowsOnly(t, "directory watch burial requires Windows writer exclusion")
	if testing.Short() {
		t.Skip("folder approval uses a real Git repository")
	}
	a, root := fixture(t)
	a.deps.Service.OwnerBatch, a.deps.Service.PrepareOwners = auto.OwnerBatch, auto.PrepareOwners
	repo := filepath.Join(root, "repo")
	testenv.InitRepo(t, repo)
	now := time.Now()
	a.deps.Service.Now = func() time.Time { return now }
	for _, name := range []string{"one", "two"} {
		dl := filepath.Join(repo, name)
		write(t, filepath.Join(dl, "a", "old.txt"), "old")
		write(t, filepath.Join(dl, "b", "new.txt"), "new")
		policy, err := a.deps.Service.SetWatchApprovedWithFilters(dl, "1h", ledger.WatchFirstSeen, lifecycle.WatchFilters{})
		if err != nil || !ledger.ExplicitlyApproved(policy) {
			t.Fatalf("watch %s: %+v %v", name, policy, err)
		}
	}
	if err := watch.Reconcile(a.deps.Service); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Hour)
	if _, err := a.deps.Service.Sweep(false); err != nil {
		t.Fatal(err)
	}
	snap, err := a.Proposals()
	if err != nil || len(snap.Proposals) != 2 {
		t.Fatalf("expected two independent cards: %+v %v", snap, err)
	}
	for _, p := range snap.Proposals {
		if len(p.WatchBurial.Entries) != 2 {
			t.Fatalf("policy card must aggregate its two entries: %+v", p)
		}
	}
	refs, fps := proposalSnapshotArgs(snap.Proposals)
	reply, err := a.ApproveAllProposals(refs, fps)
	if err != nil || reply.ApprovedCount != 2 || reply.BuriedCount != 4 || reply.FailedCount != 0 {
		t.Fatalf("two-policy batch approval: results=%+v err=%v", reply.Results, err)
	}
}

func TestApproveAllProposalsValidationAndIdempotentRepeat(t *testing.T) {
	if testing.Short() {
		t.Skip("approval registers candidates in a real Git repository")
	}
	a, root := fixture(t)
	repo1 := repository(t, filepath.Join(root, "r1"))
	repo2 := repository(t, filepath.Join(root, "r2"))
	propose(t, a, repo1, "one.log")
	propose(t, a, repo2, "two.log")

	if _, err := a.ApproveAllProposals(nil, nil); err == nil {
		t.Fatal("empty batch approval accepted")
	}
	snap, err := a.Proposals()
	if err != nil || len(snap.Proposals) != 2 {
		t.Fatalf("snapshot: %+v %v", snap, err)
	}
	refs, fps := proposalSnapshotArgs(snap.Proposals)

	mismatch, err := a.ApproveAllProposals(refs, fps[:1])
	if err != nil || mismatch.ErrorCode != lifecycle.ErrorCodeProposalChanged || mismatch.ApprovedCount != 0 {
		t.Fatalf("mismatched fingerprints accepted: %+v %v", mismatch, err)
	}

	first, err := a.ApproveAllProposals(refs, fps)
	if err != nil || first.Error != "" || first.ApprovedCount != 2 || first.FailedCount != 0 {
		t.Fatalf("first ApproveAllProposals: %+v %v", first, err)
	}

	// Repeating the exact same batch submission must be idempotent with zero side effects.
	second, err := a.ApproveAllProposals(refs, fps)
	if err != nil || second.ApprovedCount != 0 || second.FailedCount != 2 || len(second.Failures) != 2 {
		t.Fatalf("second ApproveAllProposals should report already settled: %+v %v", second, err)
	}
	st, err := a.deps.Service.Store.Read()
	if err != nil || len(st.Items) != 2 || len(st.Proposals) != 0 {
		t.Fatalf("repeated submission mutated ledger: items=%+v proposals=%+v err=%v", st.Items, st.Proposals, err)
	}
}

func TestApproveAllProposalsRejectsDuplicateRefsFailClosed(t *testing.T) {
	if testing.Short() {
		t.Skip("approval registers candidates in a real Git repository")
	}
	a, root := fixture(t)
	repo1 := repository(t, filepath.Join(root, "r1"))
	repo2 := repository(t, filepath.Join(root, "r2"))
	propose(t, a, repo1, "one.log")
	propose(t, a, repo2, "two.log")

	snap, err := a.Proposals()
	if err != nil || len(snap.Proposals) != 2 {
		t.Fatalf("snapshot: %+v %v", snap, err)
	}
	p1, p2 := snap.Proposals[0], snap.Proposals[1]
	bareID := strings.TrimPrefix(ref(p1.ID), "#")

	cases := []struct {
		name string
		refs []string
		fps  []string
	}{
		{"exact_duplicate", []string{ref(p1.ID), ref(p1.ID)}, []string{p1.Fingerprint, p1.Fingerprint}},
		{"normalized_id_duplicate_with_other", []string{ref(p1.ID), ref(p2.ID), bareID}, []string{p1.Fingerprint, p2.Fingerprint, p1.Fingerprint}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reply, err := a.ApproveAllProposals(tc.refs, tc.fps)
			if err != nil || !strings.Contains(reply.Error, "duplicate") || reply.ApprovedCount != 0 || len(reply.Results) != 0 {
				t.Fatalf("duplicate refs must fail closed at entry: %+v %v", reply, err)
			}
			st, readErr := a.deps.Service.Store.Read()
			if readErr != nil || len(st.Items) != 0 || len(st.Proposals) != 2 {
				t.Fatalf("duplicate ref rejection must not mutate ledger: items=%+v proposals=%+v err=%v", st.Items, st.Proposals, readErr)
			}
		})
	}
}

func TestApproveAllProposalsQuotaGateFailsClosedOnReadHotError(t *testing.T) {
	a, root := fixture(t)
	propose(t, a, root, "one.log")
	snap, err := a.Proposals()
	if err != nil || len(snap.Proposals) != 1 {
		t.Fatalf("snapshot: %+v %v", snap, err)
	}
	refs, fps := proposalSnapshotArgs(snap.Proposals)
	breakStore(t, a)

	reply, err := a.ApproveAllProposals(refs, fps)
	if err != nil {
		t.Fatalf("unexpected transport err: %v", err)
	}
	if reply.ApprovedCount != 0 || reply.FailedCount != 1 || len(reply.Failures) != 1 || !strings.Contains(reply.Failures[0].Error, "could not verify proposal") {
		t.Fatalf("ReadHot error must fail closed in quotaBatchRefusal: %+v", reply)
	}
}

func proposalSnapshotArgs(proposals []ReviewedProposal) ([]string, []string) {
	refs := make([]string, 0, len(proposals))
	fps := make([]string, 0, len(proposals))
	for _, p := range proposals {
		refs = append(refs, ref(p.ID))
		fps = append(fps, p.Fingerprint)
	}
	return refs, fps
}
