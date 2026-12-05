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
