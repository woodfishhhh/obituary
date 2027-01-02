package scanner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	appFileMinAge   = 30 * 24 * time.Hour
	appFileMinBytes = 10 << 20
	maxAppDirDepth  = 2
)

// AppRoot identifies a pre-validated, strictly read-only application receive
// directory (such as WeChat FileStorage/File, QQ FileRecv, Captures, Telegram,
// or Feishu) discovered via internal/userdirs.DiscoverSuggestedFolders.
type AppRoot struct {
	Path   string
	AppKey string
}

type validatedAppRoot struct {
	path   string
	appKey string
}

func (s *radarState) resolveAppRoots() []validatedAppRoot {
	if len(s.opts.AppRoots) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(s.opts.AppRoots))
	out := make([]validatedAppRoot, 0, len(s.opts.AppRoots))
	for _, raw := range s.opts.AppRoots {
		cleaned := cleanExistingPath(raw.Path)
		if cleaned == "" || s.isStaticExcluded(cleaned) {
			continue
		}
		info, err := os.Lstat(cleaned)
		if err != nil {
			if errors.Is(err, os.ErrPermission) {
				s.recordPermissionDenied(cleaned)
			}
			continue
		}
		if !info.IsDir() || isLinkOrReparse(info) {
			continue
		}
		key := normKey(cleaned)
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, validatedAppRoot{
			path:   cleaned,
			appKey: normalizeAppKey(raw.AppKey),
		})
	}
	return out
}

func normalizeAppKey(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "wechat":
		return "wechat"
	case "wecom":
		return "wecom"
	case "qq":
		return "qq"
	case "captures":
		return "captures"
	case "telegram":
		return "telegram"
	case "feishu":
		return "feishu"
	default:
		return "app"
	}
}

func appSource(appKey string) string {
	if appKey == "" || appKey == "app" {
		return "app"
	}
	return "app:" + appKey
}

func (s *radarState) scanAppRoots(ctx context.Context, roots []validatedAppRoot) {
	for _, root := range roots {
		if s.stopped(ctx) {
			return
		}
		s.roots = append(s.roots, root.path)
		if root.appKey == "wechat" || root.appKey == "wecom" {
			s.walkWeChatRoot(ctx, root.path, root.appKey)
			continue
		}
		s.walkAppDir(ctx, root.path, root.appKey, 1)
	}
}

// walkWeChatRoot strictly stays inside the WeChat received-files root and at
// most one YYYY-MM month subdirectory layer, never traversing chat databases
// or arbitrary nested subdirectories.
func (s *radarState) walkWeChatRoot(ctx context.Context, dir, appKey string) {
	if s.stopped(ctx) {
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
	var monthDirs []string
	for _, entry := range entries {
		if !s.tick(ctx) {
			return
		}
		name := entry.Name()
		if isYearMonthDir(name) && entry.IsDir() {
			monthDirs = append(monthDirs, name)
			continue
		}
		s.visitAppFile(ctx, dir, name, appKey, siblings, siblingCache)
	}
	slices.Sort(monthDirs)
	for i := len(monthDirs) - 1; i >= 0; i-- {
		if s.stopped(ctx) {
			return
		}
		s.walkWeChatMonthDir(ctx, filepath.Join(dir, monthDirs[i]), appKey)
	}
}

func (s *radarState) walkWeChatMonthDir(ctx context.Context, dir, appKey string) {
	if s.isStaticExcluded(dir) {
		return
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || isLinkOrReparse(info) {
		return
	}
	if s.isDynamicExcluded(ctx, dir, true) {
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
		s.visitAppFile(ctx, dir, entry.Name(), appKey, siblings, siblingCache)
	}
}

func (s *radarState) walkAppDir(ctx context.Context, dir, appKey string, depth int) {
	if depth > maxAppDirDepth || s.stopped(ctx) {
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
		s.visitAppEntry(ctx, dir, entry.Name(), appKey, depth, siblings, siblingCache)
	}
}

func (s *radarState) visitAppEntry(
	ctx context.Context,
	dir, name, appKey string,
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
		if isBlockedAppSubdir(name) {
			return
		}
		if depth < maxAppDirDepth && !s.isDynamicExcluded(ctx, full, true) {
			s.walkAppDir(ctx, full, appKey, depth+1)
		}
		return
	}
	s.evaluateAppRegularFile(ctx, dir, full, name, appKey, info, siblings, siblingCache)
}

func (s *radarState) visitAppFile(
	ctx context.Context,
	dir, name, appKey string,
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
	if err != nil || info.IsDir() || isLinkOrReparse(info) {
		return
	}
	s.evaluateAppRegularFile(ctx, dir, full, name, appKey, info, siblings, siblingCache)
}

func (s *radarState) evaluateAppRegularFile(
	ctx context.Context,
	dir, full, name, appKey string,
	info os.FileInfo,
	siblings map[string]string,
	siblingCache map[string]bool,
) {
	if !info.Mode().IsRegular() || isChatDatabaseFile(name) {
		return
	}
	extracted := hasExtractedSiblingDir(dir, name, info.Size(), siblings, siblingCache)
	reason, ok := classifyAppFile(name, info.Size(), s.ageOf(info.ModTime()), extracted)
	if !ok {
		return
	}
	s.tryAddCandidate(ctx, Item{
		Path:     full,
		Name:     name,
		Category: CategoryApp,
		Size:     info.Size(),
		ModTime:  info.ModTime().UTC(),
		AgeDays:  ageDays(s.ageOf(info.ModTime())),
		IsDir:    false,
		Source:   appSource(appKey),
		AppKey:   appKey,
		Reason:   reason,
	})
}

func classifyAppFile(name string, size int64, age time.Duration, extracted bool) (string, bool) {
	if extracted {
		return ReasonExtractedArchive, true
	}
	ext := strings.ToLower(filepath.Ext(name))
	if isInstallerExt(ext) && age >= installerMinAge {
		return "", true
	}
	if isArchiveExt(ext) && age >= archiveMinAge && size >= archiveMinBytes {
		return "", true
	}
	if size >= largeMinBytes && age >= largeMinAge {
		return "", true
	}
	if size >= appFileMinBytes && age >= appFileMinAge {
		return "", true
	}
	return "", false
}

func isYearMonthDir(name string) bool {
	if len(name) != 7 || name[4] != '-' {
		return false
	}
	for i := range 7 {
		if i == 4 {
			continue
		}
		if name[i] < '0' || name[i] > '9' {
			return false
		}
	}
	month := (name[5]-'0')*10 + (name[6] - '0')
	return month >= 1 && month <= 12
}

// isChatDatabaseFile hard-excludes IM chat databases, WAL/SHM journals,
// encrypted media/config caches, and account metadata from radar suggestions.
func isChatDatabaseFile(name string) bool {
	lower := strings.ToLower(name)
	for _, suf := range []string{
		".db", ".db-wal", ".db-shm", ".db-journal",
		".sqlite", ".sqlite3", ".sqlite-wal", ".sqlite-shm", ".sqlite-journal",
		".sqlite3-wal", ".sqlite3-shm", ".sqlite3-journal",
		".sql", ".ldb", ".sst", ".dat", ".ini", ".cfg", ".key",
	} {
		if strings.HasSuffix(lower, suf) {
			return true
		}
	}
	return false
}

func isBlockedAppSubdir(name string) bool {
	switch strings.ToLower(name) {
	case "msg", "micromsg", "db_storage", "nt_db", "tdata", "xwechat_files",
		"database", "databases", "config", "cache", "backup",
		"all users", "all_users", "applet", "wmpf":
		return true
	default:
		return false
	}
}
