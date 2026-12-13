package lifecycle_test

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/auto"
	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

func recursiveScopeFixture(t *testing.T) (*fixture, string, core.WatchPolicy) {
	t.Helper()
	if testing.Short() {
		t.Skip("recursive watch evidence uses a real Git repository")
	}
	f := newFixture(t)
	if out, err := exec.Command("git", "-C", f.dir, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %s %v", out, err)
	}
	f.svc.Owner, f.svc.OwnerBatch, f.svc.PrepareOwners = auto.Owner, auto.OwnerBatch, auto.PrepareOwners
	root := filepath.Join(f.dir, "downloads")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	return f, root, core.WatchPolicy{}
}

func approvedRecursivePolicy(t *testing.T, f *fixture, root string, depth, items int) core.WatchPolicy {
	t.Helper()
	p, err := f.svc.SetWatchApprovedWithConfig(root, "1h", core.WatchFirstSeen, nil, &core.WatchScopeConfig{
		Scope: core.WatchScopeRecursive, MaxDepth: depth, MaxItems: items,
	})
	if err != nil {
		t.Fatalf("approved recursive policy: %v", err)
	}
	return p
}

func TestRecursiveScopeConsentTransitions(t *testing.T) {
	for _, tc := range []struct {
		name  string
		scope core.WatchScopeConfig
		want  string
	}{
		{"tighten-depth", core.WatchScopeConfig{Scope: core.WatchScopeRecursive, MaxDepth: 4, MaxItems: 500}, core.ConsentApproved},
		{"tighten-items", core.WatchScopeConfig{Scope: core.WatchScopeRecursive, MaxDepth: 8, MaxItems: 200}, core.ConsentApproved},
		{"widen-depth", core.WatchScopeConfig{Scope: core.WatchScopeRecursive, MaxDepth: 8, MaxItems: 200}, "pending"},
		{"widen-items", core.WatchScopeConfig{Scope: core.WatchScopeRecursive, MaxDepth: 4, MaxItems: 600}, "pending"},
		{"switch-top-level", core.WatchScopeConfig{Scope: core.WatchScopeTopLevel}, "pending"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, root, _ := recursiveScopeFixture(t)
			base := core.WatchScopeConfig{Scope: core.WatchScopeRecursive, MaxDepth: 8, MaxItems: 500}
			if strings.HasPrefix(tc.name, "tighten-items") {
				base = core.WatchScopeConfig{Scope: core.WatchScopeRecursive, MaxDepth: 8, MaxItems: 200}
			}
			if tc.name == "widen-depth" {
				base = core.WatchScopeConfig{Scope: core.WatchScopeRecursive, MaxDepth: 4, MaxItems: 200}
			}
			p, err := f.svc.SetWatchApprovedWithConfig(root, "1h", core.WatchFirstSeen, nil, &base)
			if err != nil {
				t.Fatal(err)
			}
			patch := core.WatchScopePatch{Scope: &tc.scope.Scope, MaxDepth: &tc.scope.MaxDepth, MaxItems: &tc.scope.MaxItems}
			out, err := f.svc.SetWatchWithConfig(root, "1h", core.WatchFirstSeen, core.WatchSetOptions{Scope: &patch})
			if err != nil || out.Consent != tc.want {
				t.Fatalf("transition = %+v, %v; want %s", out, err, tc.want)
			}
			st, err := f.svc.Store.Read()
			if err != nil {
				t.Fatal(err)
			}
			proposals := 0
			for _, proposal := range st.Proposals {
				if proposal.Kind == core.ProposalWatch && proposal.WatchID == p.ID {
					proposals++
				}
			}
			if (tc.want == "pending") != (proposals == 1) {
				t.Fatalf("proposal count = %d, consent=%s", proposals, tc.want)
			}
		})
	}
}

func TestRecursiveScopeTopLevelToRecursiveRequiresApproval(t *testing.T) {
	f, root, _ := recursiveScopeFixture(t)
	if _, err := f.svc.SetWatchApproved(root, "1h", core.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	scope := core.WatchScopeRecursive
	out, err := f.svc.SetWatchWithConfig(root, "1h", core.WatchFirstSeen, core.WatchSetOptions{
		Scope: &core.WatchScopePatch{Scope: &scope},
	})
	if err != nil || out.Consent != "pending" {
		t.Fatalf("top-level -> recursive = %+v, %v", out, err)
	}
}

func TestRecursiveScopeApproveApplyExistingSkipsDirectories(t *testing.T) {
	f, root, _ := recursiveScopeFixture(t)
	deep := f.file("downloads/a/b/deep.txt")
	f.file("downloads/a/b/c/too-deep.txt")
	top, err := f.svc.SetWatchApprovedWithConfig(root, "1h", core.WatchFirstSeen, &core.WatchFilters{IgnoreDirs: []string{"a/b/c"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RegisterWatchChild(top, deep); err != nil {
		t.Fatal(err)
	}
	st, err := f.svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if len(st.Items) != 1 {
		t.Fatalf("fixture items = %+v", st.Items)
	}
	scope := core.WatchScopeRecursive
	out, err := f.svc.SetWatchWithConfig(root, "2h", core.WatchFirstSeen, core.WatchSetOptions{
		Scope: &core.WatchScopePatch{Scope: &scope, MaxDepth: new(2)}, ApplyToExisting: true,
	})
	if err != nil || out.Consent != "pending" {
		t.Fatalf("recursive proposal = %+v, %v", out, err)
	}
	st, err = f.svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	var proposal core.Proposal
	for _, candidate := range st.Proposals {
		if candidate.Kind == core.ProposalWatch && candidate.WatchID == out.ID {
			proposal = candidate
		}
	}
	claimed, release, err := f.svc.ClaimProposal(fmt.Sprint(proposal.ID))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	res, err := f.svc.ApproveWatchWithResult(claimed)
	if err != nil || res.RecalculatedCount != 0 {
		t.Fatalf("reapply result=%+v err=%v; want no directory recalculation", res, err)
	}
	items := f.items()
	if len(items) != 0 {
		t.Fatalf("recursive approval retained directories: %+v", items)
	}
}

func TestRecursiveScopeRegistrationDepthFilesAndGitBoundaries(t *testing.T) {
	f, root, _ := recursiveScopeFixture(t)
	p := approvedRecursivePolicy(t, f, root, 3, 20)
	rootFile := f.file("downloads/root.txt")
	if err := f.svc.RegisterWatchChild(p, rootFile); err != nil {
		t.Fatalf("register depth 1: %v", err)
	}
	accepted := f.file("downloads/one/two/ok.txt")
	if err := f.svc.RegisterWatchChild(p, accepted); err != nil {
		t.Fatalf("register depth 3: %v", err)
	}
	tooDeep := f.file("downloads/one/two/three/four/no.txt")
	requireRecursiveRefusal(t, f.svc.RegisterWatchChild(p, tooDeep), "exceeds recursive folder policy max depth (3)")
	requireRecursiveRefusal(t, f.svc.RegisterWatchChild(p, filepath.Dir(accepted)), core.WatchRecursiveFilesOnlyReason)
	gitDirFile := f.file("downloads/repo/.git")
	if err := os.WriteFile(gitDirFile, []byte("gitdir: ../metadata\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitTracked := f.file("downloads/repo/nested.txt")
	requireRecursiveRefusal(t, f.svc.RegisterWatchChild(p, gitTracked), "inside nested Git repository")
	gitDirectory := filepath.Join(root, "other-repo", ".git")
	if err := os.MkdirAll(gitDirectory, 0o700); err != nil {
		t.Fatal(err)
	}
	gitChild := f.file("downloads/other-repo/child.txt")
	requireRecursiveRefusal(t, f.svc.RegisterWatchChild(p, gitChild), "inside nested Git repository")
}

func TestRecursiveScopeRefusesGitMetadataFiles(t *testing.T) {
	f, root, _ := recursiveScopeFixture(t)
	f.svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	p := approvedRecursivePolicy(t, f, root, 4, 20)
	dotGitConfig := f.file("downloads/.git/config")
	dotGitObject := f.file("downloads/.git/objects/aa")
	requireRecursiveRefusal(t, f.svc.RegisterWatchChild(p, dotGitConfig), "Git")
	requireRecursiveRefusal(t, f.svc.RegisterWatchChild(p, dotGitObject), "Git")
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, []string{dotGitConfig, dotGitObject}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared.Ops) != 0 || len(prepared.Errors) != 2 {
		t.Fatalf(".git metadata files were not refused in batch: %+v", prepared)
	}
	// Also refuse a direct .git pointer file at depth 1 inside a recursive root.
	root2 := filepath.Join(f.dir, "worktree-watch")
	if err := os.MkdirAll(root2, 0o700); err != nil {
		t.Fatal(err)
	}
	p2 := approvedRecursivePolicy(t, f, root2, 4, 20)
	pointer := f.file("worktree-watch/.git")
	requireRecursiveRefusal(t, f.svc.RegisterWatchChild(p2, pointer), "Git")
}

func TestRecursiveScopeSymlinkIgnoreAndNestedPolicyRefusals(t *testing.T) {
	f, root, _ := recursiveScopeFixture(t)
	ignored := f.file("downloads/private/cache/file.txt")
	filters := core.WatchFilters{IgnoreDirs: []string{"private/cache"}}
	approved, err := f.svc.SetWatchApprovedWithConfig(root, "1h", core.WatchFirstSeen, &filters, &core.WatchScopeConfig{Scope: core.WatchScopeRecursive, MaxDepth: 4, MaxItems: 20})
	if err != nil {
		t.Fatal(err)
	}
	requireRecursiveRefusal(t, f.svc.RegisterWatchChild(approved, ignored), "protected by folder policy ignore-dir")
	outside := f.file("outside/linked.txt")
	link := filepath.Join(root, "linked")
	directoryLink(t, link, filepath.Dir(outside))
	requireRecursiveRefusal(t, f.svc.RegisterWatchChild(approved, filepath.Join(link, "linked.txt")), "")
	nestedRoot := filepath.Join(root, "nested")
	if err := os.MkdirAll(nestedRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	nested, err := f.svc.SetWatchApproved(nestedRoot, "1h", core.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	nestedFile := f.file("downloads/nested/file.txt")
	requireRecursiveRefusal(t, f.svc.RegisterWatchChild(approved, nestedFile), fmt.Sprintf("managed by nested folder policy #%d", nested.ID))
	if err := f.svc.RemoveWatch(nestedRoot); err != nil {
		t.Fatal(err)
	}
	approved = mustWatchPolicy(t, f, root)
	requireRecursiveRefusal(t, f.svc.RegisterWatchChild(approved, nestedFile), "excluded folder")
}

func TestRecursiveScopeCapPrepareRegisterAndRefresh(t *testing.T) {
	f, root, _ := recursiveScopeFixture(t)
	p := approvedRecursivePolicy(t, f, root, 4, 2)
	first := f.file("downloads/one/first.txt")
	second := f.file("downloads/one/two/second.txt")
	third := f.file("downloads/one/two/three/third.txt")
	fourth := f.file("downloads/one/two/three/fourth.txt")
	if err := f.svc.RegisterWatchChild(p, first); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RegisterWatchChild(p, second); err != nil {
		t.Fatal(err)
	}
	requireRecursiveRefusal(t, f.svc.RegisterWatchChild(p, third), core.WatchCapReachedReason)
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, []string{first, second, third, fourth}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if prepared.CapTruncated != 2 {
		t.Fatalf("prepare cap truncation = %+v", prepared)
	}
	if err := os.WriteFile(first, []byte("changed"), 0o600); err != nil {
		t.Fatal(err)
	}
	prepared, err = f.svc.PrepareWatchBatch(t.Context(), p, []string{first, third}, nil)
	if err != nil || prepared.CapTruncated != 1 || len(prepared.Ops) != 1 || prepared.Ops[0].Kind != core.WatchOpRefresh {
		t.Fatalf("prepare existing refresh = %+v, %v", prepared, err)
	}
	committed, err := f.svc.RegisterWatchBatch(p, prepared.Ops, nil)
	if err != nil || committed.Refreshed != 1 || committed.CapTruncated != 0 {
		t.Fatalf("commit refresh = %+v, %v", committed, err)
	}
	withdraw, ok, err := f.svc.PrepareWithdrawOp(p, second, "test withdrawal")
	if err != nil || !ok {
		t.Fatalf("prepare withdraw = %+v %v", ok, err)
	}
	add := recursiveAddOp(t, f, fourth)
	committed, err = f.svc.RegisterWatchBatch(p, []core.WatchBatchOp{withdraw, add}, nil)
	if err != nil || committed.Withdrawn != 1 || committed.Added != 1 {
		t.Fatalf("withdraw then add = %+v, %v", committed, err)
	}
	f.svc.FS = closedWatchFS{FS: f.svc.FS}
	f.clock = f.clock.Add(2 * time.Hour)
	if _, err := f.svc.Sweep(false); err != nil {
		t.Fatal(err)
	}
	if len(f.items()) > 0 {
		// POSIX watch files require a post-expiry quiet window before burial.
		f.clock = f.clock.Add(15 * time.Minute)
		if _, err := f.svc.Sweep(false); err != nil {
			t.Fatal(err)
		}
	}
	if err := f.svc.RegisterWatchChild(p, third); err != nil {
		t.Fatalf("new item after expiry: %v", err)
	}
}

func TestRecursiveScopeDirectCommitCap(t *testing.T) {
	f, root, _ := recursiveScopeFixture(t)
	p := approvedRecursivePolicy(t, f, root, 4, 1)
	first := f.file("downloads/one/first.txt")
	second := f.file("downloads/one/second.txt")
	if err := f.svc.RegisterWatchChild(p, first); err != nil {
		t.Fatal(err)
	}
	add := recursiveAddOp(t, f, second)
	res, err := f.svc.RegisterWatchBatch(p, []core.WatchBatchOp{add}, nil)
	if err != nil || res.Added != 0 || res.CapTruncated != 1 {
		t.Fatalf("direct commit cap = %+v, %v", res, err)
	}
}

func TestRecursiveScopeSwitchPrunesDirectoriesAndDeepFiles(t *testing.T) {
	f, root, _ := recursiveScopeFixture(t)
	if _, err := f.svc.SetWatchApproved(root, "1h", core.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	f.file("downloads/dir/file.txt")
	if err := f.svc.RegisterWatchChild(mustWatchPolicy(t, f, root), filepath.Join(root, "dir")); err != nil {
		t.Fatal(err)
	}
	scope := core.WatchScopeConfig{Scope: core.WatchScopeRecursive}
	if _, err := f.svc.SetWatchApprovedWithConfig(root, "1h", core.WatchFirstSeen, nil, &scope); err != nil {
		t.Fatal(err)
	}
	if got := f.items(); len(got) != 0 {
		t.Fatalf("recursive switch retained directories: %+v", got)
	}
	top := mustWatchPolicy(t, f, root)
	deep := f.file("downloads/a/b/c/deep.txt")
	if err := f.svc.RegisterWatchChild(top, deep); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SetWatchApprovedWithConfig(root, "1h", core.WatchFirstSeen, nil, &core.WatchScopeConfig{Scope: core.WatchScopeTopLevel}); err != nil {
		t.Fatal(err)
	}
	if got := f.items(); len(got) != 0 {
		t.Fatalf("top-level switch retained nested files: %+v", got)
	}
}

func TestRecursiveScopeSweepChecksRulesBeforeBurial(t *testing.T) {
	f, root, _ := recursiveScopeFixture(t)
	p := approvedRecursivePolicy(t, f, root, 4, 20)
	path := f.file("downloads/nested/file.txt")
	if err := f.svc.RegisterWatchChild(p, path); err != nil {
		t.Fatal(err)
	}
	deep := f.file("downloads/a/b/deep.txt")
	filters := core.WatchFilters{IgnoreDirs: []string{"a/b/c"}}
	approved, err := f.svc.SetWatchApprovedWithConfig(root, "1h", core.WatchFirstSeen, &filters, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RegisterWatchChild(approved, deep); err != nil {
		t.Fatal(err)
	}
	filters = core.WatchFilters{IgnoreDirs: []string{"nested"}}
	approved, err = f.svc.SetWatchApprovedWithConfig(root, "1h", core.WatchFirstSeen, &filters, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := f.items(); len(got) != 1 || got[0].Path != deep {
		t.Fatalf("filter change pruned wrong item: %+v", got)
	}
	requireRecursiveRefusal(t, f.svc.RegisterWatchChild(approved, path), "protected by folder policy ignore-dir")
	f.clock = f.clock.Add(2 * time.Hour)
	f.sweepAt(0)
	if !exists(path) {
		t.Fatal("ignored file was buried")
	}
}

func TestRecursiveScopeUpdateOptionsScopeReapply(t *testing.T) {
	f, root, _ := recursiveScopeFixture(t)
	top, err := f.svc.SetWatchApproved(root, "1h", core.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	file := f.file("downloads/dir/file.txt")
	if err := f.svc.RegisterWatchChild(top, filepath.Join(root, "dir")); err != nil {
		t.Fatal(err)
	}
	scope := core.WatchScopeConfig{Scope: core.WatchScopeRecursive, MaxDepth: 2, MaxItems: 20}
	out, res, err := f.svc.UpdateWatchWithOptions(top.ID, core.WatchUpdateOptions{
		Lifespan: "1h", Age: core.WatchFirstSeen, Scope: &scope,
		ExplicitConfirm: true, ApplyToExisting: true,
	})
	if err != nil || out.Consent != core.ConsentApproved || res.RecalculatedCount != 0 {
		t.Fatalf("recursive update = %+v %+v %v", out, res, err)
	}
	if items := f.items(); len(items) != 0 {
		t.Fatalf("scope update retained directory: %+v", items)
	}
	if err := f.svc.RegisterWatchChild(out, file); err != nil {
		t.Fatalf("register after recursive update: %v", err)
	}
}

func TestRecursiveScopeApprovedNilPreservesScope(t *testing.T) {
	f, root, _ := recursiveScopeFixture(t)
	p := approvedRecursivePolicy(t, f, root, 3, 20)
	out, err := f.svc.SetWatchApprovedWithConfig(root, "2h", core.WatchFirstSeen, nil, nil)
	if err != nil || !out.IsRecursive() || out.MaxDepth != 3 || out.MaxItems != 20 {
		t.Fatalf("nil scope did not preserve recursive config: %+v %v", out, err)
	}
	if out.ID != p.ID {
		t.Fatalf("policy ID changed: %d -> %d", p.ID, out.ID)
	}
}

func TestRecursiveScopeReapplyDepthExclusion(t *testing.T) {
	f, root, _ := recursiveScopeFixture(t)
	p := approvedRecursivePolicy(t, f, root, 4, 20)
	file := f.file("downloads/a/b/file.txt")
	if err := f.svc.RegisterWatchChild(p, file); err != nil {
		t.Fatal(err)
	}
	scope := core.WatchScopeConfig{Scope: core.WatchScopeRecursive, MaxDepth: 2, MaxItems: 20}
	out, res, err := f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{
		Lifespan: "1h", Age: core.WatchFirstSeen, Scope: &scope, ApplyToExisting: true,
	})
	if err != nil || !out.IsRecursive() || res.RecalculatedCount != 0 {
		t.Fatalf("depth tighten = %+v %+v %v", out, res, err)
	}
	if items := f.items(); len(items) != 0 {
		t.Fatalf("out-of-depth item was recalculated: %+v", items)
	}
}

func TestRecursiveScopeBatchDepthDirectoryAndGitRefusals(t *testing.T) {
	f, root, _ := recursiveScopeFixture(t)
	p := approvedRecursivePolicy(t, f, root, 2, 20)
	accepted := f.file("downloads/a/accepted.txt")
	deep := f.file("downloads/a/b/deep.txt")
	gitFile := f.file("downloads/repo/.git")
	if err := os.WriteFile(gitFile, []byte("gitdir: ../metadata\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitChild := f.file("downloads/repo/child.txt")
	targets := []string{accepted, filepath.Join(root, "a"), deep, gitChild}
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, targets, nil)
	if err != nil {
		t.Fatal(err)
	}
	if prepared.CapTruncated != 0 || len(prepared.Errors) != 3 {
		t.Fatalf("recursive prepare = %+v", prepared)
	}
	res, err := f.svc.RegisterWatchBatch(p, prepared.Ops, nil)
	if err != nil || res.Added != 1 {
		t.Fatalf("recursive batch = %+v %v", res, err)
	}
}

func TestRecursiveScopeCapAllowsWithdrawBeforeAdd(t *testing.T) {
	f, root, _ := recursiveScopeFixture(t)
	p := approvedRecursivePolicy(t, f, root, 4, 1)
	first := f.file("downloads/a/first.txt")
	second := f.file("downloads/a/second.txt")
	if err := f.svc.RegisterWatchChild(p, first); err != nil {
		t.Fatal(err)
	}
	withdraw, ok, err := f.svc.PrepareWithdrawOp(p, first, "release cap")
	if err != nil || !ok {
		t.Fatalf("withdraw = %+v %v", ok, err)
	}
	res, err := f.svc.RegisterWatchBatch(p, []core.WatchBatchOp{withdraw, recursiveAddOp(t, f, second)}, nil)
	if err != nil || res.Added != 1 || res.Withdrawn != 1 || res.CapTruncated != 0 {
		t.Fatalf("withdraw/add = %+v %v", res, err)
	}
}

func TestRecursiveScopeNestedInsideAncestorAndColdStartBatchCap(t *testing.T) {
	f, root, _ := recursiveScopeFixture(t)
	outer, err := f.svc.SetWatchApproved(root, "7d", core.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	innerDir := filepath.Join(root, "inner")
	if err := os.MkdirAll(innerDir, 0o700); err != nil {
		t.Fatal(err)
	}
	innerScope := core.WatchScopeConfig{Scope: core.WatchScopeRecursive, MaxDepth: 4, MaxItems: 2}
	inner, err := f.svc.SetWatchApprovedWithConfig(innerDir, "1h", core.WatchFirstSeen, nil, &innerScope)
	if err != nil {
		t.Fatal(err)
	}
	var targets []string
	for i := range 5 {
		targets = append(targets, f.file(fmt.Sprintf("downloads/inner/sub/f%d.txt", i)))
	}
	prepared, err := f.svc.PrepareWatchBatch(t.Context(), inner, targets, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(prepared.Ops) != 2 || prepared.CapTruncated != 3 {
		t.Fatalf("cold-start batch cap under ancestor policy #%d: ops=%d capTruncated=%d errors=%+v", outer.ID, len(prepared.Ops), prepared.CapTruncated, prepared.Errors)
	}
	committed, err := f.svc.RegisterWatchBatch(inner, prepared.Ops, nil)
	if err != nil || committed.Added != 2 || committed.ActiveCount != 2 {
		t.Fatalf("commit cold-start capped batch: %+v %v", committed, err)
	}
}

func requireRecursiveRefusal(t *testing.T, err error, reason string) {
	t.Helper()
	if err == nil {
		t.Fatal("expected refusal")
	}
	var refused *core.RefusedError
	if !errors.As(err, &refused) {
		t.Fatalf("expected RefusedError, got %v", err)
	}
	if reason != "" && !strings.Contains(refused.Reason, reason) {
		t.Fatalf("refusal = %q; want %q", refused.Reason, reason)
	}
}

func mustWatchPolicy(t *testing.T, f *fixture, root string) core.WatchPolicy {
	t.Helper()
	policies, err := f.svc.Watches()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range policies {
		if samePath(p.Path, root) {
			return p
		}
	}
	t.Fatalf("missing policy for %s", root)
	return core.WatchPolicy{}
}

func recursiveAddOp(t *testing.T, f *fixture, path string) core.WatchBatchOp {
	t.Helper()
	id, err := f.svc.FS.Identify(path)
	if err != nil {
		t.Fatal(err)
	}
	snap, release, err := f.svc.FS.ObserveWatch(path, false)
	if err != nil {
		t.Fatal(err)
	}
	release()
	rel, err := filepath.Rel(filepath.Join(f.dir, "downloads"), path)
	if err != nil {
		t.Fatal(err)
	}
	return core.WatchBatchOp{Kind: core.WatchOpAdd, Path: path, RealPath: path, RelPath: filepath.ToSlash(rel), Identity: id, Snapshot: snap}
}

type closedWatchFS struct {
	core.FS
}

func (closedWatchFS) CheckWatchClosed(string, core.Identity, bool) error { return nil }

type locateFaultFS struct {
	core.FS
	locateErr error
	calls     int
}

func (l *locateFaultFS) Locate(id core.Identity) (string, error) {
	l.calls++
	if l.locateErr != nil {
		return "", l.locateErr
	}
	return l.FS.Locate(id)
}

func (*locateFaultFS) CheckWatchClosed(string, core.Identity, bool) error { return nil }

func TestRecursiveScopeLocateUnsupportedAndOfflineVolumeFallback(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{name: "posix-unsupported", err: fmt.Errorf("locating a moved inode is unavailable: %w", core.ErrUnsupported)},
		{name: "windows-offline-volume", err: fmt.Errorf("volume Z:\\ is not available: %w", os.ErrNotExist)},
		{name: "windows-volume-mismatch", err: fmt.Errorf("volume Z:\\ is not the one the item was on")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.svc.Owner = func(string) (string, bool, error) { return "", false, nil }
			root := filepath.Join(f.dir, "downloads")
			other := filepath.Join(f.dir, "archive")
			nested := filepath.Join(root, "nested")
			excluded := filepath.Join(root, "excluded")
			for _, d := range []string{root, other, nested, excluded} {
				if err := os.MkdirAll(d, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			p := approvedRecursivePolicy(t, f, root, 4, 20)
			if _, err := f.svc.SetWatchApproved(other, "7d", core.WatchFirstSeen); err != nil {
				t.Fatal(err)
			}
			nestedPolicy, err := f.svc.SetWatchApproved(nested, "7d", core.WatchFirstSeen)
			if err != nil {
				t.Fatal(err)
			}
			excludedPolicy, err := f.svc.SetWatchApproved(excluded, "7d", core.WatchFirstSeen)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.svc.RemoveWatchID(excludedPolicy.ID); err != nil {
				t.Fatal(err)
			}
			// Add a synthetic policy on an offline drive with a different volume serial.
			if err := f.svc.Store.Update(func(st *core.State) error {
				st.Watches = append(st.Watches, core.WatchPolicy{
					ID:       999,
					Path:     filepath.Join(f.dir, "offline-drive"),
					Lifespan: "7d",
					Age:      core.WatchFirstSeen,
					Consent:  core.ConsentApproved,
					Identity: core.Identity{Volume: `Z:\`, Serial: p.Identity.Serial + 777, FileID: "00000000000000000000000000000099"},
				})
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			// Remove sibling and excluded directories so Identify misses and Locate is invoked.
			if err := os.Remove(other); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(excluded); err != nil {
				t.Fatal(err)
			}
			p = mustWatchPolicy(t, f, root)

			faultFS := &locateFaultFS{FS: f.svc.FS, locateErr: tc.err}
			f.svc.FS = faultFS

			legal := f.file("downloads/sub/legal.txt")
			batchFile := f.file("downloads/sub/batch.txt")
			nestedFile := f.file("downloads/nested/keep.txt")

			if err := f.svc.RegisterWatchChild(p, legal); err != nil {
				t.Fatalf("RegisterWatchChild failed under %s: %v", tc.name, err)
			}
			requireRecursiveRefusal(t, f.svc.RegisterWatchChild(p, nestedFile), fmt.Sprintf("managed by nested folder policy #%d", nestedPolicy.ID))

			prepared, err := f.svc.PrepareWatchBatch(t.Context(), p, []string{batchFile, nestedFile}, nil)
			if err != nil || len(prepared.Ops) != 1 || prepared.Ops[0].Path != batchFile {
				t.Fatalf("PrepareWatchBatch under %s: prepared=%+v err=%v", tc.name, prepared, err)
			}
			committed, err := f.svc.RegisterWatchBatch(p, prepared.Ops, nil)
			if err != nil || committed.Added != 1 {
				t.Fatalf("RegisterWatchBatch under %s: committed=%+v err=%v", tc.name, committed, err)
			}

			// Reapply must also succeed without aborting on Locate fallback.
			if _, _, err := f.svc.UpdateWatchWithOptions(p.ID, core.WatchUpdateOptions{
				Lifespan: "2h", Age: core.WatchFirstSeen, ApplyToExisting: true,
			}); err != nil {
				t.Fatalf("UpdateWatchWithOptions reapply under %s: %v", tc.name, err)
			}
			if faultFS.calls == 0 {
				t.Fatalf("expected Locate to be exercised in %s", tc.name)
			}

			// Sweep must verify watch scope and bury expired items cleanly even when Locate returns fallback errors.
			// Restore Locate only for the items themselves (LocateKnown handles ErrUnsupported, while Windows offline-volume
			// errors are only for other volumes).
			if errors.Is(tc.err, core.ErrUnsupported) {
				f.clock = f.clock.Add(3 * time.Hour)
				outcomes, err := f.svc.Sweep(false)
				if err != nil {
					t.Fatalf("Sweep under %s: %v", tc.name, err)
				}
				if len(f.items()) > 0 {
					// POSIX watch files start their quiet window on the first expired sweep.
					f.clock = f.clock.Add(15 * time.Minute)
					outcomes, err = f.svc.Sweep(false)
					if err != nil {
						t.Fatalf("second Sweep under %s: %v", tc.name, err)
					}
				}
				buried := 0
				for _, o := range outcomes {
					if o.Action == core.ActionBuried {
						buried++
					}
				}
				if buried != 2 {
					t.Fatalf("expected 2 buried items under %s, got outcomes=%+v", tc.name, outcomes)
				}
			}
		})
	}
}

func TestRecursiveScopeUpdateOptionsNormalizesMixedCaseScope(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	root := filepath.Join(f.dir, "downloads")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	top, err := f.svc.SetWatchApproved(root, "1h", core.WatchFirstSeen)
	if err != nil {
		t.Fatal(err)
	}
	mixed := core.WatchScopeConfig{Scope: " Recursive ", MaxDepth: 4, MaxItems: 50}
	out, _, err := f.svc.UpdateWatchWithOptions(top.ID, core.WatchUpdateOptions{
		Lifespan: "1h", Age: core.WatchFirstSeen, Scope: &mixed, ExplicitConfirm: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !out.IsRecursive() || out.Scope != core.WatchScopeRecursive || out.MaxDepth != 4 || out.MaxItems != 50 {
		t.Fatalf("mixed-case scope silently degraded: %+v", out)
	}
	persisted := mustWatchPolicy(t, f, root)
	if !persisted.IsRecursive() || persisted.MaxDepth != 4 || persisted.MaxItems != 50 {
		t.Fatalf("persisted scope degraded: %+v", persisted)
	}
	revBefore := persisted.Rev
	sameMixed := core.WatchScopeConfig{Scope: "RECURSIVE", MaxDepth: 4, MaxItems: 50}
	again, _, err := f.svc.UpdateWatchWithOptions(top.ID, core.WatchUpdateOptions{
		Lifespan: "1h", Age: core.WatchFirstSeen, Scope: &sameMixed, ExplicitConfirm: true,
	})
	if err != nil || again.Rev != revBefore || !again.IsRecursive() {
		t.Fatalf("normalized equivalent scope caused unexpected change/degradation: beforeRev=%d after=%+v err=%v", revBefore, again, err)
	}
}

func TestRecursiveScopePolicyChangePrunesNestedPolicyItems(t *testing.T) {
	f := newFixture(t)
	f.svc.Owner = func(string) (string, bool, error) { return "", false, nil }
	root := filepath.Join(f.dir, "downloads")
	nestedDir := filepath.Join(root, "nested")
	if err := os.MkdirAll(nestedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	outer := approvedRecursivePolicy(t, f, root, 4, 20)
	keepFile := f.file("downloads/keep.txt")
	nestedFile := f.file("downloads/nested/child.txt")
	if err := f.svc.RegisterWatchChild(outer, keepFile); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RegisterWatchChild(outer, nestedFile); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.SetWatchApproved(nestedDir, "7d", core.WatchFirstSeen); err != nil {
		t.Fatal(err)
	}
	// Trigger outer policy change pruning (tighten IgnoreDirs on an unrelated folder).
	filters := core.WatchFilters{IgnoreDirs: []string{"other"}}
	if _, _, err := f.svc.UpdateWatchWithOptions(outer.ID, core.WatchUpdateOptions{
		Lifespan: "1h", Age: core.WatchFirstSeen, Filters: &filters, ExplicitConfirm: true,
	}); err != nil {
		t.Fatal(err)
	}
	items := f.items()
	if len(items) != 1 || items[0].Path != keepFile {
		t.Fatalf("policy change did not prune item owned by nested policy: %+v", items)
	}
}
