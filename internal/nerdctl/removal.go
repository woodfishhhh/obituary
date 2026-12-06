package nerdctl

import (
	"context"

	"github.com/woodfishhhh/obituary/internal/containercli"
)

// ListIDs returns all container full IDs on the pinned nerdctl target.
func (c CLI) ListIDs(ctx context.Context) ([]string, error) {
	bound, err := c.bind(ctx)
	if err != nil {
		return nil, err
	}
	return bound.listIDs(ctx)
}

func (c CLI) listIDs(ctx context.Context) ([]string, error) {
	entries, err := c.listEntries(ctx)
	if err != nil {
		return nil, err
	}
	return containercli.EntryIDs(entries), nil
}

func (c CLI) listEntries(ctx context.Context) ([]containercli.PSEntry, error) {
	out, err := c.run(ctx, "ps", "--all", "--no-trunc", "--format", "json")
	if err != nil {
		return nil, err
	}
	return containercli.ParsePSEntries(out, ErrIdentity)
}

// CheckRemoval detects collateral disappearance across pre- and post-rm inventories.
func CheckRemoval(before, after []string, target string) error {
	return containercli.CheckRemoval(before, after, target, ErrAmbiguousAction)
}
