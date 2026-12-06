package ledger_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	core "github.com/woodfishhhh/obituary/internal/core/ledger"
)

func TestGraveNoticeIndexNegativeFilter(t *testing.T) {
	s := core.Store{Home: t.TempDir()}
	path := filepath.Join(s.Home, "old")
	if s.MightHaveBurial(path) {
		t.Fatal("missing index matched")
	}
	if err := s.Update(func(st *core.State) error {
		st.Burials = []core.Burial{{ID: 1, Path: path, IsDir: true, PurgeAt: time.Now().Add(time.Hour)}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path string
		want bool
	}{{path, true}, {filepath.Join(path, "child"), true}, {path + "-sibling", false}, {filepath.Join(s.Home, "OLD"), false}} {
		if got := s.MightHaveBurial(tc.path); got != tc.want {
			t.Fatalf("%s: %v", tc.path, got)
		}
	}
	before, _ := os.ReadFile(filepath.Join(s.Home, "store.json"))
	s.RefreshGraveNoticeIndex()
	after, _ := os.ReadFile(filepath.Join(s.Home, "store.json"))
	if !bytes.Equal(before, after) {
		t.Fatal("index refresh changed ledger")
	}
	if err := s.Update(func(st *core.State) error { st.Burials = nil; return nil }); err != nil {
		t.Fatal(err)
	}
	if s.MightHaveBurial(path) {
		t.Fatal("removed record retained")
	}
}

func TestGraveNoticeIndexFailurePreservesCommit(t *testing.T) {
	s := core.Store{Home: t.TempDir()}
	if err := os.Mkdir(filepath.Join(s.Home, "grave-notice-paths.json"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.Update(func(st *core.State) error {
		st.Burials = []core.Burial{{ID: 1, Path: filepath.Join(s.Home, "old")}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	st, err := s.ReadSnapshot()
	if err != nil || len(st.Burials) != 1 {
		t.Fatalf("advisory cache affected commit: %+v %v", st, err)
	}
}

func TestGraveNoticeCacheInvalidatesOnSameTickSameSizeReplacement(t *testing.T) {
	home := t.TempDir()
	s := core.Store{Home: home}
	pathA := filepath.Join(home, "alpha.txt")
	pathB := filepath.Join(home, "bravo.txt")
	if err := s.Update(func(st *core.State) error {
		st.Burials = []core.Burial{{ID: 1, Path: pathA, PurgeAt: time.Now().Add(time.Hour)}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if !s.MightHaveBurial(pathA) || s.MightHaveBurial(pathB) {
		t.Fatal("initial cache state mismatch")
	}
	indexPath := filepath.Join(home, "grave-notice-paths.json")
	infoBefore, err := os.Stat(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	// Simulate another process replacing grave-notice-paths.json atomically
	// with an equal-length payload within the same filesystem mtime tick.
	payload, err := json.Marshal(struct {
		Generation string `json:"generation"`
		Paths      []struct {
			ID   int64  `json:"id,omitempty"`
			Path string `json:"path"`
		} `json:"paths"`
	}{
		Generation: "",
		Paths: []struct {
			ID   int64  `json:"id,omitempty"`
			Path string `json:"path"`
		}{{ID: 2, Path: pathB}},
	})
	if err != nil {
		t.Fatal(err)
	}
	origRaw, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(payload) != len(origRaw) {
		// Match generation field if present so byte lengths are identical.
		var rawMap map[string]any
		if err := json.Unmarshal(origRaw, &rawMap); err == nil {
			rawMap["paths"] = []map[string]any{{"id": 2, "path": pathB}}
			payload, _ = json.Marshal(rawMap)
		}
	}
	if len(payload) != len(origRaw) {
		t.Fatalf("test setup requires equal-size replacement: %d vs %d", len(payload), len(origRaw))
	}
	tmp := filepath.Join(home, "grave-notice-paths.json.ext")
	if err := os.WriteFile(tmp, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(tmp, infoBefore.ModTime(), infoBefore.ModTime()); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, indexPath); err != nil {
		t.Fatal(err)
	}
	if !s.MightHaveBurial(pathB) {
		t.Fatal("cache returned stale index after same-tick equal-size atomic replacement")
	}
	if s.MightHaveBurial(pathA) {
		t.Fatal("cache retained removed path after same-tick equal-size atomic replacement")
	}
}

func TestGraveNoticeCacheConcurrentReadAndReplace(t *testing.T) {
	home := t.TempDir()
	s := core.Store{Home: home}
	finalPath := filepath.Join(home, "final-target.txt")
	var wg sync.WaitGroup
	stop := make(chan struct{})
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = s.MightHaveBurial(finalPath)
					_ = s.FilterMightHaveBurial([]string{finalPath}, nil)
				}
			}
		}()
	}
	for i := range 25 {
		p := filepath.Join(home, "iter-"+string(rune('a'+i%26))+".txt")
		if err := s.Update(func(st *core.State) error {
			st.Burials = []core.Burial{{ID: int64(i + 1), Path: p, PurgeAt: time.Now().Add(time.Hour)}}
			return nil
		}); err != nil {
			close(stop)
			wg.Wait()
			t.Fatal(err)
		}
	}
	if err := s.Update(func(st *core.State) error {
		st.Burials = []core.Burial{{ID: 999, Path: finalPath, PurgeAt: time.Now().Add(time.Hour)}}
		return nil
	}); err != nil {
		close(stop)
		wg.Wait()
		t.Fatal(err)
	}
	close(stop)
	wg.Wait()
	if !s.MightHaveBurial(finalPath) {
		t.Fatal("stale concurrent reader overwrote latest notice cache entry")
	}
}
