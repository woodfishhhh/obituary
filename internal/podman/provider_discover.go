package podman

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
		if row.InPod() || row.AutoRemove || !row.Valid() || !containercli.WithinSessionWindow(row.Created, window, false) {
			continue
		}
		owner, reason, err := AttributeContainer(row, window.ResolvePath, window.FindProject)
		if err != nil {
			return nil, err
		}
		if owner != "" && reason != "" {
			out = append(out, extres.Candidate{Credential: EncodeContainerCredential(row.Identity), Project: owner, Reason: reason, CreatedAt: row.Created})
		}
	}
	return out, nil
}

func AttributeContainer(row Container, resolvePath func(string) (string, error), findProject func(string) (string, bool, error)) (string, string, error) {
	return containercli.AttributeComposeOrBinds(row.Labels, []string{"com.docker.compose.project.working_dir", "io.podman.compose.working_dir"}, row.Binds, resolvePath, findProject)
}
