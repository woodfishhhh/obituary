package gui

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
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

func TestPreviewWatchReapplyAndUpdateWatchWithOptions(t *testing.T) {
	a, root := fixture(t)
	folder := filepath.Join(root, "downloads")
	autoPath := filepath.Join(folder, "auto.txt")
	customPath := filepath.Join(folder, "custom.txt")
	write(t, autoPath, "auto")
	write(t, customPath, "custom")

	created, err := a.SetWatchApproved(folder, "14d", ledger.WatchFirstSeen)
	if err != nil || created.Error != "" {
		t.Fatalf("SetWatchApproved: %+v %v", created, err)
	}
	waitWatchScans(t, a)
	if _, err := a.Extend([]string{customPath}, "10d"); err != nil {
		t.Fatalf("Extend customPath: %v", err)
	}
	origUp, err := a.Upcoming("")
	if err != nil || len(origUp.Items) != 2 {
		t.Fatalf("Upcoming: %+v %v", origUp, err)
	}
	origExpiry := map[string]time.Time{}
	for _, it := range origUp.Items {
		origExpiry[filepath.Clean(it.Path)] = it.ExpiresAt
	}

	// Default ApplyToExisting=false leaves existing items untouched.
	noReapply, err := a.UpdateWatchWithOptions(created.Policy.ID, WatchUpdateRequest{
		Lifespan: "7d",
		Age:      ledger.WatchFirstSeen,
	})
	if err != nil || noReapply.Error != "" || noReapply.RecalculatedCount != 0 {
		t.Fatalf("default UpdateWatchWithOptions: %+v %v", noReapply, err)
	}
	waitWatchScans(t, a)
	up, _ := a.Upcoming("")
	for _, it := range up.Items {
		if !it.ExpiresAt.Equal(origExpiry[filepath.Clean(it.Path)]) {
			t.Fatalf("ApplyToExisting=false mutated %s: got %v want %v", it.Path, it.ExpiresAt, origExpiry[filepath.Clean(it.Path)])
		}
	}

	// Read-only preview reports 1 affected/shortened and 1 skipped custom.
	prev, err := a.PreviewWatchReapply(created.Policy.ID, "7d", ledger.WatchFirstSeen)
	if err != nil || prev.Error != "" || prev.AffectedCount != 1 || prev.ShortenedCount != 1 || prev.SkippedCustomCount != 1 {
		t.Fatalf("PreviewWatchReapply: %+v %v", prev, err)
	}

	// Shortening with ApplyToExisting=true and ReapplyConfirmed=false is rejected safely.
	rejected, err := a.UpdateWatchWithOptions(created.Policy.ID, WatchUpdateRequest{
		Lifespan:        "7d",
		Age:             ledger.WatchFirstSeen,
		ApplyToExisting: true,
	})
	if err != nil || rejected.Error == "" {
		t.Fatalf("expected confirmation error without ReapplyConfirmed, got %+v %v", rejected, err)
	}

	// Confirmed reapply recalculates auto.txt, preserves custom.txt, and invokes AfterChange.
	afterChanges := 0
	a.deps.Service.AfterChange = func(*lifecycle.Service) { afterChanges++ }
	applied, err := a.UpdateWatchWithOptions(created.Policy.ID, WatchUpdateRequest{
		Lifespan:         "7d",
		Age:              ledger.WatchFirstSeen,
		ApplyToExisting:  true,
		ReapplyConfirmed: true,
	})
	if err != nil || applied.Error != "" || applied.RecalculatedCount != 1 || applied.ShortenedCount != 1 || applied.SkippedCustomCount != 1 || afterChanges != 1 {
		t.Fatalf("confirmed UpdateWatchWithOptions: %+v afterChanges=%d err=%v", applied, afterChanges, err)
	}
	waitWatchScans(t, a)
	afterUp, _ := a.Upcoming("")
	for _, it := range afterUp.Items {
		p := filepath.Clean(it.Path)
		if p == filepath.Clean(customPath) && !it.ExpiresAt.Equal(origExpiry[p]) {
			t.Fatalf("custom item changed: got %v want %v", it.ExpiresAt, origExpiry[p])
		}
		if p == filepath.Clean(autoPath) && !it.ExpiresAt.Before(origExpiry[p]) {
			t.Fatalf("auto item was not shortened: got %v old %v", it.ExpiresAt, origExpiry[p])
		}
	}
}

func TestSetWatchWithOptionsScopeAndValidation(t *testing.T) {
	a, root := fixture(t)
	approvedFolder := filepath.Join(root, "approved-recursive")
	pendingFolder := filepath.Join(root, "pending-recursive")
	filteredFolder := filepath.Join(root, "filtered-pending")
	write(t, filepath.Join(approvedFolder, "nested", "item.txt"), "payload")
	write(t, filepath.Join(pendingFolder, "nested", "item.txt"), "payload")
	write(t, filepath.Join(filteredFolder, "keep.pdf"), "payload")

	approved, err := a.SetWatchWithOptions(WatchCreateRequest{
		Path: approvedFolder, Lifespan: "14d", Scope: ledger.WatchScopeRecursive,
		MaxDepth: 4, MaxItems: 200, Approved: true,
	})
	if err != nil || approved.Error != "" || !ledger.ExplicitlyApproved(approved.Policy) {
		t.Fatalf("approved recursive policy: %+v %v", approved, err)
	}
	if !approved.Policy.IsRecursive() || approved.Policy.EffectiveMaxDepth() != 4 || approved.Policy.EffectiveMaxItems() != 200 {
		t.Fatalf("approved recursive scope/limits: %+v", approved.Policy)
	}
	if approved.Unchanged {
		t.Fatal("new approved policy reported unchanged")
	}
	pending, err := a.SetWatchWithOptions(WatchCreateRequest{
		Path: pendingFolder, Lifespan: "14d", Scope: ledger.WatchScopeRecursive,
		MaxDepth: 4, MaxItems: 200,
	})
	if err != nil || pending.Error != "" || ledger.ExplicitlyApproved(pending.Policy) || pending.Scan != nil {
		t.Fatalf("pending recursive policy: %+v %v", pending, err)
	}
	if !pending.Policy.IsRecursive() || pending.Policy.EffectiveMaxDepth() != 4 || pending.Policy.EffectiveMaxItems() != 200 {
		t.Fatalf("pending recursive scope/limits: %+v", pending.Policy)
	}
	filtered, err := a.SetWatchWithOptions(WatchCreateRequest{
		Path: filteredFolder, Lifespan: "14d", Filters: &WatchFilters{IgnoreExts: []string{"PDF"}},
	})
	if err != nil || filtered.Error != "" || len(filtered.Policy.IgnoreExts) != 1 || filtered.Policy.IgnoreExts[0] != ".pdf" {
		t.Fatalf("pending filter patch was not normalized: %+v %v", filtered, err)
	}

	invalid := []WatchCreateRequest{
		{Path: filepath.Join(root, "bad-scope"), Lifespan: "14d", Scope: "sideways", Approved: true},
		{Path: filepath.Join(root, "bad-depth"), Lifespan: "14d", Scope: ledger.WatchScopeRecursive, MaxDepth: ledger.HardRecursiveMaxDepth + 1, Approved: true},
		{Path: filepath.Join(root, "bad-items"), Lifespan: "14d", Scope: ledger.WatchScopeRecursive, MaxItems: ledger.HardRecursiveMaxItems + 1, Approved: true},
	}
	for _, req := range invalid {
		reply, callErr := a.SetWatchWithOptions(req)
		if callErr != nil || reply.Error == "" {
			t.Fatalf("invalid scope request should return WatchReply.Error: request=%+v reply=%+v err=%v", req, reply, callErr)
		}
	}
	waitWatchScans(t, a)
}

func TestUpdateWatchWithOptionsRecursiveScopeTransitions(t *testing.T) {
	a, root := fixture(t)
	folder := filepath.Join(root, "recursive")
	write(t, filepath.Join(folder, "nested", "item.txt"), "payload")
	created, err := a.SetWatchApproved(folder, "14d", ledger.WatchFirstSeen)
	if err != nil || created.Error != "" {
		t.Fatalf("SetWatchApproved: %+v %v", created, err)
	}
	waitWatchScans(t, a)

	pending, err := a.UpdateWatchWithOptions(created.Policy.ID, WatchUpdateRequest{
		Lifespan: "14d", Scope: ledger.WatchScopeRecursive, MaxDepth: 4, MaxItems: 200,
	})
	if err != nil || pending.Error != "" || ledger.ExplicitlyApproved(pending.Policy) || pending.Unchanged {
		t.Fatalf("unconfirmed scope widening must be pending: %+v %v", pending, err)
	}
	assertRecursiveWatchPolicy(t, pending.Policy, 4, 200)
	waitWatchScans(t, a)
	guiApproveOnlyProposal(t, a)
	waitWatchScans(t, a)

	wide, err := a.UpdateWatchWithOptions(created.Policy.ID, WatchUpdateRequest{
		Lifespan: "14d", Scope: ledger.WatchScopeRecursive, MaxDepth: 4, MaxItems: 500, Confirmed: true,
	})
	if err != nil || wide.Error != "" || !ledger.ExplicitlyApproved(wide.Policy) {
		t.Fatalf("confirmed wider item limit: %+v %v", wide, err)
	}
	assertRecursiveWatchPolicy(t, wide.Policy, 4, 500)
	tight, err := a.UpdateWatchWithOptions(created.Policy.ID, WatchUpdateRequest{
		Lifespan: "14d", Scope: ledger.WatchScopeRecursive, MaxDepth: 4, MaxItems: 200,
	})
	if err != nil || tight.Error != "" || !ledger.ExplicitlyApproved(tight.Policy) {
		t.Fatalf("unconfirmed tightening must stay approved: %+v %v", tight, err)
	}
	assertRecursiveWatchPolicy(t, tight.Policy, 4, 200)

	topLevel, err := a.UpdateWatchWithOptions(created.Policy.ID, WatchUpdateRequest{
		Lifespan: "14d", Scope: ledger.WatchScopeTopLevel, Confirmed: true,
	})
	if err != nil || topLevel.Error != "" || !ledger.ExplicitlyApproved(topLevel.Policy) {
		t.Fatalf("confirmed top-level switch: %+v %v", topLevel, err)
	}
	if topLevel.Policy.IsRecursive() || topLevel.Policy.EffectiveMaxDepth() != 0 || topLevel.Policy.EffectiveMaxItems() != 0 {
		t.Fatalf("top-level scope/limits were not reset: %+v", topLevel.Policy)
	}
	waitWatchScans(t, a)
}

func TestUpdateWatchWithOptionsConfirmedRecursiveScope(t *testing.T) {
	a, root := fixture(t)
	folder := filepath.Join(root, "confirmed-recursive")
	write(t, filepath.Join(folder, "nested", "item.txt"), "payload")
	created, err := a.SetWatchApproved(folder, "14d", ledger.WatchFirstSeen)
	if err != nil || created.Error != "" {
		t.Fatalf("SetWatchApproved: %+v %v", created, err)
	}
	waitWatchScans(t, a)
	confirmed, err := a.UpdateWatchWithOptions(created.Policy.ID, WatchUpdateRequest{
		Lifespan: "14d", Scope: ledger.WatchScopeRecursive, CleanEmptyDirs: true, MaxDepth: 4, MaxItems: 200, Confirmed: true,
	})
	if err != nil || confirmed.Error != "" || !ledger.ExplicitlyApproved(confirmed.Policy) {
		t.Fatalf("confirmed recursive scope: %+v %v", confirmed, err)
	}
	if !confirmed.Policy.CleanEmptyDirs {
		t.Fatalf("expected CleanEmptyDirs=true, got %+v", confirmed.Policy)
	}
	assertRecursiveWatchPolicy(t, confirmed.Policy, 4, 200)
	waitWatchScans(t, a)
}

func assertRecursiveWatchPolicy(t *testing.T, p ledger.WatchPolicy, maxDepth, maxItems int) {
	t.Helper()
	if !p.IsRecursive() || p.EffectiveMaxDepth() != maxDepth || p.EffectiveMaxItems() != maxItems {
		t.Fatalf("unexpected recursive scope/limits: %+v", p)
	}
}

func TestUpdateWatchWithOptionsIsolatesFilterConfirmFromReapplyConfirm(t *testing.T) {
	a, root := fixture(t)
	folder := filepath.Join(root, "downloads")
	autoPath := filepath.Join(folder, "auto.txt")
	pdfPath := filepath.Join(folder, "doc.pdf")
	write(t, autoPath, "auto")
	write(t, pdfPath, "doc")

	created, err := a.SetWatchApproved(folder, "14d", ledger.WatchFirstSeen)
	if err != nil || created.Error != "" {
		t.Fatalf("SetWatchApproved: %+v %v", created, err)
	}
	if tightened, err := a.UpdateWatchFilters(created.Policy.ID, WatchFilters{IgnoreExts: []string{".pdf"}}, false); err != nil || tightened.Error != "" {
		t.Fatalf("UpdateWatchFilters: %+v %v", tightened, err)
	}
	waitWatchScans(t, a)
	origUp, err := a.Upcoming("")
	if err != nil || len(origUp.Items) != 1 || filepath.Clean(origUp.Items[0].Path) != filepath.Clean(autoPath) {
		t.Fatalf("initial Upcoming: %+v %v", origUp, err)
	}
	origExpiry := origUp.Items[0].ExpiresAt

	// Confirmed=true (filter widening confirmation) MUST NOT bypass ReapplyConfirmed=false
	// when recalculating would shorten existing items (P1-1 TOCTOU isolation).
	emptyFilters := WatchFilters{}
	blocked, err := a.UpdateWatchWithOptions(created.Policy.ID, WatchUpdateRequest{
		Lifespan:         "7d",
		Age:              ledger.WatchFirstSeen,
		Filters:          &emptyFilters,
		Confirmed:        true,
		ApplyToExisting:  true,
		ReapplyConfirmed: false,
	})
	if err != nil || blocked.Error == "" {
		t.Fatalf("Confirmed=true bypassed ReapplyConfirmed=false: %+v %v", blocked, err)
	}
	list, err := a.Watches()
	if err != nil || len(list.Policies) != 1 || list.Policies[0].Lifespan != "14d" || len(list.Policies[0].IgnoreExts) != 1 {
		t.Fatalf("rejected update mutated policy: %+v %v", list, err)
	}
	afterBlocked, _ := a.Upcoming("")
	if len(afterBlocked.Items) != 1 || !afterBlocked.Items[0].ExpiresAt.Equal(origExpiry) {
		t.Fatalf("rejected update mutated item expiry: %+v", afterBlocked.Items)
	}

	// Providing both Confirmed=true and ReapplyConfirmed=true commits atomically.
	ok, err := a.UpdateWatchWithOptions(created.Policy.ID, WatchUpdateRequest{
		Lifespan:         "7d",
		Age:              ledger.WatchFirstSeen,
		Filters:          &emptyFilters,
		Confirmed:        true,
		ApplyToExisting:  true,
		ReapplyConfirmed: true,
	})
	if err != nil || ok.Error != "" || ok.RecalculatedCount != 1 || ok.ShortenedCount != 1 || len(ok.Policy.IgnoreExts) != 0 {
		t.Fatalf("confirmed both gates failed: %+v %v", ok, err)
	}
}
