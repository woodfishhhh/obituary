package nerdctl

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/woodfishhhh/obituary/internal/core/extres"
)

const (
	// BlockedNerdctlUnavailable is the proposal-view blocked code when nerdctl cannot be reached.
	BlockedNerdctlUnavailable = "nerdctl-unavailable"
	// CheckNerdctl is the doctor check ID for nerdctl engine reachability and safety scope.
	CheckNerdctl = "nerdctl"
	// CheckNerdctlTargets is the doctor check ID for pinned nerdctl engine/namespace metadata.
	CheckNerdctlTargets = "nerdctl-targets"
)

var _ extres.Doctor = (*ContainerProvider)(nil)

type availabilityChecker interface {
	Available(context.Context) error
}

// Available checks nerdctl reachability on the active or credential-pinned target.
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

// Diagnose reports nerdctl engine reachability and, when nerdctl records exist,
// whether every record carries a pinned engine and namespace target.
func (p *ContainerProvider) Diagnose(ctx context.Context, req extres.DiagnoseRequest) []extres.DoctorCheck {
	checks := []extres.DoctorCheck{}
	if targetCheck, ok := diagnoseNerdctlTargets(req); ok {
		checks = append(checks, targetCheck)
	}
	checks = append(checks, p.diagnoseNerdctlEngine(ctx))
	return checks
}

func diagnoseNerdctlTargets(req extres.DiagnoseRequest) (extres.DoctorCheck, bool) {
	total, unpinned := countNerdctlTargets(req.Records)
	if total == 0 {
		return extres.DoctorCheck{}, false
	}
	if unpinned > 0 {
		return extres.DoctorCheck{
			Code:    CheckNerdctlTargets,
			Status:  "WARN",
			Summary: "nerdctl-targets-missing",
			Detail:  fmt.Sprintf("%d nerdctl container references lack pinned engine/namespace target metadata", unpinned),
			Data:    map[string]string{"count": strconv.Itoa(unpinned)},
		}, true
	}
	return extres.DoctorCheck{
		Code:    CheckNerdctlTargets,
		Status:  "PASS",
		Summary: "nerdctl-targets-ok",
		Detail:  "nerdctl container endpoints, namespaces and engine identities are pinned.",
	}, true
}

func countNerdctlTargets(records []extres.ResourceRecord) (total, unpinned int) {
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

func (p *ContainerProvider) diagnoseNerdctlEngine(ctx context.Context) extres.DoctorCheck {
	_, err := p.Available(ctx)
	if err != nil {
		diag := Diagnostic(err)
		return extres.DoctorCheck{
			Code:    CheckNerdctl,
			Status:  "INFO",
			Summary: "nerdctl-unavailable",
			Detail:  "nerdctl unavailable; standalone container discovery skipped: " + diag,
			Data:    map[string]string{"diagnostic": diag},
		}
	}
	return extres.DoctorCheck{
		Code:    CheckNerdctl,
		Status:  "PASS",
		Summary: "nerdctl-available",
		Detail:  "Standalone nerdctl containers stop at expiry and retain their writable layers; Kubernetes (k8s.io), Compose, auto-remove containers, images and volumes are untouched.",
	}
}
