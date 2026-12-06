package podman

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/woodfishhhh/obituary/internal/containercli"
	"github.com/woodfishhhh/obituary/internal/core/extres"
)

var (
	// ErrNotSent proves that the podman action subprocess never started.
	ErrNotSent = fmt.Errorf("podman action was not sent: %w", extres.ErrNotSent)
	// ErrNameCollision reports that a container's name equals the target full ID.
	ErrNameCollision = errors.New("container name equals the full ID; Podman could select the named container")
	// ErrAmbiguousAction reports that Podman may have acted on another container.
	ErrAmbiguousAction = fmt.Errorf("podman may have acted on a same-name container; verify both containers: %w", extres.ErrAmbiguousAction)
	// ErrReclaimed reports that a buried container was started outside Obituary.
	ErrReclaimed = fmt.Errorf("podman container was restarted since burial; kept: %w", extres.ErrReclaimed)
)

func sameTarget(a, b *Target) bool {
	if a == nil || b == nil {
		return true
	}
	return a.Endpoint() == b.Endpoint() && a.EngineID == b.EngineID
}

func (c Container) Reclaimed(stopped Identity) (bool, error) {
	return containercli.Reclaimed(c.Running, c.StartedAt, stopped.StartedAt, "podman")
}

func (c Container) StopWait() time.Duration {
	osType := ""
	if c.Target != nil {
		osType = c.Target.OSType
	}
	return containercli.StopWait(osType, c.StopTimeout, Timeout)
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
	return containercli.CheckNameCollision(entries, want.ID, ErrNameCollision)
}

func (c CLI) afterAction(ctx context.Context, want Identity, removed bool, actionErr error) error {
	return containercli.AfterAction(func() (bool, error) {
		bound, err := c.bind(ctx)
		if err != nil {
			return false, err
		}
		got, err := bound.inspect(ctx, want.ID)
		return err == nil && got.Same(want), err
	}, removed, ErrNotFound, ErrAmbiguousAction, actionErr)
}
