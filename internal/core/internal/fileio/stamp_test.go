package fileio_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/woodfishhhh/obituary/internal/core/internal/fileio"
)

func TestStatStampMatchesReadSharedWithStamp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.json")
	want := []byte(`{"generation":"g1","paths":[]}`)
	if err := os.WriteFile(path, want, 0o600); err != nil {
		t.Fatal(err)
	}
	s1, err := fileio.StatStamp(path)
	if err != nil {
		t.Fatal(err)
	}
	if !s1.Valid {
		t.Fatalf("expected valid FileStamp, got %+v", s1)
	}
	got, s2, err := fileio.ReadSharedWithStamp(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("read %q, want %q", got, want)
	}
	if s1 != s2 {
		t.Fatalf("StatStamp (%+v) != ReadSharedWithStamp (%+v)", s1, s2)
	}
}

func TestStatStampDetectsSameTickSameSizeReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.json")
	if err := os.WriteFile(path, []byte(`{"id":"aaaa"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	infoBefore, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	before, err := fileio.StatStamp(path)
	if err != nil || !before.Valid {
		t.Fatalf("before: %+v %v", before, err)
	}
	tmp := filepath.Join(dir, "sample.json.tmp")
	if err := os.WriteFile(tmp, []byte(`{"id":"bbbb"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(tmp, infoBefore.ModTime(), infoBefore.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := fileio.ReplaceFile(tmp, path); err != nil {
		t.Fatal(err)
	}
	after, err := fileio.StatStamp(path)
	if err != nil || !after.Valid {
		t.Fatalf("after: %+v %v", after, err)
	}
	if after == before {
		t.Fatalf("FileStamp did not change after same-tick equal-size replacement: %+v", after)
	}
}
