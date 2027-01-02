//go:build darwin

package gui

import (
	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/update"
)

func defaultBundleLocation(exe string) (string, string) {
	return update.AppBundleEphemeralLocation(exe)
}

func defaultLoginItemDisabled(home string) (bool, string) {
	return app.DarwinLoginItemDisabled(home)
}
