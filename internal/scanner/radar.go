// Package scanner provides a strictly read-only space radar that finds stale
// installers, archives, large files, old screenshots, and optionally stale
// temporary items for user review before handing them to FileTomb's lifecycle.
package scanner

import (
	"cmp"
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

// Category classifies a space-radar candidate for user review.
type Category string

const (
	CategoryInstallers  Category = "installers"
	CategoryArchives    Category = "archives"
	CategoryLarge       Category = "large"
	CategoryScreenshots Category = "screenshots"
	CategoryApp         Category = "app"
	CategoryTemp        Category = "temp"
)

const (
	DefaultMaxEntries = 5000
	DefaultMaxResults = 200
	DefaultMaxDepth   = 3
	DefaultTimeout    = 3 * time.Second

	installerMinAge  = 7 * 24 * time.Hour
	archiveMinAge    = 14 * 24 * time.Hour
	archiveMinBytes  = 5 << 20
	largeMinAge      = 14 * 24 * time.Hour
	largeMinBytes    = 100 << 20
	screenshotMinAge = 30 * 24 * time.Hour
	tempMinAge       = 7 * 24 * time.Hour
)

// Options controls a read-only space radar scan. Callers supply user folders
// resolved via internal/userdirs so the scanner never reads host env vars.
type Options struct {
	DownloadsDir   string
	DesktopDir     string
	ScreenshotsDir string
	AppRoots       []AppRoot
	TempDir        string
	IncludeTemp    bool

	ExcludeDirs  []string
	TrackedPaths []string
	SparedPaths  []string

	// IsExcluded lets callers filter tracked/spared items by identity or path.
	IsExcluded func(ctx context.Context, path string, isDir bool) bool
	// AllowPath lets callers verify Guard compatibility before surfacing items.
	AllowPath func(ctx context.Context, path string, isDir bool) bool

	MaxEntries int
	MaxResults int
	MaxDepth   int
	Timeout    time.Duration
	Now        func() time.Time
}

// Item describes one read-only cleanup candidate surfaced by the radar.
type Item struct {
	Path     string    `json:"path"`
	Name     string    `json:"name"`
	Category Category  `json:"category"`
	Size     int64     `json:"size"`
	ModTime  time.Time `json:"modTime"`
	AgeDays  int       `json:"ageDays"`
	IsDir    bool      `json:"isDir"`
	Source   string    `json:"source"`
	AppKey   string    `json:"appKey,omitempty"`
	Reason   string    `json:"reason,omitempty"`
}

// CategorySummary aggregates candidate counts and bytes for one category.
type CategorySummary struct {
	Count int   `json:"count"`
	Bytes int64 `json:"bytes"`
}

// Report is the JSON-ready result of one read-only radar scan.
type Report struct {
	Items                 []Item                       `json:"items"`
	TotalBytes            int64                        `json:"totalBytes"`
	TotalCount            int                          `json:"totalCount"`
	ScannedEntries        int                          `json:"scannedEntries"`
	DurationMs            int64                        `json:"durationMs"`
	Truncated             bool                         `json:"truncated"`
	IncludeTemp           bool                         `json:"includeTemp"`
	Categories            map[Category]CategorySummary `json:"categories"`
	ScannedRoots          []string                     `json:"scannedRoots"`
	PermissionDeniedRoots []string                     `json:"permissionDeniedRoots,omitempty"`
}

type scanRoot struct {
	path   string
	source string
}

type radarState struct {
	opts        Options
	now         time.Time
	maxEntries  int
	maxResults  int
	maxDepth    int
	exclude     []string
	appRootKeys map[string]struct{}
	seenPaths   map[string]struct{}
	deniedKeys  map[string]struct{}
	candidates  []Item
	scanned     int
	truncated   bool
	roots       []string
	deniedRoots []string
}

// Scan inspects the configured user folders, pre-validated app receive
// directories, and optionally TempDir in strict read-only mode, returning up to
// MaxResults candidates sorted by size descending.
func Scan(ctx context.Context, opts Options) Report {
	if ctx == nil {
		ctx = context.Background()
	}
	started := time.Now()
	st := newRadarState(opts)
	timeout := opts.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	scanCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	appRoots := st.resolveAppRoots()
	for _, ar := range appRoots {
		st.appRootKeys[normKey(ar.path)] = struct{}{}
	}
	for _, root := range st.userRoots() {
		if st.stopped(scanCtx) {
			break
		}
		st.roots = append(st.roots, root.path)
		st.walkUserDir(scanCtx, root.path, root.source, 1)
	}
	if !st.stopped(scanCtx) {
		st.scanAppRoots(scanCtx, appRoots)
	}
	if opts.IncludeTemp && !st.stopped(scanCtx) {
		st.scanTempRoot(scanCtx)
	}
	return st.buildReport(time.Since(started))
}

func newRadarState(opts Options) *radarState {
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	maxEntries := opts.MaxEntries
	if maxEntries <= 0 {
		maxEntries = DefaultMaxEntries
	}
	maxResults := opts.MaxResults
	if maxResults <= 0 {
		maxResults = DefaultMaxResults
	}
	maxDepth := opts.MaxDepth
	if maxDepth <= 0 {
		maxDepth = DefaultMaxDepth
	}
	exclude := make([]string, 0, len(opts.ExcludeDirs)+len(opts.TrackedPaths)+len(opts.SparedPaths))
	for _, list := range [][]string{opts.ExcludeDirs, opts.TrackedPaths, opts.SparedPaths} {
		for _, p := range list {
			if cleaned := cleanExistingPath(p); cleaned != "" {
				exclude = append(exclude, cleaned)
			}
		}
	}
	return &radarState{
		opts:        opts,
		now:         nowFn(),
		maxEntries:  maxEntries,
		maxResults:  maxResults,
		maxDepth:    maxDepth,
		exclude:     exclude,
		appRootKeys: map[string]struct{}{},
		seenPaths:   map[string]struct{}{},
		deniedKeys:  map[string]struct{}{},
		candidates:  []Item{},
		roots:       []string{},
	}
}

func (s *radarState) recordPermissionDenied(path string) {
	cleaned := cleanExistingPath(path)
	if cleaned == "" {
		return
	}
	key := normKey(cleaned)
	if _, dup := s.deniedKeys[key]; dup {
		return
	}
	s.deniedKeys[key] = struct{}{}
	s.deniedRoots = append(s.deniedRoots, cleaned)
}

func (s *radarState) userRoots() []scanRoot {
	raw := []scanRoot{
		{path: s.opts.DownloadsDir, source: "downloads"},
		{path: s.opts.DesktopDir, source: "desktop"},
		{path: s.opts.ScreenshotsDir, source: "screenshots"},
	}
	seen := map[string]struct{}{}
	out := make([]scanRoot, 0, len(raw))
	for _, r := range raw {
		cleaned := cleanExistingPath(r.path)
		if cleaned == "" {
			continue
		}
		info, err := os.Stat(cleaned)
		if err != nil {
			if errors.Is(err, os.ErrPermission) {
				s.recordPermissionDenied(cleaned)
			}
			continue
		}
		if !info.IsDir() {
			continue
		}
		key := normKey(cleaned)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, scanRoot{path: cleaned, source: r.source})
	}
	return out
}

func (s *radarState) stopped(ctx context.Context) bool {
	if s.truncated {
		return true
	}
	if ctx.Err() != nil {
		s.truncated = true
		return true
	}
	if s.scanned >= s.maxEntries {
		s.truncated = true
		return true
	}
	return false
}

func (s *radarState) tick(ctx context.Context) bool {
	if s.stopped(ctx) {
		return false
	}
	s.scanned++
	if s.scanned > s.maxEntries {
		s.scanned = s.maxEntries
		s.truncated = true
		return false
	}
	return true
}

func (s *radarState) walkUserDir(ctx context.Context, dir, source string, depth int) {
	if depth > s.maxDepth || s.stopped(ctx) {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			s.recordPermissionDenied(dir)
		}
		return
	}
	if containsGitMarker(entries) {
		return
	}
	siblings := buildSiblingDirIndex(entries)
	siblingCache := make(map[string]bool)
	for _, entry := range entries {
		if !s.tick(ctx) {
			return
		}
		s.visitUserEntry(ctx, dir, entry.Name(), source, depth, siblings, siblingCache)
	}
}

func (s *radarState) visitUserEntry(
	ctx context.Context,
	dir, name, source string,
	depth int,
	siblings map[string]string,
	siblingCache map[string]bool,
) {
	if shouldSkipCommonName(name) {
		return
	}
	full := filepath.Join(dir, name)
	if s.isStaticExcluded(full) {
		return
	}
	info, err := os.Lstat(full)
	if err != nil || isLinkOrReparse(info) {
		return
	}
	if info.IsDir() {
		if _, isApp := s.appRootKeys[normKey(full)]; isApp {
			return
		}
		if depth < s.maxDepth && !s.isDynamicExcluded(ctx, full, true) {
			s.walkUserDir(ctx, full, source, depth+1)
		}
		return
	}
	if !info.Mode().IsRegular() {
		return
	}
	extracted := hasExtractedSiblingDir(dir, name, info.Size(), siblings, siblingCache)
	cat, reason, ok := classifyUserFile(name, source, info.Size(), s.ageOf(info.ModTime()), extracted)
	if !ok {
		return
	}
	s.tryAddCandidate(ctx, Item{
		Path:     full,
		Name:     name,
		Category: cat,
		Size:     info.Size(),
		ModTime:  info.ModTime().UTC(),
		AgeDays:  ageDays(s.ageOf(info.ModTime())),
		IsDir:    false,
		Source:   source,
		Reason:   reason,
	})
}

func (s *radarState) tryAddCandidate(ctx context.Context, item Item) {
	key := normKey(item.Path)
	if _, dup := s.seenPaths[key]; dup {
		return
	}
	if s.isDynamicExcluded(ctx, item.Path, item.IsDir) {
		return
	}
	if s.opts.AllowPath != nil && !s.opts.AllowPath(ctx, item.Path, item.IsDir) {
		return
	}
	s.seenPaths[key] = struct{}{}
	s.candidates = append(s.candidates, item)
}

func (s *radarState) isStaticExcluded(path string) bool {
	for _, ex := range s.exclude {
		if sameOrInside(path, ex) {
			return true
		}
	}
	return false
}

func (s *radarState) isDynamicExcluded(ctx context.Context, path string, isDir bool) bool {
	if s.opts.IsExcluded == nil {
		return false
	}
	return s.opts.IsExcluded(ctx, path, isDir)
}

func (s *radarState) ageOf(modTime time.Time) time.Duration {
	if modTime.After(s.now) {
		return 0
	}
	return s.now.Sub(modTime)
}

func (s *radarState) buildReport(elapsed time.Duration) Report {
	slices.SortFunc(s.candidates, compareItems)
	items := s.candidates
	if len(items) > s.maxResults {
		items = items[:s.maxResults]
		s.truncated = true
	}
	cats := map[Category]CategorySummary{
		CategoryInstallers:  {},
		CategoryArchives:    {},
		CategoryLarge:       {},
		CategoryScreenshots: {},
		CategoryApp:         {},
		CategoryTemp:        {},
	}
	var totalBytes int64
	for _, it := range items {
		totalBytes += it.Size
		sum := cats[it.Category]
		sum.Count++
		sum.Bytes += it.Size
		cats[it.Category] = sum
	}
	return Report{
		Items:                 items,
		TotalBytes:            totalBytes,
		TotalCount:            len(items),
		ScannedEntries:        s.scanned,
		DurationMs:            elapsed.Milliseconds(),
		Truncated:             s.truncated,
		IncludeTemp:           s.opts.IncludeTemp,
		Categories:            cats,
		ScannedRoots:          s.roots,
		PermissionDeniedRoots: s.deniedRoots,
	}
}

func compareItems(a, b Item) int {
	if n := cmp.Compare(b.Size, a.Size); n != 0 {
		return n
	}
	if n := a.ModTime.Compare(b.ModTime); n != 0 {
		return n
	}
	return cmp.Compare(a.Path, b.Path)
}

func classifyUserFile(name, source string, size int64, age time.Duration, extracted bool) (Category, string, bool) {
	ext := strings.ToLower(filepath.Ext(name))
	if isInstallerExt(ext) && age >= installerMinAge {
		return CategoryInstallers, "", true
	}
	if extracted {
		return CategoryArchives, ReasonExtractedArchive, true
	}
	if isArchiveExt(ext) && age >= archiveMinAge && size >= archiveMinBytes {
		return CategoryArchives, "", true
	}
	if age >= screenshotMinAge && isScreenCaptureCandidate(name, ext, source) {
		return CategoryScreenshots, "", true
	}
	if size >= largeMinBytes && age >= largeMinAge {
		return CategoryLarge, "", true
	}
	return "", "", false
}

func containsGitMarker(entries []os.DirEntry) bool {
	for _, e := range entries {
		if strings.EqualFold(e.Name(), ".git") {
			return true
		}
	}
	return false
}

func shouldSkipCommonName(name string) bool {
	if strings.EqualFold(name, ".git") {
		return true
	}
	return guard.IsDesktopShortcut(name) || guard.IsSystemMetadata(name) || pathutil.IsExplorerMetadata(name)
}

func isInstallerExt(ext string) bool {
	switch ext {
	case ".exe", ".msi", ".dmg", ".pkg", ".deb", ".appimage":
		return true
	default:
		return false
	}
}

func isArchiveExt(ext string) bool {
	switch ext {
	case ".zip", ".rar", ".7z", ".tar", ".gz", ".tgz", ".xz", ".bz2", ".zst":
		return true
	default:
		return false
	}
}

func isImageExt(ext string) bool {
	switch ext {
	case ".png", ".jpg", ".jpeg", ".webp", ".bmp", ".gif", ".heic", ".avif", ".tif", ".tiff":
		return true
	default:
		return false
	}
}

func isScreenCaptureCandidate(name, ext, source string) bool {
	if isImageExt(ext) {
		return source == "screenshots" || looksLikeScreenshotName(name)
	}
	if isScreenRecordingExt(ext) {
		return source == "screenshots" || looksLikeScreenRecordingName(name)
	}
	return false
}

func isScreenRecordingExt(ext string) bool {
	switch ext {
	case ".mov", ".mp4":
		return true
	default:
		return false
	}
}

func looksLikeScreenRecordingName(name string) bool {
	lower := strings.ToLower(name)
	for _, prefix := range []string{
		"screen recording", "screen_recording",
		"录屏", "螢幕錄影", "画面収録",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func looksLikeScreenshotName(name string) bool {
	if looksLikeScreenRecordingName(name) {
		return true
	}
	lower := strings.ToLower(name)
	for _, prefix := range []string{
		"screenshot", "screen shot", "screen_shot",
		"屏幕截图", "截屏", "截图", "截圖", "スクリーンショット",
		"snipaste_", "微信截图_", "qq截图",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func ageDays(d time.Duration) int {
	if d <= 0 {
		return 0
	}
	return int(d / (24 * time.Hour))
}

func cleanExistingPath(p string) string {
	trimmed := strings.TrimSpace(p)
	if trimmed == "" {
		return ""
	}
	return filepath.Clean(trimmed)
}

func normKey(p string) string {
	return normKeyForGOOS(p, runtime.GOOS)
}

func normKeyForGOOS(p, goos string) string {
	cleaned := pathutil.ComparisonPath(filepath.Clean(p))
	if goos == "windows" || goos == "darwin" {
		return strings.ToLower(cleaned)
	}
	return cleaned
}

func sameOrInside(path, root string) bool {
	p := strings.TrimRight(normKey(path), `\/`)
	r := strings.TrimRight(normKey(root), `\/`)
	if p == "" || r == "" {
		return false
	}
	if p == r {
		return true
	}
	if len(p) <= len(r)+1 {
		return false
	}
	sep := p[len(r)]
	return p[:len(r)] == r && (sep == '\\' || sep == '/')
}
