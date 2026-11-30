package nerdctl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

const defaultNamespace = "default"

// Target pins both nerdctl routing (default wrapper/socket vs explicit address,
// plus containerd namespace) and the observed engine identity so a switched
// daemon, VM, or namespace cannot redirect lifecycle actions or forge absence.
type Target struct {
	Mode           string `json:"mode,omitempty"`
	Address        string `json:"address,omitempty"`
	Namespace      string `json:"namespace,omitempty"`
	Hostname       string `json:"hostname,omitempty"`
	Driver         string `json:"driver,omitempty"`
	ContainerdRoot string `json:"containerdRoot,omitempty"`
	Rootless       bool   `json:"rootless,omitempty"`
	OSType         string `json:"osType,omitempty"`
	EngineID       string `json:"engineId,omitempty"`
}

func (t Target) Endpoint() string {
	if t.Namespace == "" {
		return ""
	}
	if t.Address != "" {
		return t.Address + "#ns=" + t.Namespace
	}
	return "default://ns/" + t.Namespace
}

func (t Target) Valid() bool {
	return t.Endpoint() != "" && t.EngineID != ""
}

func (t Target) ScopeKey() string {
	return t.Endpoint() + "|" + t.EngineID
}

func (id Identity) Key() string {
	if id.Target == nil {
		return "nerdctl:" + id.ID
	}
	return "nerdctl:" + id.Target.Endpoint() + "/" + id.Target.EngineID + "/" + id.ID
}

var ErrTarget = errors.New("nerdctl endpoint, namespace, or engine changed; original target must be restored")

type targetKey struct{}

// WithTarget pins ctx to target for subsequent nerdctl CLI calls.
func WithTarget(ctx context.Context, target *Target) context.Context {
	if target == nil {
		return ctx
	}
	return context.WithValue(ctx, targetKey{}, *target)
}

// TargetFromContext extracts a pinned nerdctl target attached via WithTarget.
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
	t := Target{
		Address:   strings.TrimSpace(os.Getenv("CONTAINERD_ADDRESS")),
		Namespace: strings.TrimSpace(os.Getenv("CONTAINERD_NAMESPACE")),
	}
	if t.Address != "" {
		t.Mode = "explicit"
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
	ID              string   `json:"ID"`
	Name            string   `json:"Name"`
	OSType          string   `json:"OSType"`
	Driver          string   `json:"Driver"`
	Namespace       string   `json:"Namespace"`
	ContainerdRoot  string   `json:"ContainerdRoot"`
	Rootless        bool     `json:"Rootless"`
	SecurityOptions []string `json:"SecurityOptions"`
	Client          struct {
		Namespace   string `json:"Namespace"`
		Snapshotter string `json:"Snapshotter"`
	} `json:"Client"`
}

func (c CLI) bind(ctx context.Context) (CLI, error) {
	t := c.selectedTarget(ctx)
	probe := c
	if t.Address != "" || t.Namespace != "" || t.Mode != "" {
		probe.target = &t
	}
	out, err := probe.run(ctx, "info", "--format", "json")
	if err != nil {
		return c, err
	}
	var info infoReply
	if err := json.Unmarshal(out, &info); err != nil {
		return c, fmt.Errorf("parse nerdctl info: %w", err)
	}
	observed, err := targetFromInfo(t, info)
	if err != nil {
		return c, err
	}
	if err := verifyTargetMatch(t, observed); err != nil {
		return c, err
	}
	c.target = &observed
	return c, nil
}

func verifyTargetMatch(want, observed Target) error {
	if want.Namespace != "" && !strings.EqualFold(want.Namespace, observed.Namespace) {
		return fmt.Errorf("%w: namespace %q (expected %q)", ErrTarget, observed.Namespace, want.Namespace)
	}
	if want.EngineID != "" && want.EngineID != observed.EngineID {
		return fmt.Errorf("%w: engine %q (expected %q) at %s", ErrTarget, observed.EngineID, want.EngineID, observed.Endpoint())
	}
	if want.ContainerdRoot != "" && want.ContainerdRoot != observed.ContainerdRoot {
		return fmt.Errorf("%w: storage %q (expected %q)", ErrTarget, observed.ContainerdRoot, want.ContainerdRoot)
	}
	return nil
}

// targetFromInfo pins the observed engine identity and namespace without ever
// copying an implicit host or Rancher Desktop VM internal socket path into
// base.Address; Address is preserved only when explicitly provided.
func targetFromInfo(base Target, info infoReply) (Target, error) {
	daemonID := strings.TrimSpace(info.ID)
	hostname := strings.TrimSpace(info.Name)
	driver := strings.TrimSpace(info.Driver)
	if driver == "" {
		driver = strings.TrimSpace(info.Client.Snapshotter)
	}
	root := strings.TrimSpace(info.ContainerdRoot)
	if daemonID == "" && hostname == "" && driver == "" && root == "" {
		return Target{}, ErrTarget
	}
	ns := observedNamespace(base.Namespace, info)
	mode := "default"
	if base.Address != "" {
		mode = "explicit"
	}
	rootless := info.Rootless || hasRootlessOption(info.SecurityOptions)
	engineID := fmt.Sprintf("%s|%s|%s|rootless=%t|%s", daemonID, hostname, driver, rootless, ns)
	if root != "" {
		engineID += "|" + root
	}
	base.Mode = mode
	base.Namespace = ns
	base.Hostname = hostname
	base.Driver = driver
	base.ContainerdRoot = root
	base.Rootless = rootless
	base.OSType = strings.TrimSpace(info.OSType)
	base.EngineID = engineID
	if !base.Valid() {
		return Target{}, ErrTarget
	}
	return base, nil
}

func observedNamespace(baseNS string, info infoReply) string {
	if ns := strings.TrimSpace(info.Client.Namespace); ns != "" {
		return ns
	}
	if ns := strings.TrimSpace(info.Namespace); ns != "" {
		return ns
	}
	if ns := strings.TrimSpace(baseNS); ns != "" {
		return ns
	}
	return defaultNamespace
}

func hasRootlessOption(opts []string) bool {
	for _, opt := range opts {
		lower := strings.ToLower(strings.TrimSpace(opt))
		if lower == "rootless" || strings.Contains(lower, "name=rootless") {
			return true
		}
	}
	return false
}

func (c CLI) arguments(args []string) []string {
	if c.target == nil {
		return args
	}
	var prefix []string
	if c.target.Address != "" {
		prefix = append(prefix, "--address", c.target.Address)
	}
	if c.target.Namespace != "" {
		prefix = append(prefix, "--namespace", c.target.Namespace)
	}
	if len(prefix) == 0 {
		return args
	}
	return append(prefix, args...)
}

func targetEnvironment() []string {
	var env []string
	for _, e := range os.Environ() {
		key, val, _ := strings.Cut(e, "=")
		if strings.EqualFold(key, "CONTAINERD_ADDRESS") || strings.EqualFold(key, "CONTAINERD_NAMESPACE") {
			continue
		}
		if strings.EqualFold(key, "NERDCTL_TOML") && strings.TrimSpace(val) == "" {
			continue
		}
		env = append(env, e)
	}
	return env
}

// cleanEmptyTargetEnv strips blank CONTAINERD_ADDRESS / CONTAINERD_NAMESPACE /
// NERDCTL_TOML vars because nerdctl fails when they are set to empty strings.
func cleanEmptyTargetEnv() []string {
	var env []string
	for _, e := range os.Environ() {
		key, val, _ := strings.Cut(e, "=")
		if isEmptyTargetVar(key, val) {
			continue
		}
		env = append(env, e)
	}
	return env
}

func isEmptyTargetVar(key, val string) bool {
	if strings.TrimSpace(val) != "" {
		return false
	}
	return strings.EqualFold(key, "CONTAINERD_ADDRESS") ||
		strings.EqualFold(key, "CONTAINERD_NAMESPACE") ||
		strings.EqualFold(key, "NERDCTL_TOML")
}
