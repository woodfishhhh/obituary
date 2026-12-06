package podman

import (
	"context"
	"errors"

	"github.com/woodfishhhh/obituary/internal/containercli"
	"github.com/woodfishhhh/obituary/internal/core/extres"
)

const (
	BlockedPodmanUnavailable = "podman-unavailable"
	CheckPodman              = "podman"
	CheckPodmanTargets       = "podman-targets"
)

var _ extres.Doctor = (*ContainerProvider)(nil)

type availabilityChecker interface{ Available(context.Context) error }

func (p *ContainerProvider) Available(ctx context.Context) (string, error) {
	if p == nil || p.client == nil {
		return BlockedPodmanUnavailable, ErrUnavailable
	}
	if cred, ok := extres.CredentialFromContext(ctx); ok {
		if id, err := DecodeContainerCredential(cred); err == nil && id.Target != nil {
			ctx = WithTarget(ctx, id.Target)
		}
	}
	var err error
	if checker, ok := p.client.(availabilityChecker); ok {
		err = checker.Available(ctx)
	} else {
		_, err = p.client.ListIDs(ctx)
	}
	if errors.Is(err, ErrUnavailable) {
		return BlockedPodmanUnavailable, err
	}
	return "", err
}

func (p *ContainerProvider) Diagnose(ctx context.Context, req extres.DiagnoseRequest) []extres.DoctorCheck {
	checks := []extres.DoctorCheck{}
	if targetCheck, ok := containercli.DiagnoseTargets(req.Records, containercli.TargetDiagSpec{
		Kind: KindContainer, Code: CheckPodmanTargets, MissingSum: "podman-targets-missing",
		MissingFmt: "%d Podman container references lack pinned engine/storage target metadata",
		OKSummary:  "podman-targets-ok", OKDetail: "Podman container endpoints and storage identities are pinned.",
		HasValidTgt: func(c extres.Credential) bool {
			id, err := DecodeContainerCredential(c)
			return err == nil && id.Target != nil && id.Target.Valid()
		},
	}); ok {
		checks = append(checks, targetCheck)
	}
	_, err := p.Available(ctx)
	checks = append(checks, containercli.DiagnoseEngine(err, CheckPodman, "podman-unavailable",
		"Podman unavailable; standalone container discovery skipped: ", "podman-available",
		"Standalone Podman containers stop at expiry and retain their writable layers; pods, auto-remove containers, images and volumes are untouched.", Diagnostic))
	return checks
}
