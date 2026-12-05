package gui

import (
	"path/filepath"
	"testing"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

func TestUpdateWatchFiltersTightenWidenAndReconcile(t *testing.T) {
	a, root := fixture(t)
	folder := filepath.Join(root, "downloads")
	pdfPath := filepath.Join(folder, "contract.pdf")
	exePath := filepath.Join(folder, "setup.exe")
	write(t, pdfPath, "important document")
	write(t, exePath, "installer payload")

	created, err := a.SetWatchApproved(folder, "14d", ledger.WatchFirstSeen)
	if err != nil || created.Error != "" || !ledger.ExplicitlyApproved(created.Policy) {
		t.Fatalf("SetWatchApproved: %+v %v", created, err)
	}
	up, err := a.Upcoming("")
	if err != nil || len(up.Items) != 2 {
		t.Fatalf("expected both files tracked initially, got %+v %v", up.Items, err)
	}

	// Tightening filter (protect .pdf) activates immediately and drops .pdf from Upcoming.
	tight, err := a.UpdateWatchFilters(created.Policy.ID, WatchFilters{
		IgnoreExts:   []string{"PDF", ".docx"},
		MaxSizeBytes: 500 << 20,
	}, false)
	if err != nil || tight.Error != "" || !ledger.ExplicitlyApproved(tight.Policy) {
		t.Fatalf("tighten filters: %+v %v", tight, err)
	}
	if len(tight.Policy.IgnoreExts) != 2 || tight.Policy.MaxSizeBytes != 500<<20 {
		t.Fatalf("unexpected saved filters: %+v", tight.Policy)
	}
	up, err = a.Upcoming("")
	if err != nil || len(up.Items) != 1 || up.Items[0].Path != exePath {
		t.Fatalf("reconcile after tightening should keep only setup.exe tracked: %+v %v", up.Items, err)
	}

	// Watches() exposes the persisted filter fields.
	list, err := a.Watches()
	if err != nil || len(list.Policies) != 1 || len(list.Policies[0].IgnoreExts) != 2 || list.Policies[0].MaxSizeBytes != 500<<20 {
		t.Fatalf("Watches omitted filter fields: %+v %v", list, err)
	}

	// Unconfirmed widening transitions policy to pending approval.
	unconfirmed, err := a.UpdateWatchFilters(created.Policy.ID, WatchFilters{}, false)
	if err != nil || unconfirmed.Error != "" || unconfirmed.Policy.Consent != "pending" {
		t.Fatalf("unconfirmed widening should become pending: %+v %v", unconfirmed, err)
	}
	// Approve pending proposal via Decisions flow.
	guiApproveOnlyProposal(t, a)

	// Re-tighten, then widen WITH explicit confirmation -> stays approved and tracks pdf again.
	if _, err := a.UpdateWatchFilters(created.Policy.ID, WatchFilters{IgnoreExts: []string{".pdf"}}, false); err != nil {
		t.Fatal(err)
	}
	confirmed, err := a.UpdateWatchFilters(created.Policy.ID, WatchFilters{}, true)
	if err != nil || confirmed.Error != "" || !ledger.ExplicitlyApproved(confirmed.Policy) {
		t.Fatalf("confirmed widening failed: %+v %v", confirmed, err)
	}
	up, err = a.Upcoming("")
	if err != nil || len(up.Items) != 2 {
		t.Fatalf("expected both files tracked after confirmed widening, got %+v %v", up.Items, err)
	}

	// Invalid size range returns WatchReply.Error cleanly.
	bad, err := a.UpdateWatchFilters(created.Policy.ID, WatchFilters{MinSizeBytes: 500, MaxSizeBytes: 100}, false)
	if err != nil || bad.Error == "" {
		t.Fatalf("expected validation error for min > max, got %+v %v", bad, err)
	}
}
