package lifecycle_test

import (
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
	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/testenv"
	"github.com/woodfishhhh/obituary/internal/watch"
)

func expiredWatchProposal(t *testing.T, f *fixture) core.Proposal {
	t.Helper()
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 || st.Proposals[0].Kind != "watch-burial" {
		t.Fatalf("expired directory did not produce one burial proposal: %+v %v", st.Proposals, err)
	}
	return st.Proposals[0]
}

func approveWatchDirectoryAt(t *testing.T, f *fixture, after time.Duration) []core.Outcome {
	t.Helper()
	f.sweepAt(after)
	p := expiredWatchProposal(t, f)
	p, release, err := f.svc.ClaimProposal(fmt.Sprint(p.ID))
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	out, err := f.svc.ApproveWatchBurial(p)
	if err != nil {
		t.Fatal(err)
	}
	return []core.Outcome{out}
}

func TestWatchAggregatedBurialProposalAndPartialApproval(t *testing.T) {
	testenv.WindowsOnly(t, "directory watch burial requires Windows writer exclusion")
	f, _, policy := watchFixture(t, "safe/old.txt", core.WatchFirstSeen)
	f.file("downloads/blocked/new.txt")
	if _, err := f.svc.UpdateWatchFilters(policy.ID, core.WatchFilters{IgnoreDirs: []string{"deps"}}); err != nil {
		t.Fatal(err)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	f.sweepAt(2 * time.Hour)
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 || len(st.Proposals[0].WatchBurial.Entries) != 2 || st.Version != 20 {
		t.Fatalf("expected one v20 two-entry proposal: %+v %v", st.Proposals, err)
	}
	p := st.Proposals[0]
	before := f.svc.Store.ModTime()
	f.sweepAt(0)
	if !f.svc.Store.ModTime().Equal(before) {
		t.Fatal("pending aggregate proposal must stay idle")
	}
	blocked := filepath.Join(f.dir, "downloads", "blocked", "deps")
	if err := os.MkdirAll(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
	protected := filepath.Join(blocked, "keep.txt")
	if err := os.WriteFile(protected, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	rows, err := (&auto.Engine{Svc: f.svc}).ApproveReviewed([]string{fmt.Sprint(p.ID)}, []string{core.ProposalFingerprint(p)})
	if err != nil || len(rows) != 1 || len(rows[0].Results) != 2 {
		st, _ := f.svc.Store.Read()
		t.Fatalf("aggregate approval: %+v %v state=%+v", rows, err, st)
	}
	st, err = f.svc.Store.Read()
	if err != nil || len(st.Burials) != 1 || !exists(protected) {
		t.Fatalf("partial approval must preserve blocked object: %+v %v", st, err)
	}
	if len(st.Proposals) != 0 || len(st.Items) != 0 || !exists(blocked) || !exists(filepath.Join(f.dir, "downloads", "blocked", "new.txt")) {
		t.Fatalf("partial approval must preserve the refused item: rows=%+v items=%+v proposals=%+v", rows[0].Results, st.Items, st.Proposals)
	}
	buried, failed := 0, 0
	for _, row := range rows[0].Results {
		if row.Action == core.ActionBuried {
			buried++
		}
		if row.Error != "" {
			failed++
		}
	}
	if buried != 1 || failed != 1 {
		t.Fatalf("missing precise partial result: %+v", rows[0].Results)
	}
}

func TestWatchAggregatedBurialDropAndReject(t *testing.T) {
	f, _, _ := watchFixture(t, "a/old.txt", core.WatchFirstSeen)
	f.file("downloads/b/new.txt")
	f.file("downloads/c/new.txt")
	f.svc.WatchFileProposals = true
	f.svc.Mode = core.ModeGraveyard
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	f.sweepAt(2 * time.Hour)
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 || len(st.Proposals[0].WatchBurial.Entries) != 3 {
		t.Fatalf("aggregate setup: %+v %v", st.Proposals, err)
	}
	old := st.Proposals[0]
	oldEntries := append([]ledger.WatchBurialEntry(nil), old.WatchBurial.Entries...)
	first := oldEntries[0].Path
	if !exists(first) || len(f.items()) != 3 {
		t.Fatalf("setup entries missing: first=%s items=%+v", first, f.items())
	}
	rowsExtend, err := f.svc.Extend([]string{fmt.Sprint(oldEntries[0].ItemID)}, time.Hour)
	if err != nil || core.Failed(rowsExtend) {
		t.Fatalf("extend: %+v %v", rowsExtend, err)
	}
	st, err = f.svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if rowsExtend[0].Item == nil || rowsExtend[0].Item.ID != oldEntries[0].ItemID {
		t.Fatalf("extended wrong item: entry=%+v result=%+v", old.WatchBurial.Entries[0], rowsExtend[0])
	}
	p := st.Proposals[0]
	entries := p.WatchBurial.NormalizedEntries(p)
	if len(entries) != 2 || p.CandidateSeq < old.CandidateSeq || core.ProposalFingerprint(p) == core.ProposalFingerprint(old) {
		t.Fatalf("drop must remove one entry and invalidate fingerprint: before=%s after=%s extended=%+v oldEntries=%+v newEntries=%+v", core.ProposalFingerprint(old), core.ProposalFingerprint(p), rowsExtend, oldEntries, entries)
	}
	rows, err := f.svc.Reject([]string{fmt.Sprint(p.ID)})
	if err != nil || len(rows) != 1 || rows[0].Error != "" {
		t.Fatalf("reject: %+v %v", rows, err)
	}
	st, err = f.svc.Store.Read()
	if err != nil || len(st.Proposals) != 0 || len(st.Items) != 1 || len(st.WatchExemptions) != 2 || st.Version != 20 {
		t.Fatalf("reject must atomically exempt every aggregate entry: %+v %v", st, err)
	}
}

func TestWatchPendingBurialIsIdle(t *testing.T) {
	f, path, _ := watchFixture(t, "tree/file.zip", core.WatchFirstSeen)
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	f.sweepAt(2 * time.Hour)
	before := f.svc.Store.ModTime()
	notifications := 0
	f.svc.AfterChange = func(*core.Service) { notifications++ }
	commits := 0
	for deadline := time.Now().Add(200 * time.Millisecond); time.Now().Before(deadline); {
		f.sweepAt(0)
		if !f.svc.Store.ModTime().Equal(before) {
			commits++
			before = f.svc.Store.ModTime()
		}
	}
	st, err := f.svc.Store.Read()
	_, due := st.NextDue()
	if err != nil || commits != 0 || notifications != 0 || due || !exists(path) || len(st.Burials) != 0 {
		t.Fatalf("pending review must stay idle and preserve content: commits=%d notifications=%d due=%v err=%v", commits, notifications, due, err)
	}
}

func TestWatchAggregateConvergesAndCapWaitsForNextRound(t *testing.T) {
	f, _, _ := watchFixture(t, "a/old.txt", core.WatchFirstSeen)
	for i := range 202 {
		name := fmt.Sprintf("d%03d/new.txt", i)
		if i == 0 {
			name = "a/old.txt"
		}
		f.file("downloads/" + name)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	f.sweepAt(2 * time.Hour)
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 || len(st.Proposals[0].WatchBurial.Entries) != ledger.MaxWatchBurialProposalEntries {
		t.Fatalf("aggregate cap: proposals=%+v err=%v", st.Proposals, err)
	}
	p := st.Proposals[0]
	var paths []string
	for _, it := range st.Items {
		if !p.WatchBurial.MatchesItem(it) {
			paths = append(paths, filepath.Join(it.Path, "new.txt"))
		}
	}
	if len(paths) == 0 {
		t.Fatal("overflow entries must remain active")
	}
	remaining := p.WatchBurial.NormalizedEntries(p)
	for len(remaining) > 1 {
		rows, err := f.svc.Extend([]string{fmt.Sprint(remaining[0].ItemID)}, time.Hour)
		if err != nil || core.Failed(rows) {
			t.Fatalf("drop: %+v %v", rows, err)
		}
		st, err = f.svc.Store.Read()
		if err != nil {
			t.Fatal(err)
		}
		next := st.Proposals[0]
		remaining = next.WatchBurial.NormalizedEntries(next)
	}
	next := st.Proposals[0]
	if len(next.WatchBurial.Entries) != 0 || next.WatchBurial.ItemID == 0 {
		t.Fatalf("last retained entry must converge to legacy form: %+v", next)
	}
	if _, err := f.svc.Extend([]string{fmt.Sprint(remaining[0].ItemID)}, time.Hour); err != nil {
		t.Fatal(err)
	}
	st, err = f.svc.Store.Read()
	if err != nil || len(st.Proposals) != 0 {
		t.Fatalf("last drop must remove the card: %+v %v", st.Proposals, err)
	}
}

func TestWatchDirectoryRequiresBurialApproval(t *testing.T) {
	f, path, _ := watchFixture(t, "tree/file.zip", core.WatchFirstSeen)
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	out := f.sweepAt(2 * time.Hour)
	if !exists(path) || len(f.burials()) != 0 || len(out) > 1 || len(out) == 1 && out[0].Action != "proposed" {
		st, readErr := f.svc.Store.Read()
		t.Fatalf("unapproved directory moved: outcomes=%+v items=%+v proposals=%+v readErr=%v", out, st.Items, st.Proposals, readErr)
	}
	p := expiredWatchProposal(t, f)
	f.sweepAt(time.Hour)
	if next := expiredWatchProposal(t, f); core.ProposalFingerprint(next) != core.ProposalFingerprint(p) {
		t.Fatal("unchanged directory proposal lost its review")
	}
	rows, err := (&auto.Engine{Svc: f.svc}).Approve([]string{fmt.Sprint(p.ID)})
	if runtime.GOOS != "windows" {
		if err != nil || len(rows) != 1 || rows[0].Error == "" || !exists(path) || len(f.items()) != 1 || len(f.burials()) != 0 {
			t.Fatalf("approval cannot supply unsupported writer exclusion: %+v %v", rows, err)
		}
		return
	}
	if err != nil || len(rows) != 1 || rows[0].Error != "" || exists(path) || len(f.burials()) != 1 {
		t.Fatalf("approved directory was not buried: %+v %v", rows, err)
	}
}

func TestWatchDirectoryRejectionSparesOnlyChild(t *testing.T) {
	f, path, policy := watchFixture(t, "tree/file.zip", core.WatchFirstSeen)
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	f.sweepAt(2 * time.Hour)
	p := expiredWatchProposal(t, f)
	rows, err := f.svc.Reject([]string{fmt.Sprint(p.ID)})
	if err != nil || rows[0].Error != "" {
		t.Fatalf("reject: %+v %v", rows, err)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Items) != 0 || st.Watches[0].Consent != core.ConsentApproved || len(st.WatchExemptions) != 1 || st.WatchExemptions[0].WatchID != policy.ID || !exists(path) {
		t.Fatalf("directory rejection failed to spare only this child: %+v %v", st, err)
	}
	e := st.WatchExemptions[0]
	if e.Reason != "rejected" || e.Path != filepath.Dir(path) || !e.KeptAt.Equal(f.clock) {
		t.Fatalf("rejection details: %+v", e)
	}
	f.file("downloads/other.txt")
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	if len(f.items()) != 1 {
		t.Fatal("rejection disabled remaining folder policy")
	}
}

func TestWatchNestedExplicitKeepAppearsInProposal(t *testing.T) {
	for _, restore := range []bool{false, true} {
		t.Run(fmt.Sprint(restore), func(t *testing.T) {
			f, path, _ := watchFixture(t, "tree/a/b/keep.txt", core.WatchFirstSeen)
			if err := watch.Reconcile(f.svc); err != nil {
				t.Fatal(err)
			}
			f.add(path, time.Hour)
			if restore {
				rows, err := f.svc.Bury([]string{path}, false, "")
				if err != nil || core.GraveFailed(rows) {
					t.Fatalf("bury: %+v %v", rows, err)
				}
				res, err := f.svc.Resurrect([]string{fmt.Sprint(rows[0].Burial.ID)})
				if err != nil || core.GraveFailed(res) {
					t.Fatalf("restore: %+v %v", res, err)
				}
			} else {
				spareWatchFixture(t, f, path, false)
			}
			st, err := f.svc.Store.Read()
			if err != nil || len(st.WatchExemptions) != 1 {
				t.Fatalf("nested keep did not receive policy exemption: %+v %v", st.WatchExemptions, err)
			}
			f.sweepAt(2 * time.Hour)
			p := expiredWatchProposal(t, f)
			if !exists(path) || !strings.Contains(p.Candidates[0].Rule, filepath.Base(path)) {
				t.Fatalf("nested keep absent from burial warning: %+v", p)
			}
		})
	}
}

func TestWatchBurialApprovalRechecksChanges(t *testing.T) {
	for _, change := range []string{"tracked", "moved", "extended", "kept"} {
		t.Run(change, func(t *testing.T) {
			f, path, _ := watchFixture(t, "tree/file.zip", core.WatchFirstSeen)
			if err := watch.Reconcile(f.svc); err != nil {
				t.Fatal(err)
			}
			f.sweepAt(2 * time.Hour)
			p := expiredWatchProposal(t, f)
			switch change {
			case "tracked":
				if out, err := exec.Command("git", "-C", f.dir, "add", "--", "downloads/tree/file.zip").CombinedOutput(); err != nil {
					t.Fatalf("git: %s %v", out, err)
				}
			case "moved":
				dest := filepath.Join(f.dir, "outside")
				if err := os.Rename(filepath.Dir(path), dest); err != nil {
					t.Fatal(err)
				}
				path = filepath.Join(dest, "file.zip")
			case "extended":
				if rows, err := f.svc.Extend([]string{filepath.Dir(path)}, time.Hour); err != nil || core.Failed(rows) {
					t.Fatalf("extend: %+v %v", rows, err)
				}
			case "kept":
				f.add(path, time.Hour)
				spareWatchFixture(t, f, path, false)
			}
			rows, err := (&auto.Engine{Svc: f.svc}).ApproveReviewed([]string{fmt.Sprint(p.ID)}, []string{core.ProposalFingerprint(p)})
			failedResult := len(rows) == 1 && (rows[0].Error != "" || len(rows[0].Results) == 1 && rows[0].Results[0].Error != "")
			if err == nil && !failedResult || !exists(path) || len(f.burials()) != 0 {
				t.Fatalf("changed burial approval moved content: %+v %v", rows, err)
			}
		})
	}
}

func TestWatchBurialProposalWithdrawnByLifespanEdit(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		t.Run(fmt.Sprint(cancel), func(t *testing.T) {
			f, path, _ := watchFixture(t, "tree/file.zip", core.WatchFirstSeen)
			if err := watch.Reconcile(f.svc); err != nil {
				t.Fatal(err)
			}
			f.sweepAt(2 * time.Hour)
			if cancel {
				spareWatchFixture(t, f, filepath.Dir(path), false)
			} else {
				if _, err := f.svc.Extend([]string{filepath.Dir(path)}, time.Hour); err != nil {
					t.Fatal(err)
				}
			}
			st, err := f.svc.Store.Read()
			if err != nil || len(st.Proposals) != 0 || !exists(path) {
				t.Fatalf("obsolete burial proposal survived lifespan edit: %+v %v", st.Proposals, err)
			}
		})
	}
}

func TestWatchFileExpiryProposal(t *testing.T) {
	f, path, _ := watchFixture(t, "file.zip", core.WatchFirstSeen)
	f.svc.WatchFileProposals = true
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatal(err)
	}
	var open bool
	f.svc.FS = watchFileProbeFS{f.svc.FS, func(core.Identity) error {
		if open {
			return fmt.Errorf("file is open")
		}
		return nil
	}}
	out := f.sweepAt(2 * time.Hour)
	if runtime.GOOS == "windows" {
		if len(out) != 1 || out[0].Action != core.ActionBuried || exists(path) {
			t.Fatalf("Windows exclusive handle should still bury: %+v", out)
		}
		return
	}
	if len(out) != 1 || out[0].Action != core.ActionProposed || !exists(path) {
		t.Fatalf("file moved without approval: %+v", out)
	}
	p := expiredWatchProposal(t, f)
	if out := f.sweepAt(time.Hour); len(out) != 0 {
		t.Fatalf("pending decision swept again: %+v", out)
	}
	engine := &auto.Engine{Svc: f.svc}
	open = true
	rows, err := engine.Approve([]string{fmt.Sprint(p.ID)})
	if err != nil || len(rows) != 1 || !strings.Contains(rows[0].Error, "file is open") || !exists(path) || len(f.burials()) != 0 {
		t.Fatalf("open file approval: %+v %v", rows, err)
	}
	open = false
	rows, err = engine.Approve([]string{fmt.Sprint(p.ID)})
	if err != nil || len(rows) != 1 || rows[0].Error != "" || exists(path) || len(f.burials()) != 1 {
		t.Fatalf("approved file not buried: %+v %v", rows, err)
	}
}

func TestWatchBurialProposalReportsNestedIgnoredExtFiles(t *testing.T) {
	f, _, policy := watchFixture(t, "2026-10/contract.pdf", core.WatchFirstSeen)
	f.file("downloads/2026-10/INVOICE.PDF")
	f.file("downloads/2026-10/cache.tmp")
	if _, err := f.svc.UpdateWatchFilters(policy.ID, core.WatchFilters{
		IgnoreExts: []string{".pdf"},
	}); err != nil {
		t.Fatalf("UpdateWatchFilters: %v", err)
	}
	if err := watch.Reconcile(f.svc); err != nil {
		t.Fatalf("Reconcile: %v", err)
	}
	out := f.sweepAt(2 * time.Hour)
	if len(out) > 1 || len(out) == 1 && out[0].Action != core.ActionProposed {
		t.Fatalf("expected directory burial proposal, got %+v", out)
	}
	p := expiredWatchProposal(t, f)
	if p.WatchBurial == nil || p.WatchBurial.Files != 3 || p.WatchBurial.IgnoredExtFiles != 2 {
		t.Fatalf("expected 3 total files and 2 ignored-ext files in review, got %+v", p.WatchBurial)
	}
	if !strings.Contains(p.Candidates[0].Rule, "2 个命中保护扩展名的文件") {
		t.Fatalf("proposal rule missing ignored-ext warning: %q", p.Candidates[0].Rule)
	}
}
