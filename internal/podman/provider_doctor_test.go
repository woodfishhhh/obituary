package podman_test

import (
	"context"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/podman"
)

func TestContainerProviderDoctorStates(t *testing.T) {
	// Unavailable engine degrades gracefully to INFO without error.
	down := podman.NewContainerProvider(&stubClient{available: podman.ErrUnavailable})
	if code, err := down.Available(context.Background()); code != podman.BlockedPodmanUnavailable || err == nil {
		t.Fatalf("Available down = (%q, %v)", code, err)
	}
	checks := down.Diagnose(context.Background(), extres.DiagnoseRequest{})
	if len(checks) != 1 || checks[0].Code != podman.CheckPodman || checks[0].Status != "INFO" || checks[0].Summary != "podman-unavailable" {
		t.Fatalf("unexpected unavailable diagnose checks: %+v", checks)
	}

	// Healthy engine with pinned vs unpinned records.
	up := podman.NewContainerProvider(&stubClient{rows: map[string]podman.Container{}})
	if code, err := up.Available(context.Background()); code != "" || err != nil {
		t.Fatalf("Available up = (%q, %v)", code, err)
	}
	pinned := sampleRow("a", "pinned", false)
	pinned.Target = validTarget()
	unpinned := sampleRow("b", "unpinned", false)
	checks = up.Diagnose(context.Background(), extres.DiagnoseRequest{
		Records: []extres.ResourceRecord{
			{Scope: "item", ID: 1, Kind: podman.KindContainer, Credential: podman.EncodeContainerCredential(pinned.Identity)},
		},
	})
	if len(checks) != 2 || checks[0].Code != podman.CheckPodmanTargets || checks[0].Status != "PASS" || checks[1].Code != podman.CheckPodman || checks[1].Status != "PASS" {
		t.Fatalf("unexpected healthy pinned checks: %+v", checks)
	}

	checks = up.Diagnose(context.Background(), extres.DiagnoseRequest{
		Records: []extres.ResourceRecord{
			{Scope: "item", ID: 2, Kind: podman.KindContainer, Credential: podman.EncodeContainerCredential(unpinned.Identity)},
		},
	})
	if len(checks) != 2 || checks[0].Code != podman.CheckPodmanTargets || checks[0].Status != "WARN" || !strings.Contains(checks[0].Detail, "1 Podman") {
		t.Fatalf("expected WARN for unpinned Podman target, got %+v", checks)
	}
}
