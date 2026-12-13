//go:build linux || darwin

package lifecycle_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

func TestPOSIXAnchoredRestoreRebuildsMissingParentsAndSequentialRestore(t *testing.T) {
	f, root, p := emptyDirLifecycleFixture(t)
	f.svc.WatchFileProposals = true
	deep := filepath.Join(root, "sub", "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	file1 := filepath.Join(deep, "one.txt")
	file2 := filepath.Join(deep, "two.txt")
	if err := os.WriteFile(file1, []byte("alpha"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file2, []byte("beta"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RegisterWatchChild(p, file1); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RegisterWatchChild(p, file2); err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(2 * time.Hour)
	if _, err := f.svc.Sweep(false); err != nil {
		t.Fatal(err)
	}
	approvePendingWatchBurials(t, f.svc)

	// Remove the entire intermediate directory chain under the watch root AND delete the WatchPolicy itself.
	if err := os.RemoveAll(filepath.Join(root, "sub")); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RemoveWatch(root); err != nil {
		t.Fatal(err)
	}

	st, err := f.svc.Store.Read()
	if err != nil || len(st.Burials) != 2 {
		t.Fatalf("expected 2 burials: %+v %v", st.Burials, err)
	}
	for _, b := range st.Burials {
		if b.WatchRootID == nil || *b.WatchRootID != p.Identity.Normalized() {
			t.Fatalf("recursive burial #%d missing WatchRootID anchor: %+v", b.ID, b)
		}
	}

	// Resurrect file1 first -> rebuilds root/sub/a/b via verified root anchor.
	r1, err := f.svc.Resurrect([]string{fmt.Sprintf("#%d", st.Burials[0].ID)})
	if err != nil || len(r1) != 1 || r1[0].Action != core.ActionResurrected {
		t.Fatalf("first POSIX anchored resurrect failed: %+v err=%v", r1, err)
	}
	// Resurrect file2 second -> reuses already-rebuilt root/sub/a/b (different inode from burial time, same verified anchor!).
	r2, err := f.svc.Resurrect([]string{fmt.Sprintf("#%d", st.Burials[1].ID)})
	if err != nil || len(r2) != 1 || r2[0].Action != core.ActionResurrected {
		t.Fatalf("second sequential POSIX anchored resurrect failed: %+v err=%v", r2, err)
	}
	if d, err := os.ReadFile(file1); err != nil || string(d) != "alpha" {
		t.Fatalf("file1 content mismatch: %q %v", d, err)
	}
	if d, err := os.ReadFile(file2); err != nil || string(d) != "beta" {
		t.Fatalf("file2 content mismatch: %q %v", d, err)
	}
}

func TestPOSIXNonRecursiveRestoreNeverLoosened(t *testing.T) {
	f := newFixture(t)
	sub := filepath.Join(f.dir, "plain", "nested")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(sub, "manual.txt")
	if err := os.WriteFile(target, []byte("manual"), 0o600); err != nil {
		t.Fatal(err)
	}
	buried, err := f.svc.Bury([]string{target}, false, "")
	if err != nil || len(buried) != 1 || buried[0].Burial == nil {
		t.Fatalf("manual bury: %+v %v", buried, err)
	}
	if buried[0].Burial.WatchRootID != nil {
		t.Fatalf("non-recursive burial must have WatchRootID == nil, got %+v", buried[0].Burial.WatchRootID)
	}
	if err := os.RemoveAll(sub); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.Resurrect([]string{fmt.Sprintf("#%d", buried[0].Burial.ID)})
	if err != nil || len(res) != 1 || res[0].Action == core.ActionResurrected || res[0].Error == "" {
		t.Fatalf("non-recursive POSIX restore with missing parent MUST fail closed: %+v err=%v", res, err)
	}
	if _, statErr := os.Stat(sub); !os.IsNotExist(statErr) {
		t.Fatalf("non-recursive POSIX restore must not create missing parent directory")
	}
}

func TestPOSIXAnchoredRestoreFailClosedGates(t *testing.T) {
	// Gate 1: Replaced watch root (new inode) must fail closed.
	t.Run("replaced-watch-root", func(t *testing.T) {
		f, root, p := emptyDirLifecycleFixture(t)
		filePath := buryOneRecursivePOSIXFile(t, f, root, p, "sub/a/file.txt")
		_ = filePath
		if err := os.RemoveAll(root); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		assertPOSIXResurrectRefused(t, f)
	})

	// Gate 2: Missing suffix replaced by symlink must fail closed.
	t.Run("symlink-in-suffix", func(t *testing.T) {
		f, root, p := emptyDirLifecycleFixture(t)
		buryOneRecursivePOSIXFile(t, f, root, p, "sub/a/file.txt")
		if err := os.RemoveAll(filepath.Join(root, "sub")); err != nil {
			t.Fatal(err)
		}
		decoy := filepath.Join(t.TempDir(), "outside")
		if err := os.MkdirAll(decoy, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(decoy, filepath.Join(root, "sub")); err != nil {
			t.Fatal(err)
		}
		assertPOSIXResurrectRefused(t, f)
		if entries, err := os.ReadDir(decoy); err != nil || len(entries) != 0 {
			t.Fatalf("symlink decoy directory was touched: %+v %v", entries, err)
		}
	})

	// Gate 3: Missing suffix occupied by regular file must fail closed.
	t.Run("file-occupies-suffix", func(t *testing.T) {
		f, root, p := emptyDirLifecycleFixture(t)
		buryOneRecursivePOSIXFile(t, f, root, p, "sub/a/file.txt")
		if err := os.RemoveAll(filepath.Join(root, "sub")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "sub"), []byte("blocker"), 0o600); err != nil {
			t.Fatal(err)
		}
		assertPOSIXResurrectRefused(t, f)
	})

	// Gate 4: Historical Reparse=true in missing suffix must fail closed.
	t.Run("reparse-history-in-suffix", func(t *testing.T) {
		f, root, p := emptyDirLifecycleFixture(t)
		buryOneRecursivePOSIXFile(t, f, root, p, "sub/a/file.txt")
		if err := os.RemoveAll(filepath.Join(root, "sub")); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.Store.UpdateGraveyard(func(st *core.State) error {
			st.Burials[0].Parents[0].Reparse = true
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		assertPOSIXResurrectRefused(t, f)
	})

	// Gate 5: Guard-protected target parent in suffix must fail closed.
	t.Run("guard-protected-suffix", func(t *testing.T) {
		f, root, p := emptyDirLifecycleFixture(t)
		buryOneRecursivePOSIXFile(t, f, root, p, "sub/a/file.txt")
		if err := os.RemoveAll(filepath.Join(root, "sub")); err != nil {
			t.Fatal(err)
		}
		f.svc.Guard.Keep = append(f.svc.Guard.Keep, filepath.Join(root, "sub"))
		assertPOSIXResurrectRefused(t, f)
	})

	// Gate 6: Missing suffix deeper than 8 levels must fail closed.
	t.Run("depth-exceeds-8", func(t *testing.T) {
		f, root, p := emptyDirLifecycleFixture(t)
		buryOneRecursivePOSIXFile(t, f, root, p, "d1/file.txt")
		if err := os.RemoveAll(filepath.Join(root, "d1")); err != nil {
			t.Fatal(err)
		}
		if err := f.svc.Store.UpdateGraveyard(func(st *core.State) error {
			b := &st.Burials[0]
			// Prepend 8 extra nested directory segments (d2..d9) so suffixLen = 9 > 8.
			cur := filepath.Join(root, "d1")
			extra := make([]core.BurialParent, 0, 8)
			for i := 2; i <= 9; i++ {
				cur = filepath.Join(cur, fmt.Sprintf("d%d", i))
				extra = append(extra, core.BurialParent{
					Path:     cur,
					Identity: core.Identity{Serial: p.Identity.Serial, FileID: fmt.Sprintf("0000000000000000%016x", uint64(9000+i))},
				})
			}
			// Burial.Parents is leaf-to-root order.
			rev := make([]core.BurialParent, len(extra))
			for i := range extra {
				rev[i] = extra[len(extra)-1-i]
			}
			b.Parents = append(rev, b.Parents...)
			b.Path = filepath.Join(cur, "file.txt")
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		assertPOSIXResurrectRefused(t, f)
		if _, err := os.Stat(filepath.Join(root, "d1")); !os.IsNotExist(err) {
			t.Fatalf("depth > 8 refusal must not create any suffix directory")
		}
	})
}

func buryOneRecursivePOSIXFile(t *testing.T, f *fixture, root string, p core.WatchPolicy, rel string) string {
	t.Helper()
	f.svc.WatchFileProposals = true
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RegisterWatchChild(p, full); err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(2 * time.Hour)
	if _, err := f.svc.Sweep(false); err != nil {
		t.Fatal(err)
	}
	approvePendingWatchBurials(t, f.svc)
	return full
}

func assertPOSIXResurrectRefused(t *testing.T, f *fixture) {
	t.Helper()
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Burials) != 1 {
		t.Fatalf("expected 1 burial: %+v %v", st.Burials, err)
	}
	res, err := f.svc.Resurrect([]string{fmt.Sprintf("#%d", st.Burials[0].ID)})
	if err != nil {
		t.Fatalf("unexpected batch error: %v", err)
	}
	if len(res) != 1 || res[0].Action == core.ActionResurrected || strings.TrimSpace(res[0].Error) == "" {
		t.Fatalf("expected POSIX restore refusal, got %+v", res)
	}
}
