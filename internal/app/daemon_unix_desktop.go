//go:build (darwin || linux) && desktop

package app

import (
	"os"
	"time"
)

func Stop(home string) error {
	if !Running(home) {
		if err := cancelPendingRestart(home); err != nil {
			return err
		}
		return clearStopRequest(home)
	}
	if err := os.WriteFile(stopPath(home), nil, 0o600); err != nil {
		return err
	}
	if err := waitFor(func() bool { return !Running(home) }, 10*time.Second, "daemon did not stop"); err != nil {
		return err
	}
	return clearStopRequest(home)
}
