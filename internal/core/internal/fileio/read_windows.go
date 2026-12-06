package fileio

import (
	"errors"
	"io"
	"os"
	"time"

	"golang.org/x/sys/windows"
)

// Diagnostic readers must share deletion so an atomic replacement can finish
// while this snapshot is read.
func openSharedHandle(path string) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return 0, err
	}
	for attempt := 0; ; attempt++ {
		h, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
		if err == nil {
			return h, nil
		}
		transient := errors.Is(err, windows.ERROR_SHARING_VIOLATION) || errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_FILE_NOT_FOUND)
		if !transient || attempt == 4 {
			return 0, &os.PathError{Op: "open", Path: path, Err: err}
		}
		time.Sleep(time.Duration(attempt+1) * time.Millisecond)
	}
}

func readShared(path string) ([]byte, error) {
	h, err := openSharedHandle(path)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(h), path)
	defer f.Close()
	return io.ReadAll(f)
}
