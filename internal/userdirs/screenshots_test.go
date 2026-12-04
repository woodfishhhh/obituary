package userdirs

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScreenshotsUsesRedirectedHomeAndLocalizedFallback(t *testing.T) {
	home := t.TempDir()
	t.Setenv("OBIT_USER_HOME", home)

	got, err := Screenshots()
	wantDefault := filepath.Join(home, "Pictures", "Screenshots")
	if err != nil || got != wantDefault {
		t.Fatalf("default screenshots: got=%q want=%q err=%v", got, wantDefault, err)
	}

	localized := filepath.Join(home, "Pictures", "屏幕截图")
	if err := os.MkdirAll(localized, 0o700); err != nil {
		t.Fatal(err)
	}
	got, err = Screenshots()
	if err != nil || got != localized {
		t.Fatalf("localized screenshots: got=%q want=%q err=%v", got, localized, err)
	}

	if err := os.MkdirAll(wantDefault, 0o700); err != nil {
		t.Fatal(err)
	}
	got, err = Screenshots()
	if err != nil || got != wantDefault {
		t.Fatalf("preferred Screenshots folder: got=%q want=%q err=%v", got, wantDefault, err)
	}
}
