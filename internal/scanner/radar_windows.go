//go:build windows

package scanner

import (
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

// isLinkOrReparse rejects symlinks, NTFS junctions, mount points, and cloud
// placeholder reparse points without following them.
func isLinkOrReparse(info os.FileInfo) bool {
	if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return true
	}
	if data, ok := info.Sys().(*syscall.Win32FileAttributeData); ok && data != nil {
		return data.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0
	}
	return false
}

// isFileBusy performs a non-destructive read-only exclusivity probe: requesting
// GENERIC_READ with shareMode 0 fails with sharing/access error whenever any
// other process currently holds a read or write handle to the file.
func isFileBusy(path string) bool {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return true
	}
	handle, err := windows.CreateFile(
		ptr,
		windows.GENERIC_READ,
		0,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT,
		0,
	)
	if err != nil {
		return true
	}
	_ = windows.CloseHandle(handle)
	return false
}
