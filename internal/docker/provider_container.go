package docker

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/woodfishhhh/obituary/internal/containercli"
	"github.com/woodfishhhh/obituary/internal/core/extres"
)

const KindContainer = "container"

var ErrReclaimed = errors.New("container was restarted since burial; kept")

type StopEvidence struct {
	StartedAt   string `json:"startedAt,omitempty"`
	Running     bool   `json:"running"`
	StopTimeout *int   `json:"stopTimeout,omitempty"`
}

type RemovalEvidence struct {
	IDs []string `json:"ids"`
}

func EncodeContainerCredential(id Identity) extres.Credential {
	return containercli.EncodeCredential(KindContainer, id.Key(), id.Display(), id)
}

func DecodeContainerCredential(cred extres.Credential) (Identity, error) {
	return containercli.DecodeCredential[Identity](cred, KindContainer, ErrIdentity)
}

type ContainerProvider struct{ client Client }

var (
	_ extres.Provider        = (*ContainerProvider)(nil)
	_ extres.RetentionPolicy = (*ContainerProvider)(nil)
)

func NewContainerProvider(client Client) *ContainerProvider {
	return &ContainerProvider{client: client}
}
func (p *ContainerProvider) Client() Client {
	if p == nil {
		return nil
	}
	return p.client
}
func (p *ContainerProvider) Kind() string                  { return KindContainer }
func (p *ContainerProvider) RequireElapsedRetention() bool { return true }
func (p *ContainerProvider) ExcludeFromRecycleMode() bool  { return true }

func (p *ContainerProvider) Validate(cred extres.Credential) error {
	if id, err := DecodeContainerCredential(cred); err != nil || !id.Valid() {
		return ErrIdentity
	}
	return nil
}

func (p *ContainerProvider) resolve(saved extres.Credential) (Identity, error) {
	want, err := DecodeContainerCredential(saved)
	if err != nil || !want.Valid() {
		return Identity{}, ErrIdentity
	}
	if p == nil || p.client == nil {
		return Identity{}, ErrUnavailable
	}
	return want, nil
}

func (p *ContainerProvider) Inspect(ctx context.Context, ref string) (extres.Credential, error) {
	if p == nil || p.client == nil {
		return extres.Credential{}, ErrUnavailable
	}
	got, err := p.client.Inspect(ctx, ref)
	if err != nil {
		return extres.Credential{}, err
	}
	if got.AutoRemove {
		return extres.Credential{}, ErrAutoRemove
	}
	if !got.Valid() {
		return extres.Credential{}, ErrIdentity
	}
	return EncodeContainerCredential(got.Identity), nil
}

func (p *ContainerProvider) Verify(ctx context.Context, saved extres.Credential) (extres.Observation, error) {
	want, err := p.resolve(saved)
	if err != nil {
		return containercli.ClassifyError(err, ErrNotFound, ErrIdentity)
	}
	got, err := p.client.Inspect(WithTarget(ctx, want.Target), want.ID)
	if err != nil {
		return containercli.ClassifyError(err, ErrNotFound, ErrIdentity)
	}
	if !got.Same(want) {
		return extres.Observation{Verdict: extres.VerdictIdentity, Detail: ErrIdentity.Error()}, ErrIdentity
	}
	updated := EncodeContainerCredential(got.Identity)
	if got.AutoRemove {
		return extres.Observation{Verdict: extres.VerdictPresent, Active: got.Running, Detail: ErrAutoRemove.Error(), Updated: &updated}, ErrAutoRemove
	}
	if want.StartedAt != "" {
		if reclaimed, err := got.Reclaimed(want); err == nil && reclaimed {
			return extres.Observation{Verdict: extres.VerdictReclaimed, Active: got.Running, Detail: ErrReclaimed.Error(), Updated: &updated}, nil
		}
	}
	return extres.Observation{Verdict: extres.VerdictPresent, Active: got.Running, Updated: &updated}, nil
}

func (p *ContainerProvider) Bury(ctx context.Context, saved extres.Credential, hooks extres.MutateHooks) (extres.GraveArtifact, error) {
	want, err := p.resolve(saved)
	if err != nil {
		return extres.GraveArtifact{}, err
	}
	var beforeSend func(Container) error
	if hooks.BeforeSend != nil {
		beforeSend = func(got Container) error {
			raw, err := json.Marshal(StopEvidence{StartedAt: got.StartedAt, Running: got.Running, StopTimeout: got.StopTimeout})
			if err != nil {
				return err
			}
			return hooks.BeforeSend("stop", raw)
		}
	}
	return extres.GraveArtifact{}, p.client.Stop(ctx, want, beforeSend)
}

func (p *ContainerProvider) Resurrect(ctx context.Context, saved extres.Credential, _ extres.GraveArtifact, _ extres.MutateHooks) error {
	want, err := p.resolve(saved)
	if err != nil {
		return err
	}
	return p.client.Start(ctx, want)
}

func (p *ContainerProvider) Purge(ctx context.Context, saved extres.Credential, _ extres.GraveArtifact, hooks extres.MutateHooks) error {
	want, err := p.resolve(saved)
	if err != nil {
		return err
	}
	reclaimed, err := p.client.Remove(ctx, want, containercli.RemovalBeforeSend(hooks))
	if err != nil {
		return err
	}
	if reclaimed {
		return ErrReclaimed
	}
	return nil
}

func (p *ContainerProvider) ListIDs(ctx context.Context, saved extres.Credential) ([]string, error) {
	want, err := p.resolve(saved)
	if err != nil {
		return nil, err
	}
	return p.client.ListIDs(WithTarget(ctx, want.Target))
}
