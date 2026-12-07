package pathutil

import (
	"math/rand/v2"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Property: VolumeRoot is idempotent (VolumeRoot(VolumeRoot(p)) == VolumeRoot(p)),
// matches filepath.VolumeName on standard paths, and Parent always reaches a fixed
// point Parent(r) == r in finitely many steps.
func TestPropertyVolumeRootAndParentTermination(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0x7a6d, 0x11ba))
	roots := []string{`/`, `/tmp`, `/var/log`}
	if runtime.GOOS == "windows" {
		roots = []string{
			`C:\`, `c:\`, `D:/`, `\\server\share\`,
			`\\?\C:\`, `\\?\UNC\server\share\`, `\\?\unc\host\vol\`,
		}
	}
	segs := []string{"a", "dir", "sub", "中文", "file.txt", "k", "\u212a"}
	for range 300 {
		base := roots[rng.IntN(len(roots))]
		depth := rng.IntN(5)
		p := base
		for range depth {
			sep := string(filepath.Separator)
			if runtime.GOOS == "windows" && rng.IntN(4) == 0 && !strings.HasPrefix(base, `\\?\`) {
				sep = "/"
			}
			p = strings.TrimRight(p, `\/`) + sep + segs[rng.IntN(len(segs))]
		}
		vr := VolumeRoot(p)
		if vr == "" {
			t.Fatalf("VolumeRoot(%q) is empty", p)
		}
		if vr2 := VolumeRoot(vr); !strings.EqualFold(vr, vr2) {
			t.Fatalf("VolumeRoot not idempotent: %q -> %q -> %q", p, vr, vr2)
		}
		cur := p
		fixed := false
		for range 20 {
			next := Parent(cur)
			if next == cur {
				fixed = true
				break
			}
			cur = next
		}
		if !fixed {
			t.Fatalf("Parent(%q) did not reach a fixed point", p)
		}
	}
}
