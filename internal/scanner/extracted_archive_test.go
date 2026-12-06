package scanner

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestArchiveStemAndPlatformNameKey(t *testing.T) {
	for _, tc := range []struct {
		name string
		stem string
		ok   bool
	}{
		{"project.zip", "project", true},
		{"Archive.7Z", "Archive", true},
		{"backup.rar", "backup", true},
		{"release.tar.gz", "release", true},
		{"release.TAR.GZ", "release", true},
		{"src.tgz", "src", true},
		{"pkg.tar.xz", "pkg", true},
		{"data.tar.bz2", "data", true},
		{"foo.tar.zst", "foo", true},
		{"FOO.TAR.ZST", "FOO", true},
		{".zip", "", false},
		{".tar.gz", "", false},
		{"..zip", "", false},
		{"   .zip", "", false},
		{"notes.pdf", "", false},
		{"plain.tar", "", false},
	} {
		got, ok := archiveStem(tc.name)
		if ok != tc.ok || got != tc.stem {
			t.Fatalf("archiveStem(%q) = (%q, %v), want (%q, %v)", tc.name, got, ok, tc.stem, tc.ok)
		}
	}

	if nameKeyForGOOS("Project", "windows") != nameKeyForGOOS("project", "windows") {
		t.Fatal("windows nameKey must be case-insensitive")
	}
	if nameKeyForGOOS("Project", "darwin") != nameKeyForGOOS("project", "darwin") {
		t.Fatal("darwin nameKey must be case-insensitive")
	}
	if nameKeyForGOOS("Project", "linux") == nameKeyForGOOS("project", "linux") {
		t.Fatal("linux nameKey must be case-sensitive")
	}
}

func TestScanDetectsExtractedArchivesAndEnforcesSafetyBounds(t *testing.T) {
	root := t.TempDir()
	downloads := filepath.Join(root, "Downloads")
	outside := filepath.Join(root, "Outside")

	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	fresh := now.Add(-2 * 24 * time.Hour)

	// 1) Fresh archives (< 14d, >= 1 MiB) with non-empty real sibling dirs -> detected.
	zipFile := filepath.Join(downloads, "project.zip")
	createAgedFile(t, zipFile, 2<<20, fresh)
	createAgedFile(t, filepath.Join(downloads, "project", "README.md"), 64, fresh)

	tarGzFile := filepath.Join(downloads, "release-v2.tar.gz")
	createAgedFile(t, tarGzFile, 3<<20, fresh)
	createAgedFile(t, filepath.Join(downloads, "release-v2", "bin", "app"), 128, fresh)

	tarZstFile := filepath.Join(downloads, "foo.tar.zst")
	createAgedFile(t, tarZstFile, 2<<20, fresh)
	createAgedFile(t, filepath.Join(downloads, "foo", "payload.bin"), 64, fresh)

	// Archive with sibling dir containing a .git repo is still non-empty.
	gitBundle := filepath.Join(downloads, "repo-drop.7z")
	createAgedFile(t, gitBundle, 2<<20, fresh)
	createAgedFile(t, filepath.Join(downloads, "repo-drop", ".git", "HEAD"), 32, fresh)

	// Case-insensitive match on Windows/macOS.
	mixedZip := filepath.Join(downloads, "MixedCase.rar")
	createAgedFile(t, mixedZip, 2<<20, fresh)
	createAgedFile(t, filepath.Join(downloads, "mixedcase", "doc.txt"), 32, fresh)

	// 2) Negative cases that must NOT be flagged:
	// Too small (< 1 MiB).
	tinyZip := filepath.Join(downloads, "tiny.zip")
	createAgedFile(t, tinyZip, 512<<10, fresh)
	createAgedFile(t, filepath.Join(downloads, "tiny", "a.txt"), 16, fresh)

	// Empty sibling directory.
	emptyZip := filepath.Join(downloads, "empty-pkg.zip")
	createAgedFile(t, emptyZip, 2<<20, fresh)
	if err := os.MkdirAll(filepath.Join(downloads, "empty-pkg"), 0o700); err != nil {
		t.Fatal(err)
	}

	// Metadata-only sibling directory (.DS_Store / Thumbs.db only).
	metaZip := filepath.Join(downloads, "meta-only.tgz")
	createAgedFile(t, metaZip, 2<<20, fresh)
	createAgedFile(t, filepath.Join(downloads, "meta-only", ".DS_Store"), 16, fresh)
	createAgedFile(t, filepath.Join(downloads, "meta-only", "Thumbs.db"), 16, fresh)

	// Sibling is a regular file, not a directory.
	fileSiblingZip := filepath.Join(downloads, "notes.tar.xz")
	createAgedFile(t, fileSiblingZip, 2<<20, fresh)
	createAgedFile(t, filepath.Join(downloads, "notes"), 64, fresh)

	// Sibling is a symlinked directory -> must NOT match.
	realOutside := filepath.Join(outside, "linked-real")
	createAgedFile(t, filepath.Join(realOutside, "secret.txt"), 64, fresh)
	symZip := filepath.Join(downloads, "linked-pkg.tar.bz2")
	createAgedFile(t, symZip, 2<<20, fresh)
	symSupported := os.Symlink(realOutside, filepath.Join(downloads, "linked-pkg")) == nil

	// Tracked/spared extracted archive must still be excluded.
	trackedZip := filepath.Join(downloads, "tracked-pkg.zip")
	createAgedFile(t, trackedZip, 2<<20, fresh)
	createAgedFile(t, filepath.Join(downloads, "tracked-pkg", "keep.txt"), 32, fresh)

	rep := Scan(context.Background(), Options{
		DownloadsDir: downloads,
		TrackedPaths: []string{trackedZip},
		Now:          func() time.Time { return now },
	})
	got := byPath(rep.Items)

	wantPaths := []string{
		filepath.Clean(zipFile),
		filepath.Clean(tarGzFile),
		filepath.Clean(tarZstFile),
		filepath.Clean(gitBundle),
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		wantPaths = append(wantPaths, filepath.Clean(mixedZip))
	}

	if len(got) != len(wantPaths) {
		t.Fatalf("matched %d items, want %d: %+v", len(got), len(wantPaths), rep.Items)
	}
	for _, p := range wantPaths {
		it, ok := got[p]
		if !ok {
			t.Fatalf("missing expected extracted archive %s; got %+v", p, rep.Items)
		}
		if it.Category != CategoryArchives || it.Reason != ReasonExtractedArchive {
			t.Fatalf("%s = (cat=%s, reason=%q), want (%s, %q)", p, it.Category, it.Reason, CategoryArchives, ReasonExtractedArchive)
		}
	}
	if symSupported {
		if _, bad := got[filepath.Clean(symZip)]; bad {
			t.Fatalf("archive with symlinked sibling dir must not match: %+v", got[filepath.Clean(symZip)])
		}
	}
}
