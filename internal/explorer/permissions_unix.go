//go:build !windows

package explorer

import (
	"errors"
	"os"
	"strings"
)

func isPermissionError(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, os.ErrPermission) || isPermissionErrorText(err.Error())
}

func isPermissionErrorText(msg string) bool {
	lower := strings.ToLower(msg)
	return strings.Contains(lower, "permission denied") || strings.Contains(lower, "operation not permitted")
}
