//go:build windows

package lifecycle_test

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/winfs"
	"golang.org/x/sys/windows"
)

func newRecoveryService(t *testing.T) (*lifecycle.Service, string) {
	t.Helper()
	root := t.TempDir()
	home := filepath.Join(root, "home")
	svc := &lifecycle.Service{
		Store: ledger.Store{Home: home},
		FS:    winfs.FS{},
	}
	return svc, root
}

func expireAllBurials(t *testing.T, svc *lifecycle.Service) {
	t.Helper()
	past := time.Now().Add(-time.Hour)
	if err := svc.Store.UpdateGraveyard(func(st *ledger.State) error {
		for i := range st.Burials {
			st.Burials[i].PurgeAt = past
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
}

func TestDiagnoseAndPurgeInternalOnlyHardlinkedBurials(t *testing.T) {
	svc, root := newRecoveryService(t)
	dirA := filepath.Join(root, "MyDrivers")
	dirB := filepath.Join(root, "BackupDrivers")
	if err := os.MkdirAll(dirA, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirB, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "driver.sys"), []byte("driver-payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirB, "readme.txt"), []byte("backup"), 0o600); err != nil {
		t.Fatal(err)
	}

	buryRes, err := svc.Bury([]string{dirA, dirB}, false, "")
	if err != nil || lifecycle.GraveFailed(buryRes) {
		t.Fatalf("bury failed: res=%+v err=%v", buryRes, err)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Burials) != 2 {
		t.Fatalf("expected 2 burials, got %+v err=%v", st.Burials, err)
	}
	// Simulate two buried driver backups whose internal files are hard-linked
	// only to each other (0 hard links outside the graveyard).
	fileA := filepath.Join(st.Burials[0].Grave, "driver.sys")
	fileB := filepath.Join(st.Burials[1].Grave, "driver.sys")
	if err := os.Link(fileA, fileB); err != nil {
		t.Fatal(err)
	}
	// Set read-only attribute to confirm internal recovery also clears it safely.
	p, err := windows.UTF16PtrFromString(fileA)
	if err != nil {
		t.Fatal(err)
	}
	if err := windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_READONLY); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = windows.SetFileAttributes(p, windows.FILE_ATTRIBUTE_NORMAL)
	})

	expireAllBurials(t, svc)

	// Standard purge must fail closed on hard links and leave both in purging state.
	results, err := svc.Purge(false, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 || !lifecycle.GraveFailed(results) {
		t.Fatalf("standard purge unexpectedly succeeded on hardlinked graves: %+v", results)
	}

	diags, err := svc.DiagnosePendingGraves()
	if err != nil {
		t.Fatal(err)
	}
	if len(diags) != 2 {
		t.Fatalf("expected 2 pending diagnostics, got %d: %+v", len(diags), diags)
	}
	for _, d := range diags {
		if d.Kind != lifecycle.GraveKindInternalHardlink || !d.CanForcePurge || !d.CanResurrect || d.ExternalLinks != 0 || d.HardlinkFiles != 1 {
			t.Fatalf("unexpected diagnostic: %+v", d)
		}
		if len(d.PeerBurialIDs) != 1 || len(d.PeerPaths) != 1 {
			t.Fatalf("expected peer burial reference, got %+v", d)
		}
	}

	// Explicitly authorize purging the first stuck burial.
	res1, err := svc.PurgeInternalHardlinkedBurial(diags[0].ID)
	if err != nil || res1.Error != "" || res1.Action != lifecycle.ActionPurged {
		t.Fatalf("internal hardlink purge #1 failed: res=%+v err=%v", res1, err)
	}
	// The second burial's file data must still exist intact before it is purged.
	st, err = svc.Store.Read()
	if err != nil || len(st.Burials) != 1 {
		t.Fatalf("expected 1 remaining burial, got %+v err=%v", st.Burials, err)
	}
	data, err := os.ReadFile(filepath.Join(st.Burials[0].Grave, "driver.sys"))
	if err != nil || string(data) != "driver-payload" {
		t.Fatalf("peer grave data damaged after unlinking first grave: %q err=%v", string(data), err)
	}

	// Explicitly purge the second burial as well.
	res2, err := svc.PurgeInternalHardlinkedBurial(diags[1].ID)
	if err != nil || res2.Error != "" || res2.Action != lifecycle.ActionPurged {
		t.Fatalf("internal hardlink purge #2 failed: res=%+v err=%v", res2, err)
	}
	remaining, err := svc.DiagnosePendingGraves()
	if err != nil || len(remaining) != 0 {
		t.Fatalf("expected 0 pending diagnostics after cleanup, got %+v err=%v", remaining, err)
	}
}

func TestRefusesPurgeWhenExternalHardlinkExistsOutsideGraveyard(t *testing.T) {
	svc, root := newRecoveryService(t)
	buriedDir := filepath.Join(root, "OldBackup")
	if err := os.MkdirAll(buriedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(buriedDir, "shared.bin"), []byte("precious-data"), 0o600); err != nil {
		t.Fatal(err)
	}
	buryRes, err := svc.Bury([]string{buriedDir}, false, "")
	if err != nil || lifecycle.GraveFailed(buryRes) {
		t.Fatalf("bury failed: res=%+v err=%v", buryRes, err)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Burials) != 1 {
		t.Fatalf("expected 1 burial, got %+v err=%v", st.Burials, err)
	}
	outside := filepath.Join(root, "active-copy.bin")
	if err := os.Link(filepath.Join(st.Burials[0].Grave, "shared.bin"), outside); err != nil {
		t.Fatal(err)
	}

	expireAllBurials(t, svc)
	if _, err := svc.Purge(false, false); err != nil {
		t.Fatal(err)
	}

	diags, err := svc.DiagnosePendingGraves()
	if err != nil || len(diags) != 1 {
		t.Fatalf("expected 1 diagnostic, got %+v err=%v", diags, err)
	}
	d := diags[0]
	if d.Kind != lifecycle.GraveKindExternalHardlink || d.CanForcePurge || d.ExternalLinks != 1 || len(d.ExternalSamples) != 1 {
		t.Fatalf("expected external_hardlink refusal diagnosis, got %+v", d)
	}

	res, err := svc.PurgeInternalHardlinkedBurial(d.ID)
	if err != nil {
		t.Fatalf("unexpected fatal error: %v", err)
	}
	if res.Action == lifecycle.ActionPurged || !strings.Contains(res.Error, "outside the graveyard") {
		t.Fatalf("external hardlink was not refused: %+v", res)
	}
	data, err := os.ReadFile(outside)
	if err != nil || string(data) != "precious-data" {
		t.Fatalf("external hardlink damaged: %q err=%v", string(data), err)
	}
}

func TestResurrectStuckPurgingBurial(t *testing.T) {
	svc, root := newRecoveryService(t)
	dirA := filepath.Join(root, "DriversA")
	dirB := filepath.Join(root, "DriversB")
	if err := os.MkdirAll(dirA, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirB, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "a.sys"), []byte("keep-me"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirB, "b.txt"), []byte("peer"), 0o600); err != nil {
		t.Fatal(err)
	}
	buryRes, err := svc.Bury([]string{dirA, dirB}, false, "")
	if err != nil || lifecycle.GraveFailed(buryRes) {
		t.Fatalf("bury failed: res=%+v err=%v", buryRes, err)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Burials) != 2 {
		t.Fatalf("expected 2 burials, got %+v err=%v", st.Burials, err)
	}
	if err := os.Link(filepath.Join(st.Burials[0].Grave, "a.sys"), filepath.Join(st.Burials[1].Grave, "a.sys")); err != nil {
		t.Fatal(err)
	}

	expireAllBurials(t, svc)
	if _, err := svc.Purge(false, false); err != nil {
		t.Fatal(err)
	}

	diags, err := svc.DiagnosePendingGraves()
	if err != nil || len(diags) != 2 {
		t.Fatalf("expected 2 diagnostics, got %+v err=%v", diags, err)
	}
	target := diags[0]
	// Standard Resurrect still refuses a burial with PurgeIntent set.
	stdRes, err := svc.Resurrect([]string{filepath.Base(target.Path)})
	if err != nil || len(stdRes) != 1 || stdRes[0].Error == "" {
		t.Fatalf("standard resurrect should still guard PurgeIntent: %+v err=%v", stdRes, err)
	}

	// Explicit ResurrectStuckBurial restores it cleanly back to its original path.
	res, err := svc.ResurrectStuckBurial(target.ID)
	if err != nil || res.Error != "" || res.Action != lifecycle.ActionResurrected {
		t.Fatalf("resurrect stuck burial failed: %+v err=%v", res, err)
	}
	data, err := os.ReadFile(filepath.Join(target.Path, "a.sys"))
	if err != nil || string(data) != "keep-me" {
		t.Fatalf("restored file missing: %q err=%v", string(data), err)
	}
}

func TestResurrectStuckBurialPreservesPurgeIntentAndBackoffOnFailure(t *testing.T) {
	svc, root := newRecoveryService(t)
	parent := filepath.Join(root, "origin")
	dirA := filepath.Join(parent, "DriversA")
	dirB := filepath.Join(root, "DriversB")
	if err := os.MkdirAll(dirA, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirB, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "a.sys"), []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirB, "b.txt"), []byte("peer"), 0o600); err != nil {
		t.Fatal(err)
	}
	buryRes, err := svc.Bury([]string{dirA, dirB}, false, "")
	if err != nil || lifecycle.GraveFailed(buryRes) {
		t.Fatalf("bury failed: res=%+v err=%v", buryRes, err)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Burials) != 2 {
		t.Fatalf("expected 2 burials, got %+v err=%v", st.Burials, err)
	}
	if err := os.Link(filepath.Join(st.Burials[0].Grave, "a.sys"), filepath.Join(st.Burials[1].Grave, "a.sys")); err != nil {
		t.Fatal(err)
	}

	expireAllBurials(t, svc)
	if _, err := svc.Purge(false, false); err != nil {
		t.Fatal(err)
	}
	// Pin a future backoff window and replace parent with a junction so restoreBurial
	// must refuse to restore into a redirected parent.
	futureRetry := time.Now().Add(2 * time.Hour).UTC().Truncate(time.Second)
	targetID := st.Burials[0].ID
	if err := svc.Store.UpdateGraveyard(func(s *ledger.State) error {
		idx := s.BurialIndex(targetID)
		s.Burials[idx].PurgeAttempts = 3
		s.Burials[idx].NextPurgeAttempt = futureRetry
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(parent); err != nil {
		t.Fatal(err)
	}
	decoy := filepath.Join(root, "decoy")
	if err := os.Mkdir(decoy, 0o700); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", parent, decoy).CombinedOutput(); err != nil {
		t.Fatalf("mklink /J failed: %v (%s)", err, string(out))
	}

	res, err := svc.ResurrectStuckBurial(targetID)
	if err != nil {
		t.Fatalf("unexpected fatal error: %v", err)
	}
	if res.Error == "" || res.Action == lifecycle.ActionResurrected {
		t.Fatalf("resurrection into redirected parent should have failed: %+v", res)
	}
	after, err := svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	idx := after.BurialIndex(targetID)
	if idx < 0 {
		t.Fatalf("burial #%d disappeared after failed resurrection", targetID)
	}
	b := after.Burials[idx]
	if b.PurgeIntent == nil || b.PurgeAttempts != 3 || !b.NextPurgeAttempt.Equal(futureRetry) {
		t.Fatalf("failed resurrection clobbered PurgeIntent/backoff: intent=%+v attempts=%d next=%v want=%v",
			b.PurgeIntent, b.PurgeAttempts, b.NextPurgeAttempt, futureRetry)
	}
}

type irregularReparseFS struct {
	winfs.FS
	irregularPath string
}

func (f irregularReparseFS) InspectHardlinks(path string) (corefs.Identity, fs.FileMode, uint32, error) {
	id, mode, links, err := f.FS.InspectHardlinks(path)
	if err == nil && strings.EqualFold(filepath.Clean(path), filepath.Clean(f.irregularPath)) {
		mode |= fs.ModeIrregular
	}
	return id, mode, links, err
}

func TestHardlinkDiagnosisMarksIrregularReparseDirIncomplete(t *testing.T) {
	svc, root := newRecoveryService(t)
	dirA := filepath.Join(root, "CloudA")
	cloudSub := filepath.Join(dirA, "zzz_placeholder")
	dirB := filepath.Join(root, "CloudB")
	if err := os.MkdirAll(cloudSub, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(dirB, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirA, "shared.dat"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dirB, "note.txt"), []byte("y"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Bury([]string{dirA, dirB}, false, ""); err != nil {
		t.Fatal(err)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Burials) != 2 {
		t.Fatalf("burials: %+v err=%v", st.Burials, err)
	}
	if err := os.Link(filepath.Join(st.Burials[0].Grave, "shared.dat"), filepath.Join(st.Burials[1].Grave, "shared.dat")); err != nil {
		t.Fatal(err)
	}
	expireAllBurials(t, svc)
	if _, err := svc.Purge(false, false); err != nil {
		t.Fatal(err)
	}

	// Mark the subdirectory as an irregular reparse point (e.g., cloud placeholder).
	placeholderInGrave := filepath.Join(st.Burials[0].Grave, "zzz_placeholder")
	if _, err := os.Stat(placeholderInGrave); err != nil {
		t.Fatalf("expected placeholder subdir to remain in grave: %v", err)
	}
	svc.FS = irregularReparseFS{
		FS:            winfs.FS{},
		irregularPath: placeholderInGrave,
	}
	diags, err := svc.DiagnosePendingGraves()
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range diags {
		if d.ID == st.Burials[0].ID {
			if d.CanForcePurge {
				t.Fatalf("grave with irregular reparse dir must not allow force purge: %+v", d)
			}
			res, purgeErr := svc.PurgeInternalHardlinkedBurial(d.ID)
			if purgeErr != nil {
				t.Fatal(purgeErr)
			}
			if res.Action == lifecycle.ActionPurged || res.Error == "" {
				t.Fatalf("purge must refuse grave with irregular reparse dir: %+v", res)
			}
			return
		}
	}
	t.Fatalf("burial #%d not found in diagnostics: %+v", st.Burials[0].ID, diags)
}
