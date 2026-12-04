//go:build darwin && !cgo

package winfs

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

const darwinTrashCommandTimeout = 30 * time.Second

func trashDarwinItem(absPath string) (string, error) {
	args, err := darwinTrashCommandArgs(absPath)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), darwinTrashCommandTimeout)
	defer cancel()
	var stdout, stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, "/usr/bin/osascript", args...)
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return "", fmt.Errorf("move %s to macOS Trash: %s: %w", absPath, detail, err)
		}
		return "", fmt.Errorf("move %s to macOS Trash: %w", absPath, err)
	}
	return parseDarwinTrashOutput(stdout.String()), nil
}
