package winfs

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
)

func TestMetadataDistinguishesReplacementWithSameSizeAndTime(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "index")
	if err := os.WriteFile(path, []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	before, err := ReadMetadata(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".lock", []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path+".lock", info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".lock", path); err != nil {
		t.Fatal(err)
	}
	after, err := ReadMetadata(path)
	if err != nil || before.Serial != after.Serial || before.FileID == after.FileID || before.Size != after.Size || before.Modified != after.Modified {
		t.Fatalf("metadata missed equal-size equal-time replacement: %+v %+v %v", before, after, err)
	}
}

func TestMetadataByNameMatchesHandle(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	file := filepath.Join(dir, "index")
	if err := os.WriteFile(file, []byte("contents"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{file, dir} {
		fast, supported, err := metadataByName(path)
		if err != nil {
			t.Fatal(err)
		}
		if !supported {
			t.Skip("GetFileInformationByName basic information is unavailable")
		}
		want, err := metadataByHandle(path)
		if err != nil || fast != want {
			t.Fatalf("by-name metadata differs from pinned handle: %+v %+v %v", fast, want, err)
		}
	}
}

func TestMetadataFollowsJunction(t *testing.T) {
	if testing.Short() {
		t.Skip("requires a real Git repository or child process")
	}
	t.Parallel()
	base := t.TempDir()
	real, link := filepath.Join(base, "real"), filepath.Join(base, "link")
	if err := os.Mkdir(real, 0700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, real).CombinedOutput(); err != nil {
		t.Fatalf("junction: %s %v", out, err)
	}
	got, err := ReadMetadata(link)
	want, wantErr := metadataByHandle(real)
	if err != nil || wantErr != nil || got != want {
		t.Fatalf("metadata observed reparse object instead of target: %+v %+v %v %v", got, want, err, wantErr)
	}
}

func TestAtExpectedPathRejectsJunctionAncestorAndInvalidIdentity(t *testing.T) {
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
	file := filepath.Join(realDir, "tracked.txt")
	if err := os.WriteFile(file, []byte("data"), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", linkDir, realDir).CombinedOutput(); err != nil {
		t.Fatalf("junction: %s %v", out, err)
	}
	id, err := fs.Identify(file)
	if err != nil {
		t.Fatal(err)
	}
	if !fs.AtExpectedPath(file, id) {
		t.Skip("GetFileInformationByName unavailable or TempDir has a reparse ancestor")
	}
	if fs.AtExpectedPath(filepath.Join(linkDir, "tracked.txt"), id) {
		t.Fatal("AtExpectedPath accepted target reached through a directory junction")
	}
	wrongVol := id
	wrongVol.Volume = `Z:\`
	if strings.EqualFold(id.Volume, wrongVol.Volume) {
		wrongVol.Volume = `Y:\`
	}
	if fs.AtExpectedPath(file, wrongVol) {
		t.Fatal("AtExpectedPath accepted identity with mismatched volume")
	}
	zeroID := corefs.Identity{Serial: id.Serial, FileID: strings.Repeat("0", 32), Volume: id.Volume}
	if validExpectedID(zeroID) {
		t.Fatal("validExpectedID accepted all-zero 128-bit FileID")
	}
	batch := fs.AtExpectedPathBatch(
		[]string{file, filepath.Join(linkDir, "tracked.txt"), file, file},
		[]corefs.Identity{id, id, wrongVol, zeroID},
	)
	if len(batch) != 4 || !batch[0] || batch[1] || batch[2] || batch[3] {
		t.Fatalf("AtExpectedPathBatch unexpected results: %v", batch)
	}
}

func BenchmarkReadMetadata(b *testing.B) {
	path := filepath.Join(b.TempDir(), "index")
	if err := os.WriteFile(path, []byte("contents"), 0600); err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		read func(string) (MetadataStamp, error)
	}{{"handle", metadataByHandle}, {"selected", ReadMetadata}} {
		b.Run(tc.name, func(b *testing.B) {
			for b.Loop() {
				if _, err := tc.read(path); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
