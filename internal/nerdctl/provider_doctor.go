package nerdctl

import (
	"context"
	"errors"

	"github.com/woodfishhhh/obituary/internal/containercli"
	"github.com/woodfishhhh/obituary/internal/core/extres"
)

const (
	BlockedNerdctlUnavailable = "nerdctl-unavailable"
	CheckNerdctl              = "nerdctl"
	CheckNerdctlTargets       = "nerdctl-targets"
)

var _ extres.Doctor = (*ContainerProvider)(nil)

type availabilityChecker interface{ Available(context.Context) error }

func (p *ContainerProvider) Available(ctx context.Context) (string, error) {
	if p == nil || p.client == nil {
		return BlockedNerdctlUnavailable, ErrUnavailable
	}
	if cred, ok := extres.CredentialFromContext(ctx); ok {
		id, err := DecodeContainerCredential(cred)
		if err != nil || id.Target == nil || !id.Target.Valid() {
			return "", ErrIdentity
		}
		ctx = WithTarget(ctx, id.Target)
	}
	var err error
	if checker, ok := p.client.(availabilityChecker); ok {
		err = checker.Available(ctx)
	} else {
		_, err = p.client.ListIDs(ctx)
	}
	if errors.Is(err, ErrUnavailable) {
		return BlockedNerdctlUnavailable, err
	}
	return "", err
}

func (p *ContainerProvider) Diagnose(ctx context.Context, req extres.DiagnoseRequest) []extres.DoctorCheck {
	checks := []extres.DoctorCheck{}
	if targetCheck, ok := containercli.DiagnoseTargets(req.Records, containercli.TargetDiagSpec{
		Kind: KindContainer, Code: CheckNerdctlTargets, MissingSum: "nerdctl-targets-missing",
		MissingFmt: "%d nerdctl container references lack pinned engine/namespace target metadata",
		OKSummary:  "nerdctl-targets-ok", OKDetail: "nerdctl container endpoints, namespaces and engine identities are pinned.",
		HasValidTgt: func(c extres.Credential) bool {
			id, err := DecodeContainerCredential(c)
			return err == nil && id.Target != nil && id.Target.Valid()
		},
	}); ok {
		checks = append(checks, targetCheck)
	}
	_, err := p.Available(ctx)
	checks = append(checks, containercli.DiagnoseEngine(err, CheckNerdctl, "nerdctl-unavailable",
		"nerdctl unavailable; standalone container discovery skipped: ", "nerdctl-available",
		"Standalone nerdctl containers stop at expiry and retain their writable layers; Kubernetes (k8s.io), Compose, auto-remove containers, images and volumes are untouched.", Diagnostic))
	return checks
}
