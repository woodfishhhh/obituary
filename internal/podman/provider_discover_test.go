package podman_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/podman"
)

func TestContainerProviderDiscoverFiltersAndAttributes(t *testing.T) {
	projectRoot := filepath.Join(t.TempDir(), "repo")
	otherRoot := filepath.Join(t.TempDir(), "other")
	started := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	ended := started.Add(time.Hour)
	inWindow := started.Add(10 * time.Minute)

	composeRow := sampleRow("1", "compose-app", true)
	composeRow.Target = validTarget()
	composeRow.Created = inWindow
	composeRow.Labels = map[string]string{"com.docker.compose.project.working_dir": projectRoot}

	bindRow := sampleRow("2", "bind-app", true)
	bindRow.Target = validTarget()
	bindRow.Created = inWindow
	bindRow.Binds = []string{filepath.Join(projectRoot, "data")}

	podRow := sampleRow("3", "pod-member", true)
	podRow.Target = validTarget()
	podRow.Created = inWindow
	podRow.Pod = strings.Repeat("9", 64)
	podRow.Binds = []string{projectRoot}

	serviceRow := sampleRow("9", "kube-service", true)
	serviceRow.Target = validTarget()
	serviceRow.Created = inWindow
	serviceRow.IsService = true
	serviceRow.Binds = []string{projectRoot}

	autoRmRow := sampleRow("4", "rm-container", true)
	autoRmRow.Target = validTarget()
	autoRmRow.Created = inWindow
	autoRmRow.AutoRemove = true
	autoRmRow.Binds = []string{projectRoot}

	oldRow := sampleRow("5", "old", true)
	oldRow.Target = validTarget()
	oldRow.Created = started.Add(-time.Minute)
	oldRow.Binds = []string{projectRoot}

	zeroCreatedRow := sampleRow("6", "zero-created", true)
	zeroCreatedRow.Target = validTarget()
	zeroCreatedRow.Created = time.Time{}
	zeroCreatedRow.Binds = []string{projectRoot}

	relComposeRow := sampleRow("7", "rel-compose", true)
	relComposeRow.Target = validTarget()
	relComposeRow.Created = inWindow
	relComposeRow.Labels = map[string]string{"com.docker.compose.project.working_dir": "relative/dir"}

	multiRepoRow := sampleRow("8", "multi-repo", true)
	multiRepoRow.Target = validTarget()
	multiRepoRow.Created = inWindow
	multiRepoRow.Binds = []string{projectRoot, otherRoot}

	client := &stubClient{rows: map[string]podman.Container{
		composeRow.ID:     composeRow,
		bindRow.ID:        bindRow,
		podRow.ID:         podRow,
		serviceRow.ID:     serviceRow,
		autoRmRow.ID:      autoRmRow,
		oldRow.ID:         oldRow,
		zeroCreatedRow.ID: zeroCreatedRow,
		relComposeRow.ID:  relComposeRow,
		multiRepoRow.ID:   multiRepoRow,
	}}
	prov := podman.NewContainerProvider(client)
	found, err := prov.Discover(context.Background(), extres.SessionWindow{
		Project: projectRoot,
		Session: "sess-1",
		Started: started,
		Ended:   ended,
		ResolvePath: func(p string) (string, error) {
			return filepath.Clean(p), nil
		},
		FindProject: func(p string) (string, bool, error) {
			switch {
			case strings.HasPrefix(p, projectRoot):
				return projectRoot, true, nil
			case strings.HasPrefix(p, otherRoot):
				return otherRoot, true, nil
			default:
				return "", false, nil
			}
		},
	})
	if err != nil {
		t.Fatalf("Discover: %v", err)
	}
	gotNames := map[string]string{}
	for _, cand := range found {
		id, err := podman.DecodeContainerCredential(cand.Credential)
		if err != nil {
			t.Fatal(err)
		}
		gotNames[id.Name] = cand.Reason
	}
	if len(gotNames) != 2 || gotNames["compose-app"] != "compose working_dir" || gotNames["bind-app"] != "bind mount in project" {
		t.Fatalf("unexpected discovered candidates: %+v", gotNames)
	}
}
