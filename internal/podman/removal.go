package podman

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

type psEntry struct {
	ID    string   `json:"Id"`
	Names []string `json:"Names"`
	Name  string   `json:"Name"`
}

func (e psEntry) allNames() []string {
	out := make([]string, 0, len(e.Names)+1)
	for _, n := range e.Names {
		if trimmed := strings.TrimPrefix(strings.TrimSpace(n), "/"); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if trimmed := strings.TrimPrefix(strings.TrimSpace(e.Name), "/"); trimmed != "" {
		out = append(out, trimmed)
	}
	return out
}

// ListIDs returns all container full IDs on the pinned Podman target.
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
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.ID)
	}
	return ids, nil
}

func (c CLI) listEntries(ctx context.Context) ([]psEntry, error) {
	out, err := c.run(ctx, "ps", "--all", "--no-trunc", "--format", "json")
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return []psEntry{}, nil
	}
	var entries []psEntry
	if err := json.Unmarshal(trimmed, &entries); err != nil {
		return nil, err
	}
	for _, entry := range entries {
		decoded, err := hex.DecodeString(entry.ID)
		if err != nil || len(decoded) != 32 || entry.ID != strings.ToLower(entry.ID) {
			return nil, ErrIdentity
		}
	}
	return entries, nil
}

// CheckRemoval detects collateral disappearance across pre- and post-rm inventories.
func CheckRemoval(before, after []string, target string) error {
	present := make(map[string]bool, len(after))
	for _, id := range after {
		present[id] = true
	}
	for _, id := range before {
		if id != target && !present[id] {
			return fmt.Errorf("%w: another container disappeared during rm: %s", ErrAmbiguousAction, id)
		}
	}
	return nil
}
