//go:build darwin

package pathutil

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"unsafe"

	"golang.org/x/sys/unix"
)

const (
	attrVolInfo    = 0x80000000
	attrVolUUID    = 0x00040000
	fsoptNofollow  = 0x00000001
	dataVolumePath = "/System/Volumes/Data"
)

// VolumeSerial derives a reboot-stable volume serial from APFS/HFS+
// ATTR_VOL_UUID instead of the volatile st_dev assigned on mount.
// Upper 32 bits are forced non-zero so persistent serials never collide with
// legacy macOS 32-bit dev_t values. Returns ok=false when the filesystem does
// not expose ATTR_VOL_UUID (e.g. devfs).
func VolumeSerial(path string) (uint64, bool, error) {
	if mount, ok, err := mountOnNamePath(path); err == nil && ok && mount == "/" {
		if serial, ok, err := dataVolumeSerialForRootPath(path); err != nil || ok {
			return serial, ok, err
		}
	}
	return volumeUUIDSerialPath(path)
}

func VolumeSerialFD(fd int) (uint64, bool, error) {
	if mount, ok, err := mountOnNameFD(fd); err == nil && ok && mount == "/" {
		if serial, ok, err := dataVolumeSerialForRootFD(fd); err != nil || ok {
			return serial, ok, err
		}
	}
	return volumeUUIDSerialFD(fd)
}

func VolumeSerialAt(fd int, name string) (uint64, bool, error) {
	if name == "" {
		return VolumeSerialFD(fd)
	}
	attrs := unix.Attrlist{
		Bitmapcount: unix.ATTR_BIT_MAP_COUNT,
		Commonattr:  unix.ATTR_CMN_RETURNED_ATTRS,
		Volattr:     attrVolInfo | attrVolUUID,
	}
	var buf [40]byte
	namePtr, err := unix.BytePtrFromString(name)
	if err != nil {
		return 0, false, err
	}
	_, _, errno := unix.Syscall6(
		unix.SYS_GETATTRLISTAT,
		uintptr(fd),
		uintptr(unsafe.Pointer(namePtr)),
		uintptr(unsafe.Pointer(&attrs)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		fsoptNofollow,
	)
	if errno != 0 {
		return mapAttrlistErrno(errno)
	}
	serial, ok := parseVolumeUUIDSerial(buf[:])
	if !ok {
		return 0, false, nil
	}
	var st unix.Stat_t
	if err := unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW); err == nil {
		if rootSerial, rootOK, rootErr := dataVolumeSerialIfRootDev(uint64(st.Dev)); rootErr == nil && rootOK {
			return rootSerial, true, nil
		}
	}
	return serial, true, nil
}

func volumeUUIDSerialPath(path string) (uint64, bool, error) {
	attrs := unix.Attrlist{
		Bitmapcount: unix.ATTR_BIT_MAP_COUNT,
		Commonattr:  unix.ATTR_CMN_RETURNED_ATTRS,
		Volattr:     attrVolInfo | attrVolUUID,
	}
	var buf [40]byte
	ptr, err := unix.BytePtrFromString(path)
	if err != nil {
		return 0, false, err
	}
	_, _, errno := unix.Syscall6(
		unix.SYS_GETATTRLIST,
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&attrs)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		fsoptNofollow,
		0,
	)
	if errno != 0 {
		return mapAttrlistErrno(errno)
	}
	serial, ok := parseVolumeUUIDSerial(buf[:])
	return serial, ok, nil
}

func volumeUUIDSerialFD(fd int) (uint64, bool, error) {
	attrs := unix.Attrlist{
		Bitmapcount: unix.ATTR_BIT_MAP_COUNT,
		Commonattr:  unix.ATTR_CMN_RETURNED_ATTRS,
		Volattr:     attrVolInfo | attrVolUUID,
	}
	var buf [40]byte
	_, _, errno := unix.Syscall6(
		unix.SYS_FGETATTRLIST,
		uintptr(fd),
		uintptr(unsafe.Pointer(&attrs)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		0,
		0,
	)
	if errno != 0 {
		return mapAttrlistErrno(errno)
	}
	serial, ok := parseVolumeUUIDSerial(buf[:])
	return serial, ok, nil
}

func mapAttrlistErrno(errno unix.Errno) (uint64, bool, error) {
	if errors.Is(errno, unix.EINVAL) || errors.Is(errno, unix.ENOTSUP) || errors.Is(errno, unix.EOPNOTSUPP) {
		return 0, false, nil
	}
	return 0, false, errno
}

func parseVolumeUUIDSerial(buf []byte) (uint64, bool) {
	if len(buf) < 40 {
		return 0, false
	}
	length := binary.LittleEndian.Uint32(buf[0:4])
	returnedVol := binary.LittleEndian.Uint32(buf[8:12])
	if length < 40 || returnedVol&attrVolUUID == 0 {
		return 0, false
	}
	raw := buf[24:40]
	var zero [16]byte
	if bytes.Equal(raw, zero[:]) {
		return 0, false
	}
	sum := sha256.Sum256(raw)
	serial := binary.BigEndian.Uint64(sum[:8])
	if serial>>32 == 0 {
		serial |= 1 << 63
	}
	return serial, true
}

func mountOnNamePath(path string) (string, bool, error) {
	var sf unix.Statfs_t
	if err := unix.Statfs(path, &sf); err != nil {
		return "", false, err
	}
	return cString(sf.Mntonname[:]), true, nil
}

func mountOnNameFD(fd int) (string, bool, error) {
	var sf unix.Statfs_t
	if err := unix.Fstatfs(fd, &sf); err != nil {
		return "", false, err
	}
	return cString(sf.Mntonname[:]), true, nil
}

// On macOS firmlinked root layouts, "/" is a sealed system snapshot whose UUID
// changes on OS updates while sharing st_dev with /System/Volumes/Data. Use the
// persistent Data volume UUID whenever their st_dev matches.
func dataVolumeSerialForRootPath(path string) (uint64, bool, error) {
	var st unix.Stat_t
	if err := unix.Lstat(path, &st); err != nil {
		return 0, false, err
	}
	return dataVolumeSerialIfRootDev(uint64(st.Dev))
}

func dataVolumeSerialForRootFD(fd int) (uint64, bool, error) {
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return 0, false, err
	}
	return dataVolumeSerialIfRootDev(uint64(st.Dev))
}

func dataVolumeSerialIfRootDev(dev uint64) (uint64, bool, error) {
	var dataSt unix.Stat_t
	if err := unix.Stat(dataVolumePath, &dataSt); err != nil || uint64(dataSt.Dev) != dev {
		return 0, false, nil
	}
	return volumeUUIDSerialPath(dataVolumePath)
}

func cString(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}
