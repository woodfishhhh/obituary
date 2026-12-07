package winfs

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/testenv"
	"golang.org/x/sys/windows"
)

func TestBurialDescentRequiresKnownReparseTag(t *testing.T) {
	attrs := uint32(windows.FILE_ATTRIBUTE_DIRECTORY | windows.FILE_ATTRIBUTE_REPARSE_POINT)
	for _, tag := range []uint32{windows.IO_REPARSE_TAG_SYMLINK, windows.IO_REPARSE_TAG_MOUNT_POINT, 0x9000001a, 0xa00000ff} {
		descend, err := burialDescent(attrs, tag)
		known := tag == windows.IO_REPARSE_TAG_SYMLINK || tag == windows.IO_REPARSE_TAG_MOUNT_POINT
		if descend || (err == nil) != known {
			t.Fatalf("tag %#x: descend=%v err=%v", tag, descend, err)
		}
	}
}

func TestBurialWatcherRechecksRootACL(t *testing.T) {
	dir := t.TempDir()
	child := filepath.Join(dir, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{dir, child} {
		t.Run(filepath.Base(target), func(t *testing.T) {
			w, err := (FS{}).NewDirectoryChanges(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close()
			if err := w.Check(); err != nil {
				t.Fatal(err)
			}
			testenv.DenyAccess(t, target, windows.FILE_LIST_DIRECTORY)
			if w.Check() == nil {
				t.Fatal("revoked list access authorized cached inventory")
			}
		})
	}
}

func createRawUTF16File(t *testing.T, dir string, leaf []uint16) {
	t.Helper()
	prefix, err := windows.UTF16FromString(longPath(dir) + `\`)
	if err != nil {
		t.Fatal(err)
	}
	full := make([]uint16, 0, len(prefix)-1+len(leaf)+1)
	full = append(full, prefix[:len(prefix)-1]...)
	full = append(full, leaf...)
	full = append(full, 0)
	h, err := windows.CreateFile(&full[0], windows.GENERIC_WRITE, shareAll, nil, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("CreateFile raw UTF-16 %x: %v", leaf, err)
	}
	_ = windows.CloseHandle(h)
	// Delete via the exact raw UTF-16 code units before t.TempDir's RemoveAll runs,
	// because Go's os.ReadDir lossily decodes unpaired surrogates to U+FFFD.
	t.Cleanup(func() {
		if err := windows.DeleteFile(&full[0]); err != nil && !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			t.Errorf("cleanup raw UTF-16 %x: %v", leaf, err)
		}
	})
}

func TestBurialDirectoryAllowsLiteralUFFFD(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "dir\uFFFDname")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	names := []string{"a\uFFFD.hmr-0.js", "a\uFFFD.js", "b\uFFFD.hmr-1.js", "b\uFFFD.js"}
	for _, name := range names {
		write(t, filepath.Join(dir, name))
	}
	backend := FS{}
	dirID, err := backend.Identify(dir)
	if err != nil {
		t.Fatal(err)
	}
	f, err := backend.OpenBurialDirectory(dir, dirID)
	if err != nil {
		t.Fatalf("OpenBurialDirectory: %v", err)
	}
	defer f.Close()
	seen := make(map[string]corefs.Identity)
	for {
		entries, err := f.ReadDir(32)
		for _, e := range entries {
			childPath := filepath.Join(dir, e.Name())
			id, descend, entryErr := backend.BurialEntry(f, childPath, dirID)
			if entryErr != nil {
				t.Fatalf("BurialEntry(%q): %v", childPath, entryErr)
			}
			if descend {
				t.Fatalf("regular file %q marked descend=true", childPath)
			}
			seen[e.Name()] = id
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatalf("ReadDir: %v", err)
		}
	}
	for _, name := range names {
		wantID, err := backend.Identify(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if gotID, ok := seen[name]; !ok || gotID != wantID {
			t.Fatalf("entry %q: got=%+v ok=%v want=%+v", name, gotID, ok, wantID)
		}
	}
}

func TestBurialDirectoryRejectsUnpairedUTF16Surrogate(t *testing.T) {
	for _, withSibling := range []bool{false, true} {
		name := "alone"
		if withSibling {
			name = "with_literal_fffd_sibling"
		}
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if withSibling {
				write(t, filepath.Join(dir, "a\uFFFD.js"))
			}
			// Genuine lone high surrogate U+D800 in NTFS filename.
			createRawUTF16File(t, dir, []uint16{'a', 0xD800, '.', 'j', 's'})
			backend := FS{}
			dirID, err := backend.Identify(dir)
			if err != nil {
				t.Fatal(err)
			}
			f, err := backend.OpenBurialDirectory(dir, dirID)
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			var gotErr error
			for {
				entries, err := f.ReadDir(32)
				for _, e := range entries {
					if _, _, entryErr := backend.BurialEntry(f, filepath.Join(dir, e.Name()), dirID); entryErr != nil {
						gotErr = entryErr
						break
					}
				}
				if gotErr != nil || errors.Is(err, io.EOF) {
					break
				}
				if err != nil {
					gotErr = err
					break
				}
			}
			if !errors.Is(gotErr, corefs.ErrUnsafe) {
				t.Fatalf("unpaired UTF-16 surrogate must return ErrUnsafe, got %v", gotErr)
			}
		})
	}
}
