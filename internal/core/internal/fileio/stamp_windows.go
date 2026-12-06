package fileio

import (
	"errors"
	"io"
	"os"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"
)

var fileInfoByNameProc = sync.OnceValue(func() *windows.LazyProc {
	p := windows.NewLazySystemDLL("api-ms-win-core-file-l2-1-4.dll").NewProc("GetFileInformationByName")
	if p.Find() != nil {
		return nil
	}
	return p
})

// FILE_STAT_BASIC_INFORMATION layout for GetFileInformationByName (class 3).
type fileStatBasicInfo struct {
	FileID                int64
	CreationTime          int64
	LastAccessTime        int64
	LastWriteTime         int64
	ChangeTime            int64
	AllocationSize        int64
	EndOfFile             int64
	FileAttributes        uint32
	ReparseTag            uint32
	NumberOfLinks         uint32
	DeviceType            uint32
	DeviceCharacteristics uint32
	Reserved              uint32
	VolumeSerialNumber    uint64
	FileID128             [16]byte
}

// Win32 FILE_BASIC_INFO / FILE_STANDARD_INFO / FILE_ID_INFO layouts for
// GetFileInformationByHandleEx so handle and by-name stamps match identically.
type winFileBasicInfo struct {
	CreationTime   int64
	LastAccessTime int64
	LastWriteTime  int64
	ChangeTime     int64
	FileAttributes uint32
	_              uint32
}

type winFileStandardInfo struct {
	AllocationSize int64
	EndOfFile      int64
	NumberOfLinks  uint32
	DeletePending  byte
	Directory      byte
	_              [2]byte
}

type winFileIDInfo struct {
	VolumeSerialNumber uint64
	FileID             [16]byte
}

func statStamp(path string) (FileStamp, error) {
	if stamp, ok, err := statStampByName(path); ok || err != nil {
		return stamp, err
	}
	h, err := openSharedHandle(path)
	if err != nil {
		return FileStamp{}, err
	}
	defer windows.CloseHandle(h)
	return handleStamp(h), nil
}

func statStampByName(path string) (FileStamp, bool, error) {
	p := fileInfoByNameProc()
	if p == nil {
		return FileStamp{}, false, nil
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return FileStamp{}, false, err
	}
	var info fileStatBasicInfo
	r, _, err := p.Call(uintptr(unsafe.Pointer(name)), 3, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if r == 0 {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) {
			return FileStamp{}, true, &os.PathError{Op: "stat", Path: path, Err: err}
		}
		return FileStamp{}, false, nil
	}
	// FILE_DEVICE_DISK=7; FILE_REMOTE_DEVICE=0x10. Reparse points fall back to
	// handle queries so both paths follow the same target object.
	if info.DeviceType != 7 || info.DeviceCharacteristics&0x10 != 0 || info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || info.FileID128 == ([16]byte{}) {
		return FileStamp{}, false, nil
	}
	return FileStamp{
		Valid:      true,
		Size:       info.EndOfFile,
		ModTick:    info.LastWriteTime,
		ChangeTick: info.ChangeTime,
		Volume:     info.VolumeSerialNumber,
		ID:         info.FileID128,
	}, true, nil
}

func handleStamp(h windows.Handle) FileStamp {
	var basic winFileBasicInfo
	if err := windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic))); err != nil {
		return FileStamp{}
	}
	var std winFileStandardInfo
	if err := windows.GetFileInformationByHandleEx(h, windows.FileStandardInfo, (*byte)(unsafe.Pointer(&std)), uint32(unsafe.Sizeof(std))); err != nil {
		return FileStamp{}
	}
	var id winFileIDInfo
	if err := windows.GetFileInformationByHandleEx(h, windows.FileIdInfo, (*byte)(unsafe.Pointer(&id)), uint32(unsafe.Sizeof(id))); err != nil || id.FileID == ([16]byte{}) {
		return FileStamp{}
	}
	return FileStamp{
		Valid:      true,
		Size:       std.EndOfFile,
		ModTick:    basic.LastWriteTime,
		ChangeTick: basic.ChangeTime,
		Volume:     id.VolumeSerialNumber,
		ID:         id.FileID,
	}
}

func readSharedWithStamp(path string) ([]byte, FileStamp, error) {
	h, err := openSharedHandle(path)
	if err != nil {
		return nil, FileStamp{}, err
	}
	f := os.NewFile(uintptr(h), path)
	defer f.Close()
	stamp := handleStamp(h)
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, FileStamp{}, err
	}
	return data, stamp, nil
}
