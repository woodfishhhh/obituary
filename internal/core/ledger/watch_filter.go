package ledger

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// WatchFilters holds optional protected-folder, extension whitelist/blacklist
// and byte-size bounds for a WatchPolicy. Empty fields are omitempty for v18
// compatibility; non-empty IgnoreDirs upgrades persisted ledgers to v19 so
// older binaries never silently drop folder protections on write.
type WatchFilters struct {
	IgnoreDirs   []string `json:"ignoreDirs,omitempty"`
	IgnoreExts   []string `json:"ignoreExts,omitempty"`
	OnlyExts     []string `json:"onlyExts,omitempty"`
	MinSizeBytes int64    `json:"minSizeBytes,omitempty"`
	MaxSizeBytes int64    `json:"maxSizeBytes,omitempty"`
}

// WatchFilterPatch updates only explicitly supplied filter fields on an
// existing WatchPolicy. Nil fields preserve their existing values.
type WatchFilterPatch struct {
	IgnoreDirs   *[]string
	IgnoreExts   *[]string
	OnlyExts     *[]string
	MinSizeBytes *int64
	MaxSizeBytes *int64
}

// Validate checks individually supplied fields before merging with persisted state.
func (p WatchFilterPatch) Validate() error {
	if p.MinSizeBytes != nil && *p.MinSizeBytes < 0 {
		return fmt.Errorf("min size must not be negative")
	}
	if p.MaxSizeBytes != nil && *p.MaxSizeBytes < 0 {
		return fmt.Errorf("max size must not be negative")
	}
	if p.IgnoreDirs != nil {
		if _, err := NormalizeWatchIgnoreDirs(*p.IgnoreDirs); err != nil {
			return fmt.Errorf("ignore-dir: %w", err)
		}
	}
	if p.IgnoreExts != nil {
		if _, err := NormalizeWatchExts(*p.IgnoreExts); err != nil {
			return fmt.Errorf("ignore-ext: %w", err)
		}
	}
	if p.OnlyExts != nil {
		if _, err := NormalizeWatchExts(*p.OnlyExts); err != nil {
			return fmt.Errorf("only-ext: %w", err)
		}
	}
	return nil
}

// Apply merges non-nil patch fields onto base and normalizes/validates the result.
func (p WatchFilterPatch) Apply(base WatchFilters) (WatchFilters, error) {
	merged := WatchFilters{
		IgnoreDirs:   slices.Clone(base.IgnoreDirs),
		IgnoreExts:   slices.Clone(base.IgnoreExts),
		OnlyExts:     slices.Clone(base.OnlyExts),
		MinSizeBytes: base.MinSizeBytes,
		MaxSizeBytes: base.MaxSizeBytes,
	}
	if p.IgnoreDirs != nil {
		merged.IgnoreDirs = slices.Clone(*p.IgnoreDirs)
	}
	if p.IgnoreExts != nil {
		merged.IgnoreExts = slices.Clone(*p.IgnoreExts)
	}
	if p.OnlyExts != nil {
		merged.OnlyExts = slices.Clone(*p.OnlyExts)
	}
	if p.MinSizeBytes != nil {
		merged.MinSizeBytes = *p.MinSizeBytes
	}
	if p.MaxSizeBytes != nil {
		merged.MaxSizeBytes = *p.MaxSizeBytes
	}
	return NormalizeWatchFilters(merged)
}

// Filters extracts the policy's current filter configuration.
func (p WatchPolicy) Filters() WatchFilters {
	return WatchFilters{
		IgnoreDirs:   slices.Clone(p.IgnoreDirs),
		IgnoreExts:   slices.Clone(p.IgnoreExts),
		OnlyExts:     slices.Clone(p.OnlyExts),
		MinSizeBytes: p.MinSizeBytes,
		MaxSizeBytes: p.MaxSizeBytes,
	}
}

// ApplyFilters writes normalized filter fields onto the policy.
func (p *WatchPolicy) ApplyFilters(f WatchFilters) {
	p.IgnoreDirs = slices.Clone(f.IgnoreDirs)
	p.IgnoreExts = slices.Clone(f.IgnoreExts)
	p.OnlyExts = slices.Clone(f.OnlyExts)
	p.MinSizeBytes = f.MinSizeBytes
	p.MaxSizeBytes = f.MaxSizeBytes
}

// HasFilters reports whether any protected-folder, extension, or size filter is active.
func (p WatchPolicy) HasFilters() bool {
	return len(p.IgnoreDirs) > 0 || len(p.IgnoreExts) > 0 || len(p.OnlyExts) > 0 || p.MinSizeBytes > 0 || p.MaxSizeBytes > 0
}

// HasSizeFilter reports whether a minimum or maximum byte-size threshold is set.
func (p WatchPolicy) HasSizeFilter() bool {
	return p.MinSizeBytes > 0 || p.MaxSizeBytes > 0
}

// Empty reports whether all filter fields are unset.
func (f WatchFilters) Empty() bool {
	return len(f.IgnoreDirs) == 0 && len(f.IgnoreExts) == 0 && len(f.OnlyExts) == 0 && f.MinSizeBytes == 0 && f.MaxSizeBytes == 0
}

// Equal reports whether two normalized WatchFilters represent the same rules.
func (f WatchFilters) Equal(other WatchFilters) bool {
	return slices.Equal(f.IgnoreDirs, other.IgnoreDirs) &&
		slices.Equal(f.IgnoreExts, other.IgnoreExts) &&
		slices.Equal(f.OnlyExts, other.OnlyExts) &&
		f.MinSizeBytes == other.MinSizeBytes &&
		f.MaxSizeBytes == other.MaxSizeBytes
}

// NormalizeWatchExt lowercases, adds a leading dot if missing, and rejects
// empty values, path separators, wildcards, whitespace, or invalid dot syntax.
func NormalizeWatchExt(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("extension must not be empty")
	}
	if !strings.HasPrefix(s, ".") {
		s = "." + s
	}
	s = strings.ToLower(s)
	body := s[1:]
	if body == "" || len(s) > 64 {
		return "", fmt.Errorf("invalid extension %q", raw)
	}
	if strings.HasPrefix(body, ".") || strings.HasSuffix(body, ".") || strings.Contains(body, "..") {
		return "", fmt.Errorf("invalid extension %q", raw)
	}
	for _, r := range body {
		if !validExtRune(r) {
			return "", fmt.Errorf("invalid character in extension %q", raw)
		}
	}
	return s, nil
}

func validExtRune(r rune) bool {
	if unicode.IsSpace(r) || unicode.IsControl(r) {
		return false
	}
	switch r {
	case '/', '\\', '*', '?', ':', '<', '>', '|', '"', '\'', ',', ';', '[', ']':
		return false
	}
	return true
}

// NormalizeWatchExts validates, lowercases, deduplicates, and sorts extensions.
func NormalizeWatchExts(exts []string) ([]string, error) {
	if len(exts) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(exts))
	for _, raw := range exts {
		ext, err := NormalizeWatchExt(raw)
		if err != nil {
			return nil, err
		}
		out = append(out, ext)
	}
	slices.Sort(out)
	out = slices.Compact(out)
	return out, nil
}

// NormalizeWatchFilters validates and canonicalizes extension lists and size bounds.
// When an extension appears in both IgnoreExts and OnlyExts, IgnoreExts always wins
// at match time (protection-first).
func NormalizeWatchFilters(f WatchFilters) (WatchFilters, error) {
	if f.MinSizeBytes < 0 {
		return WatchFilters{}, fmt.Errorf("min size must not be negative")
	}
	if f.MaxSizeBytes < 0 {
		return WatchFilters{}, fmt.Errorf("max size must not be negative")
	}
	if f.MinSizeBytes > 0 && f.MaxSizeBytes > 0 && f.MinSizeBytes > f.MaxSizeBytes {
		return WatchFilters{}, fmt.Errorf("min size (%d) must not exceed max size (%d)", f.MinSizeBytes, f.MaxSizeBytes)
	}
	ignoreDirs, err := NormalizeWatchIgnoreDirs(f.IgnoreDirs)
	if err != nil {
		return WatchFilters{}, fmt.Errorf("ignore-dir: %w", err)
	}
	ignore, err := NormalizeWatchExts(f.IgnoreExts)
	if err != nil {
		return WatchFilters{}, fmt.Errorf("ignore-ext: %w", err)
	}
	only, err := NormalizeWatchExts(f.OnlyExts)
	if err != nil {
		return WatchFilters{}, fmt.Errorf("only-ext: %w", err)
	}
	return WatchFilters{
		IgnoreDirs:   ignoreDirs,
		IgnoreExts:   ignore,
		OnlyExts:     only,
		MinSizeBytes: f.MinSizeBytes,
		MaxSizeBytes: f.MaxSizeBytes,
	}, nil
}

// WatchFiltersTighterOrEqual reports whether every object eligible under next
// was already eligible under old (i.e. next only tightens protection or keeps
// the exact same cleanup scope).
func WatchFiltersTighterOrEqual(old, next WatchFilters) bool {
	for _, dir := range old.IgnoreDirs {
		if !slices.Contains(next.IgnoreDirs, dir) {
			return false
		}
	}
	for _, ext := range old.IgnoreExts {
		if !slices.Contains(next.IgnoreExts, ext) {
			return false
		}
	}
	if len(old.OnlyExts) > 0 {
		if len(next.OnlyExts) == 0 {
			return false
		}
		for _, ext := range next.OnlyExts {
			if !slices.Contains(old.OnlyExts, ext) {
				return false
			}
		}
	}
	if next.MinSizeBytes < old.MinSizeBytes {
		return false
	}
	if old.MaxSizeBytes > 0 && (next.MaxSizeBytes == 0 || next.MaxSizeBytes > old.MaxSizeBytes) {
		return false
	}
	return true
}

// WatchFilterMatch reports whether a top-level watch child matches policy's
// extension and byte-size filters (true = eligible for folder policy tracking).
// IgnoreExts always takes precedence over OnlyExts (protection-first).
func WatchFilterMatch(policy WatchPolicy, name string, sizeBytes int64, isDir bool) bool {
	return WatchFilterSkipReason(policy, name, sizeBytes, isDir) == ""
}

// WatchFilterSkipReason returns a clear reason when policy's filters exclude
// this child, or "" when it is eligible. name may be a base name or a
// slash-separated path relative to the watched folder root.
func WatchFilterSkipReason(policy WatchPolicy, name string, sizeBytes int64, isDir bool) string {
	if !policy.HasFilters() {
		return ""
	}
	if len(policy.IgnoreDirs) > 0 {
		matcher, err := CompileWatchIgnoreDirs(policy.IgnoreDirs)
		if err != nil {
			return fmt.Sprintf("folder policy ignore-dir rule is invalid: %v", err)
		}
		if rule, matched := matcher.MatchesPath(name, isDir); matched {
			return fmt.Sprintf("folder %q is protected by folder policy ignore-dir", rule)
		}
	}
	base := strings.ToLower(filepath.Base(name))
	if ext, matched := matchAnyWatchExt(base, policy.IgnoreExts); matched {
		return fmt.Sprintf("extension %s is protected by folder policy ignore-ext", ext)
	}
	if isDir {
		return watchDirFilterSkipReason(policy)
	}
	if len(policy.OnlyExts) > 0 {
		if _, matched := matchAnyWatchExt(base, policy.OnlyExts); !matched {
			return "extension does not match folder policy only-ext"
		}
	}
	return watchSizeFilterSkipReason(policy, sizeBytes)
}

func watchDirFilterSkipReason(policy WatchPolicy) string {
	if policy.EffectiveCleanEmptyDirs() {
		return ""
	}
	if len(policy.OnlyExts) > 0 {
		return "directories are skipped when folder policy only-ext is active"
	}
	if policy.HasSizeFilter() {
		return "directories are skipped when folder policy size filter is active"
	}
	return ""
}

func watchSizeFilterSkipReason(policy WatchPolicy, sizeBytes int64) string {
	if !policy.HasSizeFilter() {
		return ""
	}
	if sizeBytes < 0 {
		return "unknown file size cannot satisfy folder policy size filter"
	}
	if policy.MinSizeBytes > 0 && sizeBytes < policy.MinSizeBytes {
		return fmt.Sprintf("size (%d bytes) is below folder policy min-size (%d bytes)", sizeBytes, policy.MinSizeBytes)
	}
	if policy.MaxSizeBytes > 0 && sizeBytes > policy.MaxSizeBytes {
		return fmt.Sprintf("size (%d bytes) exceeds folder policy max-size (%d bytes)", sizeBytes, policy.MaxSizeBytes)
	}
	return ""
}

// WatchMatchesIgnoreExt reports whether name matches any extension in ignoreExts.
func WatchMatchesIgnoreExt(name string, ignoreExts []string) bool {
	_, matched := matchAnyWatchExt(strings.ToLower(filepath.Base(name)), ignoreExts)
	return matched
}

func matchAnyWatchExt(lowerBase string, exts []string) (string, bool) {
	if len(exts) == 0 {
		return "", false
	}
	single := strings.ToLower(filepath.Ext(lowerBase))
	for _, raw := range exts {
		ext := strings.ToLower(strings.TrimSpace(raw))
		if ext == "" {
			continue
		}
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		if matchWatchExt(lowerBase, single, ext) {
			return ext, true
		}
	}
	return "", false
}

func matchWatchExt(lowerBase, singleExt, wantExt string) bool {
	if strings.Count(wantExt, ".") == 1 {
		return singleExt == wantExt
	}
	return len(lowerBase) > len(wantExt) && strings.HasSuffix(lowerBase, wantExt)
}
