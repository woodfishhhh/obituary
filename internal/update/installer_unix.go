//go:build !windows

package update

import (
	"fmt"
	"os"
)

func rejectReparseDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return fmt.Errorf("refusing non-directory or symlink path %s", path)
	}
	return nil
}

func rejectReparseFile(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return fmt.Errorf("refusing non-regular installer file %s", path)
	}
	return nil
}
