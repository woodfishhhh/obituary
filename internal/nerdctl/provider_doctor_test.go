package nerdctl_test

import (
	"context"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/nerdctl"
)

func TestContainerProviderDoctorStates(t *testing.T) {
	// Unavailable engine degrades gracefully to INFO without error.
	down := nerdctl.NewContainerProvider(&stubClient{available: nerdctl.ErrUnavailable})
	if code, err := down.Available(context.Background()); code != nerdctl.BlockedNerdctlUnavailable || err == nil {
		t.Fatalf("Available down = (%q, %v)", code, err)
	}
	checks := down.Diagnose(context.Background(), extres.DiagnoseRequest{})
	if len(checks) != 1 || checks[0].Code != nerdctl.CheckNerdctl || checks[0].Status != "INFO" || checks[0].Summary != "nerdctl-unavailable" {
		t.Fatalf("unexpected unavailable diagnose checks: %+v", checks)
	}

	// Healthy engine with pinned vs unpinned records.
	up := nerdctl.NewContainerProvider(&stubClient{rows: map[string]nerdctl.Container{}})
	if code, err := up.Available(context.Background()); code != "" || err != nil {
		t.Fatalf("Available up = (%q, %v)", code, err)
	}
	pinned := sampleRow("a", "pinned", false)
	pinned.Target = validTarget()
	unpinned := sampleRow("b", "unpinned", false)
	checks = up.Diagnose(context.Background(), extres.DiagnoseRequest{
		Records: []extres.ResourceRecord{
			{Scope: "item", ID: 1, Kind: nerdctl.KindContainer, Credential: nerdctl.EncodeContainerCredential(pinned.Identity)},
		},
	})
	if len(checks) != 2 || checks[0].Code != nerdctl.CheckNerdctlTargets || checks[0].Status != "PASS" || checks[1].Code != nerdctl.CheckNerdctl || checks[1].Status != "PASS" {
		t.Fatalf("unexpected healthy pinned checks: %+v", checks)
	}

	checks = up.Diagnose(context.Background(), extres.DiagnoseRequest{
		Records: []extres.ResourceRecord{
			{Scope: "item", ID: 2, Kind: nerdctl.KindContainer, Credential: nerdctl.EncodeContainerCredential(unpinned.Identity)},
		},
	})
	if len(checks) != 2 || checks[0].Code != nerdctl.CheckNerdctlTargets || checks[0].Status != "WARN" || !strings.Contains(checks[0].Detail, "1 nerdctl") {
		t.Fatalf("expected WARN for unpinned nerdctl target, got %+v", checks)
	}
}
