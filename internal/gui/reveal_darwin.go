//go:build darwin

package gui

import "os/exec"

var darwinRevealRunner = func(path string) error {
	cmd := exec.Command("/usr/bin/open", "-R", path)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

// revealPath opens a Finder window with path selected without launching it.
func revealPath(path string) error {
	return darwinRevealRunner(path)
}
