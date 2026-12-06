//go:build windows

package lifecycle_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

// A tracked object whose parent directory is swapped for a junction pointing
// into the graveyard must still be caught as an unverifiable pending grave
// without a manifest, never skipped by AtExpectedPath.
func TestPendingGravesDetectsTrackedItemThroughJunctionIntoGraveyard(t *testing.T) {
	if testing.Short() {
		t.Skip("requires child process for junction creation")
	}
	var fs winfs.FS
	dir, err := fs.RealPath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(dir, "work")
	sub := filepath.Join(work, "sub")
	home := filepath.Join(dir, "home")
	if err := os.MkdirAll(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(sub, "secret.txt")
	if err := os.WriteFile(target, []byte("payload"), 0o600); err != nil {
		t.Fatal(err)
	}
	clock := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)
	svc := &core.Service{
		Store: core.Store{Home: home},
		Guard: core.Guard{Keep: []string{filepath.Join(dir, "keep")}, System: []string{home}},
		FS:    fs,
		Now:   func() time.Time { return clock },
	}
	rows, err := svc.Add([]string{target}, core.AddOptions{ExpiresAt: clock.Add(24 * time.Hour)})
	if err != nil || core.Failed(rows) {
		t.Fatalf("add: %+v %v", rows, err)
	}
	graveRoot := core.GraveyardRoot(svc, target)
	if err := os.MkdirAll(graveRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	buried := filepath.Join(graveRoot, "secret.txt")
	if err := os.Rename(target, buried); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(sub); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", sub, graveRoot).CombinedOutput(); err != nil {
		t.Fatalf("junction: %s %v", out, err)
	}
	pending, err := svc.PendingGraves()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pending {
		if p.Status == "unverifiable" && strings.Contains(p.Error, "tracked object is in the graveyard without a matching manifest") {
			return
		}
	}
	t.Fatalf("PendingGraves missed tracked object reached via junction into graveyard: %+v", pending)
}
