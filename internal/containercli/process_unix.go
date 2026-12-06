//go:build !windows

package containercli

import "os/exec"

// HideWindow is a no-op on non-Windows platforms.
func HideWindow(*exec.Cmd) {}
