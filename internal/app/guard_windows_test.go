//go:build windows

package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

func TestWindowsGuardAllowsDesktopAndScreenshotsWatchWhileProtectingContainers(t *testing.T) {
	root := t.TempDir()
	user := filepath.Join(root, "user")
	downloads := filepath.Join(user, "Downloads")
	desktop := filepath.Join(user, "Desktop")
	screenshots := filepath.Join(user, "Pictures", "Screenshots")
	for _, dir := range []string{downloads, desktop, screenshots} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("OBIT_USER_HOME", user)
	home := filepath.Join(root, "data")
	t.Setenv("OBIT_HOME", home)
	g := Guard(home)

	for _, protected := range []string{downloads, desktop, screenshots} {
		if err := g.Check(protected, true); err == nil {
			t.Fatalf("container itself must remain protected from Check: %s", protected)
		}
	}
	if !g.IsDesktopDir(desktop) {
		t.Fatalf("expected Desktop to be recognized in Guard.DesktopDirs: %s", desktop)
	}
	if g.IsDesktopDir(downloads) || g.IsDesktopDir(screenshots) {
		t.Fatal("non-desktop folder misclassified as DesktopDirs")
	}

	svc, err := Open()
	if err != nil {
		t.Fatal(err)
	}
	for _, allowed := range []string{downloads, desktop, screenshots} {
		if _, err := svc.SetWatch(allowed, "14d", ledger.WatchFirstSeen); err != nil {
			t.Fatalf("expected SetWatch to allow %s: %v", allowed, err)
		}
	}
	if _, err := svc.SetWatch(home, "14d", ledger.WatchFirstSeen); err == nil {
		t.Fatal("data directory must not allow SetWatch")
	}
}
