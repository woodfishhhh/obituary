package scanner

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

const (
	// ReasonExtractedArchive marks an archive sitting beside a non-empty real
	// directory with the matching stem name in the same folder.
	ReasonExtractedArchive = "extracted_archive"

	extractedArchiveMinBytes = 1 << 20
)

var compoundArchiveSuffixes = []string{
	".tar.gz",
	".tar.xz",
	".tar.bz2",
	".tar.zst",
}

var singleArchiveSuffixes = []string{
	".zip",
	".7z",
	".rar",
	".tgz",
}

// archiveStem extracts the normalized base stem of a supported archive name
// for extracted-sibling detection. Returns false when the file is not one of
// the supported archive formats or the resulting stem is empty/dot-only.
func archiveStem(name string) (string, bool) {
	lower := strings.ToLower(name)
	for _, suf := range compoundArchiveSuffixes {
		if strings.HasSuffix(lower, suf) {
			stem := name[:len(name)-len(suf)]
			return validArchiveStem(stem)
		}
	}
	for _, suf := range singleArchiveSuffixes {
		if strings.HasSuffix(lower, suf) {
			stem := name[:len(name)-len(suf)]
			return validArchiveStem(stem)
		}
	}
	return "", false
}

func validArchiveStem(stem string) (string, bool) {
	if stem == "" || stem == "." || stem == ".." || strings.TrimSpace(stem) == "" {
		return "", false
	}
	return stem, true
}

func nameKey(name string) string {
	return nameKeyForGOOS(name, runtime.GOOS)
}

func nameKeyForGOOS(name, goos string) string {
	if goos == "windows" || goos == "darwin" {
		return strings.ToLower(name)
	}
	return name
}

func buildSiblingDirIndex(entries []os.DirEntry) map[string]string {
	var idx map[string]string
	for _, e := range entries {
		// Include only directory-typed or unknown-type entries; symlink/junction
		// checks happen lazily via Lstat when an archive stem actually matches.
		t := e.Type()
		if !t.IsDir() && t != 0 {
			continue
		}
		if idx == nil {
			idx = make(map[string]string)
		}
		key := nameKey(e.Name())
		if _, exists := idx[key]; !exists {
			idx[key] = e.Name()
		}
	}
	return idx
}

func hasExtractedSiblingDir(dir, fileName string, size int64, siblings map[string]string, cache map[string]bool) bool {
	if size < extractedArchiveMinBytes || len(siblings) == 0 {
		return false
	}
	stem, ok := archiveStem(fileName)
	if !ok {
		return false
	}
	key := nameKey(stem)
	realName, exists := siblings[key]
	if !exists {
		return false
	}
	if cached, hit := cache[key]; hit {
		return cached
	}
	nonEmpty := isNonEmptyRealDir(filepath.Join(dir, realName))
	cache[key] = nonEmpty
	return nonEmpty
}

func isNonEmptyRealDir(path string) bool {
	info, err := os.Lstat(path)
	if err != nil || !info.IsDir() || isLinkOrReparse(info) {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()

	// Read a small batch to skip OS thumbnail/folder metadata while staying O(1).
	entries, _ := f.ReadDir(16)
	for _, e := range entries {
		name := e.Name()
		if guard.IsSystemMetadata(name) || pathutil.IsExplorerMetadata(name) {
			continue
		}
		return true
	}
	return false
}
