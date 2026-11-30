package nerdctl_test

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/nerdctl"
)

func TestContainerProviderDiscoverFiltersAndAttributes(t *testing.T) {
	projectRoot := filepath.Join(t.TempDir(), "repo")
	otherRoot := filepath.Join(t.TempDir(), "other")
	started := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	ended := started.Add(time.Hour)
	inWindow := started.Add(10 * time.Minute)

	rows := buildDiscoverFixtureRows(projectRoot, otherRoot, started, inWindow)
	prov := nerdctl.NewContainerProvider(&stubClient{rows: rows})
	found, err := prov.Discover(context.Background(), extres.SessionWindow{
		Project: projectRoot,
		Session: "sess-1",
		Started: started,
		Ended:   ended,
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
		id, err := nerdctl.DecodeContainerCredential(cand.Credential)
		if err != nil {
			t.Fatal(err)
		}
		gotNames[id.Name] = cand.Reason
	}
	if len(gotNames) != 1 || gotNames["bind-app"] != "bind mount in project" {
		t.Fatalf("unexpected discovered candidates: %+v", gotNames)
	}
}

func buildDiscoverFixtureRows(projectRoot, otherRoot string, started, inWindow time.Time) map[string]nerdctl.Container {
	mk := func(ch, name string) nerdctl.Container {
		row := sampleRow(ch, name, true)
		row.Target = validTarget()
		row.Created = inWindow
		row.Binds = []string{filepath.Join(projectRoot, "data")}
		return row
	}
	bindRow := mk("1", "bind-app")
	composeRow := mk("2", "compose-app")
	composeRow.Labels = map[string]string{"com.docker.compose.project": "demo", "com.docker.compose.project.working_dir": projectRoot}
	k8sLabelRow := mk("3", "k8s-label")
	k8sLabelRow.Labels = map[string]string{"io.kubernetes.pod.name": "pod-0"}
	criLabelRow := mk("b", "cri-label")
	criLabelRow.Labels = map[string]string{"io.cri-containerd.kind": "container"}
	nsDriftRow := mk("c", "ns-drift")
	nsDriftRow.Labels = map[string]string{"nerdctl/namespace": "dev"}
	nilTargetRow := mk("d", "nil-target")
	nilTargetRow.Target = nil
	k8sNSRow := mk("4", "k8s-ns")
	k8sNSRow.Target = &nerdctl.Target{Mode: "default", Namespace: "k8s.io", EngineID: "eng-k8s"}
	serviceRow := mk("5", "service-box")
	serviceRow.IsService = true
	autoRmRow := mk("6", "rm-container")
	autoRmRow.AutoRemove = true
	oldRow := mk("7", "old")
	oldRow.Created = started.Add(-time.Minute)
	zeroCreatedRow := mk("8", "zero-created")
	zeroCreatedRow.Created = time.Time{}
	multiRepoRow := mk("9", "multi-repo")
	multiRepoRow.Binds = []string{projectRoot, otherRoot}
	unattrRow := mk("a", "unattributed")
	unattrRow.Binds = nil

	out := map[string]nerdctl.Container{}
	for _, r := range []nerdctl.Container{
		bindRow, composeRow, k8sLabelRow, criLabelRow, nsDriftRow, nilTargetRow, k8sNSRow, serviceRow, autoRmRow, oldRow, zeroCreatedRow, multiRepoRow, unattrRow,
	} {
		out[r.ID] = r
	}
	return out
}
