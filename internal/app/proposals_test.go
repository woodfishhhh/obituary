package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/docker"
	"github.com/woodfishhhh/obituary/internal/nerdctl"
	"github.com/woodfishhhh/obituary/internal/podman"
)

type proposalDocker struct {
	docker.Client
	err   error
	calls int
}

func (d *proposalDocker) ListIDs(context.Context) ([]string, error) {
	d.calls++
	return nil, d.err
}

func TestProposalViewsReportLiveDockerAvailability(t *testing.T) {
	d := &proposalDocker{err: docker.ErrUnavailable}
	svc := &lifecycle.Service{Docker: d}
	id := &docker.Identity{ID: strings.Repeat("a", 64)}
	proposals := []ledger.Proposal{{ID: 1, Candidates: []ledger.Candidate{{Kind: ledger.KindContainer, Container: id}}}, {ID: 2, Candidates: []ledger.Candidate{{Kind: ledger.KindContainer, Container: id}}}}
	for _, tc := range []struct {
		err     error
		blocked string
	}{{docker.ErrUnavailable, "docker-unavailable"}, {nil, ""}, {docker.ErrTarget, ""}, {errors.New("invalid response"), ""}} {
		d.err, d.calls = tc.err, 0
		views := ProposalViews(svc, proposals)
		if len(views) != 2 || views[0].Blocked != tc.blocked || views[1].Blocked != tc.blocked || d.calls != 1 {
			t.Fatal(views, d.calls)
		}
		data, err := json.Marshal(views)
		if err != nil || strings.Contains(string(data), `"blocked":"docker-unavailable"`) != (tc.blocked != "") {
			t.Fatal(string(data), err)
		}
	}
	svc.Docker = nil
	if views := ProposalViews(svc, proposals); views[0].Blocked != "docker-unavailable" {
		t.Fatal(views)
	}
}

type customDoctorProvider struct {
	extres.Provider
	kind    string
	blocked string
	err     error
	calls   int
}

func (c *customDoctorProvider) Kind() string { return c.kind }
func (c *customDoctorProvider) Available(context.Context) (string, error) {
	c.calls++
	return c.blocked, c.err
}
func (c *customDoctorProvider) Diagnose(context.Context, extres.DiagnoseRequest) []extres.DoctorCheck {
	return nil
}

func TestProposalViewsDispatchesCustomNonDockerDoctorProvider(t *testing.T) {
	podman := &customDoctorProvider{
		kind:    "podman-container",
		blocked: "podman-unavailable",
		err:     errors.New("podman socket down"),
	}
	svc := &lifecycle.Service{
		Providers: map[string]extres.Provider{podman.kind: podman},
	}
	proposals := []ledger.Proposal{
		{ID: 1, Candidates: []ledger.Candidate{{Kind: podman.kind, Path: "podman:web"}}},
		{ID: 2, Candidates: []ledger.Candidate{{Kind: podman.kind, Path: "podman:db"}}},
	}
	views := ProposalViews(svc, proposals)
	if len(views) != 2 || views[0].Blocked != "podman-unavailable" || views[1].Blocked != "podman-unavailable" || podman.calls != 1 {
		t.Fatalf("custom provider views = %+v calls=%d", views, podman.calls)
	}
	podman.blocked, podman.err, podman.calls = "", nil, 0
	views = ProposalViews(svc, proposals)
	if len(views) != 2 || views[0].Blocked != "" || views[1].Blocked != "" || podman.calls != 1 {
		t.Fatalf("available custom provider views = %+v calls=%d", views, podman.calls)
	}
}

type scopedPodmanClient struct {
	podman.Client
	calls map[string]int
	down  string
}

func (c *scopedPodmanClient) ListIDs(ctx context.Context) ([]string, error) {
	scope := "default"
	if target := podman.TargetFromContext(ctx); target != nil {
		scope = target.ScopeKey()
	}
	c.calls[scope]++
	if scope == c.down {
		return nil, podman.ErrUnavailable
	}
	return nil, nil
}

func TestProposalViewsPodmanCredentialScopedAvailabilityCaching(t *testing.T) {
	targetA := &podman.Target{Mode: "local", GraphRoot: "/storage/a", Hostname: "host-a", Rootless: true, EngineID: "eng-a"}
	targetB := &podman.Target{Mode: "remote", Connection: "box-b", Hostname: "host-b", EngineID: "eng-b"}
	client := &scopedPodmanClient{calls: map[string]int{}, down: targetA.ScopeKey()}
	prov := podman.NewContainerProvider(client)
	svc := &lifecycle.Service{Providers: map[string]extres.Provider{podman.KindContainer: prov}}

	now := time.Now().UTC()
	credA1 := podman.EncodeContainerCredential(podman.Identity{Target: targetA, ID: strings.Repeat("1", 64), Name: "a1", Created: now})
	credA2 := podman.EncodeContainerCredential(podman.Identity{Target: targetA, ID: strings.Repeat("2", 64), Name: "a2", Created: now})
	credB1 := podman.EncodeContainerCredential(podman.Identity{Target: targetB, ID: strings.Repeat("3", 64), Name: "b1", Created: now})

	proposals := []ledger.Proposal{
		{ID: 1, Candidates: []ledger.Candidate{{Kind: podman.KindContainer, External: &credA1, Path: credA1.Display}}},
		{ID: 2, Candidates: []ledger.Candidate{{Kind: podman.KindContainer, External: &credA2, Path: credA2.Display}}},
		{ID: 3, Candidates: []ledger.Candidate{{Kind: podman.KindContainer, External: &credB1, Path: credB1.Display}}},
	}
	views := ProposalViews(svc, proposals)
	if len(views) != 3 || views[0].Blocked != podman.BlockedPodmanUnavailable || views[1].Blocked != podman.BlockedPodmanUnavailable || views[2].Blocked != "" {
		t.Fatalf("unexpected scoped podman views: %+v", views)
	}
	if client.calls[targetA.ScopeKey()] != 1 || client.calls[targetB.ScopeKey()] != 1 {
		t.Fatalf("expected 1 probe per distinct pinned target, got %+v", client.calls)
	}
}

type scopedNerdctlClient struct {
	nerdctl.Client
	calls map[string]int
	down  string
}

func (c *scopedNerdctlClient) ListIDs(ctx context.Context) ([]string, error) {
	scope := "default"
	if target := nerdctl.TargetFromContext(ctx); target != nil {
		scope = target.ScopeKey()
	}
	c.calls[scope]++
	if scope == c.down {
		return nil, nerdctl.ErrUnavailable
	}
	return nil, nil
}

func TestProposalViewsNerdctlCredentialScopedAvailabilityCaching(t *testing.T) {
	targetA := &nerdctl.Target{Mode: "default", Namespace: "default", Hostname: "host-a", EngineID: "eng-a"}
	targetB := &nerdctl.Target{Mode: "explicit", Address: "unix:///alt/containerd.sock", Namespace: "dev", Hostname: "host-b", EngineID: "eng-b"}
	client := &scopedNerdctlClient{calls: map[string]int{}, down: targetA.ScopeKey()}
	prov := nerdctl.NewContainerProvider(client)
	svc := &lifecycle.Service{Providers: map[string]extres.Provider{nerdctl.KindContainer: prov}}

	now := time.Now().UTC()
	credA1 := nerdctl.EncodeContainerCredential(nerdctl.Identity{Target: targetA, ID: strings.Repeat("1", 64), Name: "a1", Created: now})
	credA2 := nerdctl.EncodeContainerCredential(nerdctl.Identity{Target: targetA, ID: strings.Repeat("2", 64), Name: "a2", Created: now})
	credB1 := nerdctl.EncodeContainerCredential(nerdctl.Identity{Target: targetB, ID: strings.Repeat("3", 64), Name: "b1", Created: now})

	proposals := []ledger.Proposal{
		{ID: 1, Candidates: []ledger.Candidate{{Kind: nerdctl.KindContainer, External: &credA1, Path: credA1.Display}}},
		{ID: 2, Candidates: []ledger.Candidate{{Kind: nerdctl.KindContainer, External: &credA2, Path: credA2.Display}}},
		{ID: 3, Candidates: []ledger.Candidate{{Kind: nerdctl.KindContainer, External: &credB1, Path: credB1.Display}}},
	}
	views := ProposalViews(svc, proposals)
	if len(views) != 3 || views[0].Blocked != nerdctl.BlockedNerdctlUnavailable || views[1].Blocked != nerdctl.BlockedNerdctlUnavailable || views[2].Blocked != "" {
		t.Fatalf("unexpected scoped nerdctl views: %+v", views)
	}
	if client.calls[targetA.ScopeKey()] != 1 || client.calls[targetB.ScopeKey()] != 1 {
		t.Fatalf("expected 1 probe per distinct pinned target, got %+v", client.calls)
	}
}
