//go:build darwin

package winfs

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
)

func TestRecycleDarwinRejectsEmptyMissingSwappedAndDirectory(t *testing.T) {
	fs := FS{}
	if err := fs.Recycle("", corefs.Identity{}); !errors.Is(err, corefs.ErrUnsafe) {
		t.Fatalf("empty path: %v", err)
	}
	dir := t.TempDir()
	if err := fs.Recycle(filepath.Join(dir, "missing.txt"), corefs.Identity{}); !errors.Is(err, corefs.ErrNotFound) {
		t.Fatalf("missing path: %v", err)
	}
	dirID, err := fs.Identify(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.Recycle(dir, dirID); !errors.Is(err, corefs.ErrUnsafe) || !strings.Contains(err.Error(), "directories require") {
		t.Fatalf("directory recycle: %v", err)
	}
	file := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(file, []byte("v1"), 0o600); err != nil {
		t.Fatal(err)
	}
	id, err := fs.Identify(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("v2"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := fs.Recycle(file, id); !errors.Is(err, corefs.ErrUnsafe) {
		t.Fatalf("swapped file: %v", err)
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != "v2" {
		t.Fatalf("swapped file was not preserved: %q %v", got, err)
	}
}

func TestRecycleDarwinMovesToTrashWhenOptedIn(t *testing.T) {
	if testing.Short() || os.Getenv("OBIT_TEST_RECYCLE") != "1" {
		t.Skip("set OBIT_TEST_RECYCLE=1 to exercise the real macOS Trash")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "obit-darwin-trash-test.txt")
	if err := os.WriteFile(file, []byte("trash me"), 0o600); err != nil {
		t.Fatal(err)
	}
	fs := FS{}
	id, err := fs.Identify(file)
	if err != nil {
		t.Fatal(err)
	}
	if err := fs.Recycle(file, id); err != nil {
		t.Fatalf("Recycle(%s): %v", file, err)
	}
	if _, err := os.Lstat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("file still exists after Recycle: %v", err)
	}
}
