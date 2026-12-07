//go:build windows

package lifecycle_test

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"golang.org/x/sys/windows"
)

func TestLargeBurialInventoryYieldsAndRevalidates(t *testing.T) {
	for _, change := range []bool{false, true} {
		t.Run(fmt.Sprint(change), func(t *testing.T) {
			f := newFixture(t)
			parent := f.add(filepath.Dir(f.file("parent/nested/marker")), time.Hour)
			root := filepath.Dir(parent.Path)
			f.add(root, time.Hour)
			outside := f.add(f.file("outside"), 30*24*time.Hour)
			for i := range 275 {
				f.file(fmt.Sprintf("parent/nested/%03d", i))
			}
			f.clock = f.clock.Add(time.Hour)
			starts := 0
			dst := filepath.Join(parent.Path, "arrived")
			f.svc.FS = wideInventoryFS{f.fs, func() {
				starts++
				_, err := f.svc.Store.WithDeadline(time.Now().Add(500 * time.Millisecond)).ReadSnapshot()
				if err != nil {
					t.Fatal("wide inventory held ledger lock", err)
				}
			}, func() {
				if change {
					if err := os.Rename(outside.Path, dst); err != nil {
						t.Fatal(err)
					}
				}
			}}
			rows, err := f.svc.Bury([]string{root}, false, "")
			wantStarts := 2
			if change {
				wantStarts = 1
			}
			if err != nil || len(rows) != 1 || starts != wantStarts {
				t.Fatalf("wide retries=%d outcomes=%+v err=%v", starts, rows, err)
			}
			if change {
				if rows[0].Action != core.ActionRetry || read(t, dst) != "outside" || len(f.burials()) != 0 {
					t.Fatalf("changed inventory authorized burial: %+v", rows)
				}
			} else if rows[0].Action != core.ActionBuried || len(f.burials()[0].Contains) != 1 {
				t.Fatalf("stable inventory: %+v", rows)
			}
		})
	}
}

type unreadableDescendantFS struct {
	core.FS
	blocked string
}

func (f unreadableDescendantFS) BurialEntry(parent fs.ReadDirFile, path string, dir core.Identity) (core.Identity, bool, error) {
	if samePath(path, f.blocked) {
		return core.Identity{}, false, os.ErrPermission
	}
	return f.FS.BurialEntry(parent, path, dir)
}
func TestBurialUnreadablePhysicalChildRetries(t *testing.T) {
	f := newFixture(t)
	file := f.file("parent/unreadable")
	parent := f.add(filepath.Dir(file), time.Hour)
	f.add(f.file("outside"), 24*time.Hour)
	f.svc.FS = unreadableDescendantFS{f.fs, file}
	rows := f.sweepAt(time.Hour)
	if len(rows) != 1 || rows[0].Action != core.ActionRetry || read(t, file) != "parent/unreadable" || !exists(parent.Path) {
		t.Fatalf("unreadable child authorized burial: %+v", rows)
	}
}

func TestBurialRawNTFSNames(t *testing.T) {
	for _, suffix := range []string{".", " "} {
		t.Run(fmt.Sprintf("%x", suffix), func(t *testing.T) {
			f := newFixture(t)
			ordinary := f.file("parent/item")
			f.add(ordinary, time.Minute)
			dir := filepath.Dir(ordinary)
			parent := f.add(dir, time.Hour)
			keep := f.add(f.file("keep"), 24*time.Hour)
			raw := `\\?\` + ordinary + suffix
			t.Cleanup(func() {
				if _, err := os.Lstat(raw); err == nil {
					if err := os.Rename(raw, keep.Path); err != nil {
						t.Error(err)
					}
				}
			})
			restore := core.SetAfterManifest(f.svc, func() {
				if err := os.Rename(keep.Path, raw); err != nil {
					t.Fatal(err)
				}
			})
			defer restore()
			f.clock = f.clock.Add(time.Hour)
			rows, err := f.svc.Bury([]string{parent.Path}, false, "")
			if err != nil || len(rows) != 1 || rows[0].Action != core.ActionRetry || read(t, raw) != "keep" || read(t, ordinary) != "parent/item" || len(f.burials()) != 0 {
				t.Fatalf("raw sibling lost protection: %+v %v", rows, err)
			}
		})
	}
}

func TestBurialAndResurrectLiteralUFFFD(t *testing.T) {
	files := map[string]string{
		"a\uFFFD.hmr-0.js":           "export const a0 = '\uFFFD';\n",
		"a\uFFFD.js":                 "export const a = 1;\n",
		"b\uFFFD.hmr-1.js":           "export const b1 = 2;\n",
		"b\uFFFD.js":                 "export const b = 3;\n",
		"nested\uFFFD/deep\uFFFD.js": "deep payload \x00\x01\x02",
	}
	for _, mode := range []string{core.ModeGraveyard, core.ModeRecycle} {
		t.Run(mode+"/directory_with_git_force", func(t *testing.T) {
			verifyLiteralUFFFDDirRoundTrip(t, mode, files)
		})
		t.Run(mode+"/single_file", func(t *testing.T) {
			verifyLiteralUFFFDSingleFile(t, mode)
		})
	}
}

func writeLiteralUFFFDTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for rel, content := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func assertLiteralUFFFDFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, want := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		got, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("restored file %q missing: %v", p, err)
		}
		if string(got) != want {
			t.Fatalf("restored file %q content = %q, want %q", p, string(got), want)
		}
	}
}

func verifyLiteralUFFFDDirRoundTrip(t *testing.T, mode string, files map[string]string) {
	f := newFixture(t)
	f.svc.Mode = mode
	root := filepath.Join(f.dir, "rolldown-fixture")
	writeLiteralUFFFDTree(t, root, files)

	// Both graveyard and recycle modes send directories through the verifiable graveyard path.
	rows, err := f.svc.Bury([]string{root}, true, "")
	if err != nil || len(rows) != 1 || rows[0].Action != core.ActionBuried || rows[0].Burial == nil {
		t.Fatalf("Bury(%s) = %+v err=%v", root, rows, err)
	}
	if exists(root) {
		t.Fatalf("directory still exists after burial: %s", root)
	}
	idRef := fmt.Sprint(rows[0].Burial.ID)
	resRows, err := f.svc.Resurrect([]string{idRef})
	if err != nil || len(resRows) != 1 || resRows[0].Action != core.ActionResurrected {
		t.Fatalf("Resurrect(%s) = %+v err=%v", idRef, resRows, err)
	}
	assertLiteralUFFFDFiles(t, root, files)

	// Re-bury and purge to prove graveyard purge handles literal U+FFFD descendants cleanly.
	rows, err = f.svc.Bury([]string{root}, true, "")
	if err != nil || len(rows) != 1 || rows[0].Action != core.ActionBuried || rows[0].Burial == nil {
		t.Fatalf("second Bury = %+v err=%v", rows, err)
	}
	purgeRows, err := f.svc.PurgeRefs([]string{fmt.Sprint(rows[0].Burial.ID)}, false)
	if err != nil || len(purgeRows) != 1 || purgeRows[0].Action != core.ActionPurged {
		t.Fatalf("PurgeRefs = %+v err=%v", purgeRows, err)
	}
}

func verifyLiteralUFFFDSingleFile(t *testing.T, mode string) {
	f := newFixture(t)
	f.svc.Mode = mode
	p := filepath.Join(f.dir, "a\uFFFD.hmr-0.js")
	want := "single file payload \uFFFD"
	if err := os.WriteFile(p, []byte(want), 0o600); err != nil {
		t.Fatal(err)
	}
	rows, err := f.svc.Bury([]string{p}, false, "")
	if err != nil || len(rows) != 1 || rows[0].Error != "" {
		t.Fatalf("Bury single file = %+v err=%v", rows, err)
	}
	if exists(p) {
		t.Fatalf("single file still exists after burial: %s", p)
	}
	if mode == core.ModeRecycle {
		if rows[0].Action != core.ActionRecycled {
			t.Fatalf("recycle mode single file action = %q, want %q", rows[0].Action, core.ActionRecycled)
		}
		return
	}
	if rows[0].Action != core.ActionBuried || rows[0].Burial == nil {
		t.Fatalf("graveyard mode single file = %+v", rows[0])
	}
	resRows, err := f.svc.Resurrect([]string{fmt.Sprint(rows[0].Burial.ID)})
	if err != nil || len(resRows) != 1 || resRows[0].Action != core.ActionResurrected {
		t.Fatalf("Resurrect single file = %+v err=%v", resRows, err)
	}
	if got := read(t, p); got != want {
		t.Fatalf("restored single file = %q, want %q", got, want)
	}
}

func TestBurialRejectsUnpairedUTF16SurrogateDescendant(t *testing.T) {
	f := newFixture(t)
	root := filepath.Join(f.dir, "with-surrogate")
	if err := os.MkdirAll(root, 0o700); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(root, "a\uFFFD.js")
	if err := os.WriteFile(sibling, []byte("literal"), 0o600); err != nil {
		t.Fatal(err)
	}
	prefix, err := windows.UTF16FromString(`\\?\` + root + `\`)
	if err != nil {
		t.Fatal(err)
	}
	raw := make([]uint16, 0, len(prefix)-1+6)
	raw = append(raw, prefix[:len(prefix)-1]...)
	raw = append(raw, 'a', 0xD800, '.', 'j', 's', 0)
	h, err := windows.CreateFile(&raw[0], windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.CREATE_NEW, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("CreateFile unpaired surrogate: %v", err)
	}
	_ = windows.CloseHandle(h)
	t.Cleanup(func() {
		if err := windows.DeleteFile(&raw[0]); err != nil && !errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			t.Errorf("cleanup unpaired surrogate: %v", err)
		}
	})

	parent := f.add(root, time.Hour)
	out := f.sweepAt(time.Hour)
	if len(out) != 1 || out[0].Action != core.ActionRetry || !strings.Contains(out[0].Detail, "unsafe to recycle") {
		t.Fatalf("unpaired surrogate child must retry (retaining parent registration), got: %+v", out)
	}
	if len(f.items()) != 1 || f.items()[0].ID != parent.ID || len(f.burials()) != 0 || !exists(sibling) {
		t.Fatalf("parent registration or files were not preserved: items=%+v burials=%+v", f.items(), f.burials())
	}
}
