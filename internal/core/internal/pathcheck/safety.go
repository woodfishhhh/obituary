package pathcheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/woodfishhhh/obituary/internal/pathutil"
)

func IsLink(info fs.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0
}

func comparisonPath(path string) string { return pathutil.ComparisonPath(filepath.Clean(path)) }

func samePath(a, b string) bool { return strings.EqualFold(comparisonPath(a), comparisonPath(b)) }

// IsInside reports whether child is strictly below parent.
func IsInside(child, parent string) bool {
	parent = strings.TrimRight(comparisonPath(parent), `\/`)
	child = comparisonPath(child)
	rest, ok := trimFoldPrefix(child, parent)
	if !ok || len(rest) < 2 {
		return false
	}
	return rest[0] == '\\' || rest[0] == '/'
}

func trimFoldPrefix(s, prefix string) (string, bool) {
	for len(prefix) > 0 {
		if len(s) == 0 {
			return "", false
		}
		sr, sn := utf8.DecodeRuneInString(s)
		pr, pn := utf8.DecodeRuneInString(prefix)
		if !equalFoldRune(sr, pr) {
			return "", false
		}
		s, prefix = s[sn:], prefix[pn:]
	}
	return s, true
}

func equalFoldRune(a, b rune) bool {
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

func SamePath(a, b string) bool { return samePath(a, b) }
