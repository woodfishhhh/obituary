//go:build windows

package explorer

import (
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/windows"
)

func isPermissionError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, os.ErrPermission) ||
		errors.Is(err, windows.ERROR_ACCESS_DENIED) ||
		errors.Is(err, windows.ERROR_INVALID_OWNER) ||
		errors.Is(err, windows.ERROR_PRIVILEGE_NOT_HELD) ||
		errors.Is(err, windows.ERROR_NOT_ALL_ASSIGNED) {
		return true
	}
	return isPermissionErrorText(err.Error())
}

func isPermissionErrorText(msg string) bool {
	lower := strings.ToLower(msg)
	for _, needle := range []string{
		"access is denied",
		"permission denied",
		"may not be assigned as the owner",
		"security id",
		"拒绝访问",
		"所有者",
		"权限不足",
	} {
		if strings.Contains(lower, needle) {
			return true
		}
	}
	return false
}
