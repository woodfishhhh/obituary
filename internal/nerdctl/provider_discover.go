package nerdctl

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
)

var _ extres.Discoverer = (*ContainerProvider)(nil)

// Discover lists standalone non-Compose, non-Kubernetes nerdctl containers
// created within window that carry provable Git project ownership evidence via
// unambiguous bind mounts. Kubernetes, Compose, orchestrated, and --rm
// containers are never proposed.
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
		if row.AdmissionError() != nil || !row.Valid() || row.verifyObservedNamespace(row.Target.Namespace) != nil || !withinSessionWindow(row.Created, window) {
			continue
		}
		owner, reason, err := AttributeContainer(row, window.FindProject)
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
	if created.IsZero() {
		return false
	}
	if !window.Started.IsZero() && created.Before(window.Started) {
		return false
	}
	if !window.Ended.IsZero() && created.After(window.Ended) {
		return false
	}
	return true
}

// AttributeContainer determines a standalone nerdctl container's owning project
// solely from unambiguous Git project bind mounts (independent of session cwd,
// D-0045). Non-standalone containers (Kubernetes, Compose, orchestrated, --rm)
// are never attributed.
func AttributeContainer(row Container, findProject func(string) (string, bool, error)) (string, string, error) {
	if row.AdmissionError() != nil {
		return "", "", nil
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
