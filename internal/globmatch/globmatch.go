// Package globmatch compiles .gitignore-style path patterns into regular
// expressions with platform case semantics and slash-safe character classes.
// Both .obitrules and folder-policy IgnoreDirs share this compiler so matching
// semantics never diverge.
package globmatch

import (
	"fmt"
	"regexp"
	"regexp/syntax"
	"runtime"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Compile turns a .gitignore pattern into a regexp over slash-separated paths
// relative to a base directory. A pattern without an inner slash matches at
// any depth; one with a slash is anchored to the base.
//
// Keep this compiler rather than go-git's gitignore.Pattern. That library
// treats a malformed pattern as "no match", so a broken protection rule would
// silently stop protecting. It matches with filepath.Match, which is
// case-sensitive, has no [!...] negation and no backslash escapes on Windows.
// It does not backtrack across "**", and it lets dir/** match dir itself.
func Compile(pattern string) (*regexp.Regexp, error) {
	anchored := strings.Contains(pattern, "/")
	pattern = strings.TrimPrefix(pattern, "/")
	var b strings.Builder
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		b.WriteString("(?i)") // case-insensitive file systems
	}
	if anchored {
		b.WriteString("^")
	} else {
		b.WriteString("^(?:.*/)?")
	}
	if err := writePattern(&b, []rune(pattern)); err != nil {
		return nil, err
	}
	b.WriteString("$")
	return regexp.Compile(b.String())
}

func writePattern(b *strings.Builder, runes []rune) error {
	has := func(i int, s string) bool { return strings.HasPrefix(string(runes[i:]), s) }
	for i := 0; i < len(runes); i++ {
		c := runes[i]
		switch {
		case has(i, "**/"):
			b.WriteString("(?:.*/)?")
			i += 2
		case has(i, "/**") && i+3 == len(runes):
			b.WriteString("/.+") // everything inside, not the directory itself
			i += 2
		case has(i, "**"):
			b.WriteString(".*")
			i++
		case c == '*':
			b.WriteString("[^/]*")
		case c == '?':
			b.WriteString("[^/]")
		case c == '[':
			class, next, err := CharClass(runes, i)
			if err != nil {
				return err
			}
			b.WriteString(class)
			i = next
		case c == '\\' && i+1 < len(runes):
			i++
			b.WriteString(regexp.QuoteMeta(string(runes[i])))
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	return nil
}

// CharClass translates a .gitignore bracket expression starting at runes[i]
// ("[0-9]", "[!a-z]", "[]x]") and returns it with the index of its closing
// bracket. Like Git, a class never matches "/". An unclosed bracket is an
// error rather than a silently literal pattern, because a protection rule
// that quietly matches nothing is worse than a rejected rule.
func CharClass(runes []rune, i int) (string, int, error) {
	j := i + 1
	negate := j < len(runes) && (runes[j] == '!' || runes[j] == '^')
	if negate {
		j++
	}
	var body strings.Builder
	first := true
	for ; j < len(runes); j++ {
		c := runes[j]
		if c == ']' && !first {
			class, err := compileCharClass(body.String(), negate)
			return class, j, err
		}
		first = false
		switch {
		case c == '\\' && j+1 < len(runes):
			j++
			writeEscapedClassRune(&body, runes[j])
		case c == '-':
			body.WriteRune('-')
		default:
			body.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	return "", 0, fmt.Errorf("unclosed [ in pattern %q", string(runes))
}

func writeEscapedClassRune(body *strings.Builder, c rune) {
	if c < 128 && (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') {
		body.WriteRune('\\')
	}
	body.WriteRune(c)
}

// compileCharClass parses a bracket body using Go's regexp parser (applying
// platform case-folding before complementation) and subtracts '/' so neither
// ranges like [.-0]/[/-9] nor negated classes like [!-z] cross separators.
func compileCharClass(body string, negate bool) (string, error) {
	raw := "[" + body + "]"
	if negate {
		raw = "[^" + body + "]"
	}
	flags := syntax.Perl
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		flags |= syntax.FoldCase
	}
	re, err := syntax.Parse(raw, flags)
	if err != nil {
		return "", err
	}
	return classWithoutSeparator(re)
}

func classWithoutSeparator(re *syntax.Regexp) (string, error) {
	var ranges []rune
	switch re.Op {
	case syntax.OpCharClass:
		ranges = re.Rune
	case syntax.OpLiteral:
		if len(re.Rune) == 1 && re.Rune[0] == '/' {
			return `[^\x00-\x{10ffff}]`, nil
		}
		return re.String(), nil
	case syntax.OpAnyChar:
		ranges = []rune{0, utf8.MaxRune}
	case syntax.OpAnyCharNotNL:
		ranges = []rune{0, '\n' - 1, '\n' + 1, utf8.MaxRune}
	default:
		return re.String(), nil
	}
	filtered := &syntax.Regexp{Op: syntax.OpCharClass}
	for i := 0; i < len(ranges); i += 2 {
		lo, hi := ranges[i], ranges[i+1]
		if lo <= '/' && '/' <= hi {
			if lo < '/' {
				filtered.Rune = append(filtered.Rune, lo, '/'-1)
			}
			if hi > '/' {
				filtered.Rune = append(filtered.Rune, '/'+1, hi)
			}
		} else {
			filtered.Rune = append(filtered.Rune, lo, hi)
		}
	}
	if len(filtered.Rune) == 0 {
		return `[^\x00-\x{10ffff}]`, nil
	}
	return filtered.String(), nil
}

// LiteralPrefix returns the part of an anchored pattern before its first
// wildcard.
func LiteralPrefix(pattern string) string {
	pattern = strings.TrimPrefix(pattern, "/")
	if i := strings.IndexAny(pattern, "*?[\\"); i >= 0 {
		return pattern[:i]
	}
	return strings.TrimSuffix(pattern, "/") + "/"
}

// HasPrefixFold reports whether s begins with prefix using rune-by-rune
// Unicode simple case folding (INV-04 safe).
func HasPrefixFold(s, prefix string) bool {
	_, ok := TrimPathPrefix(s, prefix, true)
	return ok
}

// TrimPathPrefix removes prefix from path rune by rune and returns the
// remaining suffix of path. When foldCase is true, runes are compared with
// EqualFoldRune so variable-length Unicode case folding (such as U+0130 'İ')
// never causes byte-offset misalignment (INV-04).
func TrimPathPrefix(path, prefix string, foldCase bool) (string, bool) {
	for len(prefix) > 0 {
		if len(path) == 0 {
			return "", false
		}
		sr, sn := utf8.DecodeRuneInString(path)
		pr, pn := utf8.DecodeRuneInString(prefix)
		if foldCase {
			if !EqualFoldRune(sr, pr) {
				return "", false
			}
		} else if sr != pr {
			return "", false
		}
		path, prefix = path[sn:], prefix[pn:]
	}
	return path, true
}

// EqualFoldRune reports whether a and b are equivalent under Unicode simple case
// folding.
func EqualFoldRune(a, b rune) bool {
	if a == b {
		return true
	}
	if a < utf8.RuneSelf && b < utf8.RuneSelf {
		if a >= 'A' && a <= 'Z' {
			a += 'a' - 'A'
		}
		if b >= 'A' && b <= 'Z' {
			b += 'a' - 'A'
		}
		return a == b
	}
	for r := unicode.SimpleFold(a); r != a; r = unicode.SimpleFold(r) {
		if r == b {
			return true
		}
	}
	return false
}
