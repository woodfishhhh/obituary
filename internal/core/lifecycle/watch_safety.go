package lifecycle

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/woodfishhhh/obituary/internal/core/guard"
	"github.com/woodfishhhh/obituary/internal/pathutil"
)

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

func (s *Service) checkWatchScope(st *State, it Item, path, reason string) error {
	if !s.watchMove(it, reason) {
		return nil
	}
	idx := slices.IndexFunc(st.Watches, func(p WatchPolicy) bool { return p.ID == it.WatchID })
	if idx >= 0 && st.Watches[idx].Consent == "pending" {
		return fmt.Errorf("folder policy awaits approval; existing lifespan paused")
	}
	if idx < 0 || st.Watches[idx].Consent != ConsentApproved {
		return &RefusedError{Path: path, Reason: "folder policy is no longer active"}
	}
	p := st.Watches[idx]
	if it.Identity == nil || watchExempt(st, p.ID, *it.Identity) {
		return &RefusedError{Path: path, Reason: "object was explicitly spared or restored"}
	}
	watchRoot, err := s.WatchPath(p)
	if err != nil {
		return err
	}
	real, err := s.FS.RealPath(path)
	if err != nil {
		return err
	}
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
	return s.checkWatchFilter(p, real, rel, *it.Identity, it.IsDir)
}
