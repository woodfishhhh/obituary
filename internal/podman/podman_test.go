package podman_test

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/podman"
	"github.com/woodfishhhh/obituary/internal/testenv"
)

func sampleRow(idChar, name string, running bool) podman.Container {
	id := strings.Repeat(idChar, 64)
	created := time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC)
	started := time.Date(2026, 11, 29, 10, 1, 0, 0, time.UTC).Format(time.RFC3339Nano)
	return podman.Container{
		Identity: podman.Identity{
			ID:        id,
			ShortID:   id[:12],
			Name:      name,
			Created:   created,
			StartedAt: started,
		},
		Running: running,
	}
}

func TestPodmanCLIFullLifecycleAndAdmissionGuards(t *testing.T) {
	if testing.Short() {
		t.Skip("fake Podman executable")
	}
	exe, state, _ := testenv.FakePodman(t)
	cli := podman.CLI{Executable: exe}
	standalone := sampleRow("a", "web", true)
	podMember := sampleRow("b", "pod-app", true)
	podMember.Pod = strings.Repeat("9", 64)
	podNamed := sampleRow("c", "pod-named", true)
	podNamed.PodName = "my-pod"
	podInfra := sampleRow("d", "pod-infra", true)
	podInfra.IsInfra = true
	podService := sampleRow("f", "pod-service", true)
	podService.IsService = true
	autoRm := sampleRow("e", "ephemeral", true)
	autoRm.AutoRemove = true

	testenv.WritePodman(t, state, standalone, podMember, podNamed, podInfra, podService, autoRm)

	got, err := cli.Inspect(context.Background(), "web")
	if err != nil || got.ID != standalone.ID || got.Target == nil || !got.Target.Valid() {
		t.Fatalf("Inspect standalone: got=%+v err=%v", got, err)
	}
	var stoppedEv podman.Container
	if err := cli.Stop(context.Background(), got.Identity, func(c podman.Container) error { stoppedEv = c; return nil }); err != nil {
		t.Fatalf("Stop standalone: %v", err)
	}
	if !stoppedEv.Running || stoppedEv.StartedAt == "" {
		t.Fatalf("beforeSend missed running evidence: %+v", stoppedEv)
	}
	got.StartedAt = stoppedEv.StartedAt
	afterStop, err := cli.Inspect(context.Background(), got.ID)
	if err != nil || afterStop.Running {
		t.Fatalf("expected stopped container, got=%+v err=%v", afterStop, err)
	}
	if err := cli.Start(context.Background(), got.Identity); err != nil {
		t.Fatalf("Start standalone: %v", err)
	}
	if err := cli.Stop(context.Background(), got.Identity, func(c podman.Container) error { got.StartedAt = c.StartedAt; return nil }); err != nil {
		t.Fatalf("second Stop: %v", err)
	}
	var preIDs []string
	reclaimed, err := cli.Remove(context.Background(), got.Identity, func(ids []string) error { preIDs = ids; return nil })
	if err != nil || reclaimed || len(preIDs) != 6 {
		t.Fatalf("Remove standalone: reclaimed=%v preIDs=%d err=%v", reclaimed, len(preIDs), err)
	}
	if _, err := cli.Inspect(context.Background(), got.ID); !errors.Is(err, podman.ErrNotFound) || !errors.Is(err, extres.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after rm, got %v", err)
	}

	// Refuse Pod/service members and AutoRemove containers on Stop/Start/Remove.
	for _, tc := range []struct {
		name string
		row  podman.Container
		want error
	}{
		{"pod-id", podMember, podman.ErrPodMember},
		{"pod-name", podNamed, podman.ErrPodMember},
		{"pod-infra", podInfra, podman.ErrPodMember},
		{"pod-service", podService, podman.ErrPodMember},
		{"auto-remove", autoRm, podman.ErrAutoRemove},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inspected, err := cli.Inspect(context.Background(), tc.row.ID)
			if err != nil {
				t.Fatalf("inspect %s: %v", tc.name, err)
			}
			if err := cli.Stop(context.Background(), inspected.Identity, nil); !errors.Is(err, tc.want) || !errors.Is(err, podman.ErrNotSent) {
				t.Fatalf("Stop %s: err=%v, want %v + ErrNotSent", tc.name, err, tc.want)
			}
			if err := cli.Start(context.Background(), inspected.Identity); !errors.Is(err, tc.want) {
				t.Fatalf("Start %s: err=%v, want %v", tc.name, err, tc.want)
			}
			if _, err := cli.Remove(context.Background(), inspected.Identity, nil); !errors.Is(err, tc.want) {
				t.Fatalf("Remove %s: err=%v, want %v", tc.name, err, tc.want)
			}
		})
	}
}

func TestPodmanNameCollisionAndCollateralRemoval(t *testing.T) {
	if testing.Short() {
		t.Skip("fake Podman executable")
	}
	exe, state, _ := testenv.FakePodman(t)
	cli := podman.CLI{Executable: exe}
	victim := sampleRow("1", "victim", false)
	collider := sampleRow("2", victim.ID, false) // container named exactly equal to victim's full ID
	testenv.WritePodman(t, state, victim, collider)

	got, err := cli.Inspect(context.Background(), victim.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := cli.Stop(context.Background(), got.Identity, nil); !errors.Is(err, podman.ErrNameCollision) || !errors.Is(err, podman.ErrNotSent) {
		t.Fatalf("expected ErrNameCollision + ErrNotSent, got %v", err)
	}
	if _, err := cli.Remove(context.Background(), got.Identity, nil); !errors.Is(err, podman.ErrNameCollision) {
		t.Fatalf("expected ErrNameCollision on rm, got %v", err)
	}

	// Late collision during rm: collateral neighbor disappears.
	other := sampleRow("3", "neighbor", false)
	testenv.WritePodman(t, state, victim, other)
	t.Setenv("OBIT_FAKE_PODMAN_RM_REPLACE", victim.ID)
	if _, err := cli.Remove(context.Background(), got.Identity, nil); !errors.Is(err, podman.ErrAmbiguousAction) || !errors.Is(err, extres.ErrAmbiguousAction) {
		t.Fatalf("expected ErrAmbiguousAction on collateral rm, got %v", err)
	}
}

func TestPodmanPinnedTargetAndStartedAtDrift(t *testing.T) {
	if testing.Short() {
		t.Skip("fake Podman executable")
	}
	exe, state, _ := testenv.FakePodman(t)
	cli := podman.CLI{Executable: exe}
	row := sampleRow("4", "pinned", false)
	testenv.WritePodman(t, state, row)

	got, err := cli.Inspect(context.Background(), "pinned")
	if err != nil {
		t.Fatal(err)
	}
	// Switching storage root must fail with ErrTarget, never ErrNotFound.
	t.Setenv("OBIT_FAKE_PODMAN_GRAPHROOT", "/var/tmp/other-storage")
	if _, err := cli.Inspect(podman.WithTarget(context.Background(), got.Target), got.ID); !errors.Is(err, podman.ErrTarget) {
		t.Fatalf("expected ErrTarget after storage switch, got %v", err)
	}
	t.Setenv("OBIT_FAKE_PODMAN_GRAPHROOT", "")

	// Manual restart + stop drifts StartedAt: Remove must report reclaimed and preserve container.
	buriedID := got.Identity
	if err := cli.Start(context.Background(), buriedID); err != nil {
		t.Fatal(err)
	}
	if err := cli.Stop(context.Background(), buriedID, nil); err != nil {
		t.Fatal(err)
	}
	reclaimed, err := cli.Remove(context.Background(), buriedID, nil)
	if err != nil || !reclaimed {
		t.Fatalf("expected reclaimed=true after StartedAt drift, got reclaimed=%v err=%v", reclaimed, err)
	}
	if _, err := cli.Inspect(context.Background(), buriedID.ID); err != nil {
		t.Fatalf("drifted container was removed: %v", err)
	}
}

func TestPodmanUnavailableGracefulDegradation(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	cli := podman.CLI{Executable: "podman-definitely-missing"}
	err := cli.Available(context.Background())
	if !errors.Is(err, podman.ErrUnavailable) || !errors.Is(err, extres.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable for missing binary, got %v", err)
	}
	if diag := podman.Diagnostic(exec.ErrNotFound); !strings.Contains(diag, "Install Podman CLI") {
		t.Fatalf("unexpected diagnostic: %s", diag)
	}
	if diag := podman.Diagnostic(context.DeadlineExceeded); !strings.Contains(diag, "timed out") {
		t.Fatalf("unexpected timeout diagnostic: %s", diag)
	}
	if diag := podman.Diagnostic(errors.New("permission denied")); !strings.Contains(diag, "permissions") {
		t.Fatalf("unexpected permission diagnostic: %s", diag)
	}
}

func TestPodmanStopWaitAndReclaimedRules(t *testing.T) {
	c := sampleRow("5", "wait", false)
	c.Target = &podman.Target{Mode: "local", GraphRoot: "/storage", OSType: "linux", EngineID: "local|h|rootless=true|/storage"}
	if got := c.StopWait(); got != 15*time.Second {
		t.Fatalf("linux default StopWait = %v, want 15s", got)
	}
	custom := 20
	c.StopTimeout = &custom
	if got := c.StopWait(); got != 25*time.Second {
		t.Fatalf("custom StopWait = %v, want 25s", got)
	}
	neg := -1
	c.StopTimeout = &neg
	if got := c.StopWait(); got != 24*time.Hour {
		t.Fatalf("infinite StopWait = %v, want 24h", got)
	}

	// Never-started container at burial: still never started -> not reclaimed (purge allowed).
	neverStarted := c
	neverStarted.StartedAt = ""
	noStamp := neverStarted.Identity
	if reclaimed, err := neverStarted.Reclaimed(noStamp); reclaimed || err != nil {
		t.Fatalf("never-started container still stopped should allow purge: reclaimed=%v err=%v", reclaimed, err)
	}
	// Never-started container at burial, started once later then stopped -> reclaimed (protected).
	if reclaimed, err := c.Reclaimed(noStamp); !reclaimed || err != nil {
		t.Fatalf("never-started container started later must be reclaimed: reclaimed=%v err=%v", reclaimed, err)
	}
	// Burial had StartedAt, but live inspect now reports empty StartedAt -> conservatively refused.
	if reclaimed, err := neverStarted.Reclaimed(c.Identity); reclaimed || err == nil {
		t.Fatalf("expected error when live StartedAt vanished: reclaimed=%v err=%v", reclaimed, err)
	}
	// Running container is always reclaimed.
	c.Running = true
	if reclaimed, err := c.Reclaimed(noStamp); !reclaimed || err != nil {
		t.Fatalf("running container must be reclaimed: reclaimed=%v err=%v", reclaimed, err)
	}
}

func TestPodmanCheckRemovalDetectsCollateralDisappearance(t *testing.T) {
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	if err := podman.CheckRemoval([]string{a, b}, []string{b}, a); err != nil {
		t.Fatalf("expected clean removal, got %v", err)
	}
	if err := podman.CheckRemoval([]string{a, b}, []string{}, a); !errors.Is(err, podman.ErrAmbiguousAction) {
		t.Fatalf("expected ErrAmbiguousAction when neighbor vanished, got %v", err)
	}
}

func TestPodmanRemoteMachineDefaultConnectionAndImplicitFallback(t *testing.T) {
	if testing.Short() {
		t.Skip("fake Podman executable")
	}
	t.Run("podman-machine-uses-default-connection-never-url", func(t *testing.T) {
		exe, state, logPath := testenv.FakePodman(t)
		t.Setenv("OBIT_FAKE_PODMAN_SERVICE_IS_REMOTE", "1")
		t.Setenv("OBIT_FAKE_PODMAN_REMOTE_SOCKET", "ssh://core@127.0.0.1:54321/run/user/1000/podman/podman.sock")
		t.Setenv("OBIT_FAKE_PODMAN_REJECT_URL", "1")
		t.Setenv("OBIT_FAKE_PODMAN_DEFAULT_CONN", "podman-machine-default")
		t.Setenv("OBIT_FAKE_PODMAN_CONNECTIONS", `[{"Name":"other","Default":false},{"Name":"podman-machine-default","Default":true,"IsMachine":true}]`)

		cli := podman.CLI{Executable: exe}
		row := sampleRow("7", "machine-app", true)
		testenv.WritePodman(t, state, row)

		got, err := cli.Inspect(context.Background(), "machine-app")
		if err != nil {
			t.Fatalf("Inspect on Podman Machine: %v", err)
		}
		if got.Target == nil || got.Target.Mode != "remote" || got.Target.Connection != "podman-machine-default" || got.Target.URL != "" {
			t.Fatalf("unexpected Podman Machine target: %+v", got.Target)
		}
		if err := cli.Stop(context.Background(), got.Identity, nil); err != nil {
			t.Fatalf("Stop on Podman Machine: %v", err)
		}
		if err := cli.Start(context.Background(), got.Identity); err != nil {
			t.Fatalf("Start on Podman Machine: %v", err)
		}
		if err := cli.Stop(context.Background(), got.Identity, func(c podman.Container) error { got.StartedAt = c.StartedAt; return nil }); err != nil {
			t.Fatalf("second Stop on Podman Machine: %v", err)
		}
		if reclaimed, err := cli.Remove(context.Background(), got.Identity, nil); err != nil || reclaimed {
			t.Fatalf("Remove on Podman Machine: reclaimed=%v err=%v", reclaimed, err)
		}
		sawConn := false
		for _, call := range testenv.PodmanCalls(t, logPath) {
			for i, arg := range call {
				if arg == "--url" {
					t.Fatalf("Podman Machine must never pass --url: %v", call)
				}
				if arg == "--connection" && i+1 < len(call) && call[i+1] == "podman-machine-default" {
					sawConn = true
				}
			}
		}
		if !sawConn {
			t.Fatalf("expected --connection podman-machine-default in call log")
		}
	})

	for _, tc := range []struct {
		name string
		envK string
		envV string
	}{
		{"implicit-remote-empty-connections", "OBIT_FAKE_PODMAN_CONNECTIONS", "[]"},
		{"implicit-remote-connection-list-fails", "OBIT_FAKE_PODMAN_CONNECTIONS_FAIL", "1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			exe, state, logPath := testenv.FakePodman(t)
			t.Setenv("OBIT_FAKE_PODMAN_SERVICE_IS_REMOTE", "1")
			t.Setenv("OBIT_FAKE_PODMAN_REMOTE_SOCKET", "/run/user/1000/podman/podman.sock")
			t.Setenv("OBIT_FAKE_PODMAN_REJECT_URL", "1")
			t.Setenv(tc.envK, tc.envV)

			cli := podman.CLI{Executable: exe}
			row := sampleRow("8", "implicit-app", true)
			testenv.WritePodman(t, state, row)

			got, err := cli.Inspect(context.Background(), "implicit-app")
			if err != nil {
				t.Fatalf("Inspect implicit remote: %v", err)
			}
			if got.Target == nil || got.Target.Mode != "remote" || got.Target.Connection != "" || got.Target.URL != "" || !got.Target.Valid() {
				t.Fatalf("unexpected implicit remote target: %+v", got.Target)
			}
			if err := cli.Stop(context.Background(), got.Identity, nil); err != nil {
				t.Fatalf("Stop implicit remote: %v", err)
			}
			for _, call := range testenv.PodmanCalls(t, logPath) {
				for _, arg := range call {
					if arg == "--url" || arg == "--connection" {
						t.Fatalf("implicit remote must not pass %s: %v", arg, call)
					}
				}
			}
			t.Setenv("OBIT_FAKE_PODMAN_GRAPHROOT", "/var/tmp/switched-remote-store")
			if _, err := cli.Inspect(podman.WithTarget(context.Background(), got.Target), got.ID); !errors.Is(err, podman.ErrTarget) {
				t.Fatalf("expected ErrTarget when implicit remote EngineID drifts, got %v", err)
			}
		})
	}
}

func TestPodmanTargetEnvStrippingAndPreservation(t *testing.T) {
	if testing.Short() {
		t.Skip("fake Podman executable")
	}
	exe, state, logPath := testenv.FakePodman(t)
	cli := podman.CLI{Executable: exe}
	localRow := sampleRow("9", "local-app", false)
	remoteRow := sampleRow("a", "remote-app", false)
	testenv.WritePodman(t, state, localRow)
	testenv.WritePodman(t, state+".other", remoteRow)

	// Empty and whitespace CONTAINER_HOST/CONTAINER_CONNECTION are stripped to keep local mode.
	for _, val := range []string{"", "   "} {
		t.Setenv("CONTAINER_HOST", val)
		t.Setenv("CONTAINER_CONNECTION", val)
		got, err := cli.Inspect(context.Background(), "local-app")
		if err != nil {
			t.Fatalf("Inspect with blank env %q failed: %v", val, err)
		}
		if got.Target == nil || got.Target.Mode != "local" || got.Target.Connection != "" || got.Target.URL != "" {
			t.Fatalf("expected local target with blank env %q, got %+v", val, got.Target)
		}
	}

	// Non-empty explicit CONTAINER_CONNECTION is preserved.
	t.Setenv("CONTAINER_HOST", "")
	t.Setenv("CONTAINER_CONNECTION", "prod-box")
	gotConn, err := cli.Inspect(context.Background(), "remote-app")
	if err != nil {
		t.Fatalf("Inspect with CONTAINER_CONNECTION: %v", err)
	}
	if gotConn.Target == nil || gotConn.Target.Mode != "remote" || gotConn.Target.Connection != "prod-box" || gotConn.Target.URL != "" {
		t.Fatalf("expected pinned --connection target, got %+v", gotConn.Target)
	}

	// Non-empty explicit CONTAINER_HOST is preserved.
	t.Setenv("CONTAINER_CONNECTION", "")
	t.Setenv("CONTAINER_HOST", "ssh://user@host/run/podman.sock")
	gotURL, err := cli.Inspect(context.Background(), "remote-app")
	if err != nil {
		t.Fatalf("Inspect with CONTAINER_HOST: %v", err)
	}
	if gotURL.Target == nil || gotURL.Target.Mode != "remote" || gotURL.Target.URL != "ssh://user@host/run/podman.sock" || gotURL.Target.Connection != "" {
		t.Fatalf("expected pinned --url target, got %+v", gotURL.Target)
	}

	var sawConn, sawURL bool
	for _, call := range testenv.PodmanCalls(t, logPath) {
		for i, arg := range call {
			if arg == "--connection" && i+1 < len(call) && call[i+1] == "prod-box" {
				sawConn = true
			}
			if arg == "--url" && i+1 < len(call) && call[i+1] == "ssh://user@host/run/podman.sock" {
				sawURL = true
			}
		}
	}
	if !sawConn || !sawURL {
		t.Fatalf("expected both explicit --connection and --url calls recorded: conn=%v url=%v", sawConn, sawURL)
	}
}

func TestPodmanNeverStartedPurgeAndReclaim(t *testing.T) {
	if testing.Short() {
		t.Skip("fake Podman executable")
	}
	exe, state, _ := testenv.FakePodman(t)
	cli := podman.CLI{Executable: exe}
	unused := sampleRow("c", "created-only", false)
	unused.StartedAt = ""
	reclaimedRow := sampleRow("d", "created-then-started", false)
	reclaimedRow.StartedAt = ""
	testenv.WritePodman(t, state, unused, reclaimedRow)

	// Never started at burial and still never started -> Remove purges cleanly.
	gotUnused, err := cli.Inspect(context.Background(), "created-only")
	if err != nil || gotUnused.StartedAt != "" {
		t.Fatalf("Inspect unused: got=%+v err=%v", gotUnused, err)
	}
	reclaimed, err := cli.Remove(context.Background(), gotUnused.Identity, nil)
	if err != nil || reclaimed {
		t.Fatalf("Remove never-started container: reclaimed=%v err=%v", reclaimed, err)
	}
	if _, err := cli.Inspect(context.Background(), gotUnused.ID); !errors.Is(err, podman.ErrNotFound) {
		t.Fatalf("expected never-started container removed, got %v", err)
	}

	// Never started at burial, then started once and stopped -> Remove preserves as reclaimed.
	gotReclaimed, err := cli.Inspect(context.Background(), "created-then-started")
	if err != nil || gotReclaimed.StartedAt != "" {
		t.Fatalf("Inspect reclaimed candidate: got=%+v err=%v", gotReclaimed, err)
	}
	if err := cli.Start(context.Background(), gotReclaimed.Identity); err != nil {
		t.Fatal(err)
	}
	if err := cli.Stop(context.Background(), gotReclaimed.Identity, nil); err != nil {
		t.Fatal(err)
	}
	reclaimed, err = cli.Remove(context.Background(), gotReclaimed.Identity, nil)
	if err != nil || !reclaimed {
		t.Fatalf("expected reclaimed=true after starting never-started container, got reclaimed=%v err=%v", reclaimed, err)
	}
	if _, err := cli.Inspect(context.Background(), gotReclaimed.ID); err != nil {
		t.Fatalf("reclaimed container must be preserved: %v", err)
	}
}
