package gui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

func TestMissingGraveDiagnosticSummaryAndDismiss(t *testing.T) {
	a, root := fixture(t)
	keepPath := filepath.Join(root, "keep.txt")
	gonePath := filepath.Join(root, "gone.txt")
	keepBurial := bury(t, a, keepPath)
	goneBurial := bury(t, a, gonePath)

	// Mark goneBurial as purging and remove its grave directory on disk.
	if err := a.deps.Service.Store.UpdateGraveyard(func(st *ledger.State) error {
		idx := st.BurialIndex(goneBurial.ID)
		st.Burials[idx].PurgeIntent = &ledger.PurgeIntent{VerifiedAt: time.Now(), Basis: "test"}
		st.Burials[idx].LastPurgeError = "grave dir missing"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Dir(goneBurial.Grave)); err != nil {
		t.Fatal(err)
	}

	diag, err := a.RecoveryDiagnostics()
	if err != nil {
		t.Fatal(err)
	}
	if len(diag.Graves) != 1 {
		t.Fatalf("expected 1 missing grave diagnostic, got %+v", diag.Graves)
	}
	g := diag.Graves[0]
	if g.ID != goneBurial.ID || g.Kind != lifecycle.GraveKindMissing || !g.CanDismissMissing || g.CanForcePurge || g.CanResurrect {
		t.Fatalf("unexpected diagnostic: %+v", g)
	}

	sum, err := a.Summary()
	if err != nil {
		t.Fatal(err)
	}
	if sum.PendingGraveCount != 1 || sum.RecoveryCount != 1 || sum.DecisionCount != 1 {
		t.Fatalf("expected DecisionCount/PendingGraveCount=1 before dismiss, got %+v", sum)
	}

	// Safety invariant: if path reappears on disk, DismissMissingGrave refuses and keeps records intact.
	if err := os.MkdirAll(filepath.Dir(goneBurial.Grave), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, goneBurial.Grave, "reappeared")
	refused, err := a.DismissMissingGrave(fmt.Sprintf("#%d", goneBurial.ID))
	if err != nil {
		t.Fatalf("API call itself should embed error in GraveReply, got %v", err)
	}
	if refused.Error == "" {
		t.Fatalf("expected refusal when grave reappeared on disk, got %+v", refused)
	}
	if err := os.RemoveAll(filepath.Dir(goneBurial.Grave)); err != nil {
		t.Fatal(err)
	}

	// Valid dismiss clears the diagnostic and drops DecisionCount to 0 while keeping keepBurial intact.
	reply, err := a.DismissMissingGrave(fmt.Sprintf("#%d", goneBurial.ID))
	if err != nil || reply.Error != "" || len(reply.Results) != 1 || reply.Results[0].Action != lifecycle.ActionLost {
		t.Fatalf("DismissMissingGrave failed: %+v err=%v", reply, err)
	}

	afterDiag, err := a.RecoveryDiagnostics()
	if err != nil || len(afterDiag.Graves) != 0 {
		t.Fatalf("expected 0 graves after dismiss, got %+v err=%v", afterDiag, err)
	}
	afterSum, err := a.Summary()
	if err != nil {
		t.Fatal(err)
	}
	if afterSum.PendingGraveCount != 0 || afterSum.RecoveryCount != 0 || afterSum.DecisionCount != 0 || afterSum.GraveCount != 1 {
		t.Fatalf("expected DecisionCount=0 and GraveCount=1 after dismiss, got %+v", afterSum)
	}
	if _, err := os.Stat(keepBurial.Grave); err != nil {
		t.Fatalf("healthy grave %s damaged: %v", keepBurial.Grave, err)
	}
}
