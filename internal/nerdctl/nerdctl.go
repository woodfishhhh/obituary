// Package nerdctl adapts the nerdctl CLI (containerd / Rancher Desktop) for
// standalone non-Compose, non-Kubernetes containers without touching k8s.io
// workloads, Compose projects, images, volumes, or build caches.
package nerdctl

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/containercli"
	"github.com/woodfishhhh/obituary/internal/core/extres"
)

const (
	// KindContainer is the external-resource kind identifier for standalone nerdctl containers.
	KindContainer = "nerdctl-container"
	// Timeout bounds ordinary nerdctl CLI inspection and lifecycle calls.
	Timeout = 5 * time.Second
	// StopTimeout bounds nerdctl stop when a container does not declare its own timeout.
	StopTimeout = 35 * time.Second
)

var (
	ErrIdentity     = fmt.Errorf("nerdctl container identity changed or is invalid: %w", extres.ErrIdentity)
	ErrNotFound     = fmt.Errorf("nerdctl container not found: %w", extres.ErrNotFound)
	ErrAutoRemove   = fmt.Errorf("nerdctl container has AutoRemove enabled; stopping it would delete its writable layer: %w", extres.ErrUnsupported)
	ErrKubernetes   = fmt.Errorf("nerdctl container belongs to Kubernetes (k8s.io namespace or io.kubernetes.*/io.cri-containerd.* labels); only standalone containers are supported: %w", extres.ErrUnsupported)
	ErrCompose      = fmt.Errorf("nerdctl container belongs to a Compose project; only standalone non-Compose containers are supported: %w", extres.ErrUnsupported)
	ErrOrchestrated = fmt.Errorf("nerdctl container belongs to an orchestrator, pod, or service; only standalone containers are supported: %w", extres.ErrUnsupported)
	ErrUnavailable  = fmt.Errorf("nerdctl unavailable: %w", extres.ErrUnavailable)
)

// Identity is immutable across renames and pins a standalone nerdctl container
// to its originating containerd engine and namespace.
type Identity struct {
	StartedAt string    `json:"startedAt,omitempty"` // Run observed at stop; not part of immutable identity.
	Target    *Target   `json:"target,omitempty"`
	ID        string    `json:"id"`
	Created   time.Time `json:"created"`
	Name      string    `json:"name"`
	ShortID   string    `json:"shortId"`
}

func (id Identity) Valid() bool {
	decoded, err := hex.DecodeString(id.ID)
	return err == nil && len(decoded) == 32 && id.ID == strings.ToLower(id.ID) &&
		!id.Created.IsZero() && id.Target != nil && id.Target.Valid()
}

func (id Identity) Display() string {
	short := id.ShortID
	if short == "" && len(id.ID) >= 12 {
		short = id.ID[:12]
	}
	if id.Name == "" {
		return "nerdctl:" + short
	}
	return "nerdctl:" + id.Name + " (" + short + ")"
}

func (id Identity) Same(other Identity) bool {
	return id.ID == other.ID && id.Created.Equal(other.Created) && sameTarget(id.Target, other.Target)
}

// Container holds the live inspection fields needed for standalone nerdctl
// container lifecycle decisions.
type Container struct {
	Identity
	Namespace   string
	Running     bool
	StopTimeout *int
	AutoRemove  bool
	Pod         string
	PodName     string
	IsInfra     bool
	IsService   bool
	Labels      map[string]string
	Binds       []string
	Volumes     []string
}

// IsKubernetes reports whether c belongs to the k8s.io namespace or carries
// Kubernetes/CRI metadata labels.
func (c Container) IsKubernetes() bool {
	if isKubernetesNamespace(c.Namespace) || (c.Target != nil && isKubernetesNamespace(c.Target.Namespace)) {
		return true
	}
	if isKubernetesNamespace(c.Labels["nerdctl/namespace"]) {
		return true
	}
	for k := range c.Labels {
		lower := strings.ToLower(strings.TrimSpace(k))
		if strings.HasPrefix(lower, "io.kubernetes.") || strings.HasPrefix(lower, "io.cri-containerd.") {
			return true
		}
	}
	return false
}

func (c Container) verifyObservedNamespace(wantNS string) error {
	if wantNS == "" {
		return ErrIdentity
	}
	if c.Namespace != "" && c.Namespace != wantNS {
		return fmt.Errorf("%w: %w: container namespace %q (expected %q)", ErrIdentity, ErrTarget, c.Namespace, wantNS)
	}
	if lbl := c.Labels["nerdctl/namespace"]; lbl != "" && lbl != wantNS {
		return fmt.Errorf("%w: %w: container label nerdctl/namespace=%q (expected %q)", ErrIdentity, ErrTarget, lbl, wantNS)
	}
	return nil
}

// IsCompose reports whether c carries Compose project/service orchestration labels.
func (c Container) IsCompose() bool {
	for k, v := range c.Labels {
		if strings.TrimSpace(v) == "" {
			continue
		}
		lower := strings.ToLower(strings.TrimSpace(k))
		if strings.HasPrefix(lower, "com.docker.compose.") ||
			strings.HasPrefix(lower, "nerdctl/compose.") ||
			strings.HasPrefix(lower, "io.podman.compose.") {
			return true
		}
	}
	return false
}

// IsOrchestrated reports whether c is a service, infra, pod, or swarm/stack container.
func (c Container) IsOrchestrated() bool {
	if c.IsService || c.IsInfra || strings.TrimSpace(c.Pod) != "" || strings.TrimSpace(c.PodName) != "" {
		return true
	}
	for k, v := range c.Labels {
		if strings.TrimSpace(v) == "" {
			continue
		}
		lower := strings.ToLower(strings.TrimSpace(k))
		if strings.HasPrefix(lower, "com.docker.swarm.") || strings.HasPrefix(lower, "com.docker.stack.") {
			return true
		}
	}
	return false
}

// AdmissionError enforces the standalone non-Compose, non-Kubernetes boundary.
func (c Container) AdmissionError() error {
	if c.IsKubernetes() {
		return ErrKubernetes
	}
	if c.IsCompose() {
		return ErrCompose
	}
	if c.IsOrchestrated() {
		return ErrOrchestrated
	}
	if c.AutoRemove {
		return ErrAutoRemove
	}
	return nil
}

// Client abstracts nerdctl container operations for providers and tests.
type Client interface {
	Inspect(context.Context, string) (Container, error)
	List(context.Context) ([]Container, error)
	ListIDs(context.Context) ([]string, error)
	// Stop calls beforeSend after preflight and immediately before starting the CLI.
	Stop(context.Context, Identity, func(Container) error) error
	Start(context.Context, Identity) error
	Remove(context.Context, Identity, func([]string) error) (reclaimed bool, err error)
}

// CLI invokes the nerdctl executable via os/exec without invoking a shell.
type CLI struct {
	Executable string
	Timeout    time.Duration
	target     *Target
}

func (c CLI) run(ctx context.Context, args ...string) ([]byte, error) {
	return c.runBefore(ctx, nil, args...)
}

func (c CLI) runBefore(ctx context.Context, beforeSend func() error, args ...string) ([]byte, error) {
	timeout := c.commandTimeout(args[0])
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	executable := c.Executable
	if executable == "" {
		executable = "nerdctl"
	}
	cmd := exec.CommandContext(ctx, executable, c.arguments(args)...)
	if c.target != nil {
		cmd.Env = targetEnvironment(c.target)
	} else {
		cmd.Env = cleanEmptyTargetEnv()
	}
	containercli.HideWindow(cmd)
	cmd.WaitDelay = time.Second
	if beforeSend != nil {
		if err := beforeSend(); err != nil {
			return nil, errors.Join(ErrNotSent, err)
		}
	}
	out, err := cmd.Output()
	if err != nil && cmd.Process == nil && beforeSend != nil {
		return nil, errors.Join(ErrNotSent, err)
	}
	return out, classifyExecError(ctx, args, err)
}

func (c CLI) commandTimeout(verb string) time.Duration {
	if c.Timeout > 0 {
		return c.Timeout
	}
	if verb == "stop" {
		return StopTimeout
	}
	return Timeout
}

func classifyExecError(ctx context.Context, args []string, err error) error {
	if ctx.Err() != nil {
		return fmt.Errorf("nerdctl %s: %w: %w", args[0], ErrUnavailable, ctx.Err())
	}
	if err == nil {
		return nil
	}
	var exit *exec.ExitError
	if len(args) == 4 && args[0] == "container" && args[1] == "inspect" && args[2] == "--" && errors.As(err, &exit) {
		if isNotFoundStderr(string(exit.Stderr), args[3]) {
			return ErrNotFound
		}
	}
	return fmt.Errorf("nerdctl %s: %w: %w%s", args[0], ErrUnavailable, err, errorSummary(err))
}

var containerdContainerNotFound = regexp.MustCompile(`\bcontainer\s+\\?"([^"\\]+)\\?"\s+in\s+namespace\s+(?:\\?"[^"\\]+\\?"|[^\s":\\]+)\s*:\s*not\s+found\b`)

func isNotFoundStderr(stderr, ref string) bool {
	lower := strings.ToLower(strings.TrimSpace(stderr))
	if strings.Contains(lower, "executable file not found") || strings.Contains(lower, "containerd.sock") {
		return false
	}
	lowerRef := strings.ToLower(ref)
	if m := containerdContainerNotFound.FindStringSubmatch(lower); len(m) == 2 {
		return lowerRef == "" || m[1] == lowerRef
	}
	definite := strings.Contains(lower, "no such container") ||
		strings.Contains(lower, "no such object") ||
		strings.Contains(lower, "no container found") ||
		strings.Contains(lower, "no container with name or id")
	if !definite {
		return false
	}
	return lowerRef == "" || strings.Contains(lower, lowerRef)
}

func (c CLI) Available(ctx context.Context) error {
	_, err := c.bind(ctx)
	return err
}

func (c CLI) Inspect(ctx context.Context, ref string) (Container, error) {
	bound, err := c.bind(ctx)
	if err != nil {
		return Container{}, err
	}
	got, err := bound.inspect(ctx, ref)
	if errors.Is(err, ErrNotFound) {
		if _, targetErr := bound.bind(ctx); targetErr != nil {
			return Container{}, targetErr
		}
	}
	return got, err
}

func (c CLI) inspect(ctx context.Context, ref string) (Container, error) {
	rows, err := c.inspectAll(ctx, []string{ref})
	if err != nil {
		return Container{}, err
	}
	if len(rows) != 1 {
		return Container{}, errors.New("nerdctl inspect did not return exactly one container")
	}
	return rows[0], nil
}

func (c CLI) List(ctx context.Context) ([]Container, error) {
	bound, err := c.bind(ctx)
	if err != nil {
		return nil, err
	}
	ids, err := bound.listIDs(ctx)
	if err != nil {
		return nil, err
	}
	var rows []Container
	for batch := range slices.Chunk(ids, 100) {
		got, err := bound.inspectAll(ctx, batch)
		if err != nil {
			return nil, err
		}
		if len(got) != len(batch) {
			return nil, ErrIdentity
		}
		for i, row := range got {
			if row.ID != batch[i] {
				return nil, ErrIdentity
			}
		}
		rows = append(rows, got...)
	}
	return rows, nil
}

func (c CLI) verified(ctx context.Context, want Identity) (Container, error) {
	if !want.Valid() {
		return Container{}, ErrIdentity
	}
	got, err := c.inspect(ctx, want.ID)
	if err != nil {
		return Container{}, err
	}
	if !got.Same(want) {
		return Container{}, ErrIdentity
	}
	if err := got.verifyObservedNamespace(want.Target.Namespace); err != nil {
		return Container{}, err
	}
	return got, nil
}

func (c CLI) Stop(ctx context.Context, want Identity, beforeSend func(Container) error) error {
	if !want.Valid() {
		return errors.Join(ErrNotSent, ErrIdentity)
	}
	ctx = WithTarget(ctx, want.Target)
	bound, err := c.bind(ctx)
	if err != nil {
		return errors.Join(ErrNotSent, err)
	}
	got, err := bound.verified(ctx, want)
	if err != nil {
		return errors.Join(ErrNotSent, err)
	}
	if err := got.AdmissionError(); err != nil {
		return errors.Join(ErrNotSent, err)
	}
	if err := bound.noNameCollision(ctx, want); err != nil {
		return errors.Join(ErrNotSent, err)
	}
	stop := bound.forStop(got)
	_, err = stop.runBefore(ctx, func() error {
		if beforeSend != nil {
			return beforeSend(got)
		}
		return nil
	}, "stop", "--", want.ID)
	if errors.Is(err, ErrNotSent) {
		return err
	}
	return bound.afterAction(ctx, want, false, err)
}

func (c CLI) Start(ctx context.Context, want Identity) error {
	if !want.Valid() {
		return ErrIdentity
	}
	ctx = WithTarget(ctx, want.Target)
	bound, err := c.bind(ctx)
	if err != nil {
		return err
	}
	got, err := bound.verified(ctx, want)
	if err != nil {
		return err
	}
	if err := got.AdmissionError(); err != nil {
		return err
	}
	if err := bound.noNameCollision(ctx, want); err != nil {
		return err
	}
	_, err = bound.run(ctx, "start", "--", want.ID)
	return bound.afterAction(ctx, want, false, err)
}

func (c CLI) Remove(ctx context.Context, want Identity, beforeSend func([]string) error) (bool, error) {
	if !want.Valid() {
		return false, ErrIdentity
	}
	ctx = WithTarget(ctx, want.Target)
	bound, err := c.bind(ctx)
	if err != nil {
		return false, err
	}
	before, err := bound.listIDs(ctx)
	if err != nil {
		return false, err
	}
	got, err := bound.verified(ctx, want)
	if err != nil {
		return false, err
	}
	if err := got.AdmissionError(); err != nil {
		return false, err
	}
	if reclaimed, err := got.Reclaimed(want); reclaimed || err != nil {
		return reclaimed, err
	}
	if err := bound.noNameCollision(ctx, want); err != nil {
		return false, err
	}
	_, err = bound.runBefore(ctx, func() error {
		if beforeSend != nil {
			return beforeSend(before)
		}
		return nil
	}, "rm", "--", want.ID)
	if errors.Is(err, ErrNotSent) {
		return false, err
	}
	// nerdctl itself refuses a concurrent start: rm never receives --force or --volumes.
	err = bound.afterAction(ctx, want, true, err)
	after, listErr := bound.listIDs(ctx)
	if listErr == nil {
		listErr = CheckRemoval(before, after, want.ID)
	}
	return false, errors.Join(err, listErr)
}
