package docker_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/docker"
)

type availableFakeClient struct {
	fakeContainerClient
	availErr error
}

func (f *availableFakeClient) Available(context.Context) error { return f.availErr }

func TestContainerProviderDoctorAvailableAndDiagnose(t *testing.T) {
	ctx := t.Context()
	client := &availableFakeClient{}
	prov := docker.NewContainerProvider(client)

	if code, err := prov.Available(ctx); err != nil || code != "" {
		t.Fatalf("available: code=%q err=%v", code, err)
	}
	client.availErr = docker.ErrUnavailable
	if code, err := prov.Available(ctx); !errors.Is(err, docker.ErrUnavailable) || code != docker.BlockedDockerUnavailable {
		t.Fatalf("unavailable: code=%q err=%v", code, err)
	}
	client.availErr = docker.ErrTarget
	if code, err := prov.Available(ctx); !errors.Is(err, docker.ErrTarget) || code != "" {
		t.Fatalf("target mismatch must not set docker-unavailable: code=%q err=%v", code, err)
	}

	legacy := docker.Identity{ID: strings.Repeat("a", 64), Created: time.Now()}
	client.availErr = nil
	checks := prov.Diagnose(ctx, extres.DiagnoseRequest{
		Records: []extres.ResourceRecord{{Scope: "item", ID: 1, Kind: docker.KindContainer, Credential: docker.EncodeContainerCredential(legacy)}},
	})
	if len(checks) != 2 || checks[0].Code != docker.CheckDockerTargets || checks[0].Status != "WARN" || checks[0].Data["count"] != "1" {
		t.Fatalf("legacy target check = %+v", checks)
	}
	if checks[1].Code != docker.CheckDocker || checks[1].Status != "PASS" {
		t.Fatalf("docker check = %+v", checks[1])
	}

	errChecks := prov.Diagnose(ctx, extres.DiagnoseRequest{HomeError: "invalid home"})
	if len(errChecks) != 2 || errChecks[0].Status != "FAIL" || errChecks[0].Detail != "invalid home" {
		t.Fatalf("home error check = %+v", errChecks)
	}
}

func TestVolumeProviderDoctorDiagnoseAndNoDiscoverer(t *testing.T) {
	prov := docker.NewVolumeProvider(&fakeVolumeClient{})
	if _, ok := any(prov).(extres.Discoverer); ok {
		t.Fatal("VolumeProvider must not implement extres.Discoverer (D-0060)")
	}
	if code, err := docker.NewVolumeProvider(nil).Available(t.Context()); err == nil || code != docker.BlockedDockerUnavailable {
		t.Fatalf("nil client volume available = %q %v", code, err)
	}

	home := t.TempDir()
	dir := filepath.Join(home, "graveyard", "docker-volumes", "1-aaaaaaaaaaaaaaaa")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	archive := filepath.Join(dir, "volume.tar")
	if err := os.WriteFile(archive, []byte("tar"), 0o600); err != nil {
		t.Fatal(err)
	}
	vol := sampleVolume(t)
	raw, err := json.Marshal(struct {
		Version int           `json:"version"`
		ID      int64         `json:"id"`
		Kind    string        `json:"kind"`
		Path    string        `json:"path"`
		Grave   string        `json:"grave"`
		Volume  docker.Volume `json:"volume"`
		Phase   string        `json:"volumePhase"`
	}{1, 1, docker.KindDockerVolume, vol.Name, archive, vol, "removed"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(archive+".json", raw, 0o600); err != nil {
		t.Fatal(err)
	}

	checks := prov.Diagnose(t.Context(), extres.DiagnoseRequest{Home: home})
	if len(checks) != 1 || checks[0].Code != docker.CheckVolumeRecovery || checks[0].Summary != "volume-commit" {
		t.Fatalf("uncommitted archive check = %+v", checks)
	}

	// Once committed in ledger records, Diagnose stays quiet.
	quiet := prov.Diagnose(t.Context(), extres.DiagnoseRequest{
		Home:    home,
		Records: []extres.ResourceRecord{{Scope: "burial", ID: 1, Kind: docker.KindDockerVolume, Grave: archive}},
	})
	if len(quiet) != 0 {
		t.Fatalf("expected committed volume archive to be quiet, got %+v", quiet)
	}
}
