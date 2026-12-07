package lifecycle

import (
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

// Property: resurrectName(path, n) for n in [1..1000] always produces a valid
// UTF-8 basename within the 255-unit platform filename limit (UTF-16 units on
// Windows, bytes on Unix), never equals the original path, and is injective on n.
func TestPropertyResurrectNameBoundsAndInjectivity(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0x2b594d12, 0x2d077f06))
	atoms := []string{"a", "b", "中文", "🪦", "🔥", "\uFFFD", "file", "longname", "."}
	exts := []string{"", ".txt", ".tar.gz", "." + strings.Repeat("x", 250), "." + strings.Repeat("🪦", 130)}
	dir := filepath.Join(t.TempDir(), "restore")
	for range 80 {
		var stem strings.Builder
		for range 1 + rng.IntN(40) {
			stem.WriteString(atoms[rng.IntN(len(atoms))])
		}
		name := stem.String() + exts[rng.IntN(len(exts))]
		orig := filepath.Join(dir, name)
		seen := make(map[string]int)
		for _, n := range []int{1, 2, 10, 99, 500, 1000} {
			got := resurrectName(orig, n)
			base := filepath.Base(got)
			if !utf8.ValidString(base) {
				t.Fatalf("resurrectName(%q, %d) produced invalid UTF-8: %q", orig, n, base)
			}
			if units := filenameUnits(base); units == 0 || units > 255 {
				t.Fatalf("resurrectName(%q, %d) basename units=%d out of (0,255]: %q", orig, n, units, base)
			}
			if got == orig {
				t.Fatalf("resurrectName(%q, %d) equals original path", orig, n)
			}
			if prev, dup := seen[got]; dup {
				t.Fatalf("resurrectName collision for %q: n=%d and n=%d -> %q", orig, prev, n, got)
			}
			seen[got] = n
		}
	}
}
