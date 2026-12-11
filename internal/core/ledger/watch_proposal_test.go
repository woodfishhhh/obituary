package ledger_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

func TestWatchProposalNormalizedEntriesAndMatches(t *testing.T) {
	id := ledger.Identity{Volume: `C:\`, Serial: 1, FileID: "file"}
	legacy := &ledger.WatchBurialReview{ItemID: 7, ItemRev: 3, Identity: id, Files: 2, Kept: []string{"kept"}, IgnoredExtFiles: 1}
	p := ledger.Proposal{Candidates: []ledger.Candidate{{Path: `C:\dir`, Size: 42}}}
	want := []ledger.WatchBurialEntry{{ItemID: 7, ItemRev: 3, Identity: id, Path: `C:\dir`, Files: 2, Size: 42, Kept: []string{"kept"}, IgnoredExtFiles: 1}}
	if got := legacy.NormalizedEntries(p); !reflect.DeepEqual(got, want) {
		t.Fatalf("legacy entries: %+v", got)
	}
	it := ledger.Item{ID: 7, Rev: 3, Identity: &id, Source: "watch", WatchID: 9}
	if !legacy.MatchesItem(it) || !(&ledger.WatchBurialReview{Entries: want}).MatchesItem(it) {
		t.Fatal("legacy and aggregate reviews must match the same item")
	}
	it.Rev++
	if legacy.MatchesItem(it) || (&ledger.WatchBurialReview{Entries: want}).MatchesItem(it) {
		t.Fatal("changed revision matched")
	}
	st := ledger.State{Proposals: []ledger.Proposal{{Kind: ledger.ProposalWatchBurial, WatchID: 9, WatchBurial: legacy}}}
	it.Rev--
	if !ledger.AwaitingWatchBurial(&st, it) {
		t.Fatal("legacy revision not awaited")
	}
	var nilReview *ledger.WatchBurialReview
	if nilReview.NormalizedEntries(p) != nil || nilReview.MatchesItem(it) {
		t.Fatal("nil review must be empty")
	}
}

func TestWatchProposalAggregatedVersionMigration(t *testing.T) {
	store := ledger.Store{Home: t.TempDir()}
	now := time.Date(2026, 12, 11, 8, 0, 0, 0, time.UTC)
	id := ledger.Identity{Volume: `C:\`, Serial: 1, FileID: "file"}
	seed := func(st *ledger.State) error {
		st.Version = 18
		st.Proposals = []ledger.Proposal{{ID: 1, Kind: ledger.ProposalWatchBurial, WatchID: 2,
			CreatedAt: now, CandidateSeq: 3,
			Candidates:  []ledger.Candidate{{Path: `C:\dir`, Rev: 3, Lifespan: "expired"}},
			WatchBurial: &ledger.WatchBurialReview{ItemID: 4, ItemRev: 5, Identity: id, Files: 1}}}
		return nil
	}
	if err := store.UpdateHot(seed); err != nil {
		t.Fatal(err)
	}
	if st, err := store.ReadSnapshot(); err != nil || st.Version != 18 {
		t.Fatalf("single review must remain v18: %d %v", st.Version, err)
	}
	if err := store.UpdateHot(func(st *ledger.State) error {
		st.Watches = []ledger.WatchPolicy{{ID: 2, Rev: 1, Path: `C:\`, Identity: id, Consent: ledger.ConsentApproved, ApprovedRev: 1, IgnoreDirs: []string{"deps"}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if st, err := store.ReadSnapshot(); err != nil || st.Version != 19 {
		t.Fatalf("IgnoreDirs single review must remain v19: %d %v", st.Version, err)
	}
	if err := store.UpdateHot(func(st *ledger.State) error {
		p := &st.Proposals[0]
		p.WatchBurial = &ledger.WatchBurialReview{PolicyPath: `C:\`, Files: 2, Entries: []ledger.WatchBurialEntry{
			{ItemID: 4, ItemRev: 5, Identity: id, Path: `C:\a`, IsDir: true, Files: 1},
			{ItemID: 6, ItemRev: 7, Identity: id, Path: `C:\b`, IsDir: true, Files: 1},
		}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if st, err := store.ReadSnapshot(); err != nil || st.Version != 20 {
		t.Fatalf("aggregate review must upgrade to v20: %d %v", st.Version, err)
	}
	if backups, _ := filepath.Glob(filepath.Join(store.Home, "store.v19-*.json.bak")); len(backups) != 1 {
		t.Fatalf("missing v19 rollback backup: %v", backups)
	}
	if hot, err := store.ReadCommittedHot(); err != nil || hot.Version != 20 || len(hot.Proposals[0].WatchBurial.Entries) != 2 {
		t.Fatalf("hot fast path: %+v %v", hot.Proposals, err)
	}
	if st, _, err := store.ReadSummary(); err != nil || st.Version != 20 {
		t.Fatalf("summary fast path: %d %v", st.Version, err)
	}
}

func TestWatchProposalRejectsFutureVersion(t *testing.T) {
	store := ledger.Store{Home: t.TempDir()}
	if err := os.WriteFile(filepath.Join(store.Home, "store.json"), []byte(`{"version":21,"nextId":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReadSnapshot(); err == nil {
		t.Fatal("v21 must be rejected")
	}
}
