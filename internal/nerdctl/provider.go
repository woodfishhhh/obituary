package nerdctl

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/woodfishhhh/obituary/internal/core/extres"
)

// EncodeContainerCredential serializes a nerdctl container identity into an
// immutable extres.Credential without dropping any identity or target fields.
func EncodeContainerCredential(id Identity) extres.Credential {
	payload, _ := json.Marshal(id)
	return extres.Credential{
		Kind:    KindContainer,
		Key:     id.Key(),
		Display: id.Display(),
		Payload: payload,
	}
}

// DecodeContainerCredential restores a nerdctl container identity from cred.
func DecodeContainerCredential(cred extres.Credential) (Identity, error) {
	if cred.Kind != "" && cred.Kind != KindContainer || len(cred.Payload) == 0 {
		return Identity{}, ErrIdentity
	}
	var id Identity
	if err := json.Unmarshal(cred.Payload, &id); err != nil {
		return Identity{}, fmt.Errorf("%w: %w", ErrIdentity, err)
	}
	return id, nil
}

// ContainerProvider adapts a nerdctl.Client to extres.Provider and optional
// lifecycle, discovery, and diagnostic capabilities for standalone non-Compose,
// non-Kubernetes containers.
type ContainerProvider struct {
	client Client
}

var (
	_ extres.Provider           = (*ContainerProvider)(nil)
	_ extres.RetentionPolicy    = (*ContainerProvider)(nil)
	_ extres.IdentityMatcher    = (*ContainerProvider)(nil)
	_ extres.RemovalVerifier    = (*ContainerProvider)(nil)
	_ extres.AvailabilityScoper = (*ContainerProvider)(nil)
)

// NewContainerProvider wraps client as an extres.Provider for standalone nerdctl containers.
func NewContainerProvider(client Client) *ContainerProvider {
	return &ContainerProvider{client: client}
}

// Client returns the wrapped nerdctl client.
func (p *ContainerProvider) Client() Client {
	if p == nil {
		return nil
	}
	return p.client
}

// Kind implements extres.Provider.
func (p *ContainerProvider) Kind() string { return KindContainer }

// RequireElapsedRetention implements extres.RetentionPolicy.
func (p *ContainerProvider) RequireElapsedRetention() bool { return true }

// ExcludeFromRecycleMode implements extres.RetentionPolicy.
func (p *ContainerProvider) ExcludeFromRecycleMode() bool { return true }

// Validate checks in memory that cred carries a valid 64-hex container ID,
// non-Kubernetes target, and matching key.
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

// SameIdentity implements extres.IdentityMatcher across mutable display or StartedAt updates.
func (p *ContainerProvider) SameIdentity(a, b extres.Credential) bool {
	left, err := DecodeContainerCredential(a)
	if err != nil || !left.Valid() {
		return false
	}
	right, err := DecodeContainerCredential(b)
	if err != nil || !right.Valid() {
		return false
	}
	return left.Same(right)
}

// AvailabilityScope implements extres.AvailabilityScoper so proposal views cache
// probes per pinned nerdctl target and namespace.
func (p *ContainerProvider) AvailabilityScope(cred extres.Credential) string {
	id, err := DecodeContainerCredential(cred)
	if err != nil || id.Target == nil {
		return ""
	}
	return id.Target.ScopeKey()
}

// Inspect resolves ref on the active nerdctl engine and rejects Kubernetes,
// Compose, orchestrated/service, and --rm containers.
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

// Verify re-inspects saved on its pinned target and classifies its live state.
func (p *ContainerProvider) Verify(ctx context.Context, saved extres.Credential) (extres.Observation, error) {
	want, err := DecodeContainerCredential(saved)
	if err != nil || !want.Valid() {
		return extres.Observation{Verdict: extres.VerdictIdentity, Detail: ErrIdentity.Error()}, ErrIdentity
	}
	if isKubernetesNamespace(want.Target.Namespace) {
		return extres.Observation{Verdict: extres.VerdictIdentity, Detail: ErrKubernetes.Error()}, ErrKubernetes
	}
	if p == nil || p.client == nil {
		return extres.Observation{Verdict: extres.VerdictUnavailable, Detail: ErrUnavailable.Error()}, ErrUnavailable
	}
	got, err := p.client.Inspect(WithTarget(ctx, want.Target), want.ID)
	if err != nil {
		return classifyContainerError(err)
	}
	if !got.Same(want) {
		return extres.Observation{Verdict: extres.VerdictIdentity, Detail: ErrIdentity.Error()}, ErrIdentity
	}
	if err := got.verifyObservedNamespace(want.Target.Namespace); err != nil {
		return extres.Observation{Verdict: extres.VerdictIdentity, Detail: err.Error()}, err
	}
	return observeContainer(want, got)
}

func classifyContainerError(err error) (extres.Observation, error) {
	if errors.Is(err, ErrNotFound) {
		return extres.Observation{Verdict: extres.VerdictNotFound, Detail: err.Error()}, nil
	}
	if errors.Is(err, ErrIdentity) {
		return extres.Observation{Verdict: extres.VerdictIdentity, Detail: err.Error()}, err
	}
	return extres.Observation{Verdict: extres.VerdictUnavailable, Detail: err.Error()}, err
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

// Bury stops the pinned standalone container, forwarding pre-send evidence through hooks.
func (p *ContainerProvider) Bury(ctx context.Context, saved extres.Credential, hooks extres.MutateHooks) (extres.GraveArtifact, error) {
	want, err := DecodeContainerCredential(saved)
	if err != nil || !want.Valid() {
		return extres.GraveArtifact{}, ErrIdentity
	}
	if want.Target != nil && isKubernetesNamespace(want.Target.Namespace) {
		return extres.GraveArtifact{}, ErrKubernetes
	}
	if p == nil || p.client == nil {
		return extres.GraveArtifact{}, ErrUnavailable
	}
	var beforeSend func(Container) error
	if hooks.BeforeSend != nil {
		beforeSend = func(got Container) error {
			return emitStopEvidence(want, got, hooks.BeforeSend)
		}
	}
	return extres.GraveArtifact{}, p.client.Stop(ctx, want, beforeSend)
}

func emitStopEvidence(want Identity, got Container, hook func(string, json.RawMessage) error) error {
	next := want
	if got.StartedAt != "" {
		next.StartedAt = got.StartedAt
	}
	updated := EncodeContainerCredential(next)
	raw, err := json.Marshal(extres.StopEvidence{
		StartedAt:   got.StartedAt,
		Running:     got.Running,
		StopTimeout: got.StopTimeout,
		StopWait:    got.StopWait(),
		Updated:     &updated,
	})
	if err != nil {
		return err
	}
	return hook("stop", raw)
}

// Resurrect starts the pinned standalone container on its original nerdctl target.
func (p *ContainerProvider) Resurrect(ctx context.Context, saved extres.Credential, _ extres.GraveArtifact, _ extres.MutateHooks) error {
	want, err := DecodeContainerCredential(saved)
	if err != nil || !want.Valid() {
		return ErrIdentity
	}
	if want.Target != nil && isKubernetesNamespace(want.Target.Namespace) {
		return ErrKubernetes
	}
	if p == nil || p.client == nil {
		return ErrUnavailable
	}
	return p.client.Start(ctx, want)
}

// Purge removes the pinned stopped container, recording pre-removal IDs via hooks.
func (p *ContainerProvider) Purge(ctx context.Context, saved extres.Credential, _ extres.GraveArtifact, hooks extres.MutateHooks) error {
	want, err := DecodeContainerCredential(saved)
	if err != nil || !want.Valid() {
		return ErrIdentity
	}
	if want.Target != nil && isKubernetesNamespace(want.Target.Namespace) {
		return ErrKubernetes
	}
	if p == nil || p.client == nil {
		return ErrUnavailable
	}
	var beforeSend func([]string) error
	if hooks.BeforeSend != nil {
		beforeSend = func(ids []string) error {
			raw, marshalErr := json.Marshal(extres.RemovalEvidence{IDs: ids})
			if marshalErr != nil {
				return marshalErr
			}
			return hooks.BeforeSend("rm", raw)
		}
	}
	reclaimed, err := p.client.Remove(ctx, want, beforeSend)
	if err != nil {
		return err
	}
	if reclaimed {
		return ErrReclaimed
	}
	return nil
}

// CheckRemoval implements extres.RemovalVerifier for post-crash collateral verification.
func (p *ContainerProvider) CheckRemoval(ctx context.Context, saved extres.Credential, beforeIDs []string) error {
	want, err := DecodeContainerCredential(saved)
	if err != nil || !want.Valid() {
		return ErrIdentity
	}
	if isKubernetesNamespace(want.Target.Namespace) {
		return ErrKubernetes
	}
	if p == nil || p.client == nil {
		return ErrUnavailable
	}
	after, err := p.client.ListIDs(WithTarget(ctx, want.Target))
	if err != nil {
		return err
	}
	return CheckRemoval(beforeIDs, after, want.ID)
}
