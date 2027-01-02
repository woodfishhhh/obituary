package scanner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const maxTempDirDepth = 4

func (s *radarState) scanTempRoot(ctx context.Context) {
	tempDir := cleanExistingPath(s.opts.TempDir)
	if tempDir == "" {
		tempDir = cleanExistingPath(os.TempDir())
	}
	if tempDir == "" {
		return
	}
	info, err := os.Stat(tempDir)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			s.recordPermissionDenied(tempDir)
		}
		return
	}
	if !info.IsDir() {
		return
	}
	s.roots = append(s.roots, tempDir)
	entries, err := os.ReadDir(tempDir)
	if err != nil {
		if errors.Is(err, os.ErrPermission) {
			s.recordPermissionDenied(tempDir)
		}
		return
	}
	for _, entry := range entries {
		if !s.tick(ctx) {
			return
		}
		s.visitTempEntry(ctx, tempDir, entry.Name())
	}
}

func (s *radarState) visitTempEntry(ctx context.Context, tempDir, name string) {
	if isUnsafeTempName(name) {
		return
	}
	full := filepath.Join(tempDir, name)
	if s.isStaticExcluded(full) {
		return
	}
	info, err := os.Lstat(full)
	if err != nil || isLinkOrReparse(info) {
		return
	}
	if info.IsDir() {
		s.visitTempDir(ctx, full, name, info.ModTime())
		return
	}
	if !info.Mode().IsRegular() || info.Size() <= 0 {
		return
	}
	age := s.ageOf(info.ModTime())
	if age < tempMinAge || isFileBusy(full) {
		return
	}
	s.tryAddCandidate(ctx, Item{
		Path:     full,
		Name:     name,
		Category: CategoryTemp,
		Size:     info.Size(),
		ModTime:  info.ModTime().UTC(),
		AgeDays:  ageDays(age),
		IsDir:    false,
		Source:   "temp",
	})
}

func (s *radarState) visitTempDir(ctx context.Context, full, name string, dirMod time.Time) {
	if s.ageOf(dirMod) < tempMinAge || s.isDynamicExcluded(ctx, full, true) {
		return
	}
	size, latestMod, safe := s.inspectTempSubtree(ctx, full, dirMod, 1)
	if !safe || size <= 0 {
		return
	}
	age := s.ageOf(latestMod)
	if age < tempMinAge {
		return
	}
	s.tryAddCandidate(ctx, Item{
		Path:     full,
		Name:     name,
		Category: CategoryTemp,
		Size:     size,
		ModTime:  latestMod.UTC(),
		AgeDays:  ageDays(age),
		IsDir:    true,
		Source:   "temp",
	})
}

// inspectTempSubtree verifies every descendant in a temp folder is stale,
// unlocked, non-link, and non-excluded. Any uncertainty or budget exhaustion
// conservatively rejects the entire folder.
func (s *radarState) inspectTempSubtree(ctx context.Context, dir string, latestMod time.Time, depth int) (int64, time.Time, bool) {
	if depth > maxTempDirDepth || s.stopped(ctx) {
		return 0, latestMod, false
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0, latestMod, false
	}
	var total int64
	for _, entry := range entries {
		if !s.tick(ctx) {
			return 0, latestMod, false
		}
		sz, mod, ok := s.inspectTempChild(ctx, dir, entry.Name(), latestMod, depth)
		if !ok {
			return 0, latestMod, false
		}
		total += sz
		if mod.After(latestMod) {
			latestMod = mod
		}
	}
	return total, latestMod, true
}

func (s *radarState) inspectTempChild(ctx context.Context, dir, name string, latestMod time.Time, depth int) (int64, time.Time, bool) {
	if isUnsafeTempName(name) {
		return 0, latestMod, false
	}
	full := filepath.Join(dir, name)
	if s.isStaticExcluded(full) {
		return 0, latestMod, false
	}
	info, err := os.Lstat(full)
	if err != nil || isLinkOrReparse(info) {
		return 0, latestMod, false
	}
	if s.ageOf(info.ModTime()) < tempMinAge {
		return 0, latestMod, false
	}
	if info.ModTime().After(latestMod) {
		latestMod = info.ModTime()
	}
	if info.IsDir() {
		if s.isDynamicExcluded(ctx, full, true) {
			return 0, latestMod, false
		}
		return s.inspectTempSubtree(ctx, full, latestMod, depth+1)
	}
	if !info.Mode().IsRegular() || isFileBusy(full) || s.isDynamicExcluded(ctx, full, false) {
		return 0, latestMod, false
	}
	return info.Size(), latestMod, true
}

func isUnsafeTempName(name string) bool {
	if shouldSkipCommonName(name) {
		return true
	}
	lower := strings.ToLower(name)
	for _, prefix := range []string{
		"obit-", "obitd-", "obit-gui-", "obituary-", ".obituary-", "filetomb-", ".filetomb-",
	} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	switch strings.ToLower(filepath.Ext(lower)) {
	case ".sock", ".socket", ".pid", ".lock", ".lck":
		return true
	default:
		return false
	}
}
