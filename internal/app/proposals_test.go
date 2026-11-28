package app

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/docker"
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
