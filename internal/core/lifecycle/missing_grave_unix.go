//go:build !windows

package lifecycle

import (
	"errors"
	"os"

	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
)

func isMissingPathError(err error) bool {
	return errors.Is(err, os.ErrNotExist) || errors.Is(err, corefs.ErrNotFound)
}
