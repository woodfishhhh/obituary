//go:build linux || darwin

package fileio

import (
	"encoding/binary"
	"io"
	"os"
	"syscall"
)

func statStamp(path string) (FileStamp, error) {
	info, err := os.Stat(path)
	if err != nil {
		return FileStamp{}, err
	}
	return stampFromFileInfo(info), nil
}

func readSharedWithStamp(path string) ([]byte, FileStamp, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, FileStamp{}, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, FileStamp{}, err
	}
	data, err := io.ReadAll(f)
	if err != nil {
		return nil, FileStamp{}, err
	}
	return data, stampFromFileInfo(info), nil
}

func stampFromFileInfo(info os.FileInfo) FileStamp {
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok || st.Ino == 0 {
		return FileStamp{}
	}
	var id [16]byte
	binary.LittleEndian.PutUint64(id[:8], uint64(st.Ino))
	return FileStamp{
		Valid:      true,
		Size:       info.Size(),
		ModTick:    info.ModTime().UnixNano(),
		ChangeTick: statChangeNano(st),
		Volume:     uint64(st.Dev),
		ID:         id,
	}
}
