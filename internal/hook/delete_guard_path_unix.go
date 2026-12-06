//go:build !windows

package hook

import "os/exec"

func lookupObitOnPATH() (string, error) {
	return exec.LookPath("obit")
}
