//go:build linux

package gui

import "path/filepath"

func revealPath(path string) error { return openDirectoryOS(filepath.Dir(path)) }
