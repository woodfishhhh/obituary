package rules

import (
	"regexp"
	"testing"

	"github.com/woodfishhhh/obituary/internal/globmatch"
)

func compile(pattern string) (*regexp.Regexp, error) { return globmatch.Compile(pattern) }

func charClass(runes []rune, i int) (string, int, error) { return globmatch.CharClass(runes, i) }

func set(t *testing.T, base, text string) Set {
	t.Helper()
	builtin, err := Parse(Builtin, "builtin")
	if err != nil {
		t.Fatal(err)
	}
	project, err := Parse(text, ".obitrules")
	if err != nil {
		t.Fatal(err)
	}
	return Set{Base: base, Rules: append(builtin, project...)}
}
