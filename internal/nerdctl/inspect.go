package nerdctl

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

// flexTime parses timestamps across nerdctl versions, accepting null, empty
// strings, RFC3339Nano/RFC3339, and Go time.String layouts without failing on
// unstarted containers that emit StartedAt: "" or "0001-01-01T00:00:00Z".
type flexTime struct {
	time.Time
}

var timeLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02 15:04:05.999999999 -0700 MST",
	"2006-01-02 15:04:05 -0700 MST",
	"2006-01-02T15:04:05",
}

func (f *flexTime) UnmarshalJSON(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		f.Time = time.Time{}
		return nil
	}
	var raw string
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return err
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		f.Time = time.Time{}
		return nil
	}
	var lastErr error
	for _, layout := range timeLayouts {
		parsed, err := time.Parse(layout, raw)
		if err == nil {
			f.Time = parsed
			return nil
		}
		lastErr = err
	}
	return lastErr
}

type inspectState struct {
	Status    string   `json:"Status"`
	Running   bool     `json:"Running"`
	StartedAt flexTime `json:"StartedAt"`
}

type inspectConfig struct {
	Labels      map[string]string `json:"Labels"`
	StopTimeout *int              `json:"StopTimeout"`
}

type inspectHostConfig struct {
	AutoRemove bool     `json:"AutoRemove"`
	Binds      []string `json:"Binds"`
}

type inspectMount struct {
	Type   string `json:"Type"`
	Source string `json:"Source"`
	Name   string `json:"Name"`
}

type inspection struct {
	ID         string             `json:"Id"`
	AltID      string             `json:"ID"`
	Created    flexTime           `json:"Created"`
	Name       string             `json:"Name"`
	Namespace  string             `json:"Namespace"`
	Pod        string             `json:"Pod"`
	PodName    string             `json:"PodName"`
	IsInfra    bool               `json:"IsInfra"`
	IsService  bool               `json:"IsService"`
	Labels     map[string]string  `json:"Labels"`
	State      *inspectState      `json:"State"`
	Config     *inspectConfig     `json:"Config"`
	HostConfig *inspectHostConfig `json:"HostConfig"`
	Mounts     []inspectMount     `json:"Mounts"`
}

func (c CLI) inspectAll(ctx context.Context, refs []string) ([]Container, error) {
	out, err := c.run(ctx, append([]string{"container", "inspect", "--"}, refs...)...)
	if err != nil {
		return nil, err
	}
	rows, err := unmarshalInspections(out)
	if err != nil {
		return nil, err
	}
	containers := make([]Container, 0, len(rows))
	for _, row := range rows {
		parsed, err := c.decodeInspection(row)
		if err != nil {
			return nil, err
		}
		containers = append(containers, parsed)
	}
	return containers, nil
}

func unmarshalInspections(out []byte) ([]inspection, error) {
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	if trimmed[0] == '{' {
		var one inspection
		if err := json.Unmarshal(trimmed, &one); err != nil {
			return nil, err
		}
		return []inspection{one}, nil
	}
	var rows []inspection
	if err := json.Unmarshal(trimmed, &rows); err != nil {
		return nil, err
	}
	return rows, nil
}

func (c CLI) decodeInspection(row inspection) (Container, error) {
	labels := mergeLabels(row.Labels, row.Config)
	rawID := strings.TrimSpace(row.ID)
	if rawID == "" {
		rawID = strings.TrimSpace(row.AltID)
	}
	name := strings.TrimPrefix(strings.TrimSpace(row.Name), "/")
	if name == "" {
		name = strings.TrimPrefix(strings.TrimSpace(labels["nerdctl/name"]), "/")
	}
	id := Identity{Target: c.target, ID: rawID, Created: row.Created.Time, Name: name}
	if !id.Valid() {
		return Container{}, ErrIdentity
	}
	ns, err := resolveAndVerifyNamespace(row.Namespace, labels, c.target)
	if err != nil {
		return Container{}, err
	}
	id.ShortID = id.ID[:12]
	running := decodeState(row.State, &id)
	result := Container{
		Identity:   id,
		Namespace:  ns,
		Running:    running,
		AutoRemove: decodeAutoRemove(row.HostConfig, labels),
		Pod:        row.Pod,
		PodName:    row.PodName,
		IsInfra:    row.IsInfra,
		IsService:  row.IsService,
		Labels:     labels,
	}
	if row.Config != nil {
		result.StopTimeout = row.Config.StopTimeout
	}
	result.Binds, result.Volumes = extractBindsAndVolumes(row.Mounts, row.HostConfig)
	return result, nil
}

func decodeState(state *inspectState, id *Identity) bool {
	if state == nil {
		return false
	}
	if !state.StartedAt.IsZero() {
		id.StartedAt = state.StartedAt.UTC().Format(time.RFC3339Nano)
	}
	return state.Running || strings.EqualFold(strings.TrimSpace(state.Status), "running")
}

func mergeLabels(top map[string]string, cfg *inspectConfig) map[string]string {
	var cfgLabels map[string]string
	if cfg != nil {
		cfgLabels = cfg.Labels
	}
	if len(top) == 0 && len(cfgLabels) == 0 {
		return nil
	}
	merged := make(map[string]string, len(top)+len(cfgLabels))
	maps.Copy(merged, top)
	maps.Copy(merged, cfgLabels)
	return merged
}

func resolveAndVerifyNamespace(raw string, labels map[string]string, target *Target) (string, error) {
	if target == nil || !target.Valid() {
		return "", ErrIdentity
	}
	lbl := labels["nerdctl/namespace"]
	if raw != "" && lbl != "" && raw != lbl {
		return "", fmt.Errorf("%w: %w: container namespace %q conflicts with label %q", ErrIdentity, ErrTarget, raw, lbl)
	}
	if raw != "" && raw != target.Namespace {
		return "", fmt.Errorf("%w: %w: container namespace %q (expected %q)", ErrIdentity, ErrTarget, raw, target.Namespace)
	}
	if lbl != "" && lbl != target.Namespace {
		return "", fmt.Errorf("%w: %w: container label nerdctl/namespace=%q (expected %q)", ErrIdentity, ErrTarget, lbl, target.Namespace)
	}
	return target.Namespace, nil
}

func decodeAutoRemove(hc *inspectHostConfig, labels map[string]string) bool {
	if hc != nil && hc.AutoRemove {
		return true
	}
	return isTrueLabel(labels, "nerdctl/auto-remove")
}

func isTrueLabel(labels map[string]string, key string) bool {
	v := strings.ToLower(strings.TrimSpace(labels[key]))
	return v == "true" || v == "1"
}

func isKubernetesNamespace(ns string) bool {
	return strings.EqualFold(strings.TrimSpace(ns), "k8s.io")
}

func extractBindsAndVolumes(mounts []inspectMount, hc *inspectHostConfig) (binds, volumes []string) {
	for _, mount := range mounts {
		switch strings.ToLower(strings.TrimSpace(mount.Type)) {
		case "bind":
			if src := strings.TrimSpace(mount.Source); src != "" && !slices.Contains(binds, src) {
				binds = append(binds, src)
			}
		case "volume":
			if name := strings.TrimSpace(mount.Name); name != "" && !slices.Contains(volumes, name) {
				volumes = append(volumes, name)
			}
		}
	}
	if hc == nil {
		return binds, volumes
	}
	for _, spec := range hc.Binds {
		if src := parseBindSource(spec); src != "" && !slices.Contains(binds, src) {
			binds = append(binds, src)
		}
	}
	return binds, volumes
}

// parseBindSource extracts the host path from a HostConfig.Binds spec such as
// "/repo:/work:ro" or "C:\repo:/work:ro", skipping named-volume specs.
func parseBindSource(spec string) string {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return ""
	}
	start := 0
	if len(spec) >= 2 && isASCIIAlpha(spec[0]) && spec[1] == ':' {
		start = 2
	}
	idx := strings.IndexByte(spec[start:], ':')
	if idx < 0 {
		return ""
	}
	source := strings.TrimSpace(spec[:start+idx])
	if !isAbsBindSource(source) {
		return ""
	}
	return source
}

func isAbsBindSource(source string) bool {
	if strings.HasPrefix(source, "/") || strings.HasPrefix(source, `\`) {
		return true
	}
	return len(source) >= 3 && isASCIIAlpha(source[0]) && source[1] == ':' && (source[2] == '\\' || source[2] == '/')
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
