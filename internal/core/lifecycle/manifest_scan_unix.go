//go:build !windows

package lifecycle

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

func readJSONManifestNames(root string) ([]string, error) {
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
	_, err := os.Lstat(path)
	return errors.Is(err, os.ErrNotExist)
}
