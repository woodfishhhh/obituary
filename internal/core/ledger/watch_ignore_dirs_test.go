package ledger_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

func TestNormalizeWatchIgnoreDirValidationAndCanonicalization(t *testing.T) {
	valid := map[string]string{
		"deps":                 "deps",
		"deps/":                "deps",
		"  ./deps/  ":          "deps",
		"/deps":                "/deps",
		"/deps/":               "/deps",
		`android\ndk\deps\`:    "android/ndk/deps",
		"/android/ndk/deps/":   "android/ndk/deps",
		"./android//ndk///tmp": "android/ndk/tmp",
		"**/vendor/":           "**/vendor",
		"/**/node_modules":     "**/node_modules",
		"cache/*/deps":         "cache/*/deps",
		"My SDK/v1/deps":       "My SDK/v1/deps",
		"sdk/[0-9]/deps":       "sdk/[0-9]/deps",
	}
	for in, want := range valid {
		got, err := ledger.NormalizeWatchIgnoreDir(in)
		if err != nil || got != want {
			t.Errorf("NormalizeWatchIgnoreDir(%q) = (%q, %v), want (%q, nil)", in, got, err, want)
		}
		// Idempotency check.
		again, err := ledger.NormalizeWatchIgnoreDir(got)
		if err != nil || again != got {
			t.Errorf("NormalizeWatchIgnoreDir not idempotent for %q: (%q, %v)", got, again, err)
		}
	}

	invalid := []string{
		"", "   ", ".", "..", "/", "./", "../deps", "a/../b", "a/./b", "a/..",
		`C:\sdk\deps`, "C:deps", "D:/deps", "deps:stream",
		`\\server\share\deps`, "//server/share/deps", `/\server/share`,
		"deps\nother", "deps\rother", "deps\tother", "deps\x00other",
		"cache/[unclosed/deps", "cache/[z-a]/deps",
		"[a/b]", "a/[b/c]/d", "[!a/b]", "sdk/[^0/9]/deps",
		strings.Repeat("a", 513),
	}
	for _, in := range invalid {
		if got, err := ledger.NormalizeWatchIgnoreDir(in); err == nil {
			t.Errorf("NormalizeWatchIgnoreDir(%q) accepted as %q, want error", in, got)
		}
	}
}

func TestNormalizeWatchIgnoreDirsPropertyInvariants(t *testing.T) {
	rng := rand.New(rand.NewPCG(35, 524))
	segPool := []string{"android", "ndk", "deps", "vendor", "cache", "v1", "My Folder", "*", "?", "[0-9]", "**"}
	badInject := []string{"..", ".", ":", "\x00", "\n", "\r", "[unclosed"}

	// Property 1: Normalization is always idempotent and sorted/deduplicated.
	for range 200 {
		n := 1 + rng.IntN(4)
		var raw []string
		for range n {
			depth := 1 + rng.IntN(4)
			segs := make([]string, depth)
			for i := range depth {
				segs[i] = segPool[rng.IntN(len(segPool))]
			}
			p := strings.Join(segs, "/")
			if rng.IntN(2) == 0 {
				p = "/" + p
			}
			if rng.IntN(2) == 0 {
				p += "/"
			}
			raw = append(raw, p)
		}
		norm, err := ledger.NormalizeWatchIgnoreDirs(raw)
		if err != nil {
			t.Fatalf("unexpected error for %v: %v", raw, err)
		}
		again, err := ledger.NormalizeWatchIgnoreDirs(norm)
		if err != nil || !slices.Equal(norm, again) {
			t.Fatalf("not idempotent: %v -> %v (%v)", norm, again, err)
		}
		if !slices.IsSorted(norm) {
			t.Fatalf("not sorted: %v", norm)
		}

		// Property 2: CanMatchUnder soundness & MatchesPath monotonicity.
		matcher, err := ledger.CompileWatchIgnoreDirs(norm)
		if err != nil {
			t.Fatalf("compile %v: %v", norm, err)
		}
		dirSegs := []string{"android", "ndk", "deps", "vendor", "cache", "v1", "other", "5"}
		for range 15 {
			depth := 1 + rng.IntN(4)
			parts := make([]string, depth)
			for i := range depth {
				parts[i] = dirSegs[rng.IntN(len(dirSegs))]
			}
			full := strings.Join(parts, "/")
			if _, matched := matcher.MatchesDir(full); matched {
				// Every strict ancestor must report either MatchesDir or CanMatchUnder!
				for k := 1; k < len(parts); k++ {
					anc := strings.Join(parts[:k], "/")
					_, ancMatch := matcher.MatchesDir(anc)
					if !ancMatch && !matcher.CanMatchUnder(anc) {
						t.Fatalf("soundness violated: patterns=%v matched=%q but ancestor=%q has CanMatchUnder=false", norm, full, anc)
					}
				}
				// Monotonicity: every child file and dir inside full is also protected.
				if _, ok := matcher.MatchesPath(full+"/child.bin", false); !ok {
					t.Fatalf("monotonicity violated for file inside %q (patterns=%v)", full, norm)
				}
				if _, ok := matcher.MatchesPath(full+"/sub/deep", true); !ok {
					t.Fatalf("monotonicity violated for subdir inside %q (patterns=%v)", full, norm)
				}
			}
		}
	}

	// Property 3: Any unsafe injection is strictly rejected.
	for _, bad := range badInject {
		candidates := []string{bad, "a/" + bad, "a/" + bad + "/b"}
		if bad != "." {
			// Leading "./" is intentionally stripped as a relative prefix;
			// standalone "." and inner "/." segments remain rejected above.
			candidates = append(candidates, bad+"/b")
		}
		for _, candidate := range candidates {
			if got, err := ledger.NormalizeWatchIgnoreDir(candidate); err == nil {
				t.Fatalf("unsafe pattern %q accepted as %q", candidate, got)
			}
		}
	}
}

func TestWatchIgnoreMatcherStaticAncestorsAndPruning(t *testing.T) {
	matcher, err := ledger.CompileWatchIgnoreDirs([]string{"android/ndk/deps", "/top-keep", "cache/*/deps", "**/vendor"})
	if err != nil {
		t.Fatalf("CompileWatchIgnoreDirs: %v", err)
	}
	if !matcher.IsStaticAncestor("android") || !matcher.IsStaticAncestor("android/ndk") {
		t.Fatal("expected android and android/ndk to be static ancestors")
	}
	if matcher.IsStaticAncestor("android/ndk/deps") || matcher.IsStaticAncestor("ios-sdk") || matcher.IsStaticAncestor("top-keep") {
		t.Fatal("unexpected static ancestor match")
	}
	// /top-keep is anchored to root: matches top-keep, not sub/top-keep.
	if _, ok := matcher.MatchesDir("top-keep"); !ok {
		t.Fatal("/top-keep must match top-keep")
	}
	if _, ok := matcher.MatchesDir("sub/top-keep"); ok {
		t.Fatal("/top-keep must not match sub/top-keep")
	}
	// Regular file named "top-keep" is NOT matched by directory-only IgnoreDirs.
	if _, ok := matcher.MatchesPath("top-keep", false); ok {
		t.Fatal("directory-only rule must not match regular file at root")
	}

	// Verify SkipDir pruning: put 80 files inside protected deps/ with limit=10.
	root := t.TempDir()
	target := filepath.Join(root, "sdk-v1")
	depsDir := filepath.Join(target, "deps")
	if err := os.MkdirAll(depsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := range 80 {
		if err := os.WriteFile(filepath.Join(depsDir, fmt.Sprintf("lib-%03d.a", i)), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	m2, err := ledger.CompileWatchIgnoreDirs([]string{"deps"})
	if err != nil {
		t.Fatal(err)
	}
	probe, err := m2.HasProtectedDescendant(context.Background(), target, "sdk-v1", 10)
	if err != nil || !probe.Found || probe.Rule != "deps" || probe.Visited > 5 {
		t.Fatalf("expected SkipDir pruning with tiny visited count, got probe=%+v err=%v", probe, err)
	}

	// Verify fail-closed when non-protected directory exceeds walk limit.
	crowded := filepath.Join(root, "crowded")
	if err := os.MkdirAll(crowded, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := range 25 {
		if err := os.WriteFile(filepath.Join(crowded, fmt.Sprintf("f-%02d.tmp", i)), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	probe, err = m2.HasProtectedDescendant(context.Background(), crowded, "crowded", 10)
	if !errors.Is(err, ledger.ErrWatchIgnoreWalkLimit) || probe.Found {
		t.Fatalf("expected ErrWatchIgnoreWalkLimit, got probe=%+v err=%v", probe, err)
	}
}

func TestWatchFiltersTighterOrEqualAndPatchWithIgnoreDirs(t *testing.T) {
	if !ledger.WatchFiltersTighterOrEqual(ledger.WatchFilters{}, ledger.WatchFilters{IgnoreDirs: []string{"deps"}}) {
		t.Fatal("adding ignoreDirs must tighten")
	}
	if !ledger.WatchFiltersTighterOrEqual(
		ledger.WatchFilters{IgnoreDirs: []string{"deps"}},
		ledger.WatchFilters{IgnoreDirs: []string{"android/ndk/deps", "deps"}},
	) {
		t.Fatal("adding another ignoreDir must tighten")
	}
	if ledger.WatchFiltersTighterOrEqual(
		ledger.WatchFilters{IgnoreDirs: []string{"android/ndk/deps", "deps"}},
		ledger.WatchFilters{IgnoreDirs: []string{"deps"}},
	) {
		t.Fatal("removing an ignoreDir must widen")
	}

	base := ledger.WatchFilters{IgnoreDirs: []string{"deps"}, IgnoreExts: []string{".pdf"}}
	nextDirs := []string{"android/ndk/deps"}
	got, err := (ledger.WatchFilterPatch{IgnoreDirs: &nextDirs}).Apply(base)
	if err != nil || !slices.Equal(got.IgnoreDirs, []string{"android/ndk/deps"}) || !slices.Equal(got.IgnoreExts, []string{".pdf"}) {
		t.Fatalf("partial IgnoreDirs patch failed: %+v %v", got, err)
	}
}

func TestLedgerV19IgnoreDirsVersionGuardAndV18RollbackCompat(t *testing.T) {
	store := ledger.Store{Home: t.TempDir()}
	now := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)

	// 1. Seed a ledger with burials and a WatchPolicy WITHOUT IgnoreDirs -> stays v18.
	wantBurial := ledger.Burial{
		ID:       1,
		Path:     filepath.Join(store.Home, "old.tmp"),
		Grave:    filepath.Join(store.Home, "graveyard", "1-grave", "old.tmp"),
		Size:     128,
		BuriedAt: now,
		PurgeAt:  now.Add(7 * 24 * time.Hour),
		Reason:   ledger.ReasonBury,
		Source:   "cli",
		Identity: &ledger.Identity{Volume: `C:\`, Serial: 1, FileID: "0001"},
		GraveID:  &ledger.Identity{Volume: `C:\`, Serial: 1, FileID: "0002"},
	}
	if err := store.UpdateGraveyard(func(st *ledger.State) error {
		st.Burials = append(st.Burials, wantBurial)
		st.Watches = append(st.Watches, ledger.WatchPolicy{
			ID: 2, Rev: 1, Path: `C:\SDKCache`,
			Identity: ledger.Identity{Volume: `C:\`, Serial: 1, FileID: "0003"},
			Lifespan: "14d", Age: ledger.WatchFirstSeen, Consent: ledger.ConsentApproved, ApprovedRev: 1,
		})
		st.NextID = 3
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	st18, err := store.ReadSnapshot()
	if err != nil || st18.Version != 18 {
		t.Fatalf("ledger without IgnoreDirs should remain v18: version=%d err=%v", st18.Version, err)
	}

	// 2. Adding IgnoreDirs via UpdateHot upgrades to v19, preserves ALL burials,
	// and writes a v18 rollback backup.
	if err := store.UpdateHot(func(st *ledger.State) error {
		st.Watches[0].IgnoreDirs = []string{"android/ndk/deps"}
		st.Watches[0].Rev++
		st.Watches[0].ApprovedRev = st.Watches[0].Rev
		return nil
	}); err != nil {
		t.Fatalf("UpdateHot adding IgnoreDirs: %v", err)
	}
	st19, err := store.ReadSnapshot()
	if err != nil || st19.Version != 19 {
		t.Fatalf("ledger with IgnoreDirs must upgrade to v19: version=%d err=%v", st19.Version, err)
	}
	if !reflect.DeepEqual(st19.Burials, []ledger.Burial{wantBurial}) {
		t.Fatalf("v18->v19 upgrade lost burial evidence: got=%+v want=%+v", st19.Burials, wantBurial)
	}
	if !slices.Equal(st19.Watches[0].IgnoreDirs, []string{"android/ndk/deps"}) {
		t.Fatalf("IgnoreDirs not persisted: %+v", st19.Watches[0])
	}
	backups, _ := filepath.Glob(filepath.Join(store.Home, "store.v18-*.json.bak"))
	if len(backups) != 1 {
		t.Fatalf("expected one v18 rollback backup, got %v", backups)
	}

	// 3. Fast paths (ReadCommittedHot, ReadSummary, Inspect, subsequent UpdateHot) work on v19.
	if hot, err := store.ReadCommittedHot(); err != nil || hot.Version != 19 {
		t.Fatalf("ReadCommittedHot on v19: version=%d err=%v", hot.Version, err)
	}
	if sumState, sum, err := store.ReadSummary(); err != nil || sumState.Version != 19 || sum.Count != 1 {
		t.Fatalf("ReadSummary on v19: version=%d sum=%+v err=%v", sumState.Version, sum, err)
	}
	if err := store.UpdateHot(func(st *ledger.State) error {
		st.Watches[0].IgnoreDirs = append(st.Watches[0].IgnoreDirs, "**/vendor")
		return nil
	}); err != nil {
		t.Fatalf("subsequent UpdateHot on v19: %v", err)
	}

	// 4. Verify on-disk JSON header version is 19 so an older v18 binary rejects it
	// with newerStoreError instead of silently dropping ignoreDirs on write.
	raw, err := os.ReadFile(filepath.Join(store.Home, "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	var hdr struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(raw, &hdr); err != nil || hdr.Version != 19 {
		t.Fatalf("on-disk store.json header version = %d (err=%v), want 19", hdr.Version, err)
	}
}
