//go:build windows

package winfs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
)

func TestLocateHardlinksEnumeratesVerifiedLinks(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "dirA", "backup.bak")
	b := filepath.Join(dir, "dirB", "alias1.bak")
	c := filepath.Join(dir, "dirC", "alias2.bak")
	for _, p := range []string{a, b, c} {
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(a, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	var fs FS
	id, err := fs.Identify(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, b); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, c); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.Locate(id); !errors.Is(err, corefs.ErrUnsafe) {
		t.Fatalf("Locate must still refuse multiply linked file, got: %v", err)
	}
	paths, err := fs.LocateHardlinks(id)
	if err != nil {
		t.Fatalf("LocateHardlinks: %v", err)
	}
	if len(paths) != 3 {
		t.Fatalf("got %d paths, want 3: %v", len(paths), paths)
	}
	for _, want := range []string{a, b, c} {
		canon, err := Canonical(want)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, got := range paths {
			if strings.EqualFold(got, canon) {
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("missing canonical link %q in %v", canon, paths)
		}
	}
}

func TestLocateHardlinksFailsClosedOnNonHardlinkOrMissing(t *testing.T) {
	dir := t.TempDir()
	single := filepath.Join(dir, "single.txt")
	if err := os.WriteFile(single, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	var fs FS
	singleID, err := fs.Identify(single)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fs.LocateHardlinks(singleID); !errors.Is(err, corefs.ErrUnsafe) {
		t.Fatalf("single-linked file must fail closed with ErrUnsafe, got: %v", err)
	}

	sub := filepath.Join(dir, "folder")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	dirID, err := fs.Identify(sub)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := fs.LocateHardlinks(dirID); !errors.Is(err, corefs.ErrUnsafe) {
		t.Fatalf("directory must fail closed with ErrUnsafe, got: %v", err)
	}

	if err := os.Remove(single); err != nil {
		t.Fatal(err)
	}
	if _, err := fs.LocateHardlinks(singleID); !errors.Is(err, corefs.ErrNotFound) {
		t.Fatalf("deleted file must return ErrNotFound, got: %v", err)
	}
}

func TestLocateHardlinksFailsClosedOnIncompleteOrMismatchedEnumeration(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a.txt")
	b := filepath.Join(dir, "b.txt")
	other := filepath.Join(dir, "other.txt")
	if err := os.WriteFile(a, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("other"), 0o600); err != nil {
		t.Fatal(err)
	}
	var fs FS
	id, err := fs.Identify(a)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Link(a, b); err != nil {
		t.Fatal(err)
	}

	t.Run("incomplete", func(t *testing.T) {
		old := enumerateHardlinkNames
		enumerateHardlinkNames = func(string) ([]string, error) { return []string{a}, nil }
		t.Cleanup(func() { enumerateHardlinkNames = old })
		if _, err := fs.LocateHardlinks(id); !errors.Is(err, corefs.ErrUnsafe) {
			t.Fatalf("incomplete enumeration must fail closed with ErrUnsafe, got: %v", err)
		}
	})

	t.Run("duplicate-hiding-second-link", func(t *testing.T) {
		old := enumerateHardlinkNames
		enumerateHardlinkNames = func(string) ([]string, error) { return []string{a, a}, nil }
		t.Cleanup(func() { enumerateHardlinkNames = old })
		if _, err := fs.LocateHardlinks(id); !errors.Is(err, corefs.ErrUnsafe) {
			t.Fatalf("duplicate enumeration hiding second link must fail closed, got: %v", err)
		}
	})

	t.Run("identity-mismatch", func(t *testing.T) {
		old := enumerateHardlinkNames
		enumerateHardlinkNames = func(string) ([]string, error) { return []string{a, other}, nil }
		t.Cleanup(func() { enumerateHardlinkNames = old })
		if _, err := fs.LocateHardlinks(id); !errors.Is(err, corefs.ErrUnsafe) {
			t.Fatalf("mismatched link identity must fail closed with ErrUnsafe, got: %v", err)
		}
	})

	t.Run("enumeration-error", func(t *testing.T) {
		old := enumerateHardlinkNames
		enumerateHardlinkNames = func(string) ([]string, error) { return nil, errors.New("not supported") }
		t.Cleanup(func() { enumerateHardlinkNames = old })
		if _, err := fs.LocateHardlinks(id); !errors.Is(err, corefs.ErrUnsafe) {
			t.Fatalf("enumeration error must fail closed with ErrUnsafe, got: %v", err)
		}
	})
}
