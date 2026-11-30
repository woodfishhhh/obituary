package podman

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// Target pins both Podman routing (local storage vs remote URL/connection) and
// the observed engine/storage identity so a switched store or connection cannot
// redirect lifecycle actions or forge absence.
type Target struct {
	Mode       string `json:"mode,omitempty"`
	Connection string `json:"connection,omitempty"`
	URL        string `json:"url,omitempty"`
	GraphRoot  string `json:"graphRoot,omitempty"`
	Hostname   string `json:"hostname,omitempty"`
	Rootless   bool   `json:"rootless,omitempty"`
	OSType     string `json:"osType,omitempty"`
	EngineID   string `json:"engineId,omitempty"`
}

func (t Target) Endpoint() string {
	switch {
	case t.URL != "":
		return t.URL
	case t.Connection != "":
		return "connection://" + t.Connection
	case t.Mode == "remote" && t.GraphRoot != "":
		return "remote://" + t.GraphRoot
	case t.Mode == "remote":
		return "remote://default"
	case t.GraphRoot != "":
		return "local://" + t.GraphRoot
	default:
		return ""
	}
}

func (t Target) Valid() bool {
	return t.Endpoint() != "" && t.EngineID != ""
}

func (t Target) ScopeKey() string {
	return t.Endpoint() + "|" + t.EngineID
}

func (id Identity) Key() string {
	if id.Target == nil {
		return "podman:" + id.ID
	}
	return "podman:" + id.Target.Endpoint() + "/" + id.Target.EngineID + "/" + id.ID
}

var ErrTarget = errors.New("podman endpoint or storage changed; original target must be restored")

type targetKey struct{}

// WithTarget pins ctx to target for subsequent Podman CLI calls.
func WithTarget(ctx context.Context, target *Target) context.Context {
	if target == nil {
		return ctx
	}
	return context.WithValue(ctx, targetKey{}, *target)
}

// TargetFromContext extracts a pinned Podman target attached via WithTarget.
func TargetFromContext(ctx context.Context) *Target {
	if ctx == nil {
		return nil
	}
	if t, ok := ctx.Value(targetKey{}).(Target); ok {
		return &t
	}
	return nil
}

func resolveTarget() Target {
	t := Target{Connection: strings.TrimSpace(os.Getenv("CONTAINER_CONNECTION"))}
	if t.Connection == "" {
		t.URL = strings.TrimSpace(os.Getenv("CONTAINER_HOST"))
	}
	if t.Connection != "" || t.URL != "" {
		t.Mode = "remote"
	}
	return t
}

func (c CLI) selectedTarget(ctx context.Context) Target {
	if t, ok := ctx.Value(targetKey{}).(Target); ok {
		return t
	}
	if c.target != nil {
		return *c.target
	}
	return resolveTarget()
}

type infoReply struct {
	Host struct {
		Hostname        string `json:"hostname"`
		OS              string `json:"os"`
		ServiceIsRemote bool   `json:"serviceIsRemote"`
		RemoteSocket    struct {
			Path string `json:"path"`
		} `json:"remoteSocket"`
		Security struct {
			Rootless bool `json:"rootless"`
		} `json:"security"`
	} `json:"host"`
	Store struct {
		GraphRoot string `json:"graphRoot"`
	} `json:"store"`
}

func (c CLI) bind(ctx context.Context) (CLI, error) {
	t := c.selectedTarget(ctx)
	probe := c
	if t.Connection != "" || t.URL != "" || t.Mode != "" {
		probe.target = &t
	}
	out, err := probe.run(ctx, "info", "--format", "json")
	if err != nil {
		return c, err
	}
	var info infoReply
	if err := json.Unmarshal(out, &info); err != nil {
		return c, fmt.Errorf("parse podman info: %w", err)
	}
	if t.URL == "" && t.Connection == "" && t.EngineID == "" && info.Host.ServiceIsRemote {
		t.Connection = probe.defaultConnection(ctx)
	}
	observed, err := targetFromInfo(t, info)
	if err != nil {
		return c, err
	}
	if t.EngineID != "" && t.EngineID != observed.EngineID {
		return c, fmt.Errorf("%w: engine %q (expected %q) at %s", ErrTarget, observed.EngineID, t.EngineID, observed.Endpoint())
	}
	if t.GraphRoot != "" && t.GraphRoot != observed.GraphRoot {
		return c, fmt.Errorf("%w: storage %q (expected %q)", ErrTarget, observed.GraphRoot, t.GraphRoot)
	}
	c.target = &observed
	return c, nil
}

type connectionEntry struct {
	Name    string `json:"Name"`
	Default bool   `json:"Default"`
}

// defaultConnection resolves the default Podman system connection name when
// Podman runs in implicit remote mode (e.g. Podman Machine on Windows/macOS).
// Using --connection preserves SSH identity and machine configuration, whereas
// passing remoteSocket.path via --url loses both.
func (c CLI) defaultConnection(ctx context.Context) string {
	out, err := c.run(ctx, "system", "connection", "list", "--format", "json")
	if err != nil {
		return ""
	}
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return ""
	}
	var entries []connectionEntry
	if err := json.Unmarshal(trimmed, &entries); err != nil {
		return ""
	}
	for _, entry := range entries {
		if !entry.Default {
			continue
		}
		if name := strings.TrimSpace(entry.Name); name != "" {
			return name
		}
	}
	return ""
}

func targetFromInfo(base Target, info infoReply) (Target, error) {
	graphRoot := strings.TrimSpace(info.Store.GraphRoot)
	remoteSocket := strings.TrimSpace(info.Host.RemoteSocket.Path)
	if graphRoot == "" && remoteSocket == "" {
		return Target{}, ErrTarget
	}
	mode := "local"
	if info.Host.ServiceIsRemote || base.Connection != "" || base.URL != "" {
		mode = "remote"
	}
	base.Mode = mode
	base.GraphRoot = graphRoot
	base.Hostname = strings.TrimSpace(info.Host.Hostname)
	base.Rootless = info.Host.Security.Rootless
	base.OSType = strings.TrimSpace(info.Host.OS)
	base.EngineID = fmt.Sprintf("%s|%s|rootless=%t|%s", base.Mode, base.Hostname, base.Rootless, graphRoot)
	if !base.Valid() {
		return Target{}, ErrTarget
	}
	return base, nil
}

func (c CLI) arguments(args []string) []string {
	if c.target == nil {
		return args
	}
	if c.target.Connection != "" {
		return append([]string{"--connection", c.target.Connection}, args...)
	}
	if c.target.URL != "" {
		return append([]string{"--url", c.target.URL}, args...)
	}
	return args
}

func targetEnvironment() []string {
	var env []string
	for _, e := range os.Environ() {
		key, _, _ := strings.Cut(e, "=")
		if strings.EqualFold(key, "CONTAINER_CONNECTION") || strings.EqualFold(key, "CONTAINER_HOST") {
			continue
		}
		env = append(env, e)
	}
	return env
}

// cleanEmptyTargetEnv removes empty CONTAINER_CONNECTION / CONTAINER_HOST vars
// because Podman 5+ treats even an empty CONTAINER_HOST="" as --remote mode.
func cleanEmptyTargetEnv() []string {
	var env []string
	for _, e := range os.Environ() {
		key, val, _ := strings.Cut(e, "=")
		if (strings.EqualFold(key, "CONTAINER_CONNECTION") || strings.EqualFold(key, "CONTAINER_HOST")) && strings.TrimSpace(val) == "" {
			continue
		}
		env = append(env, e)
	}
	return env
}
