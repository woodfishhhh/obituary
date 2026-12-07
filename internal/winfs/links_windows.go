package winfs

import (
	"encoding/hex"
	"errors"
	"fmt"
	iofs "io/fs"
	"path/filepath"
	"strings"
	"unsafe"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"golang.org/x/sys/windows"
)

var (
	findFirstFileName = kernel32.NewProc("FindFirstFileNameW")
	findNextFileName  = kernel32.NewProc("FindNextFileNameW")
)

var _ corefs.HardlinkInspector = FS{}

func (FS) HardlinkNames(path string) ([]string, error) { return HardlinkNames(path) }

// InspectHardlinks reads the literal object's identity, mode and link count
// without rejecting multiply linked regular files.
func (FS) InspectHardlinks(path string) (corefs.Identity, iofs.FileMode, uint32, error) {
	h, err := open(longPath(path))
	if err != nil {
		return corefs.Identity{}, 0, 0, mapNotFound(err)
	}
	defer windows.CloseHandle(h)
	return inspectHandleAllowHardlinks(h, volumeRoot(path))
}

func inspectHandleAllowHardlinks(h windows.Handle, volume string) (corefs.Identity, iofs.FileMode, uint32, error) {
	var basic windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &basic); err != nil {
		return corefs.Identity{}, 0, 0, err
	}
	mode, err := handleMode(h, basic.FileAttributes)
	if err != nil {
		return corefs.Identity{}, 0, 0, err
	}
	if basic.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 && mode&iofs.ModeSymlink == 0 {
		mode |= iofs.ModeIrregular
	}
	info, err := queryID(h)
	if err != nil {
		return corefs.Identity{}, 0, 0, err
	}
	id := (corefs.Identity{Volume: volume, Serial: info.VolumeSerialNumber, FileID: hex.EncodeToString(info.FileID[:])}).Normalized()
	return id, mode, basic.NumberOfLinks, nil
}

// HardlinkNames enumerates every name on the file's volume. It accepts a fully
// resolved path so a junction cannot substitute a different volume root.
// https://learn.microsoft.com/windows/win32/api/fileapi/nf-fileapi-findfirstfilenamew
func HardlinkNames(path string) ([]string, error) {
	p, err := windows.UTF16PtrFromString(longPath(path))
	if err != nil {
		return nil, err
	}
	volume := make([]uint16, 32768)
	if err := windows.GetVolumePathName(p, &volume[0], uint32(len(volume))); err != nil {
		return nil, err
	}
	volName, err := decodeUTF16ZStrict(volume)
	if err != nil {
		return nil, fmt.Errorf("volume path for %q: %w", path, err)
	}
	root := trimLongPrefix(volName)
	buf := make([]uint16, windows.MAX_PATH)
	var handle windows.Handle
	for {
		n := uint32(len(buf))
		r, _, err := findFirstFileName.Call(uintptr(unsafe.Pointer(p)), 0, uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0])))
		handle = windows.Handle(r)
		if handle != windows.InvalidHandle {
			break
		}
		if errors.Is(err, windows.ERROR_NOT_SUPPORTED) {
			// Some SMB shares reject FindFirstFileNameW. A handle-reported
			// link count of exactly one proves this is the complete name set;
			// multiple/unknown links still fail closed, including npm installs.
			h, openErr := openFollowing(path)
			if openErr != nil {
				return nil, openErr
			}
			var info windows.ByHandleFileInformation
			infoErr := windows.GetFileInformationByHandle(h, &info)
			windows.CloseHandle(h)
			if infoErr == nil && info.NumberOfLinks == 1 {
				return []string{path}, nil
			}
		}
		if !errors.Is(err, windows.ERROR_MORE_DATA) {
			return nil, fmt.Errorf("enumerate hard-link names for %q: %w", path, err)
		}
		buf = make([]uint16, n)
	}
	defer windows.FindClose(handle)
	return collectHardlinkNames(path, root, handle, buf)
}

func collectHardlinkNames(path, root string, handle windows.Handle, buf []uint16) ([]string, error) {
	var names []string
	for {
		rel, err := decodeUTF16ZStrict(buf)
		if err != nil {
			return nil, fmt.Errorf("hard-link name for %q: %w", path, err)
		}
		names = append(names, filepath.Join(root, strings.TrimLeft(rel, `\`)))
		for {
			n := uint32(len(buf))
			r, _, err := findNextFileName.Call(uintptr(handle), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&buf[0])))
			if r != 0 {
				break
			}
			if errors.Is(err, windows.ERROR_HANDLE_EOF) {
				return names, nil
			}
			if !errors.Is(err, windows.ERROR_MORE_DATA) {
				return nil, fmt.Errorf("enumerate remaining hard-link names for %q: %w", path, err)
			}
			buf = make([]uint16, n)
		}
	}
}
