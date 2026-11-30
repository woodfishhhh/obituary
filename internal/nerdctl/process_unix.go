//go:build !windows

package nerdctl

import "os/exec"

func hideWindow(cmd *exec.Cmd) {}
