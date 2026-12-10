package ledger

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/woodfishhhh/obituary/internal/globmatch"
)

// WatchIgnoreWalkLimit bounds dynamic descendant probes for unanchored or
// wildcard IgnoreDirs patterns. Directories that exceed the limit fail closed
// and are skipped rather than registered as whole-directory burial units.
const WatchIgnoreWalkLimit = 20_000

const maxWatchIgnoreDirPatternLen = 512

// ErrWatchIgnoreWalkLimit indicates a bounded IgnoreDirs descendant probe hit
// its safety limit before proving the directory holds no protected subfolder.
var ErrWatchIgnoreWalkLimit = errors.New("protected-folder scan exceeded entry limit")

// NormalizeWatchIgnoreDir validates and canonicalizes a single folder-policy
// IgnoreDirs rule using .gitignore directory semantics.
func NormalizeWatchIgnoreDir(raw string) (string, error) {
	if err := checkRawIgnoreDir(raw); err != nil {
		return "", err
	}
	s := strings.Trim(raw, " ")
	if s == "" {
		return "", fmt.Errorf("folder rule must not be empty")
	}
	if len(s) > maxWatchIgnoreDirPatternLen {
		return "", fmt.Errorf("folder rule is too long")
	}
	if strings.HasPrefix(s, `\\`) || strings.HasPrefix(s, "//") {
		return "", fmt.Errorf("UNC path %q is not allowed", raw)
	}
	s = strings.ReplaceAll(s, `\`, "/")
	if strings.HasPrefix(s, "//") {
		return "", fmt.Errorf("UNC path %q is not allowed", raw)
	}
	return finalizeIgnoreDir(raw, s)
}

func checkRawIgnoreDir(raw string) error {
	for _, r := range raw {
		if r == 0 || r == '\r' || r == '\n' || unicode.IsControl(r) {
			return fmt.Errorf("folder rule %q contains control characters", raw)
		}
		if r == ':' {
			return fmt.Errorf("folder rule %q must be a relative path without ':' or drive letter", raw)
		}
	}
	return nil
}

func finalizeIgnoreDir(raw, s string) (string, error) {
	leadingSlash := strings.HasPrefix(s, "/")
	for strings.Contains(s, "//") {
		s = strings.ReplaceAll(s, "//", "/")
	}
	for strings.HasPrefix(s, "./") {
		s = strings.TrimPrefix(s, "./")
	}
	s = strings.TrimRight(s, "/")
	if s == "" {
		return "", fmt.Errorf("invalid folder rule %q", raw)
	}
	if leadingSlash {
		rest := strings.TrimPrefix(s, "/")
		if rest == "" {
			return "", fmt.Errorf("invalid folder rule %q", raw)
		}
		if strings.Contains(rest, "/") {
			s = rest
		} else {
			s = "/" + rest
		}
	}
	body := strings.TrimPrefix(s, "/")
	if hasSlashInCharClass(body) {
		return "", fmt.Errorf("folder rule %q must not contain '/' inside a character class", raw)
	}
	for _, seg := range strings.Split(body, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", fmt.Errorf("folder rule %q contains invalid path segment %q", raw, seg)
		}
	}
	if _, err := compileWatchIgnoreRule(s); err != nil {
		return "", fmt.Errorf("invalid folder rule %q: %w", raw, err)
	}
	return s, nil
}

func hasSlashInCharClass(pattern string) bool {
	runes := []rune(pattern)
	for i := 0; i < len(runes); i++ {
		if runes[i] != '[' {
			continue
		}
		j := i + 1
		if j < len(runes) && (runes[j] == '!' || runes[j] == '^') {
			j++
		}
		first := true
		for ; j < len(runes); j++ {
			if runes[j] == ']' && !first {
				i = j
				break
			}
			first = false
			if runes[j] == '/' {
				return true
			}
		}
	}
	return false
}

// NormalizeWatchIgnoreDirs validates, canonicalizes, deduplicates, and sorts
// folder-policy IgnoreDirs patterns.
func NormalizeWatchIgnoreDirs(dirs []string) ([]string, error) {
	if len(dirs) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(dirs))
	for _, raw := range dirs {
		norm, err := NormalizeWatchIgnoreDir(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, norm)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	return out, nil
}

type watchIgnoreRule struct {
	pattern         string
	re              *regexp.Regexp
	anchored        bool
	literalAnchored bool
	segments        []string
	firstDoubleStar int
	prefixRe        []*regexp.Regexp
}

// WatchIgnoreMatcher evaluates normalized folder-policy IgnoreDirs patterns.
type WatchIgnoreMatcher struct {
	rules []watchIgnoreRule
}

// CompileWatchIgnoreDirs compiles IgnoreDirs rules using the shared .gitignore
// compiler.
func CompileWatchIgnoreDirs(patterns []string) (*WatchIgnoreMatcher, error) {
	if len(patterns) == 0 {
		return &WatchIgnoreMatcher{}, nil
	}
	norm, err := NormalizeWatchIgnoreDirs(patterns)
	if err != nil {
		return nil, err
	}
	rules := make([]watchIgnoreRule, 0, len(norm))
	for _, p := range norm {
		r, err := compileWatchIgnoreRule(p)
		if err != nil {
			return nil, err
		}
		rules = append(rules, r)
	}
	return &WatchIgnoreMatcher{rules: rules}, nil
}

func compileWatchIgnoreRule(p string) (watchIgnoreRule, error) {
	re, err := globmatch.Compile(p)
	if err != nil {
		return watchIgnoreRule{}, err
	}
	anchored := strings.Contains(p, "/")
	body := strings.TrimPrefix(p, "/")
	segs := strings.Split(body, "/")
	firstDS := slices.IndexFunc(segs, func(s string) bool { return strings.Contains(s, "**") })
	r := watchIgnoreRule{
		pattern:         p,
		re:              re,
		anchored:        anchored,
		literalAnchored: anchored && !strings.ContainsAny(body, "*?["),
		segments:        segs,
		firstDoubleStar: firstDS,
	}
	if !anchored {
		return r, nil
	}
	prefixCount := len(segs) - 1
	if firstDS >= 0 {
		prefixCount = firstDS
	}
	for k := 1; k <= prefixCount; k++ {
		pre, err := globmatch.Compile("/" + strings.Join(segs[:k], "/"))
		if err != nil {
			return watchIgnoreRule{}, err
		}
		r.prefixRe = append(r.prefixRe, pre)
	}
	return r, nil
}

// Empty reports whether no IgnoreDirs rules are configured.
func (m *WatchIgnoreMatcher) Empty() bool {
	return m == nil || len(m.rules) == 0
}

// MatchesDir reports whether relDir (a slash-separated directory path relative
// to the watch root) or any ancestor directory matches an IgnoreDirs rule.
func (m *WatchIgnoreMatcher) MatchesDir(relDir string) (string, bool) {
	return m.MatchesPath(relDir, true)
}

// MatchesPath reports whether rel (slash-separated path relative to the watch
// root) is protected: either rel itself is a matching directory, or one of its
// strict ancestor directories matches an IgnoreDirs rule.
func (m *WatchIgnoreMatcher) MatchesPath(rel string, isDir bool) (string, bool) {
	if m.Empty() {
		return "", false
	}
	clean := cleanRelSlash(rel)
	if clean == "" {
		return "", false
	}
	parts := strings.Split(clean, "/")
	limit := len(parts)
	if !isDir {
		limit--
	}
	for k := 1; k <= limit; k++ {
		prefix := strings.Join(parts[:k], "/")
		for _, r := range m.rules {
			if r.re.MatchString(prefix) {
				return r.pattern, true
			}
		}
	}
	return "", false
}

// IsStaticAncestor reports whether relDir is a strict prefix of a literal
// anchored IgnoreDirs rule (for example, "android" or "android/ndk" for
// "android/ndk/deps").
func (m *WatchIgnoreMatcher) IsStaticAncestor(relDir string) bool {
	if m.Empty() {
		return false
	}
	clean := cleanRelSlash(relDir)
	if clean == "" {
		return false
	}
	k := strings.Count(clean, "/") + 1
	for _, r := range m.rules {
		if r.literalAnchored && k < len(r.segments) && r.prefixRe[k-1].MatchString(clean) {
			return true
		}
	}
	return false
}

// CanMatchUnder reports whether any IgnoreDirs rule could match a strict
// descendant directory of relDir.
func (m *WatchIgnoreMatcher) CanMatchUnder(relDir string) bool {
	if m.Empty() {
		return false
	}
	clean := cleanRelSlash(relDir)
	if clean == "" {
		return true
	}
	parts := strings.Split(clean, "/")
	for _, r := range m.rules {
		if r.canMatchUnder(clean, parts) {
			return true
		}
	}
	return false
}

func (r watchIgnoreRule) canMatchUnder(clean string, parts []string) bool {
	if !r.anchored {
		return true
	}
	k := len(parts)
	if r.firstDoubleStar < 0 {
		return k < len(r.segments) && r.prefixRe[k-1].MatchString(clean)
	}
	if r.firstDoubleStar == 0 {
		return true
	}
	if k <= r.firstDoubleStar {
		return r.prefixRe[k-1].MatchString(clean)
	}
	head := strings.Join(parts[:r.firstDoubleStar], "/")
	return r.prefixRe[r.firstDoubleStar-1].MatchString(head)
}

// WatchIgnoreProbeResult reports the outcome of a bounded descendant probe.
type WatchIgnoreProbeResult struct {
	Found   bool
	Rule    string
	Visited int
}

// HasProtectedDescendant performs a bounded WalkDir inside dirAbs to detect
// whether any descendant directory matches an IgnoreDirs rule. Matching
// directories and branches that cannot syntactically match are pruned via
// SkipDir/SkipAll without enumerating their children. Symlinks and junctions
// are never followed.
func (m *WatchIgnoreMatcher) HasProtectedDescendant(ctx context.Context, dirAbs, relDir string, limit int) (WatchIgnoreProbeResult, error) {
	if m.Empty() {
		return WatchIgnoreProbeResult{}, nil
	}
	if limit <= 0 {
		limit = WatchIgnoreWalkLimit
	}
	baseRel := cleanRelSlash(relDir)
	var res WatchIgnoreProbeResult
	err := filepath.WalkDir(dirAbs, func(current string, d fs.DirEntry, walkErr error) error {
		if ctx != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		if walkErr != nil {
			return walkErr
		}
		if current == dirAbs {
			return nil
		}
		res.Visited++
		if res.Visited > limit {
			return ErrWatchIgnoreWalkLimit
		}
		if !d.IsDir() {
			return nil
		}
		if d.Type()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return fs.SkipDir
		}
		subRel, err := joinRelUnder(dirAbs, baseRel, current)
		if err != nil {
			return err
		}
		if rule, ok := m.MatchesDir(subRel); ok {
			res.Found, res.Rule = true, rule
			return fs.SkipAll
		}
		if !m.CanMatchUnder(subRel) {
			return fs.SkipDir
		}
		return nil
	})
	return res, err
}

func joinRelUnder(dirAbs, baseRel, current string) (string, error) {
	sub, err := filepath.Rel(dirAbs, current)
	if err != nil {
		return "", err
	}
	sub = filepath.ToSlash(sub)
	if baseRel == "" {
		return sub, nil
	}
	return baseRel + "/" + sub, nil
}

func cleanRelSlash(rel string) string {
	s := strings.ReplaceAll(strings.TrimSpace(rel), `\`, "/")
	s = strings.Trim(s, "/")
	for strings.HasPrefix(s, "./") {
		s = strings.TrimPrefix(s, "./")
	}
	if s == "." {
		return ""
	}
	return s
}
