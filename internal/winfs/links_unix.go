//go:build linux || darwin

package winfs

import (
	"errors"
	iofs "io/fs"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"golang.org/x/sys/unix"
)

// InspectHardlinks reads the literal object's identity, mode and link count
// without rejecting multiply linked regular files.
func (fs FS) InspectHardlinks(path string) (corefs.Identity, iofs.FileMode, uint32, error) {
	if fs.pins != nil {
		id, err := fs.identifyPinned(path)
		if err != nil {
			return corefs.Identity{}, 0, 0, err
		}
		return id, 0, 1, nil
	}
	st, err := fs.statAt(unix.AT_FDCWD, path)
	if err != nil {
		return corefs.Identity{}, 0, 0, mapNotFound(err)
	}
	id, err := identity(&st, path)
	if err != nil {
		return corefs.Identity{}, 0, 0, err
	}
	var mode iofs.FileMode
	switch st.Mode & unix.S_IFMT {
	case unix.S_IFDIR:
		mode = iofs.ModeDir
	case unix.S_IFLNK:
		mode = iofs.ModeSymlink
	case unix.S_IFREG:
		mode = 0
	default:
		mode = iofs.ModeIrregular
	}
	if uint64(st.Nlink) > uint64(^uint32(0)) {
		return corefs.Identity{}, 0, 0, errors.New("link count overflows uint32")
	}
	return id, mode, uint32(st.Nlink), nil
}
