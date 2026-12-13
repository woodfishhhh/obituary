package explorer

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"golang.org/x/sys/unix"
)

func TestDolphinLabelLifecycle(t *testing.T) {
	svc := syncService(t)
	item := trackedFile(t, t.TempDir(), "letter")
	if err := unix.Setxattr(item.Path, "user.xdg.tags", []byte("work,旅行"), 0); err != nil {
		t.Fatal(err)
	}
	storeItems(t, svc, item)
	check := func(lang i18n.Language, want string) {
		t.Helper()
		if err := Sync(svc, Options{Enabled: true, Everywhere: true, Language: lang}); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 2048)
		n, err := unix.Getxattr(item.Path, "user.xdg.tags", buf)
		if err != nil {
			t.Fatal(err)
		}
		if string(buf[:n]) != want {
			t.Fatalf("tags: %q, %v; want %q", buf[:n], err, want)
		}
	}
	check(i18n.English, "work,旅行,11-13 burial")
	item.ExpiresAt = item.ExpiresAt.AddDate(0, 0, 1)
	storeItems(t, svc, item)
	check(i18n.Chinese, "work,旅行,11-14 下葬")
	storeItems(t, svc)
	check(i18n.Chinese, "work,旅行")
}

func TestTagBatchWritesAndReceiptFailure(t *testing.T) {
	svc, root := syncService(t), t.TempDir()
	var paths []string
	items := make([]ledger.Item, 0, 25)
	for i := range 25 {
		path := filepath.Join(root, fmt.Sprint(i))
		paths = append(paths, path)
		items = append(items, trackedFile(t, filepath.Dir(path), filepath.Base(path)))
	}
	storeItems(t, svc, items...)
	writes := countTagWrites(t)
	options := Options{Enabled: true, Everywhere: true}
	if err := Sync(svc, options); err != nil {
		t.Fatal(err)
	}
	if *writes > 2 || *writes == 0 {
		t.Fatalf("initial tag writes=%d, want 1..2", *writes)
	}
	*writes = 0
	if err := Sync(svc, options); err != nil {
		t.Fatal(err)
	}
	if *writes != 0 {
		t.Fatalf("steady-state writes=%d, want 0", *writes)
	}
	assertTagReceiptFailureKeepsTags(t, svc, paths)
	if err := Sync(svc, Options{}); err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if _, err := unix.Getxattr(path, tagAttr, make([]byte, 128)); !errors.Is(err, noTagAttr) {
			t.Fatalf("tag remains after cleanup: %v", err)
		}
	}
}

func storeWatchPolicies(t *testing.T, svc *lifecycle.Service, watches ...ledger.WatchPolicy) {
	t.Helper()
	if err := svc.Store.Update(func(state *ledger.State) error {
		state.Watches = watches
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestRecursiveWatchSkipsTagsAndCleansPrevious(t *testing.T) {
	svc, root := syncService(t), t.TempDir()
	recursiveRoot := trackedFile(t, filepath.Join(root, "recursive"), "root.log")
	recursiveNested := trackedFile(t, filepath.Join(root, "recursive", "nested"), "child.log")
	topLevel := trackedFile(t, filepath.Join(root, "top-level"), "report.log")
	for _, item := range []*ledger.Item{&recursiveRoot, &recursiveNested, &topLevel} {
		item.Source = ledger.SourceWatch
	}
	recursiveRoot.WatchID, recursiveNested.WatchID = 101, 101
	topLevel.WatchID = 102
	watches := []ledger.WatchPolicy{
		{ID: 101, Scope: ledger.WatchScopeRecursive},
		{ID: 102, Scope: ledger.WatchScopeTopLevel},
	}
	options := Options{Enabled: true, Everywhere: true, Language: i18n.English}
	storeItems(t, svc, recursiveRoot, recursiveNested)
	storeWatchPolicies(t, svc, watches...)
	writes := countTagWrites(t)
	if err := Sync(svc, options); err != nil {
		t.Fatal(err)
	}
	assertNoTag(t, recursiveRoot.Path, recursiveNested.Path)
	if *writes != 0 {
		t.Fatalf("recursive-only receipt writes=%d, want 0", *writes)
	}
	if _, err := os.Stat(filepath.Join(svc.Store.Home, "explorer.json")); !os.IsNotExist(err) {
		t.Fatalf("recursive-only sync wrote receipt: %v", err)
	}

	storeItems(t, svc, recursiveRoot, recursiveNested, topLevel)
	if err := Sync(svc, options); err != nil {
		t.Fatal(err)
	}
	assertBurialTag(t, topLevel.Path)
	assertNoTag(t, recursiveRoot.Path, recursiveNested.Path)

	watches[1].Scope = ledger.WatchScopeRecursive
	storeWatchPolicies(t, svc, watches...)
	if err := Sync(svc, options); err != nil {
		t.Fatal(err)
	}
	assertNoTag(t, recursiveRoot.Path, recursiveNested.Path, topLevel.Path)
	index, err := loadDirectories(filepath.Join(svc.Store.Home, "explorer.json"))
	if err != nil || len(index) != 0 {
		t.Fatalf("former top-level receipt remains: %v %v", index, err)
	}
}

func assertBurialTag(t *testing.T, path string) {
	t.Helper()
	buf := make([]byte, 128)
	n, err := unix.Getxattr(path, tagAttr, buf)
	if err != nil || string(buf[:n]) != "11-13 burial" {
		t.Fatalf("top-level tag on %s: %q %v", path, buf[:n], err)
	}
}

func assertNoTag(t *testing.T, paths ...string) {
	t.Helper()
	for _, path := range paths {
		if _, err := unix.Getxattr(path, tagAttr, nil); !errors.Is(err, noTagAttr) {
			t.Fatalf("unexpected tag on %s: %v", path, err)
		}
	}
}

func countTagWrites(t *testing.T) *int {
	t.Helper()
	writes := 0
	original := persistDirectories
	persistDirectories = func(path string, dirs map[string]directory) error {
		writes++
		return original(path, dirs)
	}
	t.Cleanup(func() { persistDirectories = original })
	return &writes
}

func assertTagReceiptFailureKeepsTags(t *testing.T, svc *lifecycle.Service, paths []string) {
	t.Helper()
	prev := persistDirectories
	persistDirectories = func(string, map[string]directory) error {
		return errors.New("injected receipt failure")
	}
	defer func() { persistDirectories = prev }()
	if err := Sync(svc, Options{}); err == nil {
		t.Fatal("receipt failure ignored")
	}
	buf := make([]byte, 128)
	for _, path := range paths {
		n, err := unix.Getxattr(path, tagAttr, buf)
		if err != nil || string(buf[:n]) != "11-13 burial" {
			t.Fatalf("tag changed before receipt: %q %v", buf[:n], err)
		}
	}
}

func TestScopeAndUserOwnedTags(t *testing.T) {
	s := syncService(t)
	root := t.TempDir()
	downloads := filepath.Join(root, "Downloads")
	a := trackedFile(t, downloads, "a")
	b := trackedFile(t, root, "b")
	c := trackedFile(t, root, "c")
	c.WatchID = 7
	if err := unix.Setxattr(a.Path, tagAttr, []byte("11-13 burial"), 0); err != nil {
		t.Fatal(err)
	}
	storeItems(t, s, a, b, c)
	opts := Options{Enabled: true, Folders: []string{downloads}, Language: i18n.English}
	if err := Sync(s, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := unix.Getxattr(b.Path, tagAttr, nil); !errors.Is(err, noTagAttr) {
		t.Fatalf("out-of-scope file: %v", err)
	}
	targets, err := CleanupTargets(s.Store.Home)
	if err != nil || len(targets) != 1 || targets[0] != c.Path {
		t.Fatalf("cleanup targets: %v %v", targets, err)
	}
	if err := os.Rename(c.Path, c.Path+"-moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.Path, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := unix.Setxattr(c.Path, tagAttr, []byte("11-13 burial"), 0); err != nil {
		t.Fatal(err)
	}
	storeItems(t, s)
	if err := Sync(s, opts); err == nil {
		t.Fatal("silently dropped unresolved identity")
	}
	for _, p := range []string{a.Path, c.Path} {
		buf := make([]byte, 128)
		n, err := unix.Getxattr(p, tagAttr, buf)
		if err != nil || string(buf[:n]) != "11-13 burial" {
			t.Fatalf("lost user tag on %s: %v", p, err)
		}
	}
}
