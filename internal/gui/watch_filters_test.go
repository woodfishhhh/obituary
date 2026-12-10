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
	waitWatchScans(t, a)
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
	waitWatchScans(t, a)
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
	waitWatchScans(t, a)

	// Re-tighten, then widen WITH explicit confirmation -> stays approved and tracks pdf again.
	if _, err := a.UpdateWatchFilters(created.Policy.ID, WatchFilters{IgnoreExts: []string{".pdf"}}, false); err != nil {
		t.Fatal(err)
	}
	waitWatchScans(t, a)
	confirmed, err := a.UpdateWatchFilters(created.Policy.ID, WatchFilters{}, true)
	if err != nil || confirmed.Error != "" || !ledger.ExplicitlyApproved(confirmed.Policy) {
		t.Fatalf("confirmed widening failed: %+v %v", confirmed, err)
	}
	waitWatchScans(t, a)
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

func TestUpdateWatchWithFiltersAtomicCommitAndRollback(t *testing.T) {
	a, root := fixture(t)
	folder := filepath.Join(root, "downloads")
	pdfPath := filepath.Join(folder, "doc.pdf")
	exePath := filepath.Join(folder, "setup.exe")
	write(t, pdfPath, "doc")
	write(t, exePath, "exe")

	created, err := a.SetWatchApproved(folder, "30d", ledger.WatchFirstSeen)
	if err != nil || created.Error != "" {
		t.Fatalf("SetWatchApproved: %+v %v", created, err)
	}

	// Combined update with invalid filters must NOT commit lifespan change.
	bad, err := a.UpdateWatchWithFilters(created.Policy.ID, "7d", ledger.WatchModified, WatchFilters{MinSizeBytes: 500, MaxSizeBytes: 100}, false)
	if err != nil || bad.Error == "" {
		t.Fatalf("expected error on invalid filters: %+v %v", bad, err)
	}
	list, err := a.Watches()
	if err != nil || len(list.Policies) != 1 || list.Policies[0].Lifespan != "30d" || list.Policies[0].Age != ledger.WatchFirstSeen {
		t.Fatalf("failed combined update mutated policy: %+v %v", list, err)
	}

	// Valid combined update commits lifespan, age, and tightening filters atomically.
	ok, err := a.UpdateWatchWithFilters(created.Policy.ID, "7d", ledger.WatchModified, WatchFilters{IgnoreExts: []string{".pdf"}}, false)
	if err != nil || ok.Error != "" || ok.Policy.Lifespan != "7d" || ok.Policy.Age != ledger.WatchModified || len(ok.Policy.IgnoreExts) != 1 || !ledger.ExplicitlyApproved(ok.Policy) {
		t.Fatalf("atomic combined update failed: %+v %v", ok, err)
	}
	waitWatchScans(t, a)
	up, err := a.Upcoming("")
	if err != nil || len(up.Items) != 1 || up.Items[0].Path != exePath {
		t.Fatalf("reconcile after atomic combined update: %+v %v", up.Items, err)
	}
}

func TestResolveAndPickWatchIgnoreDirAndFilterReconcile(t *testing.T) {
	a, root := fixture(t)
	folder := filepath.Join(root, "sdk-cache")
	depsDir := filepath.Join(folder, "android", "ndk", "deps")
	siblingFile := filepath.Join(folder, "android", "ndk", "temp.log")
	topKeep := filepath.Join(folder, "top-keep")
	outside := filepath.Join(root, "outside")
	write(t, filepath.Join(depsDir, "lib.jar"), "protected")
	write(t, siblingFile, "expirable")
	write(t, filepath.Join(topKeep, "keep.txt"), "protected")
	write(t, filepath.Join(outside, "other.txt"), "outside")

	created, err := a.SetWatchApproved(folder, "14d", ledger.WatchFirstSeen)
	if err != nil || created.Error != "" {
		t.Fatalf("SetWatchApproved: %+v %v", created, err)
	}
	waitWatchScans(t, a)

	// ResolveWatchIgnoreDir converts nested path and top-level path cleanly.
	r1, err := a.ResolveWatchIgnoreDir(created.Policy.ID, depsDir)
	if err != nil || r1.Error != "" || r1.Pattern != "android/ndk/deps" {
		t.Fatalf("nested ResolveWatchIgnoreDir = %+v %v", r1, err)
	}
	r2, err := a.ResolveWatchIgnoreDir(created.Policy.ID, topKeep)
	if err != nil || r2.Error != "" || r2.Pattern != "/top-keep" {
		t.Fatalf("top-level ResolveWatchIgnoreDir = %+v %v", r2, err)
	}
	// Rejects watch root itself and outside paths.
	if bad, err := a.ResolveWatchIgnoreDir(created.Policy.ID, folder); err != nil || bad.Error == "" {
		t.Fatalf("expected error for policy root itself: %+v %v", bad, err)
	}
	if bad, err := a.ResolveWatchIgnoreDir(created.Policy.ID, outside); err != nil || bad.Error == "" {
		t.Fatalf("expected error for outside path: %+v %v", bad, err)
	}

	// PickWatchIgnoreDir delegates to folder picker and resolves result.
	SetFolderPicker(a, func() (string, error) { return depsDir, nil })
	picked, err := a.PickWatchIgnoreDir(created.Policy.ID)
	if err != nil || picked.Error != "" || picked.Pattern != "android/ndk/deps" {
		t.Fatalf("PickWatchIgnoreDir = %+v %v", picked, err)
	}
	// Cancelled picker returns empty reply without error.
	SetFolderPicker(a, func() (string, error) { return "", nil })
	cancelled, err := a.PickWatchIgnoreDir(created.Policy.ID)
	if err != nil || cancelled.Error != "" || cancelled.Pattern != "" {
		t.Fatalf("cancelled PickWatchIgnoreDir = %+v %v", cancelled, err)
	}

	// Applying IgnoreDirs tightens immediately and reconciles sibling temp.log only.
	tight, err := a.UpdateWatchFilters(created.Policy.ID, WatchFilters{
		IgnoreDirs: []string{r1.Pattern, r2.Pattern},
	}, false)
	if err != nil || tight.Error != "" || !ledger.ExplicitlyApproved(tight.Policy) {
		t.Fatalf("UpdateWatchFilters IgnoreDirs: %+v %v", tight, err)
	}
	waitWatchScans(t, a)
	up, err := a.Upcoming("")
	if err != nil || len(up.Items) != 1 || filepath.Clean(up.Items[0].Path) != filepath.Clean(siblingFile) {
		t.Fatalf("expected only sibling temp.log tracked, got %+v %v", up.Items, err)
	}
}
