package rules

import (
	"math/rand/v2"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode"
)

// refGlobMatch is an independent backtracking reference implementation of
// FileTomb's .gitignore pattern semantics over slash-separated relative paths.
func refGlobMatch(pattern, path string) (bool, bool) {
	anchored := strings.Contains(pattern, "/")
	pattern = strings.TrimPrefix(pattern, "/")
	caseInsensitive := runtime.GOOS == "windows" || runtime.GOOS == "darwin"
	tokens, ok := parseRefPattern([]rune(pattern))
	if !ok {
		return false, false
	}
	pRunes := []rune(path)
	if anchored {
		return refMatchFrom(tokens, pRunes, caseInsensitive), true
	}
	// Unanchored: match at start or immediately after any '/'.
	if refMatchFrom(tokens, pRunes, caseInsensitive) {
		return true, true
	}
	for i, r := range pRunes {
		if r == '/' && refMatchFrom(tokens, pRunes[i+1:], caseInsensitive) {
			return true, true
		}
	}
	return false, true
}

type refTokKind int

const (
	tokLit refTokKind = iota
	tokQMark
	tokStar
	tokDoubleStar
	tokDoubleStarSlash
	tokSlashDoubleStarEnd
	tokClass
)

type refRange struct{ lo, hi rune }

type refTok struct {
	kind   refTokKind
	lit    rune
	negate bool
	ranges []refRange
}

func parseRefPattern(runes []rune) ([]refTok, bool) {
	var out []refTok
	for i := 0; i < len(runes); i++ {
		rest := string(runes[i:])
		switch {
		case strings.HasPrefix(rest, "**/"):
			out = append(out, refTok{kind: tokDoubleStarSlash})
			i += 2
		case rest == "/**":
			out = append(out, refTok{kind: tokSlashDoubleStarEnd})
			i += 2
		case strings.HasPrefix(rest, "**"):
			out = append(out, refTok{kind: tokDoubleStar})
			i++
		case runes[i] == '*':
			out = append(out, refTok{kind: tokStar})
		case runes[i] == '?':
			out = append(out, refTok{kind: tokQMark})
		case runes[i] == '[':
			tok, next, ok := parseRefClass(runes, i)
			if !ok {
				return nil, false
			}
			out = append(out, tok)
			i = next
		case runes[i] == '\\' && i+1 < len(runes):
			i++
			out = append(out, refTok{kind: tokLit, lit: runes[i]})
		default:
			out = append(out, refTok{kind: tokLit, lit: runes[i]})
		}
	}
	return out, true
}

func parseRefClass(runes []rune, i int) (refTok, int, bool) {
	j := i + 1
	negate := j < len(runes) && (runes[j] == '!' || runes[j] == '^')
	if negate {
		j++
	}
	var items []struct {
		r       rune
		escaped bool
	}
	first := true
	closed := -1
	for ; j < len(runes); j++ {
		c := runes[j]
		if c == ']' && !first {
			closed = j
			break
		}
		first = false
		if c == '\\' && j+1 < len(runes) {
			j++
			items = append(items, struct {
				r       rune
				escaped bool
			}{runes[j], true})
		} else {
			items = append(items, struct {
				r       rune
				escaped bool
			}{c, false})
		}
	}
	if closed < 0 {
		return refTok{}, 0, false
	}
	var ranges []refRange
	for k := 0; k < len(items); k++ {
		if k+2 < len(items) && !items[k+1].escaped && items[k+1].r == '-' {
			if items[k].r > items[k+2].r {
				return refTok{}, 0, false
			}
			ranges = append(ranges, refRange{items[k].r, items[k+2].r})
			k += 2
		} else {
			ranges = append(ranges, refRange{items[k].r, items[k].r})
		}
	}
	return refTok{kind: tokClass, negate: negate, ranges: ranges}, closed, true
}

func foldRuneEqual(a, b rune, ci bool) bool {
	if a == b {
		return true
	}
	if !ci {
		return false
	}
	for r := unicode.SimpleFold(a); r != a; r = unicode.SimpleFold(r) {
		if r == b {
			return true
		}
	}
	return false
}

func refClassMatches(tok refTok, c rune, ci bool) bool {
	if c == '/' {
		return false
	}
	inRange := func(target rune) bool {
		for _, rg := range tok.ranges {
			if target >= rg.lo && target <= rg.hi {
				return true
			}
		}
		return false
	}
	hit := inRange(c)
	if !hit && ci {
		for r := unicode.SimpleFold(c); r != c; r = unicode.SimpleFold(r) {
			if inRange(r) {
				hit = true
				break
			}
		}
	}
	if tok.negate {
		return !hit
	}
	return hit
}

func refMatchFrom(tokens []refTok, path []rune, ci bool) bool {
	type key struct{ ti, pi int }
	memo := make(map[key]bool)
	var goMatch func(ti, pi int) bool
	goMatch = func(ti, pi int) bool {
		k := key{ti, pi}
		if v, ok := memo[k]; ok {
			return v
		}
		res := pi == len(path)
		if ti < len(tokens) {
			res = refMatchTok(tokens[ti], path, ti, pi, ci, goMatch)
		}
		memo[k] = res
		return res
	}
	return goMatch(0, 0)
}

func refMatchTok(tok refTok, path []rune, ti, pi int, ci bool, next func(int, int) bool) bool {
	switch tok.kind {
	case tokLit:
		return pi < len(path) && foldRuneEqual(tok.lit, path[pi], ci) && next(ti+1, pi+1)
	case tokQMark:
		return pi < len(path) && path[pi] != '/' && next(ti+1, pi+1)
	case tokClass:
		return pi < len(path) && refClassMatches(tok, path[pi], ci) && next(ti+1, pi+1)
	case tokStar:
		for p := pi; p <= len(path); p++ {
			if next(ti+1, p) {
				return true
			}
			if p == len(path) || path[p] == '/' {
				break
			}
		}
	case tokDoubleStar:
		for p := pi; p <= len(path); p++ {
			if next(ti+1, p) {
				return true
			}
		}
	case tokDoubleStarSlash:
		if next(ti+1, pi) {
			return true
		}
		for p := pi; p < len(path); p++ {
			if path[p] == '/' && next(ti+1, p+1) {
				return true
			}
		}
	case tokSlashDoubleStarEnd:
		return pi+1 < len(path) && path[pi] == '/'
	}
	return false
}

// Counterexample #2: Character classes with leading '-' in negated classes ([!-z])
// or ranges touching '/' ([/-9], [.-/]) must match the exact reference glob semantics.
func TestCharacterClassCounterexamples(t *testing.T) {
	t.Parallel()
	cases := []struct {
		pattern string
		path    string
		want    bool
	}{
		{"[!-z]", "a", true},
		{"[!-z]", "5", true},
		{"[!-z]", "A", true},
		{"[!-z]", "-", false},
		{"[!-z]", "z", false},
		{"[!-z]", "/", false},
		{"[/-9]", "0", true},
		{"[/-9]", "5", true},
		{"[/-9]", "9", true},
		{"[/-9]", "-", false},
		{"[/-9]", "/", false},
		{"[.-/]", ".", true},
		{"[.-/]", "-", false},
		{"[.-/]", "/", false},
		{"[/]", "/", false},
		{"[/]", "a", false},
	}
	for _, tc := range cases {
		re, err := compile(tc.pattern)
		if err != nil {
			t.Fatalf("compile(%q) error: %v", tc.pattern, err)
		}
		if got := re.MatchString(tc.path); got != tc.want {
			t.Errorf("compile(%q).MatchString(%q) = %v, want %v (re=%s)", tc.pattern, tc.path, got, tc.want, re.String())
		}
	}
	if _, err := compile("[!a-/]"); err == nil {
		t.Fatal("compile([!a-/]) accepted invalid descending range")
	}
}

// Property: For randomly generated glob patterns and paths (including *, ?, **,
// character classes, negation, escapes, slashes, Unicode fold pairs), compile()
// is 100% equivalent to the independent reference glob matcher.
func TestPropertyGlobEquivalence(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewPCG(0x20261207, 0xabcdef01))
	for range 1200 {
		pat := randomGlobPattern(rng)
		re, err := compile(pat)
		for range 8 {
			path := randomRelPath(rng)
			want, ok := refGlobMatch(pat, path)
			if !ok {
				if err == nil {
					t.Fatalf("compile(%q) succeeded on invalid pattern", pat)
				}
				break
			}
			if err != nil {
				t.Fatalf("compile(%q) failed on valid pattern: %v", pat, err)
			}
			if got := re.MatchString(path); got != want {
				t.Fatalf("glob mismatch: pattern=%q re=%q path=%q got=%v want=%v", pat, re.String(), path, got, want)
			}
		}
	}
}

func randomGlobPattern(rng *rand.Rand) string {
	parts := []string{
		"a", "b", "0", "9", ".", "-", "_", "log", "tmp", "K", "k", "\u212a", "s", "\u017f", "中文",
		"*", "?", "**/", "/**", "**", "/",
		"[a-z]", "[0-9]", "[.-0]", "[/-9]", "[.-/]", "[!-z]", "[!a-c]", "[!0-5]", "[!/-9]", "[]a]", "[-a]", "[a-]", "[/]",
	}
	n := 1 + rng.IntN(5)
	var b strings.Builder
	for range n {
		b.WriteString(parts[rng.IntN(len(parts))])
	}
	s := strings.TrimSuffix(b.String(), "/")
	if s == "" {
		return "a"
	}
	return s
}

func randomRelPath(rng *rand.Rand) string {
	segs := []string{"a", "b", "c", "0", "5", "9", ".", "-", "_", "z", "k", "K", "\u212a", "s", "\u017f", "a.log", "dir", "中文"}
	depth := 1 + rng.IntN(4)
	out := make([]string, depth)
	for i := range depth {
		out[i] = segs[rng.IntN(len(segs))]
	}
	return strings.Join(out, "/")
}

// Counterexample #3 & Property: Negation always wins over positive rules, and
// anchored negations with unequal UTF-8 byte-length case folds (k vs Kelvin U+212A)
// must prevent directory collapse.
func TestPropertyNegationDominanceAndUnicodeCollapse(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	parsed, err := Parse("k/ 1d\n!\u212a/keep/**\n", FileName)
	if err != nil {
		t.Fatal(err)
	}
	set := Set{Base: base, Rules: parsed}
	// On case-insensitive platforms (Windows/Darwin), k/ and Kelvin/ fold together in RE2 (?i).
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		m, ok, err := set.Match(filepath.Join(base, "k", "other.txt"), false)
		if err != nil {
			t.Fatal(err)
		}
		if ok && filepath.Base(m.Unit) == "k" {
			t.Fatalf("collapsed directory k despite anchored Unicode-fold negation !\u212a/keep/** (unit=%q)", m.Unit)
		}
		prot, err := set.Protects(filepath.Join(base, "k"), true)
		if err != nil || !prot {
			t.Fatalf("Protects(k, true) = (%v, %v), want (true, nil)", prot, err)
		}
	}
}

// Property: For any rule set, if Protects(p, isDir) is true, Match(p, isDir) must
// never return a positive match for p (or collapse a protected directory).
func TestPropertyProtectsPrecludesMatch(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	rng := rand.New(rand.NewPCG(0x99887766, 0x11223344))
	ruleText := "*.log 1d\noutput/ 3d\n!output/keep/**\n!*.keep.log\n!secret.log\n"
	parsed, err := Parse(ruleText, FileName)
	if err != nil {
		t.Fatal(err)
	}
	set := Set{Base: base, Rules: parsed}
	names := []string{"a.log", "secret.log", "x.keep.log", "output", "keep", "sub", "data.txt"}
	for range 300 {
		depth := 1 + rng.IntN(3)
		elems := make([]string, 0, depth+1)
		elems = append(elems, base)
		for range depth {
			elems = append(elems, names[rng.IntN(len(names))])
		}
		p := filepath.Join(elems...)
		isDir := rng.IntN(2) == 0
		prot, err := set.Protects(p, isDir)
		if err != nil {
			t.Fatal(err)
		}
		_, matched, err := set.Match(p, isDir)
		if err != nil {
			t.Fatal(err)
		}
		if prot && matched {
			t.Fatalf("Protects(%q, %v)=true yet Match returned positive match", p, isDir)
		}
	}
}
