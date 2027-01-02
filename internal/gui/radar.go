package gui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/globmatch"
	"github.com/woodfishhhh/obituary/internal/pathutil"
	"github.com/woodfishhhh/obituary/internal/scanner"
	"github.com/woodfishhhh/obituary/internal/userdirs"
)

// SpaceRadarOptions controls the read-only space radar scan exposed to the GUI.
type SpaceRadarOptions struct {
	IncludeTemp bool `json:"includeTemp"`
}

// SpaceRadarReport is the JSON-ready result returned by API.ScanSpaceRadar.
type SpaceRadarReport = scanner.Report

type radarWatchRule struct {
	policy        ledger.WatchPolicy
	roots         []string
	ignoreMatcher *ledger.WatchIgnoreMatcher
	ignoreInvalid bool
}

type radarSnapshot struct {
	trackedPaths []string
	sparedPaths  []string
	excludedIDs  map[corefs.Identity]struct{}
	watchPaths   []string
	watchRules   []radarWatchRule
	excludeDirs  []string
	guard        guard.Guard
	fs           corefs.FS
}

func (a *API) scanSpaceRadar(opts SpaceRadarOptions) (SpaceRadarReport, error) {
	snap, nowFn, err := a.captureRadarSnapshot()
	if err != nil {
		return SpaceRadarReport{}, err
	}
	probeCtx, cancelProbe := context.WithTimeout(context.Background(), userdirs.DefaultProbeTimeout)
	appRoots := discoverRadarAppRoots(probeCtx, snap)
	cancelProbe()
	scanOpts := scanner.Options{
		DownloadsDir:   radarUserDir(userdirs.Downloads),
		DesktopDir:     radarUserDir(userdirs.Desktop),
		ScreenshotsDir: radarUserDir(userdirs.Screenshots),
		AppRoots:       appRoots,
		TempDir:        os.TempDir(),
		IncludeTemp:    opts.IncludeTemp,
		ExcludeDirs:    snap.excludeDirs,
		TrackedPaths:   snap.trackedPaths,
		SparedPaths:    snap.sparedPaths,
		IsExcluded:     snap.isExcluded,
		AllowPath:      snap.allowPath,
		Now:            nowFn,
	}
	return scanner.Scan(context.Background(), scanOpts), nil
}

func radarUserDir(resolve func() (string, error)) string {
	path, err := resolve()
	if err != nil || path == "" {
		return ""
	}
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			return path
		}
		return ""
	}
	if !info.IsDir() {
		return ""
	}
	return path
}

func discoverRadarAppRoots(ctx context.Context, snap *radarSnapshot) []scanner.AppRoot {
	suggested, _ := userdirs.DiscoverSuggestedFolders(ctx)
	if len(suggested) == 0 {
		return nil
	}
	out := make([]scanner.AppRoot, 0, len(suggested))
	for _, folder := range suggested {
		if ctx.Err() != nil {
			break
		}
		if !suggestedFolderAllowed(ctx, snap.guard, snap.fs, folder.Path) {
			continue
		}
		out = append(out, scanner.AppRoot{
			Path:   folder.Path,
			AppKey: folder.AppKey,
		})
	}
	return out
}

func (a *API) captureRadarSnapshot() (*radarSnapshot, func() time.Time, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	svc, err := a.service()
	if err != nil {
		return nil, nil, err
	}
	st, err := svc.Store.Inspect()
	if err != nil {
		return nil, nil, err
	}
	snap := buildRadarSnapshot(&st, svc.Store.Home, a.deps.ConfigDir, svc.Guard, svc.FS)
	return snap, a.deps.Now, nil
}

func buildRadarSnapshot(st *ledger.State, home, configDir string, g guard.Guard, fs corefs.FS) *radarSnapshot {
	snap := &radarSnapshot{
		excludedIDs: map[corefs.Identity]struct{}{},
		excludeDirs: []string{home, configDir},
		guard:       g,
		fs:          fs,
	}
	for _, it := range st.Items {
		if !it.IsFile() {
			continue
		}
		snap.trackedPaths = appendPathAndReal(snap.trackedPaths, it.Path, fs)
		if it.Identity != nil {
			snap.excludedIDs[*it.Identity] = struct{}{}
		}
	}
	for _, ex := range st.WatchExemptions {
		if ex.Path != "" {
			snap.sparedPaths = appendPathAndReal(snap.sparedPaths, ex.Path, fs)
		}
		snap.excludedIDs[ex.Identity] = struct{}{}
	}
	for _, ex := range st.AutoExemptions {
		snap.excludedIDs[ex.Identity] = struct{}{}
	}
	for _, w := range st.Watches {
		snap.watchPaths = appendPathAndReal(snap.watchPaths, w.Path, fs)
		if ledger.ExplicitlyApproved(w) && w.HasFilters() {
			roots := appendPathAndReal(nil, w.Path, fs)
			for _, alias := range w.Aliases {
				roots = appendPathAndReal(roots, alias, fs)
			}
			var matcher *ledger.WatchIgnoreMatcher
			ignoreInvalid := false
			if len(w.IgnoreDirs) > 0 {
				var compileErr error
				matcher, compileErr = ledger.CompileWatchIgnoreDirs(w.IgnoreDirs)
				if compileErr != nil {
					ignoreInvalid = true
				}
			}
			snap.watchRules = append(snap.watchRules, radarWatchRule{
				policy:        w,
				roots:         roots,
				ignoreMatcher: matcher,
				ignoreInvalid: ignoreInvalid,
			})
		}
	}
	return snap
}

func appendPathAndReal(dst []string, path string, fs corefs.FS) []string {
	if path == "" {
		return dst
	}
	dst = append(dst, path)
	if fs != nil {
		if real, err := fs.RealPath(path); err == nil && real != "" && real != path {
			dst = append(dst, real)
		}
	}
	return dst
}

func (s *radarSnapshot) isExcluded(_ context.Context, path string, isDir bool) bool {
	if len(s.excludedIDs) > 0 && s.fs != nil {
		if id, err := s.fs.Identify(path); err == nil {
			if _, found := s.excludedIDs[id]; found {
				return true
			}
		}
	}
	if len(s.watchRules) == 0 {
		return false
	}
	return s.excludedByWatchRule(path, isDir)
}

func (s *radarSnapshot) excludedByWatchRule(path string, isDir bool) bool {
	real := path
	if s.fs != nil {
		if resolved, err := s.fs.RealPath(path); err == nil && resolved != "" {
			real = resolved
		}
	}
	if s.excludedByWatchIgnoreDir(real, isDir) {
		return true
	}
	parent := filepath.Dir(real)
	var parentID corefs.Identity
	var hasParentID bool
	if s.fs != nil {
		if id, err := s.fs.IdentifyFollowing(parent); err == nil && id.RequirePersistent() == nil {
			parentID, hasParentID = id, true
		}
	}
	base := filepath.Base(real)
	if isDir {
		return s.dirIgnoredByWatchRule(parent, parentID, hasParentID, base)
	}
	size := int64(-1)
	sized := false
	for _, rule := range s.watchRules {
		if !matchesRadarWatchRule(rule, parent, parentID, hasParentID) {
			continue
		}
		if rule.policy.HasSizeFilter() && !sized {
			sized = true
			if info, err := os.Lstat(real); err == nil {
				size = info.Size()
			}
		}
		if ledger.WatchFilterSkipReason(rule.policy, base, size, false) != "" {
			return true
		}
	}
	return false
}

func (s *radarSnapshot) dirIgnoredByWatchRule(parent string, parentID corefs.Identity, hasParentID bool, base string) bool {
	for _, rule := range s.watchRules {
		if len(rule.policy.IgnoreExts) == 0 {
			continue
		}
		if !matchesRadarWatchRule(rule, parent, parentID, hasParentID) {
			continue
		}
		if ledger.WatchMatchesIgnoreExt(base, rule.policy.IgnoreExts) {
			return true
		}
	}
	return false
}

func matchesRadarWatchRule(rule radarWatchRule, parent string, parentID corefs.Identity, hasParentID bool) bool {
	if hasParentID && rule.policy.Identity.RequirePersistent() == nil &&
		parentID.Serial == rule.policy.Identity.Serial && parentID.FileID == rule.policy.Identity.FileID {
		return true
	}
	for _, root := range rule.roots {
		if radarSameOrAncestor(root, parent) {
			return true
		}
	}
	return false
}

func (s *radarSnapshot) allowPath(ctx context.Context, path string, isDir bool) bool {
	if err := s.guard.CheckContext(ctx, path, false); err != nil {
		return false
	}
	if !isDir || len(s.watchPaths) == 0 {
		return true
	}
	for _, wp := range s.watchPaths {
		if radarSameOrAncestor(path, wp) {
			return false
		}
	}
	return true
}

func (s *radarSnapshot) excludedByWatchIgnoreDir(real string, isDir bool) bool {
	for _, rule := range s.watchRules {
		if !rule.ignoreInvalid && (rule.ignoreMatcher == nil || rule.ignoreMatcher.Empty()) {
			continue
		}
		for _, root := range rule.roots {
			rel, ok := radarRelInside(root, real)
			if !ok {
				continue
			}
			// Fail closed: if a policy's IgnoreDirs failed to compile, never
			// recommend deleting anything inside that policy's tree.
			if rule.ignoreInvalid {
				return true
			}
			if _, matched := rule.ignoreMatcher.MatchesPath(rel, isDir); matched {
				return true
			}
			if isDir && rule.ignoreMatcher.IsStaticAncestor(rel) {
				return true
			}
		}
	}
	return false
}

func radarRelInside(root, target string) (string, bool) {
	rClean := strings.TrimRight(pathutil.ComparisonPath(filepath.Clean(root)), `\/`)
	tClean := strings.TrimRight(pathutil.ComparisonPath(filepath.Clean(target)), `\/`)
	if rClean == "" || tClean == "" {
		return "", false
	}
	fold := runtime.GOOS == "windows" || runtime.GOOS == "darwin"
	rest, ok := globmatch.TrimPathPrefix(tClean, rClean, fold)
	if !ok || len(rest) < 2 || (rest[0] != '\\' && rest[0] != '/') {
		return "", false
	}
	rel := filepath.ToSlash(rest[1:])
	if rel == "" {
		return "", false
	}
	return rel, true
}

func radarSameOrAncestor(dir, watched string) bool {
	d := strings.TrimRight(pathutil.ComparisonPath(filepath.Clean(dir)), `\/`)
	w := strings.TrimRight(pathutil.ComparisonPath(filepath.Clean(watched)), `\/`)
	if d == "" || w == "" {
		return false
	}
	fold := runtime.GOOS == "windows" || runtime.GOOS == "darwin"
	rest, ok := globmatch.TrimPathPrefix(w, d, fold)
	if !ok {
		return false
	}
	if rest == "" {
		return true
	}
	return len(rest) >= 2 && (rest[0] == '\\' || rest[0] == '/')
}
