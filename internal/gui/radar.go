package gui

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/pathutil"
	"github.com/woodfishhhh/obituary/internal/scanner"
)

// SpaceRadarOptions controls the read-only space radar scan exposed to the GUI.
type SpaceRadarOptions struct {
	IncludeTemp bool `json:"includeTemp"`
}

// SpaceRadarReport is the JSON-ready result returned by API.ScanSpaceRadar.
type SpaceRadarReport = scanner.Report

type radarSnapshot struct {
	trackedPaths []string
	sparedPaths  []string
	excludedIDs  map[corefs.Identity]struct{}
	watchPaths   []string
	excludeDirs  []string
	guard        guard.Guard
	fs           corefs.FS
}

func (a *API) scanSpaceRadar(opts SpaceRadarOptions) (SpaceRadarReport, error) {
	snap, nowFn, err := a.captureRadarSnapshot()
	if err != nil {
		return SpaceRadarReport{}, err
	}
	scanOpts := scanner.Options{
		DownloadsDir:   downloadsFolder(),
		DesktopDir:     desktopFolder(),
		ScreenshotsDir: screenshotsFolder(),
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

func (s *radarSnapshot) isExcluded(_ context.Context, path string, _ bool) bool {
	if len(s.excludedIDs) == 0 || s.fs == nil {
		return false
	}
	id, err := s.fs.Identify(path)
	if err != nil {
		return false
	}
	_, found := s.excludedIDs[id]
	return found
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

func radarSameOrAncestor(dir, watched string) bool {
	d := strings.TrimRight(pathutil.ComparisonPath(filepath.Clean(dir)), `\/`)
	w := strings.TrimRight(pathutil.ComparisonPath(filepath.Clean(watched)), `\/`)
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		d = strings.ToLower(d)
		w = strings.ToLower(w)
	}
	if d == "" || w == "" {
		return false
	}
	if d == w {
		return true
	}
	if len(w) <= len(d)+1 {
		return false
	}
	sep := w[len(d)]
	return w[:len(d)] == d && (sep == '\\' || sep == '/')
}
