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

func countGraveyardWrites(t *testing.T, fn func()) int {
	t.Helper()
	writes := 0
	restore := core.SetReplacementSync(func(file *os.File) error {
		base := filepath.Base(file.Name())
		if strings.HasPrefix(base, "graveyard.") && strings.HasSuffix(base, ".json.tmp") {
			writes++
		}
		return file.Sync()
	})
	defer restore()
	fn()
	return writes
}

func TestPurgeAllBatchesFailuresAndBackoff(t *testing.T) {
	core.RequireFsync(t)
	f := newFixture(t)
	const n = 2000
	now := f.clock
	root := filepath.Join(f.svc.Store.Home, "graveyard")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	burials := make([]core.Burial, n)
	for i := range n {
		id := int64(i + 1)
		graveDir := filepath.Join(root, fmt.Sprintf("%d-%s-aabbcc", id, now.UTC().Format("20060102T150405Z")))
		name := fmt.Sprintf("item-%d.txt", id)
		// Non-existent grave roots aren't needed: a mismatched GraveID fails verifyGraveAt
		// cleanly on a real directory while avoiding creating 2000 redundant payloads.
		if err := os.Mkdir(graveDir, 0700); err != nil {
			t.Fatal(err)
		}
		grave := filepath.Join(graveDir, name)
		burials[i] = core.Burial{
			ID:       id,
			Path:     filepath.Join(f.dir, name),
			Grave:    grave,
			GraveID:  &core.Identity{Volume: filepath.VolumeName(f.dir) + string(filepath.Separator), Serial: 0x100000000 | uint64(i+1), FileID: strings.Repeat("a", 32)},
			Identity: &core.Identity{Volume: filepath.VolumeName(f.dir) + string(filepath.Separator), Serial: 0x100000000 | uint64(i+1), FileID: strings.Repeat("b", 32)},
			BuriedAt: now.Add(-2 * time.Hour),
			PurgeAt:  now.Add(-time.Hour),
			Reason:   core.ReasonBury,
		}
	}
	if err := f.svc.Store.UpdateGraveyard(func(st *core.State) error {
		st.NextID = n + 1
		st.Burials = burials
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	var rows []core.GraveResult
	var purgeErr error
	writes := countGraveyardWrites(t, func() {
		rows, purgeErr = f.svc.Purge(true, false)
	})
	if purgeErr != nil || len(rows) != n {
		t.Fatalf("purge all failures: rows=%d err=%v", len(rows), purgeErr)
	}
	if writes != 1 {
		t.Fatalf("expected 1 batched graveyard write for %d failing burials, got %d", n, writes)
	}
	st, err := f.svc.Store.ReadSnapshot()
	if err != nil || len(st.Burials) != n {
		t.Fatalf("burials lost on failed purge: len=%d err=%v", len(st.Burials), err)
	}
	for i, b := range st.Burials {
		if b.PurgeAttempts != 1 || !b.NextPurgeAttempt.After(now) || b.LastPurgeError == "" {
			t.Fatalf("burial %d missing backoff state: %+v", i, b)
		}
	}

	// Repeating before backoff elapses with identical errors must perform zero graveyard writes.
	secondWrites := countGraveyardWrites(t, func() {
		rows, purgeErr = f.svc.Purge(true, false)
	})
	if purgeErr != nil || len(rows) != n || secondWrites != 0 {
		t.Fatalf("repeated failed purge rewrote graveyard: writes=%d rows=%d err=%v", secondWrites, len(rows), purgeErr)
	}
}

func TestPurgeAllBatchesValidDeletions(t *testing.T) {
	core.RequireFsync(t)
	f := newFixture(t)
	const n = 2000
	now := f.clock
	root := filepath.Join(f.svc.Store.Home, "graveyard")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	burials := make([]core.Burial, n)
	for i := range n {
		id := int64(i + 1)
		graveDir := filepath.Join(root, fmt.Sprintf("%d-%s-ddeeff", id, now.UTC().Format("20060102T150405Z")))
		if err := os.Mkdir(graveDir, 0700); err != nil {
			t.Fatal(err)
		}
		name := fmt.Sprintf("ok-%d.txt", id)
		grave := filepath.Join(graveDir, name)
		if err := os.WriteFile(grave, []byte("x"), 0600); err != nil {
			t.Fatal(err)
		}
		gID, err := f.fs.Identify(graveDir)
		if err != nil {
			t.Fatal(err)
		}
		oID, err := f.fs.Identify(grave)
		if err != nil {
			t.Fatal(err)
		}
		burials[i] = core.Burial{
			ID:       id,
			Path:     filepath.Join(f.dir, name),
			Grave:    grave,
			GraveID:  &gID,
			Identity: &oID,
			Size:     1,
			BuriedAt: now.Add(-2 * time.Hour),
			PurgeAt:  now.Add(-time.Hour),
			Reason:   core.ReasonBury,
		}
	}
	if err := f.svc.Store.UpdateGraveyard(func(st *core.State) error {
		st.NextID = n + 1
		st.Burials = burials
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	var rows []core.GraveResult
	var purgeErr error
	writes := countGraveyardWrites(t, func() {
		rows, purgeErr = f.svc.Purge(true, false)
	})
	if purgeErr != nil || core.GraveFailed(rows) || len(rows) != n {
		t.Fatalf("purge all valid: rows=%d failed=%v err=%v", len(rows), core.GraveFailed(rows), purgeErr)
	}
	// Batch size is 500 (maxPendingAudit/2): 4 confirms + 4 commits = 8 writes,
	// far below the old 2*N = 4000 writes.
	if writes > 16 {
		t.Fatalf("expected O(N/batch) graveyard writes for %d valid burials, got %d", n, writes)
	}
	st, err := f.svc.Store.ReadSnapshot()
	if err != nil || len(st.Burials) != 0 || st.Stats.Purged != n || st.Stats.PurgedBytes != n {
		t.Fatalf("incomplete purge: remaining=%d purged=%d bytes=%d err=%v", len(st.Burials), st.Stats.Purged, st.Stats.PurgedBytes, err)
	}
}
