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
var _ corefs.HardlinkLocator = FS{}

func (FS) HardlinkNames(path string) ([]string, error) { return HardlinkNames(path) }

// LocateHardlinks opens a multiply linked regular file by its file ID and
// returns every verified canonical path on the volume. Single-linked files,
// directories, reparse points, incomplete enumerations, or concurrent link
// changes fail closed.
func (FS) LocateHardlinks(id corefs.Identity) ([]string, error) {
	id = id.Normalized()
	h, err := openByFileID(id)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(h)
	got, mode, links, err := inspectHandleAllowHardlinks(h, id.Volume)
	if err != nil {
		return nil, err
	}
	if got != id {
		return nil, fmt.Errorf("file identity mismatch while locating hard links: %w", corefs.ErrUnsafe)
	}
	if mode.IsDir() || mode&(iofs.ModeSymlink|iofs.ModeIrregular) != 0 || links <= 1 {
		return nil, fmt.Errorf("expected multiply linked regular file, got links=%d: %w", links, corefs.ErrUnsafe)
	}
	return verifiedHandleHardlinkPaths(h, id, mode, links)
}

func openByFileID(id corefs.Identity) (windows.Handle, error) {
	raw, err := hex.DecodeString(id.FileID)
	if err != nil || len(raw) != 16 {
		return 0, fmt.Errorf("bad file ID %q", id.FileID)
	}
	root, err := open(id.Volume)
	if err != nil {
		return 0, fmt.Errorf("volume %s is not available: %w", id.Volume, err)
	}
	defer windows.CloseHandle(root)
	if info, err := queryID(root); err != nil || info.VolumeSerialNumber != id.Serial {
		return 0, fmt.Errorf("volume %s is not the one the item was on", id.Volume)
	}
	desc := fileIDDescriptor{Size: uint32(unsafe.Sizeof(fileIDDescriptor{})), Type: extendedFileIDType}
	copy(desc.FileID[:], raw)
	r, _, callErr := procOpenFileByID.Call(uintptr(root), uintptr(unsafe.Pointer(&desc)),
		windows.FILE_READ_ATTRIBUTES, shareAll, 0, openFlags)
	h := windows.Handle(r)
	if h == windows.InvalidHandle {
		return 0, mapNotFound(callErr)
	}
	return h, nil
}

func verifiedHandleHardlinkPaths(h windows.Handle, id corefs.Identity, mode iofs.FileMode, links uint32) ([]string, error) {
	resolved, err := checkedFinalPath(h, open)
	if err != nil {
		return nil, fmt.Errorf("resolve hard-linked object (%w): %w", err, corefs.ErrUnsafe)
	}
	names, err := enumerateHardlinkNames(resolved)
	if err != nil {
		return nil, fmt.Errorf("cannot verify hard links (%w): %w", err, corefs.ErrUnsafe)
	}
	if uint32(len(names)) < links {
		return nil, fmt.Errorf("incomplete hard-link list (%d < %d): %w", len(names), links, corefs.ErrUnsafe)
	}
	seen := make(map[string]bool, len(names))
	paths := make([]string, 0, len(names))
	for _, name := range names {
		canon, err := Canonical(longPath(name))
		if err != nil {
			return nil, fmt.Errorf("cannot resolve hard link %q: %w", name, corefs.ErrUnsafe)
		}
		if err := verifyLinkIdentity(canon, id); err != nil {
			return nil, err
		}
		if !seen[canon] {
			seen[canon] = true
			paths = append(paths, canon)
		}
	}
	gotAfter, modeAfter, linksAfter, err := inspectHandleAllowHardlinks(h, id.Volume)
	if err != nil || gotAfter != id || modeAfter != mode || linksAfter != links || uint32(len(paths)) != linksAfter {
		return nil, fmt.Errorf("hard-link set changed while locating: %w", corefs.ErrUnsafe)
	}
	return paths, nil
}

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
