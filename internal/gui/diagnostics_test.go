//go:build windows

package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

func TestRecoveryDiagnosticsBridgeAndActions(t *testing.T) {
	a, root := fixture(t)

	// Empty state returns empty JSON arrays, not nulls.
	empty, err := a.RecoveryDiagnostics()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(empty)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != `{"graves":[],"explorerConflicts":[]}` {
		t.Fatalf("expected empty JSON arrays, got %s", string(raw))
	}

	// Scenario A: two buried directories sharing internal-only hardlink.
	dirA := filepath.Join(root, "DriversA")
	dirB := filepath.Join(root, "DriversB")
	write(t, filepath.Join(dirA, "drv.sys"), "bin")
	write(t, filepath.Join(dirB, "note.txt"), "ok")
	if _, err := a.deps.Service.Bury([]string{dirA, dirB}, false, ""); err != nil {
		t.Fatal(err)
	}
	st, err := a.deps.Service.Store.Read()
	if err != nil || len(st.Burials) != 2 {
		t.Fatalf("burials: %+v err=%v", st.Burials, err)
	}
	if err := os.Link(filepath.Join(st.Burials[0].Grave, "drv.sys"), filepath.Join(st.Burials[1].Grave, "drv.sys")); err != nil {
		t.Fatal(err)
	}
	if err := a.deps.Service.Store.UpdateGraveyard(func(st *ledger.State) error {
		past := time.Now().Add(-time.Hour)
		for i := range st.Burials {
			st.Burials[i].PurgeAt = past
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.deps.Service.Purge(false, false); err != nil {
		t.Fatal(err)
	}

	// Scenario B: Explorer permission conflict for a non-managed folder.
	music := filepath.Join(root, "CloudMusic")
	mp3Path := filepath.Join(music, "song.mp3")
	add(t, a, mp3Path, time.Now().Add(time.Hour))
	dirID, err := a.deps.Service.FS.Identify(music)
	if err != nil {
		t.Fatal(err)
	}
	idxData, err := json.Marshal(map[string]any{
		"conflict": map[string]any{
			"path":            music,
			"identity":        dirID,
			"permissionError": "Access is denied.",
			"failureCount":    3,
			"noOwnedLabels":   true,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(a.deps.Service.Store.Home, "explorer.json"), string(idxData))

	diag, err := a.RecoveryDiagnostics()
	if err != nil {
		t.Fatal(err)
	}
	if len(diag.Graves) != 2 || len(diag.ExplorerConflicts) != 1 {
		t.Fatalf("unexpected diagnostics: %+v", diag)
	}
	sum, err := a.Summary()
	if err != nil {
		t.Fatal(err)
	}
	if sum.RecoveryCount != 3 || sum.DecisionCount < 3 {
		t.Fatalf("summary did not count recovery diagnostics: %+v", sum)
	}

	// Action 1: Force purge first stuck internal-hardlink burial.
	purgeReply, err := a.ForcePurgeInternalHardlink(diag.Graves[0].ID)
	if err != nil || purgeReply.Error != "" || len(purgeReply.Results) != 1 || purgeReply.Results[0].Action != lifecycle.ActionPurged {
		t.Fatalf("force purge failed: %+v err=%v", purgeReply, err)
	}
	// Action 2: Resurrect second stuck burial.
	resReply, err := a.ResurrectStuckBurial(diag.Graves[1].ID)
	if err != nil || resReply.Error != "" || len(resReply.Results) != 1 || resReply.Results[0].Action != lifecycle.ActionResurrected {
		t.Fatalf("resurrect stuck burial failed: %+v err=%v", resReply, err)
	}
	// Action 3: Dismiss Explorer permission conflict while keeping original mp3 intact.
	dismissed, err := a.DismissExplorerConflict(music)
	if err != nil || !dismissed.RemovedTarget || len(dismissed.CancelledIDs) != 1 {
		t.Fatalf("dismiss explorer conflict failed: %+v err=%v", dismissed, err)
	}
	if data, err := os.ReadFile(mp3Path); err != nil || string(data) != "payload" {
		t.Fatalf("original mp3 damaged: %q err=%v", string(data), err)
	}

	after, err := a.RecoveryDiagnostics()
	if err != nil || len(after.Graves) != 0 || len(after.ExplorerConflicts) != 0 {
		t.Fatalf("diagnostics did not clear after actions: %+v err=%v", after, err)
	}
}
