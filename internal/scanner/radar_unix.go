//go:build !windows

package scanner

import (
	"os"

	"golang.org/x/sys/unix"
)

// isLinkOrReparse rejects symlinks, sockets, pipes, devices, and irregular entries.
func isLinkOrReparse(info os.FileInfo) bool {
	return info.Mode()&(os.ModeSymlink|os.ModeIrregular|os.ModeSocket|os.ModeNamedPipe|os.ModeDevice) != 0
}

// isFileBusy checks read-only openability without following symlinks or
// blocking on pipes, and rejects files holding an active exclusive flock.
func isFileBusy(path string) bool {
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOFOLLOW, 0)
	if err != nil {
		return true
	}
	defer func() { _ = unix.Close(fd) }()
	if err := unix.Flock(fd, unix.LOCK_SH|unix.LOCK_NB); err != nil {
		return true
	}
	_ = unix.Flock(fd, unix.LOCK_UN)
	return false
}
