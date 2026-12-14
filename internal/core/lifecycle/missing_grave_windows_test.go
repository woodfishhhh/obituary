//go:build windows

package lifecycle_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"golang.org/x/sys/windows"
)

func unusedDriveLetter(t *testing.T) string {
	t.Helper()
	for _, letter := range []string{"Z", "Y", "X", "W", "Q"} {
		drive := letter + `:\`
		if _, err := os.Lstat(drive); errors.Is(err, os.ErrNotExist) {
			return drive
		}
	}
	t.Skip("no unused Windows drive letter available")
	return ""
}

func TestWindowsMissingDriveRootDiagnosisAndDismiss(t *testing.T) {
	f := newFixture(t)
	keepPath := f.file("keep-on-c.txt")
	if _, err := f.svc.Bury([]string{keepPath}, false, ""); err != nil {
		t.Fatal(err)
	}

	goneDrive := unusedDriveLetter(t)
	gonePath := filepath.Join(goneDrive, "work", "gone.bin")
	goneRoot := core.GraveyardRoot(f.svc, gonePath)
	if !strings.HasPrefix(strings.ToUpper(goneRoot), strings.ToUpper(goneDrive)) {
		t.Fatalf("expected cross-volume root under %s, got %s", goneDrive, goneRoot)
	}

	// Simulate an existing burial from the now-removed drive (like merging/deleting D:\).
	if err := f.svc.Store.UpdateGraveyard(func(st *ledger.State) error {
		id := st.NextID
		st.NextID++
		st.Burials = append(st.Burials, core.Burial{
			ID:       id,
			Path:     gonePath,
			Grave:    filepath.Join(goneRoot, "99-20261201T000000Z-abcdef", "gone.bin"),
			BuriedAt: f.clock,
			PurgeAt:  f.clock.Add(24 * time.Hour),
			Identity: &core.Identity{Volume: goneDrive, Serial: 0x11223344, FileID: "00000000000000000000000000000099"},
			GraveID:  &core.Identity{Volume: goneDrive, Serial: 0x11223344, FileID: "000000000000000000000000000000aa"},
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	diags, scanErr := f.svc.DiagnosePendingGraves()
	if scanErr == nil || len(diags) != 1 {
		t.Fatalf("expected 1 missing-drive diagnostic, got diags=%+v err=%v", diags, scanErr)
	}
	d := diags[0]
	if d.Kind != core.GraveKindMissing || !d.CanDismissMissing || d.CanForcePurge || d.CanResurrect || d.MissingScope != "volume" {
		t.Fatalf("unexpected Windows missing-drive diagnostic: %+v", d)
	}
	if !strings.EqualFold(d.Volume, goneDrive) {
		t.Fatalf("expected volume %s, got %q", goneDrive, d.Volume)
	}

	st, err := f.svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	if !f.svc.HasPendingManifests(st) {
		t.Fatal("HasPendingManifests must return true when a ledger volume is missing")
	}

	reply, err := f.svc.DismissMissingGrave(d.Manifest)
	if err != nil || reply.Error != "" || reply.Action != core.ActionLost {
		t.Fatalf("DismissMissingGrave failed: %+v %v", reply, err)
	}

	after, err := f.svc.Store.Read()
	if err != nil || len(after.Burials) != 1 || after.Burials[0].Path != keepPath {
		t.Fatalf("local burial damaged or gone burial remained: %+v err=%v", after.Burials, err)
	}
	if !exists(after.Burials[0].Grave) {
		t.Fatal("local grave file disappeared")
	}
	if rem, err := f.svc.DiagnosePendingGraves(); err != nil || len(rem) != 0 {
		t.Fatalf("diagnostics not cleared: %+v err=%v", rem, err)
	}
}

func TestWindowsMissingPathErrorClassification(t *testing.T) {
	if !core.IsMissingPathErrorForTest(windows.ERROR_INVALID_DRIVE) {
		t.Fatal("ERROR_INVALID_DRIVE must classify as missing")
	}
	if !core.IsMissingPathErrorForTest(windows.ERROR_PATH_NOT_FOUND) {
		t.Fatal("ERROR_PATH_NOT_FOUND must classify as missing")
	}
	if !core.IsMissingPathErrorForTest(windows.ERROR_FILE_NOT_FOUND) {
		t.Fatal("ERROR_FILE_NOT_FOUND must classify as missing")
	}
	if core.IsMissingPathErrorForTest(windows.ERROR_ACCESS_DENIED) {
		t.Fatal("ERROR_ACCESS_DENIED must never classify as missing")
	}
}
