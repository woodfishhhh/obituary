package nerdctl

import (
	"context"

	"github.com/woodfishhhh/obituary/internal/containercli"
	"github.com/woodfishhhh/obituary/internal/core/extres"
)

var _ extres.Discoverer = (*ContainerProvider)(nil)

func (p *ContainerProvider) Discover(ctx context.Context, window extres.SessionWindow) ([]extres.Candidate, error) {
	if p == nil || p.client == nil {
		return nil, ErrUnavailable
	}
	rows, err := p.client.List(ctx)
	if err != nil {
		return nil, err
	}
	var out []extres.Candidate
	for _, row := range rows {
		if row.AdmissionError() != nil || !row.Valid() || row.verifyObservedNamespace(row.Target.Namespace) != nil || !containercli.WithinSessionWindow(row.Created, window, true) {
			continue
		}
		owner, reason, err := AttributeContainer(row, window.FindProject)
		if err != nil {
			return nil, err
		}
		if owner != "" && reason != "" {
			out = append(out, extres.Candidate{Credential: EncodeContainerCredential(row.Identity), Project: owner, Reason: reason, CreatedAt: row.Created})
		}
	}
	return out, nil
}

func AttributeContainer(row Container, findProject func(string) (string, bool, error)) (string, string, error) {
	if row.AdmissionError() != nil {
		return "", "", nil
	}
	return containercli.AttributeBinds(row.Binds, findProject)
}
