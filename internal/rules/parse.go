package rules

import (
	"bufio"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/woodfishhhh/obituary/internal/core/lifespan"
	"github.com/woodfishhhh/obituary/internal/globmatch"
)

// Parse reads rules text. source labels the rules in diagnostics.
func Parse(text, source string) ([]Rule, error) {
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return nil, &ParseError{Source: source, Line: 1, Kind: "encoding", Cause: errors.New("rules must be UTF-8 (UTF-8 BOM is accepted)")}
	}
	text = strings.TrimPrefix(text, "\ufeff")
	var out []Rule
	scanner := bufio.NewScanner(strings.NewReader(text))
	for n := 1; scanner.Scan(); n++ {
		line := strings.TrimSpace(scanner.Text())
		if i := strings.Index(line, " #"); i >= 0 {
			line = strings.TrimSpace(line[:i])
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		r, err := parseLine(line, source, n)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if err := scanner.Err(); err != nil {
		return nil, &ParseError{Source: source, Kind: "read", Cause: err}
	}
	return out, nil
}

func parseLine(line, source string, n int) (Rule, error) {
	fields := strings.Fields(line)
	r := Rule{Source: source, Line: n}
	fail := func(kind string, err error) (Rule, error) {
		return r, &ParseError{Source: source, Line: n, Kind: kind, Cause: err}
	}
	pattern := fields[0]
	negated := strings.HasPrefix(pattern, "!")
	if negated && len(fields) > 1 {
		return fail("syntax", errors.New("a negated pattern takes no lifespan"))
	}
	if !negated && len(fields) != 2 {
		return fail("syntax", errors.New("want `pattern lifespan` (for example `output/** 7d`)"))
	}
	if negated {
		r.Negate, pattern = true, pattern[1:]
	} else {
		d, err := ruleLifespan(fields[1])
		if err != nil {
			return fail("lifespan", err)
		}
		r.Lifespan, r.Negate = d, d == 0
	}
	if pattern == "" || pattern == "/" {
		return fail("pattern", errors.New("empty pattern"))
	}
	r.DirOnly, r.Pattern = strings.HasSuffix(pattern, "/"), pattern
	re, err := globmatch.Compile(strings.TrimSuffix(pattern, "/"))
	if err != nil {
		return fail("pattern", err)
	}
	r.re = re
	return r, nil
}

func ruleLifespan(text string) (time.Duration, error) {
	if strings.EqualFold(text, "off") || strings.EqualFold(text, "never") {
		return 0, nil
	}
	return lifespan.ParseDuration(text)
}
