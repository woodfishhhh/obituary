package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/scanner"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

func setIsolatedTempEnv(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEMP", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TMPDIR", dir)
}

func writeAged(t *testing.T, path, content string, modTime time.Time) {
	t.Helper()
	write(t, path, content)
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
}

func TestScanSpaceRadarExcludesTrackedSparedAndGuardRefused(t *testing.T) {
	a, root := fixture(t)
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	old := now.Add(-20 * 24 * time.Hour)
	a.deps.Now = func() time.Time { return now }
	a.deps.Service.Now = a.deps.Now

	userHome := filepath.Join(root, "user")
	downloads := filepath.Join(userHome, "Downloads")
	tempDir := filepath.Join(root, "isolated-temp")
	setIsolatedTempEnv(t, tempDir)

	// Empty scan must serialize empty arrays, never null.
	emptyRep, err := a.ScanSpaceRadar(SpaceRadarOptions{})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := json.Marshal(emptyRep)
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`"(items|scannedRoots)":null`).Match(raw) {
		t.Fatalf("ScanSpaceRadar emitted null array: %s", raw)
	}

	tracked := filepath.Join(downloads, "tracked-setup.exe")
	spared := filepath.Join(downloads, "spared-setup.exe")
	candidate := filepath.Join(downloads, "free-setup.exe")
	staleTemp := filepath.Join(tempDir, "stale-cache.tmp")

	writeAged(t, tracked, "tracked-binary", old)
	writeAged(t, spared, "spared-binary", old)
	writeAged(t, candidate, "free-binary", old)
	writeAged(t, staleTemp, "temp-payload", old)

	// Track one file via API.Add, spare another via Service.SparePaths.
	addReply, err := a.Add([]string{tracked}, "7d", "keep tracked")
	if err != nil || addReply.AddedCount != 1 {
		t.Fatalf("Add failed: %+v %v", addReply, err)
	}
	if _, err := a.deps.Service.SparePaths([]string{spared}); err != nil {
		t.Fatalf("SparePaths failed: %v", err)
	}

	rep, err := a.ScanSpaceRadar(SpaceRadarOptions{IncludeTemp: false})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Items) != 1 || filepath.Clean(rep.Items[0].Path) != filepath.Clean(candidate) {
		t.Fatalf("expected only %s, got %+v", candidate, rep.Items)
	}

	// Applying a 7-day lifespan via Add removes it from subsequent radar scans.
	added, err := a.Add([]string{rep.Items[0].Path}, "7d", "space-radar")
	if err != nil || added.AddedCount != 1 {
		t.Fatalf("Add candidate failed: %+v %v", added, err)
	}
	afterAdd, err := a.ScanSpaceRadar(SpaceRadarOptions{IncludeTemp: false})
	if err != nil {
		t.Fatal(err)
	}
	if len(afterAdd.Items) != 0 {
		t.Fatalf("candidate still surfaced after Add: %+v", afterAdd.Items)
	}

	// If Guard.System blocks TempDir (e.g. C:\Windows\Temp or /var/folders),
	// ScanSpaceRadar must filter it out rather than emitting unburiable fakes.
	a.deps.Service.Guard.System = append(a.deps.Service.Guard.System, tempDir)
	blockedRep, err := a.ScanSpaceRadar(SpaceRadarOptions{IncludeTemp: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(blockedRep.Items) != 0 {
		t.Fatalf("Guard-refused temp candidate must not be returned: %+v", blockedRep.Items)
	}
}

func TestScanSpaceRadarTempCandidateBuryAndResurrectE2E(t *testing.T) {
	a, root := fixture(t)
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	old := now.Add(-15 * 24 * time.Hour)
	a.deps.Now = func() time.Time { return now }
	a.deps.Service.Now = a.deps.Now

	// Mirror real Windows layout where %TEMP% lives inside %LOCALAPPDATA%\Temp
	// and Guard protects LOCALAPPDATA in Keep (not System) while home is in System.
	profile := filepath.Join(root, "profile")
	localAppData := filepath.Join(profile, "AppData", "Local")
	tempDir := filepath.Join(localAppData, "Temp")
	setIsolatedTempEnv(t, tempDir)

	home := a.deps.Service.Store.Home
	g := guard.Guard{
		Keep:   []string{profile, localAppData, filepath.Join(profile, "Downloads"), filepath.Join(profile, "Desktop"), home},
		System: []string{home},
	}.WithCanonical(winfs.Canonical)
	a.deps.Service.Guard = g

	staleFile := filepath.Join(tempDir, "old-installer-cache.tmp")
	staleDir := filepath.Join(tempDir, "old-unpack-dir")
	staleNested := filepath.Join(staleDir, "payload.bin")

	writeAged(t, staleFile, "stale-temp-file-body", old)
	writeAged(t, staleNested, "stale-nested-dir-body", old)
	if err := os.Chtimes(staleDir, old, old); err != nil {
		t.Fatal(err)
	}

	rep, err := a.ScanSpaceRadar(SpaceRadarOptions{IncludeTemp: true})
	if err != nil {
		t.Fatalf("ScanSpaceRadar failed: %v", err)
	}
	if len(rep.Items) != 2 {
		t.Fatalf("expected 2 temp candidates, got %d: %+v", len(rep.Items), rep.Items)
	}
	paths := make([]string, 0, len(rep.Items))
	for _, it := range rep.Items {
		if it.Category != scanner.CategoryTemp {
			t.Fatalf("expected temp category, got %+v", it)
		}
		paths = append(paths, it.Path)
	}

	// Bury discovered temp candidates into the isolated graveyard via API.BuryPaths.
	buried, err := a.BuryPaths(paths, "space-radar")
	if err != nil {
		t.Fatalf("BuryPaths failed: %v", err)
	}
	if buried.BuriedCount != 2 || buried.ProtectedCount != 0 || buried.FailedCount != 0 || buried.Error != "" {
		t.Fatalf("unexpected BuryPaths reply: %+v", buried)
	}
	if len(buried.BuriedIDs) != 2 {
		t.Fatalf("expected 2 buried IDs, got %+v", buried.BuriedIDs)
	}
	for _, p := range []string{staleFile, staleDir} {
		if _, statErr := os.Lstat(p); !os.IsNotExist(statErr) {
			t.Fatalf("buried path %s still exists: %v", p, statErr)
		}
	}

	// Resurrect both back to their original %TEMP% paths and verify contents.
	refs := make([]string, len(buried.BuriedIDs))
	for i, id := range buried.BuriedIDs {
		refs[i] = strconv.FormatInt(id, 10)
	}
	resurrected, err := a.Resurrect(refs)
	if err != nil || resurrected.Error != "" || len(resurrected.Results) != 2 {
		t.Fatalf("Resurrect failed: %+v %v", resurrected, err)
	}
	for _, r := range resurrected.Results {
		if r.Error != "" {
			t.Fatalf("resurrect item failed: %+v", r)
		}
	}
	gotFile, err := os.ReadFile(staleFile)
	if err != nil || string(gotFile) != "stale-temp-file-body" {
		t.Fatalf("restored temp file mismatch: %q %v", string(gotFile), err)
	}
	gotNested, err := os.ReadFile(staleNested)
	if err != nil || string(gotNested) != "stale-nested-dir-body" {
		t.Fatalf("restored temp dir payload mismatch: %q %v", string(gotNested), err)
	}
}

func createSizedAged(t *testing.T, path string, size int64, modTime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if size > 0 {
		if err := f.Truncate(size); err != nil {
			_ = f.Close()
			t.Fatal(err)
		}
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
}

func TestScanSpaceRadarRespectsApprovedWatchFilters(t *testing.T) {
	a, root := fixture(t)
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	old := now.Add(-20 * 24 * time.Hour)
	a.deps.Now = func() time.Time { return now }
	a.deps.Service.Now = a.deps.Now

	userHome := filepath.Join(root, "user")
	downloads := filepath.Join(userHome, "Downloads")
	setIsolatedTempEnv(t, filepath.Join(root, "isolated-temp"))

	largePDF := filepath.Join(downloads, "architecture-spec.pdf")
	nestedPDF := filepath.Join(downloads, "sub", "contract-archive.PDF")
	oversizeISO := filepath.Join(downloads, "ubuntu-desktop.iso")
	installer := filepath.Join(downloads, "old-setup.exe")

	createSizedAged(t, largePDF, 150<<20, old)
	createSizedAged(t, nestedPDF, 120<<20, old)
	createSizedAged(t, oversizeISO, 520<<20, old)
	createSizedAged(t, installer, 40<<20, old)

	if _, err := a.deps.Service.SetWatchApprovedWithFilters(downloads, "30d", ledger.WatchFirstSeen, ledger.WatchFilters{
		IgnoreExts:   []string{".pdf"},
		MaxSizeBytes: 500 << 20,
	}); err != nil {
		t.Fatalf("SetWatchApprovedWithFilters: %v", err)
	}

	rep, err := a.ScanSpaceRadar(SpaceRadarOptions{IncludeTemp: false})
	if err != nil {
		t.Fatalf("ScanSpaceRadar: %v", err)
	}
	if len(rep.Items) != 1 || filepath.Clean(rep.Items[0].Path) != filepath.Clean(installer) {
		t.Fatalf("expected only unprotected installer %s, got %+v", installer, rep.Items)
	}
}

func TestScanSpaceRadarDiscoversAppFoldersAndRespectsWatchFiltersAndChatDBSafety(t *testing.T) {
	a, root := fixture(t)
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	old40 := now.Add(-40 * 24 * time.Hour)
	old20 := now.Add(-20 * 24 * time.Hour)
	fresh := now.Add(-1 * 24 * time.Hour)
	a.deps.Now = func() time.Time { return now }
	a.deps.Service.Now = a.deps.Now

	userHome := filepath.Join(root, "user")
	downloads := filepath.Join(userHome, "Downloads")
	setIsolatedTempEnv(t, filepath.Join(root, "isolated-temp"))

	// Build realistic WeChat 3.x and QQ FileRecv trees under isolated OBIT_USER_HOME.
	wechatFileDir := filepath.Join(userHome, "Documents", "WeChat Files", "wxid_demo", "FileStorage", "File")
	wechatChatDB := filepath.Join(userHome, "Documents", "WeChat Files", "wxid_demo", "Msg", "Multi", "MSG0.db")
	qqFileRecv := filepath.Join(userHome, "Documents", "Tencent Files", "10001", "FileRecv")

	wechatOldVideo := filepath.Join(wechatFileDir, "2026-10", "demo-review.mp4")
	wechatProtectedPDF := filepath.Join(wechatFileDir, "2026-10", "contract.pdf")
	wechatExtractedZip := filepath.Join(wechatFileDir, "2026-11", "assets.zip")
	wechatSparedVideo := filepath.Join(wechatFileDir, "2026-10", "spared-clip.mp4")
	qqBigISO := filepath.Join(qqFileRecv, "distro.iso")
	downloadsExtracted := filepath.Join(downloads, "sdk-bundle.tar.gz")

	createSizedAged(t, wechatOldVideo, 20<<20, old40)
	createSizedAged(t, wechatProtectedPDF, 20<<20, old40)
	createSizedAged(t, wechatExtractedZip, 2<<20, fresh)
	createSizedAged(t, filepath.Join(wechatFileDir, "2026-11", "assets", "logo.png"), 128, fresh)
	createSizedAged(t, wechatSparedVideo, 25<<20, old40)
	createSizedAged(t, wechatChatDB, 200<<20, old40)
	createSizedAged(t, qqBigISO, 120<<20, old20)
	createSizedAged(t, downloadsExtracted, 3<<20, fresh)
	createSizedAged(t, filepath.Join(downloads, "sdk-bundle", "README.md"), 64, fresh)

	// Protect .pdf via approved WatchPolicy on WeChat receive dir, and spare one video.
	if _, err := a.deps.Service.SetWatchApprovedWithFilters(wechatFileDir, "30d", ledger.WatchModified, ledger.WatchFilters{
		IgnoreExts: []string{".pdf"},
	}); err != nil {
		t.Fatalf("SetWatchApprovedWithFilters: %v", err)
	}
	if _, err := a.deps.Service.SparePaths([]string{wechatSparedVideo}); err != nil {
		t.Fatalf("SparePaths: %v", err)
	}

	rep, err := a.ScanSpaceRadar(SpaceRadarOptions{IncludeTemp: false})
	if err != nil {
		t.Fatalf("ScanSpaceRadar: %v", err)
	}

	byPath := make(map[string]scanner.Item, len(rep.Items))
	for _, it := range rep.Items {
		byPath[filepath.Clean(it.Path)] = it
	}

	if _, bad := byPath[filepath.Clean(wechatChatDB)]; bad {
		t.Fatalf("WeChat chat database must never be surfaced: %+v", rep.Items)
	}
	if _, bad := byPath[filepath.Clean(wechatProtectedPDF)]; bad {
		t.Fatalf("WatchPolicy-ignored PDF must not be surfaced: %+v", rep.Items)
	}
	if _, bad := byPath[filepath.Clean(wechatSparedVideo)]; bad {
		t.Fatalf("spared WeChat file must not be surfaced: %+v", rep.Items)
	}

	want := map[string]struct {
		cat    scanner.Category
		appKey string
		reason string
	}{
		filepath.Clean(wechatOldVideo):     {scanner.CategoryApp, "wechat", ""},
		filepath.Clean(wechatExtractedZip): {scanner.CategoryApp, "wechat", scanner.ReasonExtractedArchive},
		filepath.Clean(qqBigISO):           {scanner.CategoryApp, "qq", ""},
		filepath.Clean(downloadsExtracted): {scanner.CategoryArchives, "", scanner.ReasonExtractedArchive},
	}
	if len(byPath) != len(want) {
		t.Fatalf("matched %d items, want %d: %+v", len(byPath), len(want), rep.Items)
	}
	for p, w := range want {
		it, ok := byPath[p]
		if !ok {
			t.Fatalf("missing expected item %s in %+v", p, rep.Items)
		}
		if it.Category != w.cat || it.AppKey != w.appKey || it.Reason != w.reason {
			t.Fatalf("%s = %+v, want %+v", p, it, w)
		}
	}
}

func TestRadarExcludesWatchIgnoreDirsAndDescendants(t *testing.T) {
	root := t.TempDir()
	sdkRoot := filepath.Join(root, "sdk-cache")
	protectedDir := filepath.Join(sdkRoot, "android", "ndk", "deps")
	protectedDeepFile := filepath.Join(protectedDir, "sub", "huge-sdk.zip")
	siblingFile := filepath.Join(sdkRoot, "android", "ndk", "temp", "old.exe")
	ancestorDir := filepath.Join(sdkRoot, "android", "ndk")
	write(t, protectedDeepFile, "keep")
	write(t, siblingFile, "cleanable")

	fs := winfs.FS{}
	id, err := fs.Identify(sdkRoot)
	if err != nil {
		t.Fatal(err)
	}
	st := &ledger.State{
		Watches: []ledger.WatchPolicy{{
			ID: 1, Rev: 1, ApprovedRev: 1, Consent: ledger.ConsentApproved,
			Path: sdkRoot, Identity: id, Lifespan: "14d", Age: ledger.WatchFirstSeen,
			IgnoreDirs: []string{"android/ndk/deps"},
		}},
	}
	snap := buildRadarSnapshot(st, filepath.Join(root, "home"), filepath.Join(root, "cfg"), guard.Guard{}, fs)
	if !snap.excludedByWatchRule(protectedDir, true) {
		t.Fatal("protected directory must be excluded from Space Radar")
	}
	if !snap.excludedByWatchRule(protectedDeepFile, false) {
		t.Fatal("file deeply nested inside protected directory must be excluded from Space Radar")
	}
	if !snap.excludedByWatchRule(ancestorDir, true) {
		t.Fatal("ancestor directory containing protected subfolder must be excluded from Space Radar")
	}
	if snap.excludedByWatchRule(siblingFile, false) {
		t.Fatal("sibling file outside protected directory should remain eligible in Space Radar")
	}
}

func TestRadarFailsClosedOnInvalidWatchIgnoreDirs(t *testing.T) {
	root := t.TempDir()
	sdkRoot := filepath.Join(root, "sdk-cache")
	insideFile := filepath.Join(sdkRoot, "android", "temp.exe")
	outsideFile := filepath.Join(root, "other", "free.exe")
	write(t, insideFile, "inside")
	write(t, outsideFile, "outside")

	fs := winfs.FS{}
	id, err := fs.Identify(sdkRoot)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a hand-edited or legacy malformed IgnoreDirs pattern in state.
	st := &ledger.State{
		Watches: []ledger.WatchPolicy{{
			ID: 1, Rev: 1, ApprovedRev: 1, Consent: ledger.ConsentApproved,
			Path: sdkRoot, Identity: id, Lifespan: "14d", Age: ledger.WatchFirstSeen,
			IgnoreDirs: []string{"[a/b]"},
		}},
	}
	snap := buildRadarSnapshot(st, filepath.Join(root, "home"), filepath.Join(root, "cfg"), guard.Guard{}, fs)
	if !snap.excludedByWatchRule(insideFile, false) {
		t.Fatal("invalid IgnoreDirs must fail closed and exclude paths inside the watched folder")
	}
	if snap.excludedByWatchRule(outsideFile, false) {
		t.Fatal("invalid IgnoreDirs on one policy must not exclude unrelated outside paths")
	}
}

func TestRadarRelInsideUnicodeCaseFolding(t *testing.T) {
	// Turkish dotted capital I (U+0130, 2 UTF-8 bytes) expands to 3 bytes under
	// strings.ToLower; rune-by-rune folding must never panic or misalign slices.
	root := filepath.Join(`C:\`, "\u0130stanbul", "sdk")
	target := filepath.Join(root, "android", "ndk", "deps")
	rel, ok := radarRelInside(root, target)
	if !ok || rel != "android/ndk/deps" {
		t.Fatalf("radarRelInside with U+0130 = (%q, %v), want (android/ndk/deps, true)", rel, ok)
	}
	if !radarSameOrAncestor(root, target) || !radarSameOrAncestor(root, root) {
		t.Fatal("radarSameOrAncestor failed with U+0130 path")
	}
	if radarSameOrAncestor(root, root+"2") {
		t.Fatal("radarSameOrAncestor matched sibling prefix without separator")
	}
}
