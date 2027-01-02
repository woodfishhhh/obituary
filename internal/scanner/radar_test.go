package scanner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func createAgedFile(t *testing.T, path string, size int64, modTime time.Time) {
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

func setDirAge(t *testing.T, dir string, modTime time.Time) {
	t.Helper()
	if err := os.Chtimes(dir, modTime, modTime); err != nil {
		t.Fatal(err)
	}
}

func byPath(items []Item) map[string]Item {
	m := make(map[string]Item, len(items))
	for _, it := range items {
		m[filepath.Clean(it.Path)] = it
	}
	return m
}

func TestScanClassifiesAllFiveCategoriesAndThresholds(t *testing.T) {
	root := t.TempDir()
	downloads := filepath.Join(root, "Downloads")
	desktop := filepath.Join(root, "Desktop")
	screenshots := filepath.Join(root, "Pictures", "Screenshots")
	tempDir := filepath.Join(root, "Temp")

	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	daysAgo := func(d int) time.Time { return now.Add(-time.Duration(d) * 24 * time.Hour) }

	// Installers: >= 7d matched, < 7d skipped.
	oldExe := filepath.Join(downloads, "setup-old.exe")
	freshMsi := filepath.Join(downloads, "setup-fresh.msi")
	createAgedFile(t, oldExe, 20<<20, daysAgo(10))
	createAgedFile(t, freshMsi, 20<<20, daysAgo(3))

	// Archives: >= 14d AND >= 5 MiB matched; small or fresh skipped.
	oldZip := filepath.Join(downloads, "bundle.zip")
	smallZip := filepath.Join(downloads, "tiny.zip")
	freshZip := filepath.Join(downloads, "recent.7z")
	createAgedFile(t, oldZip, 12<<20, daysAgo(20))
	createAgedFile(t, smallZip, 2<<20, daysAgo(20))
	createAgedFile(t, freshZip, 12<<20, daysAgo(5))

	// Large files: >= 100 MiB AND >= 14d matched; smaller or newer skipped.
	bigVideo := filepath.Join(downloads, "sub", "recording.mkv")
	subLarge := filepath.Join(downloads, "almost-big.bin")
	freshBig := filepath.Join(downloads, "fresh-big.iso")
	createAgedFile(t, bigVideo, 150<<20, daysAgo(21))
	createAgedFile(t, subLarge, 80<<20, daysAgo(21))
	createAgedFile(t, freshBig, 150<<20, daysAgo(4))

	// Screenshots: >= 30d in ScreenshotsDir or screenshot-named on Desktop.
	oldShot := filepath.Join(screenshots, "img001.png")
	freshShot := filepath.Join(screenshots, "img002.png")
	desktopShot := filepath.Join(desktop, "Screenshot 2026-10-01.png")
	desktopNormalImg := filepath.Join(desktop, "wallpaper.png")
	createAgedFile(t, oldShot, 3<<20, daysAgo(40))
	createAgedFile(t, freshShot, 3<<20, daysAgo(10))
	createAgedFile(t, desktopShot, 2<<20, daysAgo(35))
	createAgedFile(t, desktopNormalImg, 2<<20, daysAgo(45))

	// Temp: >= 7d file and stale subdir when IncludeTemp=true.
	oldTmp := filepath.Join(tempDir, "leftover-installer.tmp")
	createAgedFile(t, oldTmp, 8<<20, daysAgo(9))

	// First scan with IncludeTemp=false must not touch tempDir.
	repOff := Scan(context.Background(), Options{
		DownloadsDir:   downloads,
		DesktopDir:     desktop,
		ScreenshotsDir: screenshots,
		TempDir:        tempDir,
		IncludeTemp:    false,
		Now:            func() time.Time { return now },
	})
	if repOff.IncludeTemp {
		t.Fatal("expected IncludeTemp=false in report")
	}
	gotOff := byPath(repOff.Items)
	if _, found := gotOff[filepath.Clean(oldTmp)]; found {
		t.Fatalf("temp file appeared when IncludeTemp=false: %+v", repOff.Items)
	}
	if repOff.Categories[CategoryTemp].Count != 0 {
		t.Fatalf("expected 0 temp candidates, got %+v", repOff.Categories[CategoryTemp])
	}

	// Now scan with IncludeTemp=true.
	rep := Scan(context.Background(), Options{
		DownloadsDir:   downloads,
		DesktopDir:     desktop,
		ScreenshotsDir: screenshots,
		TempDir:        tempDir,
		IncludeTemp:    true,
		Now:            func() time.Time { return now },
	})
	got := byPath(rep.Items)
	want := map[string]Category{
		filepath.Clean(oldExe):      CategoryInstallers,
		filepath.Clean(oldZip):      CategoryArchives,
		filepath.Clean(bigVideo):    CategoryLarge,
		filepath.Clean(oldShot):     CategoryScreenshots,
		filepath.Clean(desktopShot): CategoryScreenshots,
		filepath.Clean(oldTmp):      CategoryTemp,
	}
	if len(got) != len(want) {
		t.Fatalf("matched %d items, want %d: %+v", len(got), len(want), rep.Items)
	}
	for p, cat := range want {
		item, ok := got[p]
		if !ok {
			t.Fatalf("missing expected candidate %s", p)
		}
		if item.Category != cat {
			t.Fatalf("%s category = %s, want %s", p, item.Category, cat)
		}
	}
	// Verify descending size order.
	for i := 1; i < len(rep.Items); i++ {
		if rep.Items[i-1].Size < rep.Items[i].Size {
			t.Fatalf("items not sorted descending by size: %+v", rep.Items)
		}
	}
	wantTotal := int64((150 + 20 + 12 + 8 + 3 + 2) << 20)
	if rep.TotalBytes != wantTotal || rep.TotalCount != len(want) {
		t.Fatalf("total = (%d, %d), want (%d, %d)", rep.TotalCount, rep.TotalBytes, len(want), wantTotal)
	}
	if rep.Categories[CategoryScreenshots].Count != 2 || rep.Categories[CategoryTemp].Count != 1 {
		t.Fatalf("unexpected category counts: %+v", rep.Categories)
	}
}

func TestScanSafetySkipsShortcutsGitMetadataLinksTrackedAndSpared(t *testing.T) {
	root := t.TempDir()
	downloads := filepath.Join(root, "Downloads")
	desktop := filepath.Join(root, "Desktop")
	outside := filepath.Join(root, "Outside")

	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	old := now.Add(-40 * 24 * time.Hour)

	// Desktop shortcuts & OS metadata must always be skipped.
	for _, name := range []string{"app.lnk", "site.url", "launcher.desktop", "clickonce.appref-ms", "desktop.ini", ".DS_Store", "Thumbs.db"} {
		createAgedFile(t, filepath.Join(desktop, name), 120<<20, old)
	}

	// Git repo inside Downloads must be skipped completely.
	repo := filepath.Join(downloads, "my-repo")
	createAgedFile(t, filepath.Join(repo, ".git", "HEAD"), 16, old)
	createAgedFile(t, filepath.Join(repo, "big-artifact.exe"), 30<<20, old)

	// Depth > 3 must not be walked.
	deepFile := filepath.Join(downloads, "a", "b", "c", "deep.exe")
	createAgedFile(t, deepFile, 25<<20, old)

	// Tracked and spared files must be excluded.
	trackedFile := filepath.Join(downloads, "tracked.exe")
	sparedFile := filepath.Join(downloads, "spared.exe")
	keptFile := filepath.Join(downloads, "valid.exe")
	createAgedFile(t, trackedFile, 15<<20, old)
	createAgedFile(t, sparedFile, 15<<20, old)
	createAgedFile(t, keptFile, 15<<20, old)

	// Symlink to outside big file must NOT be followed.
	outsideTarget := filepath.Join(outside, "outside.exe")
	createAgedFile(t, outsideTarget, 120<<20, old)
	symPath := filepath.Join(downloads, "linked.exe")
	if err := os.Symlink(outsideTarget, symPath); err != nil {
		t.Logf("symlink creation unavailable on this host (%v); skipping symlink assertion", err)
	}

	rep := Scan(context.Background(), Options{
		DownloadsDir: downloads,
		DesktopDir:   desktop,
		TrackedPaths: []string{trackedFile},
		SparedPaths:  []string{sparedFile},
		Now:          func() time.Time { return now },
	})
	if len(rep.Items) != 1 || filepath.Clean(rep.Items[0].Path) != filepath.Clean(keptFile) {
		t.Fatalf("expected only %s, got %+v", keptFile, rep.Items)
	}
}

func TestScanTempSafetyExcludesActiveLockOwnAndBusyFiles(t *testing.T) {
	root := t.TempDir()
	tempDir := filepath.Join(root, "Temp")
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	old := now.Add(-15 * 24 * time.Hour)
	fresh := now.Add(-2 * 24 * time.Hour)

	// Valid stale temp file.
	staleFile := filepath.Join(tempDir, "old-dump.tmp")
	createAgedFile(t, staleFile, 1024, old)

	// Valid stale temp directory (all descendants >= 7d).
	staleDir := filepath.Join(tempDir, "old-unpack")
	createAgedFile(t, filepath.Join(staleDir, "nested", "payload.bin"), 4096, old)
	setDirAge(t, filepath.Join(staleDir, "nested"), old)
	setDirAge(t, staleDir, old)

	// Mixed temp directory (directory old, one child fresh -> must skip entire dir).
	mixedDir := filepath.Join(tempDir, "active-cache")
	createAgedFile(t, filepath.Join(mixedDir, "old.dat"), 2048, old)
	createAgedFile(t, filepath.Join(mixedDir, "fresh.dat"), 512, fresh)
	setDirAge(t, mixedDir, old)

	// Active (< 7d) file.
	createAgedFile(t, filepath.Join(tempDir, "recent.tmp"), 4096, fresh)

	// Lock / pid / sock files.
	for _, name := range []string{"daemon.sock", "service.pid", "app.lock", "db.lck"} {
		createAgedFile(t, filepath.Join(tempDir, name), 4096, old)
	}

	// FileTomb's own temp prefixes.
	for _, name := range []string{"obit-1234.tmp", "obitd-run.tmp", "obit-gui-cache.tmp", ".obituary-update-1"} {
		createAgedFile(t, filepath.Join(tempDir, name), 4096, old)
	}

	// Directory containing .git inside temp must be skipped.
	gitTempDir := filepath.Join(tempDir, "cloned-repo")
	createAgedFile(t, filepath.Join(gitTempDir, ".git", "config"), 64, old)
	setDirAge(t, filepath.Join(gitTempDir, ".git"), old)
	setDirAge(t, gitTempDir, old)

	// Actively held file on Windows (open handle) must be skipped as busy.
	busyFile := filepath.Join(tempDir, "in-use.log")
	createAgedFile(t, busyFile, 8192, old)
	var held *os.File
	if runtime.GOOS == "windows" {
		var err error
		held, err = os.OpenFile(busyFile, os.O_RDWR, 0)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = held.Close() }()
	}

	rep := Scan(context.Background(), Options{
		TempDir:     tempDir,
		IncludeTemp: true,
		Now:         func() time.Time { return now },
	})
	got := byPath(rep.Items)
	if _, ok := got[filepath.Clean(staleFile)]; !ok {
		t.Fatalf("missing stale temp file %s; got %+v", staleFile, rep.Items)
	}
	dirItem, ok := got[filepath.Clean(staleDir)]
	if !ok || !dirItem.IsDir || dirItem.Size != 4096 {
		t.Fatalf("expected stale temp dir %s (isDir=true, size=4096), got %+v", staleDir, dirItem)
	}
	if _, bad := got[filepath.Clean(mixedDir)]; bad {
		t.Fatalf("mixed active temp dir must be skipped: %+v", rep.Items)
	}
	if _, bad := got[filepath.Clean(gitTempDir)]; bad {
		t.Fatalf("git temp dir must be skipped: %+v", rep.Items)
	}
	if runtime.GOOS == "windows" {
		if _, bad := got[filepath.Clean(busyFile)]; bad {
			t.Fatalf("actively open temp file must be skipped: %+v", rep.Items)
		}
		if len(got) != 2 {
			t.Fatalf("expected exactly 2 temp candidates on Windows, got %d: %+v", len(got), rep.Items)
		}
	} else if len(got) != 3 {
		t.Fatalf("expected 3 temp candidates on non-Windows without flock, got %d: %+v", len(got), rep.Items)
	}
}

func TestScanRespectsEntryCapResultCapAndCancellation(t *testing.T) {
	root := t.TempDir()
	downloads := filepath.Join(root, "Downloads")
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	old := now.Add(-20 * 24 * time.Hour)

	for i := range 25 {
		p := filepath.Join(downloads, fmt.Sprintf("setup-%02d.exe", i))
		createAgedFile(t, p, int64((i+1)<<10), old)
	}

	// Entry cap truncates traversal cleanly.
	capped := Scan(context.Background(), Options{
		DownloadsDir: downloads,
		MaxEntries:   10,
		Now:          func() time.Time { return now },
	})
	if !capped.Truncated || capped.ScannedEntries != 10 {
		t.Fatalf("expected truncated at 10 entries, got truncated=%v scanned=%d", capped.Truncated, capped.ScannedEntries)
	}

	// Result cap keeps largest MaxResults items and marks truncated.
	top := Scan(context.Background(), Options{
		DownloadsDir: downloads,
		MaxEntries:   100,
		MaxResults:   5,
		Now:          func() time.Time { return now },
	})
	if !top.Truncated || len(top.Items) != 5 || top.Items[0].Size != 25<<10 {
		t.Fatalf("expected top 5 capped report, got truncated=%v len=%d first=%+v", top.Truncated, len(top.Items), top.Items)
	}

	// Already-canceled context stops immediately and marks truncated.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	aborted := Scan(ctx, Options{
		DownloadsDir: downloads,
		Now:          func() time.Time { return now },
	})
	if !aborted.Truncated || len(aborted.Items) != 0 {
		t.Fatalf("expected aborted scan to truncate with 0 items, got %+v", aborted)
	}
}

func TestScanTempSkipsZeroByteFilesAndEmptyDirs(t *testing.T) {
	root := t.TempDir()
	tempDir := filepath.Join(root, "Temp")
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	old := now.Add(-15 * 24 * time.Hour)

	zeroFile := filepath.Join(tempDir, "zero.tmp")
	createAgedFile(t, zeroFile, 0, old)

	emptyDir := filepath.Join(tempDir, "empty-dir")
	if err := os.MkdirAll(emptyDir, 0o700); err != nil {
		t.Fatal(err)
	}
	setDirAge(t, emptyDir, old)

	zeroOnlyDir := filepath.Join(tempDir, "zero-only-dir")
	createAgedFile(t, filepath.Join(zeroOnlyDir, "empty.dat"), 0, old)
	setDirAge(t, zeroOnlyDir, old)

	nonEmptyFile := filepath.Join(tempDir, "real-stale.tmp")
	createAgedFile(t, nonEmptyFile, 512, old)

	rep := Scan(context.Background(), Options{
		TempDir:     tempDir,
		IncludeTemp: true,
		Now:         func() time.Time { return now },
	})
	if len(rep.Items) != 1 || filepath.Clean(rep.Items[0].Path) != filepath.Clean(nonEmptyFile) {
		t.Fatalf("expected only non-empty temp file %s, got %+v", nonEmptyFile, rep.Items)
	}
}

func TestNormKeyCaseSensitivityByPlatform(t *testing.T) {
	if normKeyForGOOS("/tmp/Setup.exe", "linux") == normKeyForGOOS("/tmp/setup.exe", "linux") {
		t.Fatal("linux normKey must preserve path case")
	}
	if normKeyForGOOS("/tmp/Setup.exe", "darwin") != normKeyForGOOS("/tmp/setup.exe", "darwin") {
		t.Fatal("darwin normKey must fold path case")
	}
	if normKeyForGOOS(`C:\Temp\Setup.exe`, "windows") != normKeyForGOOS(`c:\temp\setup.exe`, "windows") {
		t.Fatal("windows normKey must fold path case")
	}
}

func TestScanRecognizesLocalizedScreenshotsAndScreenRecordings(t *testing.T) {
	root := t.TempDir()
	desktop := filepath.Join(root, "Desktop")
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	old := now.Add(-35 * 24 * time.Hour)

	matchedNames := []string{
		"截圖 2026-10-01 下午3.00.00.png",
		"スクリーンショット 2026-10-01 15.00.00.png",
		"Screen Recording 2026-10-01 at 15.00.00.mov",
		"录屏2026-10-01 15.00.00.mov",
		"螢幕錄影 2026-10-01 下午3.00.00.mov",
		"画面収録 2026-10-01 15.00.00.mp4",
	}
	for _, name := range matchedNames {
		createAgedFile(t, filepath.Join(desktop, name), 4<<20, old)
	}
	// Ordinary video below largeMinBytes on Desktop must NOT be treated as a screen recording.
	createAgedFile(t, filepath.Join(desktop, "vacation-clip.mov"), 20<<20, old)

	rep := Scan(context.Background(), Options{
		DesktopDir: desktop,
		Now:        func() time.Time { return now },
	})
	if len(rep.Items) != len(matchedNames) || rep.Categories[CategoryScreenshots].Count != len(matchedNames) {
		t.Fatalf("expected %d screenshot/recording items, got %d (%+v)", len(matchedNames), len(rep.Items), rep.Items)
	}
}

func TestScanRecordsPermissionDeniedRootsWithoutFailingHealthyFolders(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("POSIX chmod 0000 permission-denied fixture")
	}
	root := t.TempDir()
	downloads := filepath.Join(root, "Downloads")
	desktop := filepath.Join(root, "Desktop")
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)

	createAgedFile(t, filepath.Join(downloads, "installer.dmg"), 10<<20, now.Add(-15*24*time.Hour))
	if err := os.MkdirAll(desktop, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(desktop, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(desktop, 0o700) })

	rep := Scan(context.Background(), Options{
		DownloadsDir: downloads,
		DesktopDir:   desktop,
		Now:          func() time.Time { return now },
	})
	if len(rep.Items) != 1 || rep.Categories[CategoryInstallers].Count != 1 {
		t.Fatalf("expected healthy Downloads candidate to remain visible, got %+v", rep.Items)
	}
	if len(rep.PermissionDeniedRoots) != 1 || filepath.Clean(rep.PermissionDeniedRoots[0]) != filepath.Clean(desktop) {
		t.Fatalf("expected Desktop in PermissionDeniedRoots, got %+v", rep.PermissionDeniedRoots)
	}
}
