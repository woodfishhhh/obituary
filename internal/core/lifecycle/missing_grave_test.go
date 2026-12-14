package lifecycle_test

import (
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

type missingVolumeFS struct {
	*testFS
	offlineRoots []string
	offlineVols  []string
	err          error
}

func (f missingVolumeFS) isOffline(path string) bool {
	for _, r := range f.offlineRoots {
		if samePath(path, r) || strings.HasPrefix(strings.ToLower(filepath.Clean(path)), strings.ToLower(filepath.Clean(r))+string(filepath.Separator)) {
			return true
		}
	}
	for _, v := range f.offlineVols {
		if samePath(path, v) {
			return true
		}
	}
	return false
}

func (f missingVolumeFS) RealPath(path string) (string, error) {
	if f.isOffline(path) {
		if f.err != nil {
			return "", f.err
		}
		return "", corefs.ErrNotFound
	}
	return f.testFS.RealPath(path)
}

func (f missingVolumeFS) Identify(path string) (core.Identity, error) {
	if f.isOffline(path) {
		if f.err != nil {
			return core.Identity{}, f.err
		}
		return core.Identity{}, corefs.ErrNotFound
	}
	return f.testFS.Identify(path)
}

type permDeniedFS struct {
	*testFS
	target string
}

func (f permDeniedFS) RealPath(path string) (string, error) {
	if samePath(path, f.target) {
		return "", os.ErrPermission
	}
	return f.testFS.RealPath(path)
}

func (f permDeniedFS) Identify(path string) (core.Identity, error) {
	if samePath(path, f.target) {
		return core.Identity{}, os.ErrPermission
	}
	return f.testFS.Identify(path)
}

func TestDiagnoseAndDismissMissingBurialOnDisk(t *testing.T) {
	f := newFixture(t)
	keepPath := f.file("keep.txt")
	gonePath := f.file("gone.txt")
	res, err := f.svc.Bury([]string{keepPath, gonePath}, false, "")
	if err != nil || core.GraveFailed(res) || len(res) != 2 {
		t.Fatalf("bury setup failed: %+v %v", res, err)
	}
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Burials) != 2 {
		t.Fatalf("expected 2 burials: %+v %v", st.Burials, err)
	}
	keepBurial := st.Burials[0]
	goneBurial := st.Burials[1]
	// Mark goneBurial as purging and delete its grave directory externally.
	if err := f.svc.Store.UpdateGraveyard(func(st *ledger.State) error {
		st.Burials[1].PurgeIntent = &ledger.PurgeIntent{VerifiedAt: f.clock, Basis: "test"}
		st.Burials[1].LastPurgeError = "scan failed"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Dir(goneBurial.Grave)); err != nil {
		t.Fatal(err)
	}

	diags, err := f.svc.DiagnosePendingGraves()
	if err != nil {
		t.Fatalf("DiagnosePendingGraves err: %v", err)
	}
	if len(diags) != 1 {
		t.Fatalf("expected 1 diagnostic, got %+v", diags)
	}
	d := diags[0]
	if d.ID != goneBurial.ID || d.Kind != core.GraveKindMissing || !d.CanDismissMissing || d.CanForcePurge || d.CanResurrect {
		t.Fatalf("unexpected missing diagnostic: %+v", d)
	}

	// Refusal invariant: if the grave directory reappears on disk, DismissMissingGrave MUST refuse!
	if err := os.MkdirAll(filepath.Dir(goneBurial.Grave), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(goneBurial.Grave, []byte("restored-on-disk"), 0o600); err != nil {
		t.Fatal(err)
	}
	if reply, err := f.svc.DismissMissingGrave(fmt.Sprintf("#%d", goneBurial.ID)); err == nil || reply.Action != "" {
		t.Fatalf("DismissMissingGrave accepted existing grave on disk: %+v %v", reply, err)
	}
	if !exists(goneBurial.Grave) {
		t.Fatal("refused dismissal deleted disk file")
	}

	// Remove the grave again and dismiss legitimately.
	if err := os.RemoveAll(filepath.Dir(goneBurial.Grave)); err != nil {
		t.Fatal(err)
	}
	reply, err := f.svc.DismissMissingGrave(fmt.Sprintf("#%d", goneBurial.ID))
	if err != nil || reply.Error != "" || reply.Action != core.ActionLost {
		t.Fatalf("DismissMissingGrave failed: %+v %v", reply, err)
	}

	// Verify isolation: keepBurial and its grave file are completely intact, goneBurial is removed.
	after, err := f.svc.Store.Read()
	if err != nil || len(after.Burials) != 1 || after.Burials[0].ID != keepBurial.ID {
		t.Fatalf("unexpected burials after dismiss: %+v err=%v", after.Burials, err)
	}
	if !exists(keepBurial.Grave) || read(t, keepBurial.Grave) != "keep.txt" {
		t.Fatal("healthy sibling grave damaged")
	}
	rem, err := f.svc.DiagnosePendingGraves()
	if err != nil || len(rem) != 0 {
		t.Fatalf("diagnostics did not clear: %+v %v", rem, err)
	}
	events, err := f.svc.Store.History(20)
	if err != nil {
		t.Fatal(err)
	}
	foundLost := false
	for _, ev := range events {
		if ev.Action == core.ActionLost && ev.ID == goneBurial.ID {
			foundLost = true
			break
		}
	}
	if !foundLost {
		t.Fatalf("missing ActionLost audit event for #%d: %+v", goneBurial.ID, events)
	}
}

func TestDiagnoseAndDismissMissingRootAndVolume(t *testing.T) {
	f := newFixture(t)
	goneDir := filepath.Join(f.dir, "external-drive")
	goneRoot := core.GraveyardRoot(f.svc, goneDir)
	goneGrave := filepath.Join(goneRoot, "99-20261201T000000Z-abcdef", "removed.txt")
	goneItemPath := filepath.Join(goneDir, "tracked.txt")

	// Add burial and active item whose graveyard root is goneRoot, with nothing on disk.
	err := f.svc.Store.UpdateGraveyard(func(st *ledger.State) error {
		id := st.NextID
		st.NextID++
		st.Burials = append(st.Burials, core.Burial{
			ID:       id,
			Path:     filepath.Join(goneDir, "removed.txt"),
			Grave:    goneGrave,
			BuriedAt: f.clock,
			PurgeAt:  f.clock.Add(24 * time.Hour),
			Identity: &core.Identity{Volume: goneDir, Serial: 42, FileID: "00000000000000000000000000000001"},
			GraveID:  &core.Identity{Volume: goneDir, Serial: 42, FileID: "00000000000000000000000000000002"},
		})
		itID := st.NextID
		st.NextID++
		st.Items = append(st.Items, core.Item{
			ID:        itID,
			Path:      goneItemPath,
			ExpiresAt: f.clock.Add(time.Hour),
			Identity:  &core.Identity{Volume: goneDir, Serial: 42, FileID: "00000000000000000000000000000003"},
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	vol := pathutil.VolumeRoot(goneRoot)
	offlineFS := missingVolumeFS{
		testFS:       f.fs,
		offlineRoots: []string{goneRoot, goneDir},
		offlineVols:  []string{vol},
		err:          os.ErrNotExist,
	}
	f.svc.FS = offlineFS

	diags, scanErr := f.svc.DiagnosePendingGraves()
	if scanErr == nil || len(diags) == 0 {
		t.Fatalf("expected missing root diagnostic, got diags=%+v err=%v", diags, scanErr)
	}
	var rootDiag *core.GraveDiagnostic
	for i := range diags {
		if diags[i].Manifest == goneRoot {
			rootDiag = &diags[i]
			break
		}
	}
	if rootDiag == nil || rootDiag.Kind != core.GraveKindMissing || !rootDiag.CanDismissMissing || rootDiag.CanForcePurge || rootDiag.CanResurrect || rootDiag.MissingScope != "volume" {
		t.Fatalf("unexpected root diagnostic: %+v", diags)
	}
	stRead, err := f.svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if !f.svc.HasPendingManifests(stRead) {
		t.Fatal("HasPendingManifests should report true for offline root")
	}

	// Reconnecting the volume/root on disk must cause DismissMissingGrave to refuse!
	if err := os.MkdirAll(goneRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	f.svc.FS = f.fs
	if reply, err := f.svc.DismissMissingGrave(rootDiag.Manifest); err == nil || reply.Action != "" {
		t.Fatalf("DismissMissingGrave accepted reconnected root: %+v %v", reply, err)
	}
	if err := os.RemoveAll(goneRoot); err != nil {
		t.Fatal(err)
	}
	f.svc.FS = offlineFS

	reply, err := f.svc.DismissMissingGrave(rootDiag.Manifest)
	if err != nil || reply.Error != "" || reply.Action != core.ActionLost {
		t.Fatalf("DismissMissingGrave(root) failed: %+v %v", reply, err)
	}
	after, err := f.svc.Store.Read()
	if err != nil || len(after.Burials) != 0 || len(after.Items) != 0 {
		t.Fatalf("gone records remained after root dismiss: burials=%+v items=%+v err=%v", after.Burials, after.Items, err)
	}
	if after.GraveyardIndex != nil && len(after.GraveyardIndex.Volumes) != 0 {
		t.Fatalf("GraveyardIndex.Volumes remained non-empty after root dismissal: %+v", after.GraveyardIndex.Volumes)
	}
	// Restore online FS for Home/graveyard (on POSIX Home/graveyard shares the same mount as f.dir)
	// and verify no pending manifests or diagnostics remain.
	f.svc.FS = f.fs
	if f.svc.HasPendingManifests(after) {
		t.Fatal("HasPendingManifests remained true after root dismissal")
	}
	if diagsAfter, err := f.svc.DiagnosePendingGraves(); err != nil || len(diagsAfter) != 0 {
		t.Fatalf("diagnostics did not clear after root dismissal: %+v %v", diagsAfter, err)
	}
}

func TestDismissMissingGraveRefusesPermissionAndEmptyGrave(t *testing.T) {
	f := newFixture(t)
	p := f.file("empty-grave.txt")
	if _, err := f.svc.Bury([]string{p}, false, ""); err != nil {
		t.Fatal(err)
	}
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Burials) != 1 {
		t.Fatal(st.Burials, err)
	}
	b := st.Burials[0]
	// Case 1: Empty grave directory still exists on disk -> MUST NOT dismiss.
	if err := os.Remove(b.Grave); err != nil {
		t.Fatal(err)
	}
	diags, err := f.svc.DiagnosePendingGraves()
	if err != nil || len(diags) != 1 || diags[0].CanDismissMissing {
		t.Fatalf("empty grave on disk must not be dismissible as missing: %+v err=%v", diags, err)
	}
	if _, err := f.svc.DismissMissingGrave(fmt.Sprintf("#%d", b.ID)); !errors.Is(err, core.ErrUnsafe) {
		t.Fatalf("expected ErrUnsafe when dismissing existing empty grave, got %v", err)
	}

	// Case 2: Grave dir missing, but FS returns ErrPermission -> MUST NOT dismiss.
	if err := os.RemoveAll(filepath.Dir(b.Grave)); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.Store.UpdateGraveyard(func(st *ledger.State) error {
		st.Burials[0].PurgeIntent = &ledger.PurgeIntent{VerifiedAt: f.clock, Basis: "test"}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.svc.FS = permDeniedFS{testFS: f.fs, target: filepath.Dir(b.Grave)}
	diags, _ = f.svc.DiagnosePendingGraves()
	if len(diags) != 1 || diags[0].CanDismissMissing {
		t.Fatalf("permission error must not be treated as missing: %+v", diags)
	}
	if _, err := f.svc.DismissMissingGrave(fmt.Sprintf("#%d", b.ID)); !errors.Is(err, core.ErrUnsafe) {
		t.Fatalf("expected ErrUnsafe on permission error, got %v", err)
	}
}

// Property: For randomized existing graves, non-existent IDs, and mixed healthy/missing
// records, DismissMissingGrave NEVER deletes or modifies ledger records for existing
// graves or invalid targets, and ONLY removes the explicitly targeted missing record.
func TestPropertyDismissMissingGraveSafetyAndIsolation(t *testing.T) {
	rng := rand.New(rand.NewPCG(0x5a17, 0x99ef))
	f := newFixture(t)

	var keepIDs []int64
	var missingIDs []int64
	for i := range 10 {
		path := f.file(fmt.Sprintf("item-%d.txt", i))
		if _, err := f.svc.Bury([]string{path}, false, ""); err != nil {
			t.Fatal(err)
		}
	}
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Burials) != 10 {
		t.Fatal(st.Burials, err)
	}
	missingSet := map[int64]bool{}
	for i, b := range st.Burials {
		if rng.IntN(2) == 0 && len(keepIDs) < 6 {
			keepIDs = append(keepIDs, b.ID)
			// Half of kept burials also have PurgeIntent (still present on disk -> must refuse!).
			if i%2 == 0 {
				_ = f.svc.Store.UpdateGraveyard(func(s *ledger.State) error {
					s.Burials[s.BurialIndex(b.ID)].PurgeIntent = &ledger.PurgeIntent{VerifiedAt: f.clock, Basis: "test"}
					return nil
				})
			}
			continue
		}
		missingIDs = append(missingIDs, b.ID)
		missingSet[b.ID] = true
		_ = f.svc.Store.UpdateGraveyard(func(s *ledger.State) error {
			s.Burials[s.BurialIndex(b.ID)].PurgeIntent = &ledger.PurgeIntent{VerifiedAt: f.clock, Basis: "test"}
			return nil
		})
		if err := os.RemoveAll(filepath.Dir(b.Grave)); err != nil {
			t.Fatal(err)
		}
	}
	if len(keepIDs) == 0 || len(missingIDs) == 0 {
		// Ensure deterministic coverage if RNG skewed.
		b := st.Burials[0]
		if missingSet[b.ID] {
			keepIDs = append(keepIDs, b.ID)
			delete(missingSet, b.ID)
		}
	}

	// Property A: Attempting to dismiss any still-existing burial or random nonexistent ID
	// MUST return an error and leave Store.Read() completely unchanged.
	beforeBytes, err := os.ReadFile(filepath.Join(f.svc.Store.Home, "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	for range 25 {
		var badTarget string
		switch rng.IntN(4) {
		case 0:
			badTarget = fmt.Sprintf("#%d", keepIDs[rng.IntN(len(keepIDs))])
		case 1:
			badTarget = fmt.Sprintf("#%d", 10000+rng.IntN(90000))
		case 2:
			badTarget = ""
		default:
			badTarget = filepath.Join(f.dir, fmt.Sprintf("nonexistent-%d", rng.IntN(9999)))
		}
		if _, err := f.svc.DismissMissingGrave(badTarget); err == nil {
			t.Fatalf("expected refusal for bad target %q", badTarget)
		}
		afterBytes, err := os.ReadFile(filepath.Join(f.svc.Store.Home, "store.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(beforeBytes, afterBytes) {
			t.Fatalf("refused DismissMissingGrave(%q) mutated store.json", badTarget)
		}
	}

	// Property B: Dismissing each truly missing burial removes ONLY that ID,
	// leaving every kept burial and its file on disk untouched.
	for _, id := range missingIDs {
		if !missingSet[id] {
			continue
		}
		if res, err := f.svc.DismissMissingGrave(fmt.Sprintf("#%d", id)); err != nil || res.Action != core.ActionLost {
			t.Fatalf("dismiss #%d failed: %+v %v", id, res, err)
		}
		cur, err := f.svc.Store.Read()
		if err != nil {
			t.Fatal(err)
		}
		for _, kid := range keepIDs {
			idx := cur.BurialIndex(kid)
			if idx < 0 {
				t.Fatalf("kept burial #%d was removed when dismissing #%d", kid, id)
			}
			if !exists(cur.Burials[idx].Grave) {
				t.Fatalf("kept grave file for #%d disappeared", kid)
			}
		}
	}
}
