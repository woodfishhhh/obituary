package ledger_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

func TestNormalizeWatchScopeAndPatchValidation(t *testing.T) {
	top, err := ledger.NormalizeWatchScope(ledger.WatchScopeConfig{Scope: "  TOP-LEVEL "})
	if err != nil || top != (ledger.WatchScopeConfig{}) {
		t.Fatalf("top-level normalization = (%+v, %v), want zero value", top, err)
	}
	rec, err := ledger.NormalizeWatchScope(ledger.WatchScopeConfig{Scope: "Recursive"})
	if err != nil || rec.Scope != ledger.WatchScopeRecursive || rec.EffectiveMaxDepth() != ledger.DefaultRecursiveMaxDepth || rec.EffectiveMaxItems() != ledger.DefaultRecursiveMaxItems {
		t.Fatalf("recursive defaults = (%+v, %v)", rec, err)
	}
	bounded, err := ledger.NormalizeWatchScope(ledger.WatchScopeConfig{Scope: ledger.WatchScopeRecursive, MaxDepth: 4, MaxItems: 1000})
	if err != nil || bounded.EffectiveMaxDepth() != 4 || bounded.EffectiveMaxItems() != 1000 {
		t.Fatalf("bounded recursive = (%+v, %v)", bounded, err)
	}

	for _, bad := range []ledger.WatchScopeConfig{
		{Scope: "deep"},
		{Scope: "top_level"},
		{Scope: ledger.WatchScopeTopLevel, MaxDepth: 4},
		{Scope: ledger.WatchScopeTopLevel, MaxItems: 500},
		{Scope: ledger.WatchScopeRecursive, MaxDepth: -1},
		{Scope: ledger.WatchScopeRecursive, MaxDepth: ledger.HardRecursiveMaxDepth + 1},
		{Scope: ledger.WatchScopeRecursive, MaxItems: -1},
		{Scope: ledger.WatchScopeRecursive, MaxItems: ledger.HardRecursiveMaxItems + 1},
	} {
		if got, err := ledger.NormalizeWatchScope(bad); err == nil {
			t.Errorf("NormalizeWatchScope(%+v) accepted as %+v", bad, got)
		}
	}

	// Switching recursive -> top-level via patch clears previous recursive limits automatically.
	topName := ledger.WatchScopeTopLevel
	cleared, err := (ledger.WatchScopePatch{Scope: &topName}).Apply(bounded)
	if err != nil || cleared != (ledger.WatchScopeConfig{}) {
		t.Fatalf("switch to top-level patch = (%+v, %v), want zero", cleared, err)
	}
	// Tightening max-depth without respecifying scope preserves recursive mode.
	depth3 := 3
	narrowed, err := (ledger.WatchScopePatch{MaxDepth: &depth3}).Apply(bounded)
	if err != nil || !narrowed.IsRecursive() || narrowed.EffectiveMaxDepth() != 3 || narrowed.EffectiveMaxItems() != 1000 {
		t.Fatalf("depth-only patch = (%+v, %v)", narrowed, err)
	}
}

func TestWatchScopeTighterOrEqualAndEqual(t *testing.T) {
	top := ledger.WatchScopeConfig{}
	recDefault := ledger.WatchScopeConfig{Scope: ledger.WatchScopeRecursive}
	recExplicitDefault := ledger.WatchScopeConfig{Scope: ledger.WatchScopeRecursive, MaxDepth: 8, MaxItems: 500}
	recTight := ledger.WatchScopeConfig{Scope: ledger.WatchScopeRecursive, MaxDepth: 4, MaxItems: 250}
	recWide := ledger.WatchScopeConfig{Scope: ledger.WatchScopeRecursive, MaxDepth: 8, MaxItems: 1000}

	if !recDefault.Equal(recExplicitDefault) {
		t.Fatal("default recursive config must equal explicit 8/500")
	}
	if !ledger.WatchScopeTighterOrEqual(top, top) {
		t.Fatal("top -> top must be tighter-or-equal")
	}
	if ledger.WatchScopeTighterOrEqual(top, recDefault) {
		t.Fatal("top -> recursive widens scope and must require approval")
	}
	if ledger.WatchScopeTighterOrEqual(recDefault, top) {
		t.Fatal("recursive -> top changes managed units and must require approval")
	}
	if !ledger.WatchScopeTighterOrEqual(recDefault, recTight) {
		t.Fatal("reducing depth and items must be tighter")
	}
	if ledger.WatchScopeTighterOrEqual(recDefault, recWide) {
		t.Fatal("increasing max-items must widen scope")
	}
	if ledger.WatchScopeTighterOrEqual(recTight, recDefault) {
		t.Fatal("increasing depth/items must widen scope")
	}
}

func TestWatchRecursiveScopeVersionMigrationAndReviewBinding(t *testing.T) {
	store := ledger.Store{Home: t.TempDir()}
	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	id := ledger.Identity{Volume: `C:\`, Serial: 1, FileID: "dir"}

	// Top-level policy with IgnoreDirs stays v19 and emits no scope/limit fields.
	if err := store.UpdateHot(func(st *ledger.State) error {
		st.Version = 18
		st.Watches = []ledger.WatchPolicy{{
			ID: 1, Rev: 1, Path: `C:\work`, Identity: id, Lifespan: "7d", Age: ledger.WatchFirstSeen,
			Consent: ledger.ConsentApproved, ApprovedRev: 1, CreatedAt: now, IgnoreDirs: []string{"deps"},
		}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	st19, err := store.ReadSnapshot()
	if err != nil || st19.Version != 19 {
		t.Fatalf("expected v19 before recursive scope: version=%d err=%v", st19.Version, err)
	}
	raw19, err := json.Marshal(st19.Watches[0])
	if err != nil || strings.Contains(string(raw19), `"scope"`) || strings.Contains(string(raw19), `"maxDepth"`) || strings.Contains(string(raw19), `"maxItems"`) {
		t.Fatalf("top-level policy leaked recursive JSON fields: %s %v", raw19, err)
	}

	// Upgrading to recursive policy upgrades store to v20 with automatic v19 .bak backup.
	if err := store.UpdateHot(func(st *ledger.State) error {
		st.Watches[0].ApplyScope(ledger.WatchScopeConfig{Scope: ledger.WatchScopeRecursive, MaxDepth: 6, MaxItems: 750})
		st.Watches[0].Rev = 2
		st.Watches[0].Consent = "pending"
		st.Watches[0].ApprovedRev = 0
		ledger.ProposeWatch(st, st.Watches[0], now)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	st20, err := store.ReadSnapshot()
	if err != nil || st20.Version != 20 {
		t.Fatalf("recursive watch must upgrade to v20: version=%d err=%v", st20.Version, err)
	}
	if backups, _ := filepath.Glob(filepath.Join(store.Home, "store.v19-*.json.bak")); len(backups) != 1 {
		t.Fatalf("missing v19 migration backup: %v", backups)
	}
	got := st20.Watches[0]
	if !got.IsRecursive() || got.EffectiveMaxDepth() != 6 || got.EffectiveMaxItems() != 750 {
		t.Fatalf("roundtrip lost recursive config: %+v", got)
	}
	if len(st20.Proposals) != 1 || st20.Proposals[0].WatchReview == nil {
		t.Fatalf("missing watch review: %+v", st20.Proposals)
	}
	review := *st20.Proposals[0].WatchReview
	if !review.Equal(ledger.WatchReviewOf(got)) {
		t.Fatalf("WatchReview mismatch: got=%+v want=%+v", review, ledger.WatchReviewOf(got))
	}
	if !strings.Contains(st20.Proposals[0].Candidates[0].Rule, "scope=recursive; max-depth=6; max-items=750") {
		t.Fatalf("proposal rule missing recursive scope summary: %q", st20.Proposals[0].Candidates[0].Rule)
	}
	mutated := review
	mutated.MaxItems = 1000
	if review.Equal(mutated) {
		t.Fatal("WatchReview.Equal ignored MaxItems change")
	}
	mutated = review
	mutated.MaxDepth = 8
	if review.Equal(mutated) {
		t.Fatal("WatchReview.Equal ignored MaxDepth change")
	}
	mutated = review
	mutated.Scope = ""
	if review.Equal(mutated) {
		t.Fatal("WatchReview.Equal ignored Scope change")
	}
}

func TestWatchRecursiveV20RoundtripAndNewerVersionRejection(t *testing.T) {
	store := ledger.Store{Home: t.TempDir()}
	now := time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)
	cases := []ledger.WatchScopeConfig{
		{},
		{Scope: ledger.WatchScopeRecursive},
		{Scope: ledger.WatchScopeRecursive, MaxDepth: 1, MaxItems: 1},
		{Scope: ledger.WatchScopeRecursive, MaxDepth: 8, MaxItems: 500},
		{Scope: ledger.WatchScopeRecursive, MaxDepth: 5, MaxItems: 1000},
	}
	for i, cfg := range cases {
		id := ledger.Identity{Volume: `C:\`, Serial: 1, FileID: "dir"}
		if err := store.UpdateHot(func(st *ledger.State) error {
			p := ledger.WatchPolicy{
				ID: int64(i + 1), Rev: 1, Path: `C:\work`, Identity: id, Lifespan: "7d",
				Age: ledger.WatchFirstSeen, Consent: ledger.ConsentApproved, ApprovedRev: 1, CreatedAt: now,
			}
			p.ApplyScope(cfg)
			st.Watches = []ledger.WatchPolicy{p}
			return nil
		}); err != nil {
			t.Fatalf("case %d write: %v", i, err)
		}
		got, err := store.ReadSnapshot()
		if err != nil || len(got.Watches) != 1 || !got.Watches[0].ScopeConfig().Equal(cfg) {
			t.Fatalf("case %d roundtrip mismatch: got=%+v want=%+v err=%v", i, got.Watches, cfg, err)
		}
	}
	// Version newer than v20 must be cleanly rejected.
	storePath := filepath.Join(store.Home, "store.json")
	raw, err := os.ReadFile(storePath)
	if err != nil {
		t.Fatal(err)
	}
	future := strings.Replace(string(raw), `"version": 20`, `"version": 21`, 1)
	if future == string(raw) {
		future = strings.Replace(string(raw), `"version":20`, `"version":21`, 1)
	}
	if err := os.WriteFile(storePath, []byte(future), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Read(); err == nil || !strings.Contains(err.Error(), "21") {
		t.Fatalf("future v21 ledger must be rejected: %v", err)
	}
}

func TestWatchCleanEmptyDirsScopeAndV20FourWaySync(t *testing.T) {
	if _, err := ledger.NormalizeWatchScope(ledger.WatchScopeConfig{CleanEmptyDirs: true}); err == nil {
		t.Fatal("expected top-level CleanEmptyDirs to fail validation")
	}
	recOff := ledger.WatchScopeConfig{Scope: ledger.WatchScopeRecursive}
	recOn := ledger.WatchScopeConfig{Scope: ledger.WatchScopeRecursive, CleanEmptyDirs: true}
	if recOff.Equal(recOn) {
		t.Fatal("WatchScopeConfig.Equal must distinguish CleanEmptyDirs")
	}
	if ledger.WatchScopeTighterOrEqual(recOff, recOn) {
		t.Fatal("enabling CleanEmptyDirs must require explicit approval (not tighter)")
	}
	if !ledger.WatchScopeTighterOrEqual(recOn, recOff) {
		t.Fatal("disabling CleanEmptyDirs should tighten cleanup scope")
	}
	now := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	store := ledger.Store{Home: t.TempDir()}
	rootID := ledger.Identity{Volume: `C:\`, Serial: 7, FileID: "00000000000000000000000000000077"}
	if err := store.UpdateGraveyard(func(st *ledger.State) error {
		st.Burials = append(st.Burials, ledger.Burial{
			ID: 1, Path: `C:\work\sub\a.txt`, Grave: `C:\work\.obituary\graveyard\1\a.txt`,
			Identity:    &ledger.Identity{Volume: `C:\`, Serial: 7, FileID: "00000000000000000000000000000011"},
			GraveID:     &ledger.Identity{Volume: `C:\`, Serial: 7, FileID: "00000000000000000000000000000022"},
			WatchID:     9,
			WatchRootID: &rootID,
			Size:        42, BuriedAt: now, PurgeAt: now.Add(7 * 24 * time.Hour), Reason: ledger.ReasonExpired,
		})
		st.NextID = 2
		return nil
	}); err != nil {
		t.Fatalf("write WatchRootID burial: %v", err)
	}
	stSummary, summary, err := store.ReadSummary()
	if err != nil {
		t.Fatalf("ReadSummary with WatchRootID failed (check DisallowUnknownFields sync): %v", err)
	}
	if stSummary.Version != 20 || summary.Count != 1 || summary.Bytes != 42 {
		t.Fatalf("unexpected v20 summary: version=%d summary=%+v", stSummary.Version, summary)
	}
	full, err := store.Read()
	if err != nil || len(full.Burials) != 1 || full.Burials[0].WatchRootID == nil || *full.Burials[0].WatchRootID != rootID {
		t.Fatalf("WatchRootID roundtrip failed: err=%v burials=%+v", err, full.Burials)
	}
	// WatchReview must bind CleanEmptyDirs and trigger v20 upgrade on its own.
	p := ledger.WatchPolicy{
		ID: 2, Rev: 1, Path: `C:\work`, Identity: rootID, Lifespan: "7d", Age: ledger.WatchFirstSeen,
		Scope: ledger.WatchScopeRecursive, CleanEmptyDirs: true, CreatedAt: now,
	}
	rev1 := ledger.WatchReviewOf(p)
	rev2 := rev1
	rev2.CleanEmptyDirs = false
	if rev1.Equal(rev2) {
		t.Fatal("WatchReview.Equal must distinguish CleanEmptyDirs")
	}
	prop := ledger.WatchProposal(p, 3)
	if !strings.Contains(prop.Candidates[0].Rule, "clean-empty-dirs=true") {
		t.Fatalf("WatchProposal rule missing clean-empty-dirs=true: %q", prop.Candidates[0].Rule)
	}
	// EmptyDir item triggers v20 upgrade even without other v20 markers.
	itemStore := ledger.Store{Home: t.TempDir()}
	if err := itemStore.UpdateHot(func(st *ledger.State) error {
		st.Items = []ledger.Item{{
			ID: 1, Rev: 1, Path: `C:\work\empty`, IsDir: true, CreatedAt: now, ExpiresAt: now.Add(24 * time.Hour),
			Source: ledger.SourceWatch, WatchID: 2,
			Watch: &ledger.WatchTiming{Age: ledger.WatchFirstSeen, Lifespan: "1d", Automatic: now.Add(24 * time.Hour), StableSince: now, EmptyDir: true, EmptySince: now},
		}}
		st.NextID = 2
		return nil
	}); err != nil {
		t.Fatalf("write EmptyDir item: %v", err)
	}
	gotItemStore, err := itemStore.ReadSnapshot()
	if err != nil || gotItemStore.Version != 20 || !gotItemStore.Items[0].Watch.EmptyDir || !gotItemStore.Items[0].Watch.EmptySince.Equal(now) {
		t.Fatalf("EmptyDir v20 roundtrip failed: err=%v st=%+v", err, gotItemStore)
	}
}
