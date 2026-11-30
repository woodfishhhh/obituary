package doctor

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/docker"
	"github.com/woodfishhhh/obituary/internal/nerdctl"
	"github.com/woodfishhhh/obituary/internal/podman"
	"github.com/woodfishhhh/obituary/internal/testenv"
)

func TestDockerUnavailableIsInformational(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	row := english.diagnoseDocker()
	if row.Status != "INFO" || !strings.Contains(row.Detail, "skipped") {
		t.Fatal(row)
	}
}

func TestDockerDoctorPolicy(t *testing.T) {
	if testing.Short() {
		t.Skip("fake Docker executable")
	}
	_, state, _ := testenv.FakeDocker(t)
	testenv.WriteDocker(t, state)
	row := english.diagnoseDocker()
	if row.Status != "PASS" || !strings.Contains(row.Detail, "recycle") || !strings.Contains(row.Detail, "volumes") {
		t.Fatal(row)
	}
	t.Setenv("OBIT_FAKE_DOCKER_MODE", "fail")
	if row := english.diagnoseDocker(); row.Status != "INFO" {
		t.Fatal(row)
	}
}

func TestDockerDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		err  error
		want string
	}{
		{exec.ErrNotFound, "Install Docker CLI"},
		{context.DeadlineExceeded, "timed out"},
		{errors.New("permission denied"), "socket permissions"},
		{errors.New("daemon unavailable"), "Start Docker Desktop"},
	} {
		if got := docker.Diagnostic(tc.err); !strings.Contains(got, tc.want) {
			t.Fatal(got, tc.want)
		}
	}
}

func TestDockerDoctorUnavailable(t *testing.T) {
	if testing.Short() {
		t.Skip("fake Docker executable")
	}
	testenv.FakeDocker(t)
	t.Setenv("OBIT_FAKE_DOCKER_MODE", "fail")
	c := english.diagnoseDocker()
	if c.Status != "INFO" || !strings.Contains(c.Detail, "daemon unavailable") || !strings.Contains(c.Detail, "Start Docker Desktop") {
		t.Fatal(c)
	}
}

func TestDockerDoctorLegacyTarget(t *testing.T) {
	st := ledger.State{Items: []ledger.Item{{Container: &docker.Identity{ID: "legacy"}}}}
	c := english.diagnoseDockerTargets(st)
	if c.Status != "WARN" || !strings.Contains(c.Detail, "legacy v14") {
		t.Fatal(c)
	}
	st.Items[0].Container.Target = &docker.Target{Endpoint: "test", DaemonID: "one"}
	if c := english.diagnoseDockerTargets(st); c.Status != "PASS" {
		t.Fatal(c)
	}
}

type stubDoctorProvider struct {
	extres.Provider
	kind   string
	checks []extres.DoctorCheck
}

func (s stubDoctorProvider) Kind() string { return s.kind }
func (s stubDoctorProvider) Available(context.Context) (string, error) {
	return "", nil
}
func (s stubDoctorProvider) Diagnose(context.Context, extres.DiagnoseRequest) []extres.DoctorCheck {
	return s.checks
}

func TestDoctorCollectsCustomExtresDoctorProviders(t *testing.T) {
	_, executable := doctorAgentFixture(t)
	lang := diagnostics{
		Localizer: english.Localizer,
		providers: map[string]extres.Provider{
			"zeta": stubDoctorProvider{
				kind: "zeta",
				checks: []extres.DoctorCheck{
					{Code: "zeta-engine", Status: "PASS", Detail: "Zeta runtime reachable"},
				},
			},
			"podman": stubDoctorProvider{
				kind: "podman",
				checks: []extres.DoctorCheck{
					{Code: "podman", Status: "INFO", Summary: "Podman rootless socket not running"},
				},
			},
		},
	}
	checks := lang.diagnose(time.Now(), executable, "claude")
	var gotNames []string
	byName := map[string]DoctorCheck{}
	for _, c := range checks {
		if c.Name == "podman" || c.Name == "zeta-engine" {
			gotNames = append(gotNames, c.Name)
			byName[c.Name] = c
		}
	}
	if strings.Join(gotNames, ",") != "podman,zeta-engine" {
		t.Fatalf("expected deterministic provider check order [podman, zeta-engine], got %v", gotNames)
	}
	if byName["podman"].Status != "INFO" || byName["podman"].Detail != "Podman rootless socket not running" {
		t.Fatalf("unexpected podman check: %+v", byName["podman"])
	}
	if byName["zeta-engine"].Status != "PASS" || byName["zeta-engine"].Detail != "Zeta runtime reachable" {
		t.Fatalf("unexpected zeta check: %+v", byName["zeta-engine"])
	}
}

func TestPodmanDoctorGracefulDegradationAndPolicy(t *testing.T) {
	t.Run("unavailable", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		prov := app.DefaultProviders()[podman.KindContainer]
		rows := english.diagnoseProvider(context.Background(), prov, extres.DiagnoseRequest{})
		if len(rows) != 1 || rows[0].Name != "podman" || rows[0].Status != "INFO" || !strings.Contains(rows[0].Detail, "skipped") {
			t.Fatalf("unavailable podman check: %+v", rows)
		}
		zhRows := chinese.diagnoseProvider(context.Background(), prov, extres.DiagnoseRequest{})
		if len(zhRows) != 1 || zhRows[0].Status != "INFO" || !strings.Contains(zhRows[0].Detail, "Podman 不可用") {
			t.Fatalf("zh-CN unavailable podman check: %+v", zhRows)
		}
	})
	if testing.Short() {
		return
	}
	t.Run("policy", func(t *testing.T) {
		_, state, _ := testenv.FakePodman(t)
		testenv.WritePodman(t, state)
		rows := english.diagnoseProvider(context.Background(), app.DefaultProviders()[podman.KindContainer], extres.DiagnoseRequest{})
		if len(rows) != 1 || rows[0].Name != "podman" || rows[0].Status != "PASS" || !strings.Contains(rows[0].Detail, "pods") {
			t.Fatalf("healthy podman check: %+v", rows)
		}
		t.Setenv("OBIT_FAKE_PODMAN_MODE", "fail")
		rows = english.diagnoseProvider(context.Background(), app.DefaultProviders()[podman.KindContainer], extres.DiagnoseRequest{})
		if len(rows) != 1 || rows[0].Status != "INFO" || !strings.Contains(rows[0].Detail, "cannot connect to Podman") {
			t.Fatalf("failing podman check: %+v", rows)
		}
	})
}

func TestPodmanDoctorTargets(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	unpinned := podman.EncodeContainerCredential(podman.Identity{ID: strings.Repeat("a", 64), Name: "loose", Created: time.Now().UTC()})
	st := ledger.State{Items: []ledger.Item{{ID: 1, Kind: podman.KindContainer, External: &unpinned, Path: unpinned.Display}}}
	req := extres.DiagnoseRequest{Records: lifecycle.ExternalResourceRecords(st)}
	rows := english.diagnoseProvider(context.Background(), app.DefaultProviders()[podman.KindContainer], req)
	if len(rows) != 2 || rows[0].Name != "podman-targets" || rows[0].Status != "WARN" || !strings.Contains(rows[0].Detail, "1 Podman container") {
		t.Fatalf("unpinned podman targets: %+v", rows)
	}
	pinned := podman.EncodeContainerCredential(podman.Identity{
		Target:  &podman.Target{Mode: "local", GraphRoot: "/var/lib/containers", Hostname: "host", Rootless: true, EngineID: "eng-1"},
		ID:      strings.Repeat("a", 64),
		Name:    "pinned",
		Created: time.Now().UTC(),
	})
	st.Items[0].External = &pinned
	req = extres.DiagnoseRequest{Records: lifecycle.ExternalResourceRecords(st)}
	rows = english.diagnoseProvider(context.Background(), app.DefaultProviders()[podman.KindContainer], req)
	if len(rows) != 2 || rows[0].Name != "podman-targets" || rows[0].Status != "PASS" {
		t.Fatalf("pinned podman targets: %+v", rows)
	}
}

func TestNerdctlDoctorGracefulDegradationAndPolicy(t *testing.T) {
	t.Run("unavailable", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		prov := app.DefaultProviders()[nerdctl.KindContainer]
		rows := english.diagnoseProvider(context.Background(), prov, extres.DiagnoseRequest{})
		if len(rows) != 1 || rows[0].Name != "nerdctl" || rows[0].Status != "INFO" || !strings.Contains(rows[0].Detail, "skipped") {
			t.Fatalf("unavailable nerdctl check: %+v", rows)
		}
		zhRows := chinese.diagnoseProvider(context.Background(), prov, extres.DiagnoseRequest{})
		if len(zhRows) != 1 || zhRows[0].Status != "INFO" || !strings.Contains(zhRows[0].Detail, "nerdctl 不可用") {
			t.Fatalf("zh-CN unavailable nerdctl check: %+v", zhRows)
		}
	})
	if testing.Short() {
		return
	}
	t.Run("policy", func(t *testing.T) {
		_, state, _ := testenv.FakeNerdctl(t)
		testenv.WriteNerdctl(t, state)
		rows := english.diagnoseProvider(context.Background(), app.DefaultProviders()[nerdctl.KindContainer], extres.DiagnoseRequest{})
		if len(rows) != 1 || rows[0].Name != "nerdctl" || rows[0].Status != "PASS" || !strings.Contains(rows[0].Detail, "Kubernetes") {
			t.Fatalf("healthy nerdctl check: %+v", rows)
		}
		t.Setenv("OBIT_FAKE_NERDCTL_MODE", "fail")
		rows = english.diagnoseProvider(context.Background(), app.DefaultProviders()[nerdctl.KindContainer], extres.DiagnoseRequest{})
		if len(rows) != 1 || rows[0].Status != "INFO" || !strings.Contains(rows[0].Detail, "cannot connect to containerd") {
			t.Fatalf("failing nerdctl check: %+v", rows)
		}
	})
}

func TestNerdctlDoctorTargets(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	unpinned := nerdctl.EncodeContainerCredential(nerdctl.Identity{ID: strings.Repeat("a", 64), Name: "loose", Created: time.Now().UTC()})
	st := ledger.State{Items: []ledger.Item{{ID: 1, Kind: nerdctl.KindContainer, External: &unpinned, Path: unpinned.Display}}}
	req := extres.DiagnoseRequest{Records: lifecycle.ExternalResourceRecords(st)}
	rows := english.diagnoseProvider(context.Background(), app.DefaultProviders()[nerdctl.KindContainer], req)
	if len(rows) != 2 || rows[0].Name != "nerdctl-targets" || rows[0].Status != "WARN" || !strings.Contains(rows[0].Detail, "1 nerdctl container") {
		t.Fatalf("unpinned nerdctl targets: %+v", rows)
	}
	pinned := nerdctl.EncodeContainerCredential(nerdctl.Identity{
		Target:  &nerdctl.Target{Mode: "default", Namespace: "default", Hostname: "host", Driver: "overlayfs", Rootless: true, EngineID: "eng-1"},
		ID:      strings.Repeat("a", 64),
		Name:    "pinned",
		Created: time.Now().UTC(),
	})
	st.Items[0].External = &pinned
	req = extres.DiagnoseRequest{Records: lifecycle.ExternalResourceRecords(st)}
	rows = english.diagnoseProvider(context.Background(), app.DefaultProviders()[nerdctl.KindContainer], req)
	if len(rows) != 2 || rows[0].Name != "nerdctl-targets" || rows[0].Status != "PASS" {
		t.Fatalf("pinned nerdctl targets: %+v", rows)
	}
}
