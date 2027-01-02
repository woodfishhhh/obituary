package guard

import (
	"path/filepath"
	"testing"
)

func TestDesktopShortcutAndSystemMetadataClassification(t *testing.T) {
	for _, name := range []string{"Chrome.lnk", "APP.LNK", "docs.url", "Steam.URL", "code.desktop", "ClickOnce.appref-ms", "Apple.webloc", "DOCS.WEBLOC", "Feed.inetloc", "SHARE.INETLOC"} {
		if !IsDesktopShortcut(name) {
			t.Errorf("expected desktop shortcut to be protected: %q", name)
		}
	}
	for _, name := range []string{"report.pdf", "notes.txt", "installer.exe", "screenshot.png", "archive.zip", "shortcut.lnk.bak"} {
		if IsDesktopShortcut(name) {
			t.Errorf("ordinary file misclassified as desktop shortcut: %q", name)
		}
	}
	for _, name := range []string{".DS_Store", ".ds_store", "Thumbs.db", "THUMBS.DB", "Icon\r", "icon\r"} {
		if !IsSystemMetadata(name) {
			t.Errorf("expected system metadata to be protected: %q", name)
		}
	}
	for _, name := range []string{"desktop.txt", "thumbs.png", "notes.md", "Icon", "Icon.png"} {
		if IsSystemMetadata(name) {
			t.Errorf("ordinary file misclassified as system metadata: %q", name)
		}
	}
}

func TestIsDesktopDirMatchesConfiguredDesktop(t *testing.T) {
	root := t.TempDir()
	desktop := filepath.Join(root, "Desktop")
	downloads := filepath.Join(root, "Downloads")
	g := Guard{DesktopDirs: []string{desktop}}
	if !g.IsDesktopDir(desktop) {
		t.Fatalf("expected %s to match DesktopDirs", desktop)
	}
	if g.IsDesktopDir(downloads) || g.IsDesktopDir(filepath.Join(desktop, "sub")) {
		t.Fatal("non-desktop path matched DesktopDirs")
	}
}
