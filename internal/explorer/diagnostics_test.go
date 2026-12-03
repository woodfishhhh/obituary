//go:build windows

package explorer

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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
