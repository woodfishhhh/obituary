package containercli

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ValidFullID reports whether id is a canonical lowercase 64-hex container ID.
func ValidFullID(id string) bool {
	decoded, err := hex.DecodeString(id)
	return err == nil && len(decoded) == 32 && id == strings.ToLower(id)
}

// NameList unmarshals container names from either a JSON string (comma-separated
// NDJSON) or a JSON string array.
type NameList []string

func (n *NameList) UnmarshalJSON(data []byte) error {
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

// PSEntry is one row from `<runtime> ps --all --no-trunc --format json`.
type PSEntry struct {
	ID    string   `json:"ID"`
	AltID string   `json:"Id"`
	Names NameList `json:"Names"`
	Name  string   `json:"Name"`
}

func (e PSEntry) ContainerID() string {
	if id := strings.TrimSpace(e.ID); id != "" {
		return id
	}
	return strings.TrimSpace(e.AltID)
}

func (e PSEntry) AllNames() []string {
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

// ParsePSEntries decodes JSON array or NDJSON ps output and validates full IDs.
func ParsePSEntries(out []byte, errIdentity error) ([]PSEntry, error) {
	entries, err := decodePSEntries(bytes.TrimSpace(out))
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !ValidFullID(entry.ContainerID()) {
			return nil, errIdentity
		}
	}
	return entries, nil
}

func decodePSEntries(trimmed []byte) ([]PSEntry, error) {
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return []PSEntry{}, nil
	}
	if trimmed[0] == '[' {
		var entries []PSEntry
		return entries, json.Unmarshal(trimmed, &entries)
	}
	var entries []PSEntry
	for _, line := range bytes.Split(trimmed, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		var entry PSEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	return entries, nil
}

// EntryIDs extracts canonical container IDs from parsed ps entries.
func EntryIDs(entries []PSEntry) []string {
	ids := make([]string, 0, len(entries))
	for _, entry := range entries {
		ids = append(ids, entry.ContainerID())
	}
	return ids
}

// CheckNameCollision fails if any container's name equals wantID.
func CheckNameCollision(entries []PSEntry, wantID string, errCollision error) error {
	for _, entry := range entries {
		for _, name := range entry.AllNames() {
			if name == wantID {
				return fmt.Errorf("%w: %s", errCollision, wantID)
			}
		}
	}
	return nil
}

// AfterAction verifies container identity after a mutating CLI call.
func AfterAction(verify func() (same bool, err error), removed bool, errNotFound, errAmbiguous, actionErr error) error {
	same, err := verify()
	if errors.Is(err, errNotFound) && removed {
		return actionErr
	}
	if err == nil && !same {
		return errors.Join(actionErr, errAmbiguous)
	}
	if err != nil {
		return errors.Join(actionErr, err)
	}
	return actionErr
}
