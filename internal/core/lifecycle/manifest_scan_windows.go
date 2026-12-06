//go:build windows

package lifecycle

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"golang.org/x/sys/windows"
)

func readJSONManifestNames(root string) ([]string, error) {
	if len(root) >= 240 {
		return readJSONManifestNamesFallback(root)
	}
	pattern, err := windows.UTF16PtrFromString(filepath.Join(root, "*.json"))
	if err != nil {
		return readJSONManifestNamesFallback(root)
	}
	var data windows.Win32finddata
	h, err := windows.FindFirstFile(pattern, &data)
	if err != nil {
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			if dirErr := verifyReadableDir(root); dirErr != nil {
				return nil, dirErr
			}
			return nil, nil
		}
		return readJSONManifestNamesFallback(root)
	}
	defer windows.FindClose(h)
	var names []string
	for {
		name := windows.UTF16ToString(data.FileName[:])
		if strings.EqualFold(filepath.Ext(name), ".json") {
			names = append(names, name)
		}
		if err := windows.FindNextFile(h, &data); err != nil {
			if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
				break
			}
			return nil, err
		}
	}
	slices.Sort(names)
	return names, nil
}

func verifyReadableDir(root string) error {
	f, err := os.Open(root)
	if err != nil {
		return err
	}
	info, statErr := f.Stat()
	closeErr := f.Close()
	if statErr != nil {
		return statErr
	}
	if !info.IsDir() {
		return os.ErrInvalid
	}
	return closeErr
}

func readJSONManifestNamesFallback(root string) ([]string, error) {
	f, err := os.Open(root)
	if err != nil {
		return nil, err
	}
	all, err := f.Readdirnames(-1)
	closeErr := f.Close()
	if err != nil {
		return nil, err
	}
	if closeErr != nil {
		return nil, closeErr
	}
	var names []string
	for _, name := range all {
		if strings.EqualFold(filepath.Ext(name), ".json") {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names, nil
}

func graveFileMissing(path string) bool {
	if len(path) >= 240 {
		_, err := os.Lstat(path)
		return errors.Is(err, os.ErrNotExist)
	}
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		_, err = os.Lstat(path)
		return errors.Is(err, os.ErrNotExist)
	}
	_, err = windows.GetFileAttributes(p)
	return errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND)
}
