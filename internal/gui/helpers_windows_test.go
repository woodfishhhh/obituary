//go:build windows

package gui

import (
	"testing"

	"github.com/woodfishhhh/obituary/internal/contextmenu"
)

func isolateMenuPlatform(t *testing.T) {
	t.Helper()
	// Default GUI fixtures to deterministic classic mode so existing tests do
	// not vary across Win10, Win11 developer mode on/off, or Server runners.
	restore := contextmenu.SetWindowsProbeForTesting(
		func() bool { return false },
		func() bool { return false },
		nil,
	)
	t.Cleanup(restore)
}
