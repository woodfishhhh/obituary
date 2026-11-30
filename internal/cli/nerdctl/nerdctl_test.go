package nerdctl_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	cancelcmd "github.com/woodfishhhh/obituary/internal/cli/cancel"
	"github.com/woodfishhhh/obituary/internal/cli/clitest"
	listcmd "github.com/woodfishhhh/obituary/internal/cli/list"
	nerdctlcmd "github.com/woodfishhhh/obituary/internal/cli/nerdctl"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/nerdctl"
	"github.com/woodfishhhh/obituary/internal/testenv"
)

func TestNerdctlHelp(t *testing.T) {
	out, _, err := clitest.Execute(t, nerdctlcmd.NewCmd(), "--help")
	for _, text := range []string{"standalone", "retention_days", "Kubernetes", "Compose", "--rm", "add", "list"} {
		if err != nil || !strings.Contains(out, text) {
			t.Fatalf("missing %s: %s %v", text, out, err)
		}
	}
}

func TestNerdctlUnavailableGracefulError(t *testing.T) {
	clitest.IsolateRunner(t)
	clitest.CommandDir(t)
	t.Setenv("PATH", t.TempDir())
	_, _, err := clitest.Execute(t, nerdctlcmd.NewCmd(), "add", "web", "2d")
	if err == nil || !strings.Contains(err.Error(), "nerdctl") {
		t.Fatalf("expected nerdctl unavailable error, got %v", err)
	}
}

func TestNerdctlAddListCancelAndAdmissionRefusals(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl executable")
	}
	clitest.IsolateRunner(t)
	clitest.CommandDir(t)
	_, state, log := testenv.FakeNerdctl(t)
	now := time.Now().UTC().Add(-time.Hour)
	testenv.WriteNerdctl(t, state,
		nerdctl.Container{Identity: nerdctl.Identity{ID: strings.Repeat("a", 64), Name: "standalone", Created: now}, Running: true},
		nerdctl.Container{Identity: nerdctl.Identity{ID: strings.Repeat("b", 64), Name: "k8s-pod", Created: now}, Running: true, Labels: map[string]string{"io.kubernetes.pod.name": "web-0"}},
		nerdctl.Container{Identity: nerdctl.Identity{ID: strings.Repeat("c", 64), Name: "compose-svc", Created: now}, Running: true, Labels: map[string]string{"com.docker.compose.project": "demo"}},
		nerdctl.Container{Identity: nerdctl.Identity{ID: strings.Repeat("d", 64), Name: "ephemeral", Created: now}, Running: true, AutoRemove: true},
	)

	if _, _, err := clitest.Execute(t, nerdctlcmd.NewCmd(), "add", "k8s-pod", "2d"); err == nil || !strings.Contains(err.Error(), "Kubernetes") {
		t.Fatalf("expected Kubernetes refusal, got %v", err)
	}
	if _, _, err := clitest.Execute(t, nerdctlcmd.NewCmd(), "add", "compose-svc", "2d"); err == nil || !strings.Contains(err.Error(), "Compose") {
		t.Fatalf("expected Compose refusal, got %v", err)
	}
	if _, _, err := clitest.Execute(t, nerdctlcmd.NewCmd(), "add", "ephemeral", "2d"); err == nil || !strings.Contains(err.Error(), "AutoRemove") {
		t.Fatalf("expected --rm refusal, got %v", err)
	}

	out, _, err := clitest.Execute(t, nerdctlcmd.NewCmd(), "add", "standalone", "2d", "--json")
	if err != nil || !strings.Contains(out, `"kind": "nerdctl-container"`) || !strings.Contains(out, "nerdctl:standalone") {
		t.Fatalf("nerdctl add: %s %v", out, err)
	}
	var added ledger.Item
	if err := json.Unmarshal([]byte(out), &added); err != nil || added.ID == 0 {
		t.Fatalf("parse added item: %s %v", out, err)
	}

	before := len(testenv.NerdctlCalls(t, log))
	for _, listAll := range []bool{false, true} {
		cmd := nerdctlcmd.NewCmd()
		args := []string{"list", "--json"}
		if listAll {
			cmd = listcmd.NewCmd()
			args = []string{"--json"}
		}
		out, _, err = clitest.Execute(t, cmd, args...)
		if err != nil || !strings.Contains(out, "aaaaaaaaaaaa") || !strings.Contains(out, `"nerdctl-container"`) {
			t.Fatalf("list(%v): %s %v", listAll, out, err)
		}
	}
	if len(testenv.NerdctlCalls(t, log)) != before {
		t.Fatal("listing invoked nerdctl")
	}

	out, _, err = clitest.Execute(t, cancelcmd.NewCmd(), "#1")
	if err != nil || !strings.Contains(out, "nerdctl:standalone") || !strings.Contains(out, "container kept") {
		t.Fatalf("cancel nerdctl item: %s %v", out, err)
	}
}
