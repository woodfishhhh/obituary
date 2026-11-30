package nerdctl

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
)

// nameList unmarshals Names from either a JSON string (standard nerdctl ps
// NDJSON) or a JSON string array.
type nameList []string

func (n *nameList) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		*n = nil
		return nil
	}
	if trimmed[0] == '[' {
		var list []string
		if err := json.Unmarshal(trimmed, &list); err != nil {
			return err
		}
		*n = list
		return nil
	}
	var one string
	if err := json.Unmarshal(trimmed, &one); err != nil {
		return err
	}
	if strings.TrimSpace(one) == "" {
		*n = nil
		return nil
	}
	*n = strings.Split(one, ",")
	return nil
}

type psEntry struct {
	ID    string   `json:"ID"`
	AltID string   `json:"Id"`
	Names nameList `json:"Names"`
	Name  string   `json:"Name"`
}

func (e psEntry) containerID() string {
	if id := strings.TrimSpace(e.ID); id != "" {
		return id
	}
	return strings.TrimSpace(e.AltID)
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
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.containerID())
	}
	return ids, nil
}

func (c CLI) listEntries(ctx context.Context) ([]psEntry, error) {
	out, err := c.run(ctx, "ps", "--all", "--no-trunc", "--format", "json")
	if err != nil {
		return nil, err
	}
	entries, err := parsePSEntries(out)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !validContainerID(entry.containerID()) {
			return nil, ErrIdentity
		}
	}
	return entries, nil
}

// parsePSEntries accepts both NDJSON (nerdctl's default --format json output)
// and JSON arrays.
func parsePSEntries(out []byte) ([]psEntry, error) {
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return []psEntry{}, nil
	}
	if trimmed[0] == '[' {
		var entries []psEntry
		if err := json.Unmarshal(trimmed, &entries); err != nil {
			return nil, err
		}
		return entries, nil
	}
	var entries []psEntry
	for _, line := range bytes.Split(trimmed, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var entry psEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

func validContainerID(id string) bool {
	decoded, err := hex.DecodeString(id)
	return err == nil && len(decoded) == 32 && id == strings.ToLower(id)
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
