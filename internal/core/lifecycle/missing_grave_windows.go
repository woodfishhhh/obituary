//go:build windows

package lifecycle

import (
	"errors"
	"os"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"golang.org/x/sys/windows"
)

func isMissingPathError(err error) bool {
	return errors.Is(err, os.ErrNotExist) ||
		errors.Is(err, corefs.ErrNotFound) ||
		errors.Is(err, windows.ERROR_FILE_NOT_FOUND) ||
		errors.Is(err, windows.ERROR_PATH_NOT_FOUND) ||
		errors.Is(err, windows.ERROR_INVALID_DRIVE) ||
		errors.Is(err, windows.ERROR_DEV_NOT_EXIST)
}
