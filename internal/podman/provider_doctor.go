package podman

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/woodfishhhh/obituary/internal/core/extres"
)

const (
	// BlockedPodmanUnavailable is the proposal-view blocked code when Podman cannot be reached.
	BlockedPodmanUnavailable = "podman-unavailable"
	// CheckPodman is the doctor check ID for Podman engine reachability and safety scope.
	CheckPodman = "podman"
	// CheckPodmanTargets is the doctor check ID for pinned Podman engine/storage metadata.
	CheckPodmanTargets = "podman-targets"
)

var _ extres.Doctor = (*ContainerProvider)(nil)

type availabilityChecker interface {
	Available(context.Context) error
}

// Available checks Podman reachability on the active or credential-pinned target.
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

// Diagnose reports Podman engine reachability and, when Podman records exist,
// whether every record carries a pinned engine target.
func (p *ContainerProvider) Diagnose(ctx context.Context, req extres.DiagnoseRequest) []extres.DoctorCheck {
	checks := []extres.DoctorCheck{}
	if targetCheck, ok := diagnosePodmanTargets(req); ok {
		checks = append(checks, targetCheck)
	}
	checks = append(checks, p.diagnosePodmanEngine(ctx))
	return checks
}

func diagnosePodmanTargets(req extres.DiagnoseRequest) (extres.DoctorCheck, bool) {
	total, unpinned := countPodmanTargets(req.Records)
	if total == 0 {
		return extres.DoctorCheck{}, false
	}
	if unpinned > 0 {
		return extres.DoctorCheck{
			Code:    CheckPodmanTargets,
			Status:  "WARN",
			Summary: "podman-targets-missing",
			Detail:  fmt.Sprintf("%d Podman container references lack pinned engine/storage target metadata", unpinned),
			Data:    map[string]string{"count": strconv.Itoa(unpinned)},
		}, true
	}
	return extres.DoctorCheck{
		Code:    CheckPodmanTargets,
		Status:  "PASS",
		Summary: "podman-targets-ok",
		Detail:  "Podman container endpoints and storage identities are pinned.",
	}, true
}

func countPodmanTargets(records []extres.ResourceRecord) (total, unpinned int) {
	for _, rec := range records {
		if rec.Kind != KindContainer {
			continue
		}
		total++
		id, err := DecodeContainerCredential(rec.Credential)
		if err != nil || id.Target == nil || !id.Target.Valid() {
			unpinned++
		}
	}
	return total, unpinned
}

func (p *ContainerProvider) diagnosePodmanEngine(ctx context.Context) extres.DoctorCheck {
	_, err := p.Available(ctx)
	if err != nil {
		diag := Diagnostic(err)
		return extres.DoctorCheck{
			Code:    CheckPodman,
			Status:  "INFO",
			Summary: "podman-unavailable",
			Detail:  "Podman unavailable; standalone container discovery skipped: " + diag,
			Data:    map[string]string{"diagnostic": diag},
		}
	}
	return extres.DoctorCheck{
		Code:    CheckPodman,
		Status:  "PASS",
		Summary: "podman-available",
		Detail:  "Standalone Podman containers stop at expiry and retain their writable layers; pods, auto-remove containers, images and volumes are untouched.",
	}
}
