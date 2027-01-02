//go:build darwin

package gui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestShowInFolderDarwinRevealsExactPath(t *testing.T) {
	a := &API{}
	dir := t.TempDir()
	target := filepath.Join(dir, "Screen Shot, 2026 & 'test'.png")
	if err := os.WriteFile(target, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	var revealed string
	old := darwinRevealRunner
	t.Cleanup(func() { darwinRevealRunner = old })
	darwinRevealRunner = func(path string) error {
		revealed = path
		return nil
	}
	if err := a.ShowInFolder(target); err != nil {
		t.Fatalf("ShowInFolder: %v", err)
	}
	if revealed != target {
		t.Fatalf("revealed = %q, want %q", revealed, target)
	}
	if err := a.ShowInFolder(filepath.Join(dir, "missing.png")); err == nil {
		t.Fatal("ShowInFolder accepted missing path")
	}
}
