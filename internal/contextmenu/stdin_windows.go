//go:build windows

package contextmenu

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const maxStdinSelectionBytes = 64 << 20

var stdinActions = map[string]bool{
	"1d":        true,
	"7d":        true,
	"30d":       true,
	"spare":     true,
	"bury":      true,
	"resurrect": true,
	"policy":    true,
}

// RunFromStdin reads NUL-separated UTF-8 paths from in (up to 64 MiB) and
// forwards them to Run, reusing existing execution, Toast and last-result logic.
// Invoked by `obitd --context-menu-stdin <obit.exe> <action>`.
func RunFromStdin(args []string, in io.Reader, execute func(string, []string) ([]byte, error), notify func(string, string) error) error {
	if len(args) != 2 {
		return errors.New("context menu stdin requires an executable and action")
	}
	exe, action := args[0], args[1]
	if !filepath.IsAbs(exe) || !strings.EqualFold(filepath.Base(exe), "obit.exe") {
		return errors.New("context menu requires the absolute obit.exe path")
	}
	if !stdinActions[action] {
		return fmt.Errorf("unknown context menu action %q", action)
	}
	paths, err := readStdinPaths(in)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		if action != "resurrect" {
			return errors.New("context menu selection is empty")
		}
		// Resurrect always restores the most recent burial regardless of operand;
		// supply a placeholder so menuCommand and obit context-menu stay uniform.
		paths = []string{"."}
	}
	return Run(append([]string{exe, action}, paths...), execute, notify)
}

func readStdinPaths(in io.Reader) ([]string, error) {
	if in == nil {
		return nil, nil
	}
	data, err := io.ReadAll(io.LimitReader(in, maxStdinSelectionBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read context menu stdin: %w", err)
	}
	if len(data) > maxStdinSelectionBytes {
		return nil, fmt.Errorf("context menu stdin selection exceeds %d bytes", maxStdinSelectionBytes)
	}
	var paths []string
	for _, part := range bytes.Split(data, []byte{0}) {
		if len(part) == 0 {
			continue
		}
		if !utf8.Valid(part) {
			return nil, errors.New("context menu stdin contains invalid UTF-8 path")
		}
		paths = append(paths, string(part))
	}
	return paths, nil
}
