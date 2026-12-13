//go:build linux || darwin

package watch

import "os"

// isLinkOrReparse rejects symlinks, sockets, pipes, devices, and irregular entries.
func isLinkOrReparse(info os.FileInfo) bool {
	return info.Mode()&(os.ModeSymlink|os.ModeIrregular|os.ModeSocket|os.ModeNamedPipe|os.ModeDevice) != 0
}
