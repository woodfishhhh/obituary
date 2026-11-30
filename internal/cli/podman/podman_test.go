package podman_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	cancelcmd "github.com/woodfishhhh/obituary/internal/cli/cancel"
	"github.com/woodfishhhh/obituary/internal/cli/clitest"
	listcmd "github.com/woodfishhhh/obituary/internal/cli/list"
	podmancmd "github.com/woodfishhhh/obituary/internal/cli/podman"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/podman"
	"github.com/woodfishhhh/obituary/internal/testenv"
)

func TestPodmanHelp(t *testing.T) {
	out, _, err := clitest.Execute(t, podmancmd.NewCmd(), "--help")
	for _, text := range []string{"standalone", "retention_days", "Pod", "--rm", "add", "list"} {
		if err != nil || !strings.Contains(out, text) {
			t.Fatalf("missing %s: %s %v", text, out, err)
		}
	}
}

func TestPodmanUnavailableGracefulError(t *testing.T) {
	clitest.IsolateRunner(t)
	clitest.CommandDir(t)
	t.Setenv("PATH", t.TempDir())
	_, _, err := clitest.Execute(t, podmancmd.NewCmd(), "add", "web", "2d")
	if err == nil || !strings.Contains(err.Error(), "podman") {
		t.Fatalf("expected podman unavailable error, got %v", err)
	}
}

func TestPodmanAddListCancelAndAdmissionRefusals(t *testing.T) {
	if testing.Short() {
		t.Skip("fake Podman executable")
	}
	clitest.IsolateRunner(t)
	clitest.CommandDir(t)
	_, state, log := testenv.FakePodman(t)
	now := time.Now().UTC().Add(-time.Hour)
	testenv.WritePodman(t, state,
		podman.Container{Identity: podman.Identity{ID: strings.Repeat("a", 64), Name: "standalone", Created: now}, Running: true},
		podman.Container{Identity: podman.Identity{ID: strings.Repeat("b", 64), Name: "in-pod", Created: now}, Running: true, Pod: "pod-1", PodName: "demo-pod"},
		podman.Container{Identity: podman.Identity{ID: strings.Repeat("c", 64), Name: "ephemeral", Created: now}, Running: true, AutoRemove: true},
	)

	if _, _, err := clitest.Execute(t, podmancmd.NewCmd(), "add", "in-pod", "2d"); err == nil || !strings.Contains(strings.ToLower(err.Error()), "pod") {
		t.Fatalf("expected Pod member refusal, got %v", err)
	}
	if _, _, err := clitest.Execute(t, podmancmd.NewCmd(), "add", "ephemeral", "2d"); err == nil || !strings.Contains(err.Error(), "AutoRemove") {
		t.Fatalf("expected --rm refusal, got %v", err)
	}

	out, _, err := clitest.Execute(t, podmancmd.NewCmd(), "add", "standalone", "2d", "--json")
	if err != nil || !strings.Contains(out, `"kind": "podman-container"`) || !strings.Contains(out, "podman:standalone") {
		t.Fatalf("podman add: %s %v", out, err)
	}
	var added ledger.Item
	if err := json.Unmarshal([]byte(out), &added); err != nil || added.ID == 0 {
		t.Fatalf("parse added item: %s %v", out, err)
	}

	before := len(testenv.PodmanCalls(t, log))
	for _, listAll := range []bool{false, true} {
		cmd := podmancmd.NewCmd()
		args := []string{"list", "--json"}
		if listAll {
			cmd = listcmd.NewCmd()
			args = []string{"--json"}
		}
		out, _, err = clitest.Execute(t, cmd, args...)
		if err != nil || !strings.Contains(out, "aaaaaaaaaaaa") || !strings.Contains(out, `"podman-container"`) {
			t.Fatalf("list(%v): %s %v", listAll, out, err)
		}
	}
	if len(testenv.PodmanCalls(t, log)) != before {
		t.Fatal("listing invoked Podman")
	}

	out, _, err = clitest.Execute(t, cancelcmd.NewCmd(), "#1")
	if err != nil || !strings.Contains(out, "podman:standalone") {
		t.Fatalf("cancel podman item: %s %v", out, err)
	}
}
