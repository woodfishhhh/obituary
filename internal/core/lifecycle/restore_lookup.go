package lifecycle

import (
	"errors"
	"fmt"
	iofs "io/fs"
	"path/filepath"
	"runtime"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
)

// POSIX needs a parent spelling because it cannot reopen a directory by inode.
// The backend verifies the supplied spelling against the persisted identity;
// missing or renamed parents retain recovery evidence instead of guessing.
func (s *Service) findRestored(b Burial, intent *restoreIntent) (string, error) {
	if fs, ok := s.FS.(interface {
		FindRestoredIn(string, Identity, Identity) (string, error)
	}); ok {
		return fs.FindRestoredIn(filepath.Dir(b.Path), intent.Parent, *b.Identity)
	}
	return s.FS.FindRestored(intent.Parent, *b.Identity)
}

// LocateKnown uses a remembered spelling only if it still names the same object.
// A missing or replaced spelling cannot establish that an inode is gone.
func (s *Service) LocateKnown(path string, want Identity) (string, error) {
	current, err := s.FS.Locate(want)
	if !errors.Is(err, ErrUnsupported) {
		return current, err
	}
	got, checkErr := s.FS.Identify(path)
	if checkErr != nil && !errors.Is(checkErr, ErrNotFound) {
		return "", checkErr
	}
	if checkErr == nil && got == want {
		return s.FS.RealPath(path)
	}
	return "", err
}

// LocateKnownHardlinks returns every verified canonical path of a multiply
// linked regular file for read-only containment checks against another target.
// Backends without volume-wide link enumeration return ErrUnsupported so
// callers stay fail-closed unless a stronger check covers the target tree.
func (s *Service) LocateKnownHardlinks(path string, want Identity) ([]string, error) {
	locator, ok := s.FS.(corefs.HardlinkLocator)
	if !ok {
		return nil, ErrUnsupported
	}
	paths, err := locator.LocateHardlinks(want)
	if err != nil {
		return nil, err
	}
	if len(paths) < 2 {
		return nil, fmt.Errorf("expected multiple hard links for %s: %w", path, ErrUnsafe)
	}
	return paths, nil
}

// isOutsideHardlinkPOSIX checks whether a POSIX entry that failed LocateKnown
// with ErrUnsafe is a verified multiply linked regular file whose recorded
// path sits outside targetReal (when non-empty).
func (s *Service) isOutsideHardlinkPOSIX(path string, want Identity, targetReal string) bool {
	if runtime.GOOS == "windows" {
		return false
	}
	inspector, ok := s.FS.(interface {
		InspectHardlinks(string) (Identity, iofs.FileMode, uint32, error)
	})
	if !ok {
		return false
	}
	got, mode, links, err := inspector.InspectHardlinks(path)
	if err != nil || got != want || mode.IsDir() || mode&(iofs.ModeSymlink|iofs.ModeIrregular) != 0 || links <= 1 {
		return false
	}
	if targetReal == "" {
		return true
	}
	real, err := s.FS.RealPath(path)
	return err == nil && !samePath(real, targetReal) && !isInside(real, targetReal)
}

func overlapsPath(a, b string) bool {
	return samePath(a, b) || isInside(a, b) || isInside(b, a)
}
