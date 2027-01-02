package lifecycle

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

// IsDesktopWatch reports whether policy targets a Desktop folder or its alias.
func (s *Service) IsDesktopWatch(p WatchPolicy) bool {
	return s.isDesktopWatch(p)
}

func (s *Service) isDesktopWatch(p WatchPolicy) bool {
	if s.Guard.IsDesktopDir(p.Path) {
		return true
	}
	for _, alias := range p.Aliases {
		if s.Guard.IsDesktopDir(alias) {
			return true
		}
	}
	return false
}

func (s *Service) watchGuard() Guard {
	g := s.Guard
	g.Keep = slices.DeleteFunc(slices.Clone(g.Keep), func(kept string) bool {
		return slices.ContainsFunc(g.WatchAllowed, func(allowed string) bool { return samePath(kept, allowed) })
	})
	return g
}

// WatchPath verifies the configured name still denotes the approved directory.
// Directory replacement or a new reparse target needs a new explicit policy.
func (s *Service) WatchPath(p WatchPolicy) (string, error) {
	path, id, err := s.watchDirectory(p.Path)
	if err != nil {
		return "", err
	}
	if id != p.Identity {
		return "", fmt.Errorf("watched directory was replaced: %w", ErrUnsafe)
	}
	return path, nil
}

// Called under store.lock for registration and immediately before moving.
func (s *Service) checkWatchedFolders(st *State, path string, identity Identity, isDir bool) error {
	if !isDir || len(st.Watches) == 0 {
		return nil
	}
	real, err := s.FS.RealPath(path)
	if err != nil {
		return err
	}
	for _, p := range st.Watches {
		if identity == p.Identity || samePath(real, p.Path) || isInside(p.Path, real) {
			return &RefusedError{Path: path, Reason: "it is or contains a watched folder"}
		}
		current := p.Path
		got, err := s.FS.Identify(current)
		if err != nil || got != p.Identity {
			current, err = s.FS.Locate(p.Identity)
		}
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return err
		}
		if samePath(real, current) || isInside(current, real) {
			return &RefusedError{Path: path, Reason: "it is or contains a watched folder"}
		}
	}
	return nil
}

// Recursive policy guardrails and registration outcomes.
const (
	WatchCapReachedReason         = "recursive folder policy reached max items limit"
	WatchRecursiveFilesOnlyReason = "recursive folder policy manages files only"
)

type resolvedNestedPolicy struct {
	id      int64
	stored  string
	current string
}

func (s *Service) resolveWatchPathFallback(storedPath string, targetID, scopeID Identity) (string, error) {
	if targetID == (Identity{}) {
		return storedPath, nil
	}
	if scopeID != (Identity{}) && !scopeID.SameVolume(targetID) && !targetID.SameVolume(scopeID) {
		return storedPath, nil
	}
	if got, err := s.FS.Identify(storedPath); err == nil && sameWatchIdentity(got, targetID) {
		return storedPath, nil
	}
	located, err := s.FS.Locate(targetID)
	if err == nil {
		return located, nil
	}
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrUnsupported) || isVolumeUnavailableError(err) {
		return storedPath, nil
	}
	return "", err
}

func isVolumeUnavailableError(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, " is not available") || strings.Contains(msg, " is not the one ")
}

func sameNestedWatchPath(a, b string) bool {
	if runtime.GOOS == "linux" {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return samePath(a, b)
}

func isInsideNestedWatch(child, parent string) bool {
	if runtime.GOOS != "linux" {
		return isInside(child, parent)
	}
	p := strings.TrimRight(filepath.Clean(parent), "/")
	c := filepath.Clean(child)
	if p == "/" {
		return len(c) > 1 && c[0] == '/'
	}
	return len(c) > len(p)+1 && strings.HasPrefix(c, p) && c[len(p)] == '/'
}

func (s *Service) resolveNestedWatchPolicies(watches []WatchPolicy, p WatchPolicy, watchRoot string) ([]resolvedNestedPolicy, error) {
	if !p.IsRecursive() {
		return nil, nil
	}
	var out []resolvedNestedPolicy
	for _, other := range watches {
		if other.ID == p.ID {
			continue
		}
		current, err := s.resolveWatchPathFallback(other.Path, other.Identity, p.Identity)
		if err != nil {
			return nil, err
		}
		nested := isInsideNestedWatch(other.Path, p.Path) || isInsideNestedWatch(current, p.Path) ||
			(watchRoot != "" && (isInsideNestedWatch(other.Path, watchRoot) || isInsideNestedWatch(current, watchRoot)))
		if nested {
			out = append(out, resolvedNestedPolicy{id: other.ID, stored: other.Path, current: current})
		}
	}
	return out, nil
}

func matchNestedWatchPolicy(nested []resolvedNestedPolicy, real string) error {
	for _, other := range nested {
		if sameNestedWatchPath(real, other.stored) || isInsideNestedWatch(real, other.stored) ||
			sameNestedWatchPath(real, other.current) || isInsideNestedWatch(real, other.current) {
			return &RefusedError{Path: real, Reason: fmt.Sprintf("managed by nested folder policy #%d", other.id)}
		}
	}
	return nil
}

func (s *Service) checkNestedWatchPolicy(st *State, p WatchPolicy, watchRoot, real string) error {
	nested, err := s.resolveNestedWatchPolicies(st.Watches, p, watchRoot)
	if err != nil {
		return err
	}
	return matchNestedWatchPolicy(nested, real)
}

func (s *Service) checkWatchScope(st *State, it Item, path, reason string) error {
	if !s.watchMove(it, reason) {
		return nil
	}
	p, err := s.watchScopePolicy(st, it, path)
	if err != nil {
		return err
	}
	watchRoot, err := s.WatchPath(p)
	if err != nil {
		return err
	}
	real, err := s.FS.RealPath(path)
	if err != nil {
		return err
	}
	nested, err := s.resolveNestedWatchPolicies(st.Watches, p, watchRoot)
	if err != nil {
		return err
	}
	if err := matchNestedWatchPolicy(nested, real); err != nil {
		return err
	}
	return s.checkWatchScopeTarget(st, p, it, watchRoot, path, real, nested)
}

func (s *Service) watchScopePolicy(st *State, it Item, path string) (WatchPolicy, error) {
	idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == it.WatchID })
	if idx >= 0 && st.Watches[idx].Consent == "pending" {
		return WatchPolicy{}, fmt.Errorf("folder policy awaits approval; existing lifespan paused")
	}
	if idx < 0 || st.Watches[idx].Consent != ConsentApproved {
		return WatchPolicy{}, &RefusedError{Path: path, Reason: "folder policy is no longer active"}
	}
	p := st.Watches[idx]
	if p.IsRecursive() && it.IsDir && (!p.EffectiveCleanEmptyDirs() || !isEmptyDirWatchItem(it)) {
		return WatchPolicy{}, &RefusedError{Path: path, Reason: WatchRecursiveFilesOnlyReason}
	}
	if it.Identity == nil || watchExempt(st, p.ID, *it.Identity) {
		return WatchPolicy{}, &RefusedError{Path: path, Reason: "object was explicitly spared or restored"}
	}
	return p, nil
}

func (s *Service) checkWatchScopeTarget(st *State, p WatchPolicy, it Item, watchRoot, path, real string, nested []resolvedNestedPolicy) error {
	const leftWatched = "it left the watched folder"
	rel, ancestors, err := s.walkWatchAncestors(p, watchRoot, path, real, leftWatched)
	if err != nil {
		return err
	}
	if err := s.checkWatchAncestors(p, real, ancestors, leftWatched); err != nil {
		return err
	}
	if pathutil.IsExplorerMetadata(filepath.Base(path)) || guard.IsSystemMetadata(filepath.Base(path)) {
		return &RefusedError{Path: path, Reason: "system metadata is never buried automatically"}
	}
	if s.isDesktopWatch(p) && guard.IsDesktopShortcut(filepath.Base(path)) {
		return &RefusedError{Path: path, Reason: "desktop shortcut is protected by default"}
	}
	if err := s.checkWatchExclusions(p, path, *it.Identity); err != nil {
		return err
	}
	if p.EffectiveCleanEmptyDirs() && isEmptyDirWatchItem(it) {
		if _, err := s.checkCleanableEmptyDir(st, p, watchRoot, real, rel, *it.Identity, nested); err != nil {
			return err
		}
	}
	return s.checkWatchFilter(p, real, rel, *it.Identity, it.IsDir)
}
