//go:build windows

package winfs

import (
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
)

// Property: AtExpectedPathBatch is 100% identical to element-wise AtExpectedPath
// (both below and above the 64-entry parallel threshold) and NEVER accepts zero
// FileID, hard-linked files, reparse targets, reparse ancestors, mismatched
// volume roots, 8.3 tilde spellings, relative paths, or unclean paths.
func TestPropertyAtExpectedPathBatchConsistencyAndSafety(t *testing.T) {
	if testing.Short() {
		t.Skip("requires child process for junction creation")
	}
	t.Parallel()
	var fs FS
	base, err := fs.RealPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	realDir := filepath.Join(base, "real")
	linkDir := filepath.Join(base, "link")
	if err := os.Mkdir(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", linkDir, realDir).CombinedOutput(); err != nil {
		t.Fatalf("junction: %s %v", out, err)
	}
	probe := filepath.Join(realDir, "probe.txt")
	if err := os.WriteFile(probe, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	probeID, err := fs.Identify(probe)
	if err != nil {
		t.Fatal(err)
	}
	if !fs.AtExpectedPath(probe, probeID) {
		t.Skip("GetFileInformationByName unavailable or TempDir has a reparse ancestor")
	}
	paths, wants, mustFalse := buildExpectedPathCases(t, fs, realDir, linkDir, probeID)
	batch := fs.AtExpectedPathBatch(paths, wants)
	if len(batch) != len(paths) {
		t.Fatalf("batch len = %d, want %d", len(batch), len(paths))
	}
	for i := range paths {
		single := fs.AtExpectedPath(paths[i], wants[i])
		if batch[i] != single {
			t.Fatalf("case %d (%q): AtExpectedPathBatch=%v != AtExpectedPath=%v", i, paths[i], batch[i], single)
		}
		if mustFalse[i] && batch[i] {
			t.Fatalf("case %d (%q): unsafe target accepted", i, paths[i])
		}
	}
}

func buildExpectedPathCases(t *testing.T, fs FS, realDir, linkDir string, probeID corefs.Identity) ([]string, []corefs.Identity, []bool) {
	t.Helper()
	rng := rand.New(rand.NewPCG(0xd25d38ff, 0x1332c6e0))
	hlFile, hlID := createHardlinkFixture(t, fs, realDir)
	var paths []string
	var wants []corefs.Identity
	var mustFalse []bool
	add := func(p string, id corefs.Identity, unsafe bool) {
		paths = append(paths, p)
		wants = append(wants, id)
		mustFalse = append(mustFalse, unsafe)
	}
	// Create 72 entries (> 64 worker threshold) mixing valid files, dirs, and unsafe variants.
	for i := range 72 {
		p, id := createExpectedPathEntry(t, fs, realDir, i)
		addExpectedPathVariant(rng, p, filepath.Join(linkDir, filepath.Base(p)), realDir, hlFile, id, hlID, probeID, add)
	}
	// Explicit edge cases: junction itself, relative path, tilde path, empty path.
	add(linkDir, probeID, true)
	add("relative.txt", probeID, true)
	add(filepath.Join(realDir, "SHORT~1.TXT"), probeID, true)
	add("", probeID, true)
	return paths, wants, mustFalse
}

func createHardlinkFixture(t *testing.T, fs FS, realDir string) (string, corefs.Identity) {
	t.Helper()
	hlFile := filepath.Join(realDir, "hardlink-a.txt")
	if err := os.WriteFile(hlFile, []byte("hl"), 0o600); err != nil {
		t.Fatal(err)
	}
	hlID, err := fs.Identify(hlFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Link(hlFile, filepath.Join(realDir, "hardlink-b.txt")); err != nil {
		t.Fatal(err)
	}
	return hlFile, hlID
}

func createExpectedPathEntry(t *testing.T, fs FS, realDir string, i int) (string, corefs.Identity) {
	t.Helper()
	name := fmt.Sprintf("f-%03d.txt", i)
	p := filepath.Join(realDir, name)
	if i%9 == 0 {
		if err := os.Mkdir(p, 0o700); err != nil {
			t.Fatal(err)
		}
	} else if err := os.WriteFile(p, []byte(name), 0o600); err != nil {
		t.Fatal(err)
	}
	id, err := fs.Identify(p)
	if err != nil {
		t.Fatal(err)
	}
	return p, id
}

func addExpectedPathVariant(
	rng *rand.Rand,
	p, viaLink, realDir, hlFile string,
	id, hlID, probeID corefs.Identity,
	add func(string, corefs.Identity, bool),
) {
	switch rng.IntN(7) {
	case 0: // valid canonical target
		add(p, id, false)
	case 1: // via junction ancestor
		add(viaLink, id, true)
	case 2: // zero 128-bit FileID
		z := id
		z.FileID = strings.Repeat("0", 32)
		add(p, z, true)
	case 3: // mismatched volume spelling
		w := id
		w.Volume = `Z:\`
		if strings.EqualFold(id.Volume, w.Volume) {
			w.Volume = `Y:\`
		}
		add(p, w, true)
	case 4: // unclean path
		name := filepath.Base(p)
		add(filepath.Join(realDir, ".", name)+`\..`+`\`+name, id, true)
	case 5: // hardlinked file (Nlink > 1)
		add(hlFile, hlID, true)
	default: // mismatched FileID (swapped object)
		add(p, probeID, true)
	}
}
