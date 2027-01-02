//go:build !windows

package gui

import "runtime"

func platformCapabilities() Capabilities {
	return Capabilities{Platform: runtime.GOOS, Recycle: runtime.GOOS == "linux" || runtime.GOOS == "darwin", ContextMenu: true}
}
