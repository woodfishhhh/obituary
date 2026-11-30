package nerdctl

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
)

var (
	// ErrNotSent proves that the nerdctl action subprocess never started.
	ErrNotSent = fmt.Errorf("nerdctl action was not sent: %w", extres.ErrNotSent)
	// ErrNameCollision reports that a container's name equals the target full ID.
	ErrNameCollision = errors.New("container name equals the full ID; nerdctl could select the named container")
	// ErrAmbiguousAction reports that nerdctl may have acted on another container.
	ErrAmbiguousAction = fmt.Errorf("nerdctl may have acted on a same-name container; verify both containers: %w", extres.ErrAmbiguousAction)
	// ErrReclaimed reports that a buried container was started outside Obituary.
	ErrReclaimed = fmt.Errorf("nerdctl container was restarted since burial; kept: %w", extres.ErrReclaimed)
)

func sameTarget(a, b *Target) bool {
	if a == nil || b == nil || !a.Valid() || !b.Valid() {
		return false
	}
	return a.Endpoint() == b.Endpoint() && a.EngineID == b.EngineID
}

// Reclaimed compares engine-reported StartedAt timestamps, never local wall clocks.
// A container that was never started at burial (zero StartedAt) and remains
// stopped with a zero StartedAt at purge was never reclaimed and may be purged;
// starting it once (non-zero StartedAt or currently running) marks it reclaimed.
func (c Container) Reclaimed(stopped Identity) (bool, error) {
	if c.Running {
		return true, nil
	}
	if stopped.StartedAt == "" {
		return c.StartedAt != "", nil
	}
	if c.StartedAt == "" {
		return false, errors.New("cannot verify nerdctl container start time at burial; container kept; use obit resurrect to reclaim it")
	}
	return c.StartedAt != stopped.StartedAt, nil
}

// StopWait bounds how long a nerdctl stop call may run before timeout recovery.
func (c Container) StopWait() time.Duration {
	seconds := 10
	if c.Target != nil && c.Target.OSType != "" && !strings.EqualFold(c.Target.OSType, "linux") {
		seconds = 30
	}
	if c.StopTimeout != nil {
		seconds = *c.StopTimeout
	}
	if seconds < 0 {
		return 24 * time.Hour
	}
	maxSeconds := int64((time.Duration(1<<63-1) - Timeout) / time.Second)
	if int64(seconds) > maxSeconds {
		return time.Duration(1<<63 - 1)
	}
	return time.Duration(seconds)*time.Second + Timeout
}

func (c CLI) forStop(got Container) CLI {
	if c.Timeout <= 0 {
		c.Timeout = got.StopWait()
	}
	return c
}

func (c CLI) noNameCollision(ctx context.Context, want Identity) error {
	entries, err := c.listEntries(ctx)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		for _, name := range entry.allNames() {
			if name == want.ID {
				return fmt.Errorf("%w: %s", ErrNameCollision, want.ID)
			}
		}
	}
	return nil
}

func (c CLI) afterAction(ctx context.Context, want Identity, removed bool, actionErr error) error {
	ctx = WithTarget(ctx, want.Target)
	bound, err := c.bind(ctx)
	if err != nil {
		return errors.Join(actionErr, err)
	}
	got, err := bound.inspect(ctx, want.ID)
	if errors.Is(err, ErrNotFound) && removed {
		return actionErr
	}
	if err == nil && !got.Same(want) {
		return errors.Join(actionErr, ErrAmbiguousAction)
	}
	if err != nil {
		return errors.Join(actionErr, err)
	}
	return actionErr
}
