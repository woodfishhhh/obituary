package docker

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
)

var _ extres.Discoverer = (*ContainerProvider)(nil)

// Discover lists containers created within window that carry provable project
// ownership evidence (compose working_dir or an unambiguous project bind mount).
// It runs only in background finish paths and never relaxes D-0045 attribution.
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
		if !withinSessionWindow(row.Created, window) {
			continue
		}
		owner, reason, err := AttributeContainer(row, window.ResolvePath, window.FindProject)
		if err != nil {
			return nil, err
		}
		if owner == "" || reason == "" {
			continue
		}
		out = append(out, extres.Candidate{
			Credential: EncodeContainerCredential(row.Identity),
			Project:    owner,
			Reason:     reason,
			CreatedAt:  row.Created,
		})
	}
	return out, nil
}

func withinSessionWindow(created time.Time, window extres.SessionWindow) bool {
	if !window.Started.IsZero() && created.Before(window.Started) {
		return false
	}
	if !window.Ended.IsZero() && created.After(window.Ended) {
		return false
	}
	return true
}

// AttributeContainer determines a container's owning project solely from
// explicit container metadata (compose working_dir or an unambiguous Git
// project bind mount), independent of session cwd (D-0045).
func AttributeContainer(row Container, resolvePath func(string) (string, error), findProject func(string) (string, bool, error)) (string, string, error) {
	if dir := row.Labels["com.docker.compose.project.working_dir"]; dir != "" {
		if !filepath.IsAbs(dir) {
			return "", "", nil
		}
		if resolvePath != nil {
			root, err := resolvePath(dir)
			return root, "compose working_dir", err
		}
		return filepath.Clean(dir), "compose working_dir", nil
	}
	return attributeContainerBinds(row.Binds, findProject)
}

func attributeContainerBinds(binds []string, findProject func(string) (string, bool, error)) (string, string, error) {
	if findProject == nil {
		return "", "", nil
	}
	var root string
	for _, bind := range binds {
		if !filepath.IsAbs(bind) {
			continue
		}
		foundRoot, found, err := findProject(bind)
		if err != nil {
			return "", "", err
		}
		if !found {
			continue
		}
		if root != "" && !strings.EqualFold(filepath.Clean(root), filepath.Clean(foundRoot)) {
			return "", "", nil
		}
		root = foundRoot
	}
	if root == "" {
		return "", "", nil
	}
	return root, "bind mount in project", nil
}
