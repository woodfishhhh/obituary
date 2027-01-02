//go:build darwin

package userdirs

import (
	"os"
	"path/filepath"
	"testing"

	"howett.net/plist"
)

func TestScreenshotsDarwinParsesBinaryPlistAndGuardsHome(t *testing.T) {
	home := t.TempDir()
	t.Setenv("OBIT_USER_HOME", home)

	prefDir := filepath.Join(home, "Library", "Preferences")
	if err := os.MkdirAll(prefDir, 0o700); err != nil {
		t.Fatal(err)
	}
	prefPath := filepath.Join(prefDir, "com.apple.screencapture.plist")

	writeBinaryLocation := func(loc string) {
		t.Helper()
		data, err := plist.Marshal(map[string]any{"location": loc}, plist.BinaryFormat)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(prefPath, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	custom := filepath.Join(home, "Desktop", "MyCaptures")
	if err := os.MkdirAll(custom, 0o700); err != nil {
		t.Fatal(err)
	}
	writeBinaryLocation("~/Desktop/MyCaptures")
	got, err := Screenshots()
	if err != nil || got != custom {
		t.Fatalf("binary plist tilde location: got=%q want=%q err=%v", got, custom, err)
	}

	absCustom := filepath.Join(t.TempDir(), "ExternalShots")
	if err := os.MkdirAll(absCustom, 0o700); err != nil {
		t.Fatal(err)
	}
	writeBinaryLocation(absCustom)
	got, err = Screenshots()
	if err != nil || got != absCustom {
		t.Fatalf("binary plist absolute location: got=%q want=%q err=%v", got, absCustom, err)
	}

	// Unsafe home/root locations must never be accepted as watchable screenshot dirs.
	for _, unsafeLoc := range []string{"~", home, "/", "/Users", "/System"} {
		writeBinaryLocation(unsafeLoc)
		got, err = Screenshots()
		if err != nil || got != "" {
			t.Fatalf("unsafe location %q should be rejected, got=%q err=%v", unsafeLoc, got, err)
		}
	}
}
