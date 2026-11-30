package nerdctl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

const (
	defaultNamespace  = "default"
	maxNamespaceBytes = 76
)

var namespaceRe = regexp.MustCompile(`^[A-Za-z0-9]+(?:[._-][A-Za-z0-9]+)*$`)

// Target pins both nerdctl routing (default wrapper/socket vs explicit address,
// optional NERDCTL_TOML config path, plus containerd namespace) and the
// observed engine identity so a switched daemon, VM, config file, or namespace
// cannot redirect lifecycle actions or forge absence.
type Target struct {
	Mode           string `json:"mode,omitempty"`
	Address        string `json:"address,omitempty"`
	Namespace      string `json:"namespace,omitempty"`
	ConfigFile     string `json:"configFile,omitempty"`
	Hostname       string `json:"hostname,omitempty"`
	Driver         string `json:"driver,omitempty"`
	ContainerdRoot string `json:"containerdRoot,omitempty"`
	Rootless       bool   `json:"rootless,omitempty"`
	OSType         string `json:"osType,omitempty"`
	EngineID       string `json:"engineId,omitempty"`
}

func validNamespace(ns string) bool {
	return len(ns) > 0 && len(ns) <= maxNamespaceBytes &&
		strings.TrimSpace(ns) == ns && namespaceRe.MatchString(ns)
}

func validAddress(addr string) bool {
	if addr == "" {
		return true
	}
	if strings.HasPrefix(addr, "-") {
		return false
	}
	for _, r := range addr {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r == '#' || r == '|' {
			return false
		}
	}
	return true
}

func validConfigFile(path string) bool {
	if path == "" {
		return true
	}
	if strings.TrimSpace(path) != path {
		return false
	}
	for _, r := range path {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func (t Target) Endpoint() string {
	if !validNamespace(t.Namespace) || !validAddress(t.Address) || !validConfigFile(t.ConfigFile) {
		return ""
	}
	base := "default://ns/" + t.Namespace
	if t.Address != "" {
		base = t.Address + "#ns=" + t.Namespace
	}
	if t.ConfigFile != "" {
		return base + "#toml=" + url.QueryEscape(t.ConfigFile)
	}
	return base
}

func (t Target) Valid() bool {
	return validNamespace(t.Namespace) &&
		validAddress(t.Address) &&
		validConfigFile(t.ConfigFile) &&
		t.Endpoint() != "" &&
		strings.TrimSpace(t.EngineID) != ""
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

func resolveTarget() (Target, error) {
	addr, err := envTargetAddress()
	if err != nil {
		return Target{}, err
	}
	ns, err := envTargetNamespace()
	if err != nil {
		return Target{}, err
	}
	cfg, err := envTargetConfigFile()
	if err != nil {
		return Target{}, err
	}
	t := Target{Address: addr, Namespace: ns, ConfigFile: cfg}
	if t.Address != "" {
		t.Mode = "explicit"
	}
	return t, nil
}

func envTargetAddress() (string, error) {
	raw := os.Getenv("CONTAINERD_ADDRESS")
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	if !validAddress(raw) {
		return "", fmt.Errorf("%w: invalid CONTAINERD_ADDRESS %q", ErrTarget, raw)
	}
	return raw, nil
}

func envTargetNamespace() (string, error) {
	raw := os.Getenv("CONTAINERD_NAMESPACE")
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	if !validNamespace(raw) {
		return "", fmt.Errorf("%w: invalid CONTAINERD_NAMESPACE %q", ErrTarget, raw)
	}
	return raw, nil
}

func envTargetConfigFile() (string, error) {
	raw := os.Getenv("NERDCTL_TOML")
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	if !validConfigFile(raw) {
		return "", fmt.Errorf("%w: invalid NERDCTL_TOML %q", ErrTarget, raw)
	}
	abs, err := filepath.Abs(raw)
	if err != nil || !validConfigFile(abs) {
		return "", fmt.Errorf("%w: invalid NERDCTL_TOML %q", ErrTarget, raw)
	}
	return abs, nil
}

func (c CLI) selectedTarget(ctx context.Context) (Target, error) {
	if t, ok := ctx.Value(targetKey{}).(Target); ok {
		return validateSelectedTarget(t)
	}
	if c.target != nil {
		return validateSelectedTarget(*c.target)
	}
	return resolveTarget()
}

func validateSelectedTarget(t Target) (Target, error) {
	if (t.Namespace != "" && !validNamespace(t.Namespace)) || !validAddress(t.Address) || !validConfigFile(t.ConfigFile) {
		return Target{}, ErrTarget
	}
	return t, nil
}

type infoDaemonServer struct {
	UUID    string `json:"uuid"`
	AltUUID string `json:"UUID"`
}

type infoDaemon struct {
	Server *infoDaemonServer `json:"Server"`
}

type infoReply struct {
	// Native mode (nerdctl info --mode native --format json) fields:
	Namespace   string      `json:"Namespace"`
	Snapshotter string      `json:"Snapshotter"`
	Rootless    bool        `json:"Rootless"`
	Daemon      *infoDaemon `json:"Daemon"`

	// Dockercompat / wrapper fallback fields:
	ID              string   `json:"ID"`
	Name            string   `json:"Name"`
	OSType          string   `json:"OSType"`
	Driver          string   `json:"Driver"`
	ContainerdRoot  string   `json:"ContainerdRoot"`
	SecurityOptions []string `json:"SecurityOptions"`
	Client          struct {
		Namespace   string `json:"Namespace"`
		Snapshotter string `json:"Snapshotter"`
	} `json:"Client"`
}

func (info infoReply) daemonID() string {
	if id := strings.TrimSpace(info.ID); id != "" {
		return id
	}
	if info.Daemon == nil || info.Daemon.Server == nil {
		return ""
	}
	if id := strings.TrimSpace(info.Daemon.Server.UUID); id != "" {
		return id
	}
	return strings.TrimSpace(info.Daemon.Server.AltUUID)
}

func (info infoReply) driver() string {
	if d := strings.TrimSpace(info.Snapshotter); d != "" {
		return d
	}
	if d := strings.TrimSpace(info.Driver); d != "" {
		return d
	}
	return strings.TrimSpace(info.Client.Snapshotter)
}

func (c CLI) bind(ctx context.Context) (CLI, error) {
	t, err := c.selectedTarget(ctx)
	if err != nil {
		return c, err
	}
	probe := c
	if t.Address != "" || t.Namespace != "" || t.Mode != "" || t.ConfigFile != "" {
		probe.target = &t
	}
	out, err := probe.fetchInfo(ctx)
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

func (c CLI) fetchInfo(ctx context.Context) ([]byte, error) {
	out, err := c.run(ctx, "info", "--mode", "native", "--format", "json")
	if err == nil || !isUnsupportedInfoMode(err) {
		return out, err
	}
	return c.run(ctx, "info", "--format", "json")
}

func isUnsupportedInfoMode(err error) bool {
	lower := strings.ToLower(err.Error())
	return strings.Contains(lower, "unknown flag: --mode") ||
		strings.Contains(lower, "flag provided but not defined: -mode") ||
		strings.Contains(lower, "unknown mode")
}

func verifyTargetMatch(want, observed Target) error {
	if want.Namespace != "" && want.Namespace != observed.Namespace {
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
	daemonID := info.daemonID()
	hostname := strings.TrimSpace(info.Name)
	driver := info.driver()
	root := strings.TrimSpace(info.ContainerdRoot)
	if daemonID == "" && hostname == "" && driver == "" && root == "" {
		return Target{}, ErrTarget
	}
	ns, err := observedNamespace(base.Namespace, info)
	if err != nil {
		return Target{}, err
	}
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

func observedNamespace(baseNS string, info infoReply) (string, error) {
	if info.Namespace != "" && info.Client.Namespace != "" && info.Namespace != info.Client.Namespace {
		return "", fmt.Errorf("%w: conflicting info namespaces %q and %q", ErrTarget, info.Namespace, info.Client.Namespace)
	}
	if info.Namespace != "" {
		return info.Namespace, nil
	}
	if info.Client.Namespace != "" {
		return info.Client.Namespace, nil
	}
	if baseNS != "" {
		return baseNS, nil
	}
	return defaultNamespace, nil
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

func targetEnvironment(target *Target) []string {
	var env []string
	for _, e := range os.Environ() {
		key, _, _ := strings.Cut(e, "=")
		if strings.EqualFold(key, "CONTAINERD_ADDRESS") ||
			strings.EqualFold(key, "CONTAINERD_NAMESPACE") ||
			strings.EqualFold(key, "NERDCTL_TOML") {
			continue
		}
		env = append(env, e)
	}
	if target != nil && target.ConfigFile != "" {
		env = append(env, "NERDCTL_TOML="+target.ConfigFile)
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
