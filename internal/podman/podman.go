// Package podman adapts the Podman CLI for standalone non-Pod containers
// without touching pods, images, volumes, build caches, or Podman Machine VMs.
package podman

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/containercli"
	"github.com/woodfishhhh/obituary/internal/core/extres"
)

const (
	// KindContainer is the external-resource kind identifier for standalone Podman containers.
	KindContainer = "podman-container"
	// Timeout bounds ordinary Podman CLI inspection and lifecycle calls.
	Timeout = 5 * time.Second
	// StopTimeout bounds podman stop when a container does not declare its own timeout.
	StopTimeout = 35 * time.Second
)

var (
	ErrIdentity    = fmt.Errorf("podman container identity changed or is invalid: %w", extres.ErrIdentity)
	ErrNotFound    = fmt.Errorf("podman container not found: %w", extres.ErrNotFound)
	ErrAutoRemove  = fmt.Errorf("podman container has AutoRemove enabled; stopping it would delete its writable layer: %w", extres.ErrUnsupported)
	ErrPodMember   = fmt.Errorf("podman container belongs to a pod; only standalone non-pod containers are supported: %w", extres.ErrUnsupported)
	ErrUnavailable = fmt.Errorf("podman unavailable: %w", extres.ErrUnavailable)
)

// Identity is immutable across renames and pins a standalone Podman container
// to its originating Podman engine and storage root.
type Identity struct {
	StartedAt string    `json:"startedAt,omitempty"` // Run observed at stop; not part of immutable identity.
	Target    *Target   `json:"target,omitempty"`
	ID        string    `json:"id"`
	Created   time.Time `json:"created"`
	Name      string    `json:"name"`
	ShortID   string    `json:"shortId"`
}

func (id Identity) Valid() bool {
	return containercli.ValidFullID(id.ID) && !id.Created.IsZero() && (id.Target == nil || id.Target.Valid())
}

func (id Identity) Display() string { return "podman:" + id.Name + " (" + id.ShortID + ")" }

func (id Identity) Same(other Identity) bool {
	return id.ID == other.ID && id.Created.Equal(other.Created) && sameTarget(id.Target, other.Target)
}

// Container holds the live inspection fields needed for standalone Podman
// container lifecycle decisions.
type Container struct {
	Identity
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

// InPod reports whether the container is a member of or infra/service container
// for a Podman Pod or kube play service.
func (c Container) InPod() bool {
	return strings.TrimSpace(c.Pod) != "" || strings.TrimSpace(c.PodName) != "" || c.IsInfra || c.IsService
}

// Client abstracts Podman container operations for providers and tests.
type Client interface {
	Inspect(context.Context, string) (Container, error)
	List(context.Context) ([]Container, error)
	ListIDs(context.Context) ([]string, error)
	// Stop calls beforeSend after preflight and immediately before starting the CLI.
	Stop(context.Context, Identity, func(Container) error) error
	Start(context.Context, Identity) error
	Remove(context.Context, Identity, func([]string) error) (reclaimed bool, err error)
}

// CLI invokes the podman executable via os/exec without invoking a shell.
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
		executable = "podman"
	}
	cmd := exec.CommandContext(ctx, executable, c.arguments(args)...)
	if c.target != nil {
		cmd.Env = targetEnvironment()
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
		return fmt.Errorf("podman %s: %w: %w", args[0], ErrUnavailable, ctx.Err())
	}
	if err == nil {
		return nil
	}
	var exit *exec.ExitError
	if len(args) == 4 && args[0] == "container" && args[1] == "inspect" && errors.As(err, &exit) {
		if isNotFoundStderr(string(exit.Stderr), args[3]) {
			return ErrNotFound
		}
	}
	return fmt.Errorf("podman %s: %w: %w%s", args[0], ErrUnavailable, err, errorSummary(err))
}

func isNotFoundStderr(stderr, ref string) bool {
	lower := strings.ToLower(strings.TrimSpace(stderr))
	if !strings.Contains(lower, "no such container") && !strings.Contains(lower, "no such object") && !strings.Contains(lower, "no container with name or id") {
		return false
	}
	return ref == "" || strings.Contains(lower, strings.ToLower(ref))
}

type inspection struct {
	ID        string `json:"Id"`
	Created   time.Time
	Name      string
	Pod       string
	PodName   string
	IsInfra   bool
	IsService bool
	State     struct {
		Running   bool
		StartedAt *time.Time
	}
	Config struct {
		Labels      map[string]string
		StopTimeout *int
	}
	HostConfig struct{ AutoRemove bool }
	Mounts     []struct {
		Type   string
		Source string
		Name   string
	}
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
		return Container{}, errors.New("podman inspect did not return exactly one container")
	}
	return rows[0], nil
}

func (c CLI) inspectAll(ctx context.Context, refs []string) ([]Container, error) {
	out, err := c.run(ctx, append([]string{"container", "inspect", "--"}, refs...)...)
	if err != nil {
		return nil, err
	}
	var rows []inspection
	if err := json.Unmarshal(out, &rows); err != nil {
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

func (c CLI) decodeInspection(row inspection) (Container, error) {
	id := Identity{Target: c.target, ID: row.ID, Created: row.Created, Name: strings.TrimPrefix(row.Name, "/")}
	if !id.Valid() {
		return Container{}, ErrIdentity
	}
	id.ShortID = id.ID[:12]
	if row.State.StartedAt != nil && !row.State.StartedAt.IsZero() {
		id.StartedAt = row.State.StartedAt.UTC().Format(time.RFC3339Nano)
	}
	result := Container{
		Identity:    id,
		StopTimeout: row.Config.StopTimeout,
		Running:     row.State.Running,
		AutoRemove:  row.HostConfig.AutoRemove,
		Pod:         row.Pod,
		PodName:     row.PodName,
		IsInfra:     row.IsInfra,
		IsService:   row.IsService,
		Labels:      row.Config.Labels,
	}
	for _, mount := range row.Mounts {
		switch mount.Type {
		case "bind":
			result.Binds = append(result.Binds, mount.Source)
		case "volume":
			if mount.Name != "" {
				result.Volumes = append(result.Volumes, mount.Name)
			}
		}
	}
	return result, nil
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
	return containercli.ListBatched(ctx, ids, bound.inspectAll, func(row Container) string { return row.ID }, ErrIdentity)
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
	return got, nil
}

func (c CLI) lifecycleOps(ctx context.Context, want Identity) containercli.LifecycleOps[Container] {
	return containercli.LifecycleOps[Container]{
		ID:         want.ID,
		ErrNotSent: ErrNotSent,
		ListIDs:    func() ([]string, error) { return c.listIDs(ctx) },
		Verify:     func() (Container, error) { return c.verified(ctx, want) },
		Admit: func(got Container) error {
			if got.InPod() {
				return ErrPodMember
			}
			if got.AutoRemove {
				return ErrAutoRemove
			}
			return nil
		},
		Reclaimed:   func(got Container) (bool, error) { return got.Reclaimed(want) },
		NoCollision: func() error { return c.noNameCollision(ctx, want) },
		RunStop: func(got Container, pre func() error) error {
			_, err := c.forStop(got).runBefore(ctx, pre, "stop", "--", want.ID)
			return err
		},
		RunStart: func() error {
			_, err := c.run(ctx, "start", "--", want.ID)
			return err
		},
		RunRemove: func(pre func() error) error {
			_, err := c.runBefore(ctx, pre, "rm", "--", want.ID)
			return err
		},
		AfterAction: func(removed bool, err error) error { return c.afterAction(ctx, want, removed, err) },
		CheckRem:    func(before, after []string) error { return CheckRemoval(before, after, want.ID) },
	}
}

func (c CLI) Stop(ctx context.Context, want Identity, beforeSend func(Container) error) error {
	bound, err := c.bind(WithTarget(ctx, want.Target))
	if err != nil {
		return errors.Join(ErrNotSent, err)
	}
	return containercli.RunStop(bound.lifecycleOps(ctx, want), beforeSend)
}

func (c CLI) Start(ctx context.Context, want Identity) error {
	bound, err := c.bind(WithTarget(ctx, want.Target))
	if err != nil {
		return err
	}
	return containercli.RunStart(bound.lifecycleOps(ctx, want))
}

func (c CLI) Remove(ctx context.Context, want Identity, beforeSend func([]string) error) (bool, error) {
	bound, err := c.bind(WithTarget(ctx, want.Target))
	if err != nil {
		return false, err
	}
	return containercli.RunRemove(bound.lifecycleOps(ctx, want), beforeSend)
}
