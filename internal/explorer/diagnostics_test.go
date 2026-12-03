//go:build windows

package explorer

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"golang.org/x/sys/windows"
)

func TestPermissionConflictDiagnosisBackoffAndDismiss(t *testing.T) {
	svc, root := syncService(t), t.TempDir()
	cloudMusic := filepath.Join(root, "CloudMusic")
	mp3 := trackedFile(t, cloudMusic, "song.mp3")
	mp3.WatchID = 7
	mp3.Source = "watch"
	storeItems(t, svc, mp3)
	// Non-FileTomb desktop.ini (e.g., customized icon owned by Administrators).
	if err := os.WriteFile(filepath.Join(cloudMusic, iniName), []byte("[.ShellClassInfo]\r\nIconResource=cloudmusic.exe,0\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	dirID, err := svc.FS.Identify(cloudMusic)
	if err != nil {
		t.Fatal(err)
	}
	// Persist a permission failure record as Sync records when SetSecurityInfo fails
	// with ERROR_INVALID_OWNER / ERROR_ACCESS_DENIED.
	index := filepath.Join(svc.Store.Home, "explorer.json")
	now := time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC)
	oldNow := nowFunc
	nowFunc = func() time.Time { return now }
	t.Cleanup(func() { nowFunc = oldNow })

	dir := directory{Path: cloudMusic, Identity: dirID}
	dir.recordPermissionFailure(cloudMusic, windows.ERROR_INVALID_OWNER, now)
	if err := saveDirectories(index, map[string]directory{directoryKey(dirID): dir}); err != nil {
		t.Fatal(err)
	}

	// While in permission backoff, Sync must not retry or return an error.
	if err := Sync(svc, Options{Enabled: true}); err != nil {
		t.Fatalf("sync should back off on repeated permission error without spamming: %v", err)
	}

	conflicts, err := DiagnosePermissions(svc)
	if err != nil {
		t.Fatal(err)
	}
	if len(conflicts) != 1 {
		t.Fatalf("expected 1 permission conflict, got %+v", conflicts)
	}
	c := conflicts[0]
	if !strings.EqualFold(c.Directory, cloudMusic) || c.HasOwnedLabel || !c.CanDismiss {
		t.Fatalf("unexpected conflict diagnosis: %+v", c)
	}
	if len(c.Items) != 1 || c.Items[0].Name != "song.mp3" {
		t.Fatalf("expected affected song.mp3, got %+v", c.Items)
	}

	// Dismissing stops tracking song.mp3 (leaving the original file intact) and
	// clears the directory from explorer.json.
	res, err := DismissPermissionConflict(svc, cloudMusic)
	if err != nil {
		t.Fatalf("dismiss failed: %v", err)
	}
	if !res.RemovedTarget || len(res.CancelledIDs) != 1 {
		t.Fatalf("unexpected dismiss result: %+v", res)
	}
	data, err := os.ReadFile(mp3.Path)
	if err != nil || string(data) != "payload" {
		t.Fatalf("original file was touched or removed: %q err=%v", string(data), err)
	}
	st, err := svc.Store.Read()
	if err != nil || len(st.Items) != 0 {
		t.Fatalf("tracked item was not cancelled: %+v err=%v", st.Items, err)
	}
	targets, err := CleanupTargets(svc.Store.Home)
	if err != nil || len(targets) != 0 {
		t.Fatalf("explorer.json target not removed: %+v err=%v", targets, err)
	}
	remaining, err := DiagnosePermissions(svc)
	if err != nil || len(remaining) != 0 {
		t.Fatalf("expected 0 conflicts after dismiss, got %+v err=%v", remaining, err)
	}
}

func TestDiagnosePermissionsDetectsLegacyLogConflicts(t *testing.T) {
	svc, root := syncService(t), t.TempDir()
	folder := filepath.Join(root, "CloudMusic")
	mp3 := trackedFile(t, folder, "track.mp3")
	storeItems(t, svc, mp3)
	dirID, err := svc.FS.Identify(folder)
	if err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(svc.Store.Home, "explorer.json")
	if err := saveDirectories(index, map[string]directory{
		directoryKey(dirID): {Path: folder, Identity: dirID},
	}); err != nil {
		t.Fatal(err)
	}
	logLine := "2026/12/03 22:00:00 Explorer labels: " + folder + ": This security ID may not be assigned as the owner of this object.\n"
	if err := os.WriteFile(filepath.Join(svc.Store.Home, "explorer.log"), []byte(logLine+logLine), 0o600); err != nil {
		t.Fatal(err)
	}
	conflicts, err := DiagnosePermissions(svc)
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("legacy permission log conflict not detected: %+v err=%v", conflicts, err)
	}
	if conflicts[0].FailureCount != 2 || !conflicts[0].CanDismiss || len(conflicts[0].Items) != 1 {
		t.Fatalf("unexpected legacy conflict: %+v", conflicts[0])
	}
}

func TestDismissRefusesWhenDesktopIniHasOwnedLabels(t *testing.T) {
	svc, dir := syncService(t), t.TempDir()
	item := trackedFile(t, dir, "report.log")
	storeItems(t, svc, item)
	if err := Sync(svc, Options{Enabled: true, Everywhere: true}); err != nil {
		t.Fatal(err)
	}
	dirID, err := svc.FS.Identify(dir)
	if err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(svc.Store.Home, "explorer.json")
	if err := saveDirectories(index, map[string]directory{
		directoryKey(dirID): {
			Path:            dir,
			Identity:        dirID,
			PermissionError: "Access is denied.",
			FailureCount:    2,
		},
	}); err != nil {
		t.Fatal(err)
	}
	conflicts, err := DiagnosePermissions(svc)
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("expected 1 conflict, got %+v err=%v", conflicts, err)
	}
	if !conflicts[0].HasOwnedLabel || conflicts[0].CanDismiss {
		t.Fatalf("directory with owned labels must not be dismissible: %+v", conflicts[0])
	}
	if _, err := DismissPermissionConflict(svc, dir); err == nil {
		t.Fatal("dismissing directory with owned FileTomb labels must fail")
	}
}

func TestDismissRefusesRenamedDirectoryWithOwnedLabels(t *testing.T) {
	svc, root := syncService(t), t.TempDir()
	oldDir := filepath.Join(root, "MusicA")
	item := trackedFile(t, oldDir, "track.mp3")
	storeItems(t, svc, item)
	if err := Sync(svc, Options{Enabled: true, Everywhere: true}); err != nil {
		t.Fatal(err)
	}
	dirID, err := svc.FS.Identify(oldDir)
	if err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(svc.Store.Home, "explorer.json")
	if err := saveDirectories(index, map[string]directory{
		directoryKey(dirID): {
			Path:            oldDir,
			Identity:        dirID,
			PermissionError: "Access is denied.",
			FailureCount:    3,
		},
	}); err != nil {
		t.Fatal(err)
	}

	// Rename MusicA -> MusicB; explorer.json still holds stale Path=MusicA, while
	// MusicB\desktop.ini still contains FileTomb's owned labels.
	newDir := filepath.Join(root, "MusicB")
	if err := os.Rename(oldDir, newDir); err != nil {
		t.Fatal(err)
	}

	conflicts, err := DiagnosePermissions(svc)
	if err != nil || len(conflicts) != 1 {
		t.Fatalf("expected 1 conflict for renamed dir, got %+v err=%v", conflicts, err)
	}
	if !conflicts[0].HasOwnedLabel || conflicts[0].CanDismiss {
		t.Fatalf("renamed dir with owned labels must not be dismissible: %+v", conflicts[0])
	}
	if _, err := DismissPermissionConflict(svc, newDir); err == nil {
		t.Fatal("dismissing renamed dir with owned FileTomb labels must fail")
	}
	targets, err := CleanupTargets(svc.Store.Home)
	if err != nil || len(targets) != 1 {
		t.Fatalf("explorer.json cleanup target must remain preserved: %+v err=%v", targets, err)
	}
}

type failLocateFS struct {
	corefs.FS
	locateErr error
}

func (f failLocateFS) Locate(corefs.Identity) (string, error) { return "", f.locateErr }

func TestDismissFailsClosedWhenLocateFails(t *testing.T) {
	svc, dir := syncService(t), t.TempDir()
	dirID, err := svc.FS.Identify(dir)
	if err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(svc.Store.Home, "explorer.json")
	if err := saveDirectories(index, map[string]directory{
		directoryKey(dirID): {
			Path:            dir,
			Identity:        dirID,
			PermissionError: "Access is denied.",
			FailureCount:    2,
		},
	}); err != nil {
		t.Fatal(err)
	}
	// Simulate transient Locate error (e.g., offline volume / permission denied).
	svc.FS = failLocateFS{FS: svc.FS, locateErr: errors.New("volume offline")}
	if owned, _ := directoryHasOwnedLabels(svc, directory{Path: dir, Identity: dirID}); !owned {
		t.Fatal("Locate error must fail closed as owned=true")
	}
	if _, err := DismissPermissionConflict(svc, dir); err == nil {
		t.Fatal("dismiss must fail closed when Locate fails")
	}
	targets, err := CleanupTargets(svc.Store.Home)
	if err != nil || len(targets) != 1 {
		t.Fatalf("explorer.json entry must stay intact on Locate failure: %+v err=%v", targets, err)
	}
}

func TestPermissionBackoffResumesOnClockRollbackOrFarFuture(t *testing.T) {
	base := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	d := directory{
		PermissionError: "Access is denied.",
		NoOwnedLabels:   true,
		LastFailureAt:   base,
		NextRetryAt:     base.Add(30 * time.Minute),
	}
	if !d.inPermissionBackoff(base.Add(5 * time.Minute)) {
		t.Fatal("expected backoff active inside valid retry window")
	}
	if d.inPermissionBackoff(base.Add(-1 * time.Minute)) {
		t.Fatal("clock rollback before LastFailureAt must exit backoff immediately")
	}
	farFuture := d
	farFuture.NextRetryAt = base.Add(365 * 24 * time.Hour)
	if farFuture.inPermissionBackoff(base.Add(5 * time.Minute)) {
		t.Fatal("abnormal far-future NextRetryAt (>24h) must exit backoff immediately")
	}
}
