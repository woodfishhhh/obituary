package docker_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/docker"
)

type listContainersClient struct {
	fakeContainerClient
	rows    []docker.Container
	listErr error
}

func (l *listContainersClient) List(context.Context) ([]docker.Container, error) {
	if l.listErr != nil {
		return nil, l.listErr
	}
	return l.rows, nil
}

func TestContainerProviderDiscoverEnforcesWindowAndAttribution(t *testing.T) {
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	projectDir := t.TempDir()
	otherDir := t.TempDir()
	target := &docker.Target{Context: "default", Endpoint: "unix:///docker.sock", DaemonID: "d1", OSType: "linux"}
	makeRow := func(ch, name string, created time.Time) docker.Container {
		return docker.Container{
			Identity: docker.Identity{
				Target:  target,
				ID:      strings.Repeat(ch, 64),
				ShortID: strings.Repeat(ch, 12),
				Name:    name,
				Created: created,
			},
		}
	}

	compose := makeRow("1", "compose", now.Add(5*time.Minute))
	compose.Labels = map[string]string{"com.docker.compose.project.working_dir": projectDir}

	bound := makeRow("2", "bound", now.Add(6*time.Minute))
	bound.Binds = []string{filepath.Join(projectDir, "sub")}

	unattributed := makeRow("3", "unattr", now.Add(7*time.Minute))
	tooOld := makeRow("4", "old", now.Add(-time.Minute))
	tooOld.Labels = map[string]string{"com.docker.compose.project.working_dir": projectDir}

	ambiguous := makeRow("5", "ambiguous", now.Add(8*time.Minute))
	ambiguous.Binds = []string{projectDir, otherDir}

	client := &listContainersClient{rows: []docker.Container{compose, bound, unattributed, tooOld, ambiguous}}
	prov := docker.NewContainerProvider(client)

	window := extres.SessionWindow{
		Project: projectDir,
		Session: "s1",
		Started: now,
		Ended:   now.Add(10 * time.Minute),
		FindProject: func(p string) (string, bool, error) {
			if strings.HasPrefix(p, projectDir) {
				return projectDir, true, nil
			}
			if strings.HasPrefix(p, otherDir) {
				return otherDir, true, nil
			}
			return "", false, nil
		},
	}

	got, err := prov.Discover(t.Context(), window)
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 attributed candidates, got %+v", got)
	}
	if got[0].Reason != "compose working_dir" || got[0].Project != projectDir {
		t.Fatalf("unexpected compose candidate: %+v", got[0])
	}
	if got[1].Reason != "bind mount in project" || got[1].Project != projectDir {
		t.Fatalf("unexpected bind candidate: %+v", got[1])
	}
}
