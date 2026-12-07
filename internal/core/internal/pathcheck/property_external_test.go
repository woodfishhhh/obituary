package pathcheck_test

import (
	"math/rand/v2"
	"path/filepath"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/core/internal/pathcheck"
)

// Counterexample #3: SamePath(dir, parent) MUST imply IsInside(Join(dir, leaf), parent),
// even when Unicode simple case-folding changes UTF-8 byte length (e.g. k vs Kelvin U+212A,
// s vs long-s U+017F).
func TestIsInsideUnicodeCaseFoldConsistency(t *testing.T) {
	t.Parallel()
	pairs := [][2]string{
		{`C:\k`, `C:\` + "\u212a"},
		{`C:\` + "\u212a", `C:\k`},
		{`C:\s`, `C:\` + "\u017f"},
		{`C:\` + "\u017f", `C:\s`},
		{`/tmp/k`, `/tmp/` + "\u212a"},
		{`/tmp/s`, `/tmp/` + "\u017f"},
	}
	for _, pair := range pairs {
		parent, alias := pair[0], pair[1]
		if !pathcheck.SamePath(alias, parent) {
			t.Fatalf("expected SamePath(%q, %q) to be true", alias, parent)
		}
		child := filepath.Join(alias, "file.txt")
		if !pathcheck.IsInside(child, parent) {
			t.Errorf("SamePath(%q, %q)=true but IsInside(%q, %q)=false", alias, parent, child, parent)
		}
	}
}

// Property: SamePath is reflexive & symmetric; IsInside is irreflexive, respects
// directory boundaries (never matches sibling prefixes like C:\ab vs C:\a), and
// satisfies SamePath(d, p) ==> IsInside(Join(d, child), p).
func TestPropertyPathcheckAlgebra(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0x424242, 0x987654))
	tokens := []string{"a", "A", "k", "K", "\u212a", "s", "S", "\u017f", "ab", "dir", "中文"}
	for range 500 {
		depth := 1 + rng.IntN(3)
		pParts := make([]string, depth)
		for i := range depth {
			pParts[i] = tokens[rng.IntN(len(tokens))]
		}
		root := `C:\`
		if filepath.Separator == '/' {
			root = "/"
		}
		parent := filepath.Join(append([]string{root}, pParts...)...)
		if !pathcheck.SamePath(parent, parent) {
			t.Fatalf("SamePath not reflexive: %q", parent)
		}
		if pathcheck.IsInside(parent, parent) {
			t.Fatalf("IsInside not irreflexive: %q", parent)
		}
		sibling := parent + "x"
		if pathcheck.IsInside(sibling, parent) {
			t.Fatalf("IsInside matched sibling prefix: child=%q parent=%q", sibling, parent)
		}
		leaf := tokens[rng.IntN(len(tokens))]
		child := filepath.Join(parent, leaf)
		if !pathcheck.IsInside(child, parent) {
			t.Fatalf("IsInside(%q, %q) = false, want true", child, parent)
		}
		foldedParent := swapFoldVariants(rng, parent)
		if pathcheck.SamePath(foldedParent, parent) {
			if !pathcheck.SamePath(parent, foldedParent) {
				t.Fatalf("SamePath not symmetric: %q vs %q", foldedParent, parent)
			}
			foldedChild := filepath.Join(foldedParent, leaf)
			if !pathcheck.IsInside(foldedChild, parent) {
				t.Fatalf("SamePath(%q, %q)=true but IsInside(%q, %q)=false", foldedParent, parent, foldedChild, parent)
			}
		}
	}
}

func swapFoldVariants(rng *rand.Rand, s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case (r == 'k' || r == 'K') && rng.IntN(2) == 0:
			b.WriteRune('\u212a')
		case r == '\u212a' && rng.IntN(2) == 0:
			b.WriteRune('k')
		case (r == 's' || r == 'S') && rng.IntN(2) == 0:
			b.WriteRune('\u017f')
		case r == '\u017f' && rng.IntN(2) == 0:
			b.WriteRune('s')
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}
