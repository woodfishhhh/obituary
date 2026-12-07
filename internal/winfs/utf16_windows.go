package winfs

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"unicode/utf16"
	"unsafe"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"golang.org/x/sys/windows"
)

const strictDirBufWords = 1024 // 8192 bytes, 8-byte aligned for FILE_FULL_DIR_INFO.

// fileFullDirInfo mirrors Win32 FILE_FULL_DIR_INFO.
// golang.org/x/sys/windows exposes GetFileInformationByHandleEx and
// FileFullDirectoryInfo/FileFullDirectoryRestartInfo, but not this struct.
type fileFullDirInfo struct {
	NextEntryOffset uint32
	FileIndex       uint32
	CreationTime    windows.Filetime
	LastAccessTime  windows.Filetime
	LastWriteTime   windows.Filetime
	ChangeTime      windows.Filetime
	EndOfFile       uint64
	AllocationSize  uint64
	FileAttributes  uint32
	FileNameLength  uint32
	EaSize          uint32
	FileName        [1]uint16
}

const fileFullDirNameOffset = int(unsafe.Offsetof(fileFullDirInfo{}.FileName))

// decodeUTF16Strict decodes raw NTFS UTF-16 code units into UTF-8 while
// rejecting embedded NULs and unpaired UTF-16 surrogates (0xD800..0xDFFF).
// Standard syscall.UTF16ToString maps unpaired surrogates to U+FFFD, making
// them indistinguishable from valid literal U+FFFD (0xFFFD) NTFS characters.
func decodeUTF16Strict(units []uint16) (string, error) {
	for i := 0; i < len(units); i++ {
		u := units[i]
		if u == 0 {
			return "", fmt.Errorf("filename contains embedded NUL: %w", corefs.ErrUnsafe)
		}
		if u >= 0xD800 && u <= 0xDBFF {
			if i+1 >= len(units) || units[i+1] < 0xDC00 || units[i+1] > 0xDFFF {
				return "", fmt.Errorf("filename contains unpaired UTF-16 surrogate: %w", corefs.ErrUnsafe)
			}
			i++
			continue
		}
		if u >= 0xDC00 && u <= 0xDFFF {
			return "", fmt.Errorf("filename contains unpaired UTF-16 surrogate: %w", corefs.ErrUnsafe)
		}
	}
	return string(utf16.Decode(units)), nil
}

// decodeUTF16ZStrict decodes a NUL-terminated UTF-16 buffer with surrogate checks.
func decodeUTF16ZStrict(buf []uint16) (string, error) {
	if i := slices.Index(buf, 0); i >= 0 {
		buf = buf[:i]
	}
	return decodeUTF16Strict(buf)
}

func isDotEntry(units []uint16) bool {
	return len(units) == 1 && units[0] == '.' || len(units) == 2 && units[0] == '.' && units[1] == '.'
}

type strictDirEntry struct {
	dir   string
	name  string
	attrs uint32
}

func (e strictDirEntry) Name() string { return e.name }
func (e strictDirEntry) IsDir() bool  { return e.Type().IsDir() }
func (e strictDirEntry) Type() fs.FileMode {
	if e.attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fs.ModeSymlink
	}
	if e.attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		return fs.ModeDir
	}
	return 0
}
func (e strictDirEntry) Info() (fs.FileInfo, error) {
	return os.Lstat(longPath(filepath.Join(e.dir, e.name)))
}

// strictDirEnumerator enumerates an already-opened Windows directory handle via
// GetFileInformationByHandleEx(FileFullDirectoryInfo) so every entry's raw
// UTF-16 name is checked for unpaired surrogates before decoding to UTF-8.
type strictDirEnumerator struct {
	buf     []uint64
	offset  int
	started bool
	done    bool
	err     error
}

func (e *strictDirEnumerator) rawBuffer() []byte {
	if e.buf == nil {
		e.buf = make([]uint64, strictDirBufWords)
	}
	return unsafe.Slice((*byte)(unsafe.Pointer(&e.buf[0])), len(e.buf)*8)
}

func (e *strictDirEnumerator) refill(f *os.File) error {
	raw := e.rawBuffer()
	class := uint32(windows.FileFullDirectoryInfo)
	if !e.started {
		class = windows.FileFullDirectoryRestartInfo
	}
	err := windows.GetFileInformationByHandleEx(windows.Handle(f.Fd()), class, &raw[0], uint32(len(raw)))
	runtime.KeepAlive(f)
	if err != nil {
		if errors.Is(err, windows.ERROR_NO_MORE_FILES) || !e.started && errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			e.done = true
			return io.EOF
		}
		return err
	}
	e.started = true
	return nil
}

func (e *strictDirEnumerator) nextEntry(raw []byte, dir string) (entry strictDirEntry, skip, last bool, err error) {
	if e.offset+fileFullDirNameOffset > len(raw) {
		return strictDirEntry{}, false, true, windows.ERROR_INVALID_DATA
	}
	info := (*fileFullDirInfo)(unsafe.Pointer(&raw[e.offset]))
	if info.FileNameLength == 0 || info.FileNameLength%2 != 0 || e.offset+fileFullDirNameOffset+int(info.FileNameLength) > len(raw) {
		return strictDirEntry{}, false, true, windows.ERROR_INVALID_DATA
	}
	units := unsafe.Slice(&info.FileName[0], int(info.FileNameLength/2))
	next := info.NextEntryOffset
	if next == 0 {
		e.offset = 0
		last = true
	} else {
		if next < uint32(fileFullDirNameOffset) || next%8 != 0 || e.offset+int(next) > len(raw) {
			return strictDirEntry{}, false, true, windows.ERROR_INVALID_DATA
		}
		e.offset += int(next)
	}
	if isDotEntry(units) {
		return strictDirEntry{}, true, last, nil
	}
	name, err := decodeUTF16Strict(units)
	if err != nil {
		return strictDirEntry{}, false, true, err
	}
	return strictDirEntry{dir: dir, name: name, attrs: info.FileAttributes}, false, last, nil
}

func (e *strictDirEnumerator) read(f *os.File, dir string, n int) ([]strictDirEntry, error) {
	if e.err != nil {
		return nil, e.err
	}
	wantAll := n <= 0
	if e.done {
		if wantAll {
			return nil, nil
		}
		return nil, io.EOF
	}
	var out []strictDirEntry
	for wantAll || len(out) < n {
		if e.offset == 0 {
			if err := e.refill(f); err != nil {
				if errors.Is(err, io.EOF) {
					break
				}
				e.err = err
				return nil, err
			}
		}
		raw := e.rawBuffer()
		for wantAll || len(out) < n {
			entry, skip, last, err := e.nextEntry(raw, dir)
			if err != nil {
				e.err = err
				return nil, err
			}
			if !skip {
				out = append(out, entry)
			}
			if last {
				break
			}
		}
	}
	if !wantAll && len(out) == 0 {
		return nil, io.EOF
	}
	return out, nil
}

type strictDirFile struct {
	*os.File
	path string
	enum strictDirEnumerator
}

func (d *strictDirFile) ReadDir(n int) ([]fs.DirEntry, error) {
	entries, err := d.enum.read(d.File, d.path, n)
	if err != nil {
		return nil, err
	}
	out := make([]fs.DirEntry, len(entries))
	for i := range entries {
		out[i] = entries[i]
	}
	return out, nil
}
