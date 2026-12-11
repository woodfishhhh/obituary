package gui

import (
	"encoding/json"
	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSummaryOmitsAbsentProposalCandidates(t *testing.T) {
	a, root := fixture(t)
	if _, _, _, err := a.deps.Service.Propose("leftovers", root, "s", []ledger.Candidate{{Path: filepath.Join(root, "absent.log"), Lifespan: "1d"}}); err != nil {
		t.Fatal(err)
	}
	list, err := a.Proposals()
	if err != nil || len(list.Proposals) != 0 {
		t.Fatalf("review displayed an absent candidate: %+v %v", list, err)
	}
	summary, err := a.Summary()
	if err != nil || summary.DecisionCount != len(list.Proposals) {
		t.Fatalf("summary disagrees with reviewed proposals: %+v %v", summary, err)
	}
}

func TestSummaryCountsAndErrors(t *testing.T) {
	a, root := fixture(t)
	add(t, a, filepath.Join(root, "tracked"), time.Now().Add(time.Hour))
	b := bury(t, a, filepath.Join(root, "buried"))
	repo := repository(t, root)
	propose(t, a, repo, "proposal.log")
	write(t, filepath.Join(repo, ".obitrules"), "*.log 2d\n")
	if err := app.SetPaused(a.deps.Service.Store.Home, true); err != nil {
		t.Fatal(err)
	}
	summary, err := a.Summary()
	if err != nil || summary.Error != "" || summary.TrackedCount != 1 || summary.GraveCount != 1 || summary.GraveBytes != b.Size || summary.DecisionCount != 2 || !summary.Paused {
		t.Fatalf("summary: %+v %v", summary, err)
	}
	breakStore(t, a)
	if _, err := a.Summary(); err == nil {
		t.Fatal("summary hid corrupt ledger")
	}
}

func TestSummaryStableSnapshotCounts(t *testing.T) {
	a, root := fixture(t)
	active := add(t, a, filepath.Join(root, "tracked"), time.Now().Add(time.Hour))
	grave := bury(t, a, filepath.Join(root, "buried"))
	summary, err := a.Summary()
	if err != nil || summary.Error != "" || summary.TrackedCount != 1 || summary.GraveCount != 1 || summary.GraveBytes != grave.Size || summary.GraveQuotaBytes != grave.Size || summary.DecisionCount != 0 || summary.PendingGraveCount != 0 || summary.RecoveryCount != 0 {
		t.Fatalf("stable summary: %+v %v", summary, err)
	}
	if summary.Mode != lifecycle.ModeGraveyard {
		t.Fatalf("stable summary mode: %+v", summary)
	}
	if _, err := os.Stat(filepath.Join(a.deps.Service.Store.Home, "store.json")); err != nil {
		t.Fatal(err)
	}
	if active.ID == grave.ID {
		t.Fatal("fixture reused an ID")
	}
}

func TestSummaryPendingManifestCounts(t *testing.T) {
	a, root := fixture(t)
	grave := bury(t, a, filepath.Join(root, "buried"))
	write(t, filepath.Join(filepath.Dir(filepath.Dir(grave.Grave)), "999.json"), "broken manifest")
	summary, err := a.Summary()
	if err != nil || summary.Error != "" || summary.PendingGraveCount != 1 || summary.RecoveryCount != 1 || summary.DecisionCount != 1 || summary.GraveCount != 1 {
		t.Fatalf("pending summary: %+v %v", summary, err)
	}
}

func TestSummaryPendingPurgeIntentCounts(t *testing.T) {
	a, root := fixture(t)
	b := bury(t, a, filepath.Join(root, "buried"))
	if err := a.deps.Service.Store.Update(func(st *ledger.State) error {
		st.Burials[0].PurgeIntent = &ledger.PurgeIntent{Basis: "test"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	_, graveSum, err := a.deps.Service.Store.ReadSummary()
	if err != nil || graveSum.PendingCount != 1 || graveSum.Count != 1 {
		t.Fatalf("ReadSummary pending intent: %+v %v", graveSum, err)
	}
	summary, err := a.Summary()
	if err != nil || summary.Error != "" || summary.PendingGraveCount != 1 || summary.RecoveryCount != 1 || summary.DecisionCount != 1 || summary.GraveCount != 1 || summary.GraveBytes != b.Size {
		t.Fatalf("purge intent summary: %+v %v", summary, err)
	}
}

func TestSummaryAndUpcomingTrackEffectiveServiceMode(t *testing.T) {
	a, root := fixture(t)
	s, err := a.Summary()
	if err != nil || s.Mode != lifecycle.ModeGraveyard {
		t.Fatalf("default summary mode = %q, err = %v", s.Mode, err)
	}
	up, err := a.Upcoming("")
	if err != nil || up.Mode != lifecycle.ModeGraveyard {
		t.Fatalf("default upcoming mode = %q, err = %v", up.Mode, err)
	}

	// External disk edits to config.toml must not diverge Summary/Upcoming from
	// the live Service.Mode that Bury actually executes.
	cfgPath := filepath.Join(a.deps.ConfigDir, "config.toml")
	a.deps.Service.Mode = lifecycle.ModeRecycle
	write(t, cfgPath, "[graveyard]\nmode = \"graveyard\"\n")
	if s, err := a.Summary(); err != nil || s.Mode != lifecycle.ModeRecycle {
		t.Fatalf("summary drifted to disk config: mode=%q err=%v", s.Mode, err)
	}
	if up, err := a.Upcoming(""); err != nil || up.Mode != lifecycle.ModeRecycle {
		t.Fatalf("upcoming drifted to disk config: mode=%q err=%v", up.Mode, err)
	}

	// Reverse direction: live graveyard mode stays graveyard even if disk says recycle.
	a.deps.Service.Mode = lifecycle.ModeGraveyard
	write(t, cfgPath, "[graveyard]\nmode = \"recycle\"\n")
	it := add(t, a, filepath.Join(root, "plain.txt"), time.Now().Add(time.Hour))
	if s, err := a.Summary(); err != nil || s.Mode != lifecycle.ModeGraveyard {
		t.Fatalf("summary drifted to recycle: mode=%q err=%v", s.Mode, err)
	}
	if up, err := a.Upcoming(""); err != nil || up.Mode != lifecycle.ModeGraveyard {
		t.Fatalf("upcoming drifted to recycle: mode=%q err=%v", up.Mode, err)
	}
	reply, err := a.Bury([]string{"#" + ref(it.ID)})
	if err != nil || len(reply.BuriedIDs) != 1 || reply.Results[0].Action != ledger.ActionBuried {
		t.Fatalf("bury should follow live graveyard mode: %+v %v", reply, err)
	}

	// Even when Summary fails due to an unrelated corrupt rule trust file,
	// Upcoming still succeeds and delivers the live recycle mode.
	repo := repository(t, root)
	propose(t, a, repo, "note.log")
	write(t, filepath.Join(repo, ".obitrules"), "*.log 2d\n")
	write(t, a.deps.Engine.Trust.Path, "{not-valid-json")
	a.deps.Service.Mode = lifecycle.ModeRecycle
	if _, err := a.Summary(); err == nil {
		t.Fatal("expected Summary to fail on corrupt trust file")
	}
	up, err = a.Upcoming("")
	if err != nil || up.Mode != lifecycle.ModeRecycle {
		t.Fatalf("Upcoming must still report live recycle mode when Summary fails: %+v %v", up, err)
	}
}

func TestSummaryCountsExplorerConflictWithoutPendingGraves(t *testing.T) {
	a, root := fixture(t)
	dir := filepath.Join(root, "locked-music")
	add(t, a, filepath.Join(dir, "song.mp3"), time.Now().Add(time.Hour))
	dirID, err := a.deps.Service.FS.Identify(dir)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(map[string]any{
		"conflict": map[string]any{
			"path":            dir,
			"identity":        dirID,
			"permissionError": "Access is denied.",
			"failureCount":    2,
			"noOwnedLabels":   true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(a.deps.Service.Store.Home, "explorer.json"), string(raw))
	sum, err := a.Summary()
	if err != nil || sum.PendingGraveCount != 0 || sum.RecoveryCount != 1 || sum.DecisionCount != 1 {
		t.Fatalf("explorer conflict missed in steady-state Summary: %+v %v", sum, err)
	}
}
