package nerdctl

import (
	"context"
	"errors"

	"github.com/woodfishhhh/obituary/internal/containercli"
	"github.com/woodfishhhh/obituary/internal/core/extres"
)

func EncodeContainerCredential(id Identity) extres.Credential {
	return containercli.EncodeCredential(KindContainer, id.Key(), id.Display(), id)
}

func DecodeContainerCredential(cred extres.Credential) (Identity, error) {
	return containercli.DecodeCredential[Identity](cred, KindContainer, ErrIdentity)
}

type ContainerProvider struct{ client Client }

var (
	_ extres.Provider           = (*ContainerProvider)(nil)
	_ extres.RetentionPolicy    = (*ContainerProvider)(nil)
	_ extres.IdentityMatcher    = (*ContainerProvider)(nil)
	_ extres.RemovalVerifier    = (*ContainerProvider)(nil)
	_ extres.AvailabilityScoper = (*ContainerProvider)(nil)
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
	id, err := DecodeContainerCredential(cred)
	if err != nil || !id.Valid() {
		return ErrIdentity
	}
	if id.Target != nil && isKubernetesNamespace(id.Target.Namespace) {
		return ErrKubernetes
	}
	if cred.Key != "" && cred.Key != id.Key() {
		return ErrIdentity
	}
	return nil
}

func (p *ContainerProvider) SameIdentity(a, b extres.Credential) bool {
	left, err1 := DecodeContainerCredential(a)
	right, err2 := DecodeContainerCredential(b)
	return err1 == nil && err2 == nil && left.Valid() && right.Valid() && left.Same(right)
}

func (p *ContainerProvider) AvailabilityScope(cred extres.Credential) string {
	if id, err := DecodeContainerCredential(cred); err == nil && id.Target != nil {
		return id.Target.ScopeKey()
	}
	return ""
}

func (p *ContainerProvider) resolve(saved extres.Credential) (Identity, error) {
	want, err := DecodeContainerCredential(saved)
	if err != nil || !want.Valid() {
		return Identity{}, ErrIdentity
	}
	if want.Target != nil && isKubernetesNamespace(want.Target.Namespace) {
		return Identity{}, ErrKubernetes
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
	if err := got.AdmissionError(); err != nil {
		return extres.Credential{}, err
	}
	if !got.Valid() {
		return extres.Credential{}, ErrIdentity
	}
	if err := got.verifyObservedNamespace(got.Target.Namespace); err != nil {
		return extres.Credential{}, err
	}
	return EncodeContainerCredential(got.Identity), nil
}

func (p *ContainerProvider) Verify(ctx context.Context, saved extres.Credential) (extres.Observation, error) {
	want, err := p.resolve(saved)
	if err != nil {
		if errors.Is(err, ErrKubernetes) {
			return extres.Observation{Verdict: extres.VerdictIdentity, Detail: ErrKubernetes.Error()}, ErrKubernetes
		}
		return containercli.ClassifyError(err, ErrNotFound, ErrIdentity)
	}
	got, err := p.client.Inspect(WithTarget(ctx, want.Target), want.ID)
	if err != nil {
		return containercli.ClassifyError(err, ErrNotFound, ErrIdentity)
	}
	if !got.Same(want) {
		return extres.Observation{Verdict: extres.VerdictIdentity, Detail: ErrIdentity.Error()}, ErrIdentity
	}
	if err := got.verifyObservedNamespace(want.Target.Namespace); err != nil {
		return extres.Observation{Verdict: extres.VerdictIdentity, Detail: err.Error()}, err
	}
	return observeContainer(want, got)
}

func observeContainer(want Identity, got Container) (extres.Observation, error) {
	updated := EncodeContainerCredential(got.Identity)
	if err := got.AdmissionError(); err != nil {
		verdict := extres.VerdictIdentity
		if errors.Is(err, ErrAutoRemove) {
			verdict = extres.VerdictPresent
		}
		return extres.Observation{Verdict: verdict, Active: got.Running, Detail: err.Error(), Updated: &updated}, err
	}
	reclaimed, err := got.Reclaimed(want)
	if err != nil {
		return extres.Observation{Verdict: extres.VerdictUnavailable, Active: got.Running, Detail: err.Error(), Updated: &updated}, err
	}
	if reclaimed {
		return extres.Observation{Verdict: extres.VerdictReclaimed, Active: got.Running, Detail: ErrReclaimed.Error(), Updated: &updated}, nil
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
			next := want
			if got.StartedAt != "" {
				next.StartedAt = got.StartedAt
			}
			return containercli.EmitStopEvidence(got.StartedAt, got.Running, got.StopTimeout, got.StopWait(), EncodeContainerCredential(next), hooks.BeforeSend)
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

func (p *ContainerProvider) CheckRemoval(ctx context.Context, saved extres.Credential, beforeIDs []string) error {
	want, err := p.resolve(saved)
	if err != nil {
		return err
	}
	after, err := p.client.ListIDs(WithTarget(ctx, want.Target))
	if err != nil {
		return err
	}
	return CheckRemoval(beforeIDs, after, want.ID)
}
