package gui

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// Success opens a real Explorer window, so only refusals are tested here.
func TestShowInFolderRefusesWhatIsNotThere(t *testing.T) {
	a := &API{}
	missing := filepath.Join(t.TempDir(), "gone.log")
	if err := a.ShowInFolder(missing); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("missing item: %v", err)
	}
	file := filepath.Join(t.TempDir(), "kept.log")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.ShowInFolder(file + ":stream"); err == nil {
		t.Fatal("alternate data stream accepted")
	}
}

func TestPresetFoldersDetectExistingUserDirs(t *testing.T) {
	home := t.TempDir()
	t.Setenv("OBIT_USER_HOME", home)
	if downloadsFolder() != "" || desktopFolder() != "" || screenshotsFolder() != "" {
		t.Fatal("missing directories should return empty string")
	}
	dl := filepath.Join(home, "Downloads")
	dt := filepath.Join(home, "Desktop")
	sc := filepath.Join(home, "Pictures", "Screenshots")
	for _, dir := range []string{dl, dt, sc} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if downloadsFolder() != dl || desktopFolder() != dt || screenshotsFolder() != sc {
		t.Fatalf("unexpected preset folders: dl=%q dt=%q sc=%q", downloadsFolder(), desktopFolder(), screenshotsFolder())
	}
}
