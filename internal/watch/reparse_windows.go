//go:build windows

package watch

import (
	"os"
	"syscall"
)

// isLinkOrReparse rejects symlinks, NTFS junctions, volume mount points, and
// other Windows reparse points (such as cloud placeholders).
func isLinkOrReparse(info os.FileInfo) bool {
	if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return true
	}
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		return data.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
	}
	return false
}
