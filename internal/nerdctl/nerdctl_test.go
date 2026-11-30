package nerdctl_test

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/nerdctl"
	"github.com/woodfishhhh/obituary/internal/testenv"
)

func sampleRow(idChar, name string, running bool) nerdctl.Container {
	id := strings.Repeat(idChar, 64)
	created := time.Date(2026, 11, 30, 10, 0, 0, 0, time.UTC)
	started := time.Date(2026, 11, 30, 10, 1, 0, 0, time.UTC).Format(time.RFC3339Nano)
	return nerdctl.Container{
		Identity: nerdctl.Identity{
			ID:        id,
			ShortID:   id[:12],
			Name:      name,
			Created:   created,
			StartedAt: started,
		},
		Running: running,
	}
}

func TestNerdctlCLIFullLifecycleAndAdmissionGuards(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl executable")
	}
	exe, state, _ := testenv.FakeNerdctl(t)
	cli := nerdctl.CLI{Executable: exe}

	standalone := sampleRow("a", "web", true)
	k8sLabel := sampleRow("b", "k8s-app", true)
	k8sLabel.Labels = map[string]string{"io.kubernetes.pod.name": "web-0"}
	criLabel := sampleRow("c", "cri-app", true)
	criLabel.Labels = map[string]string{"io.cri-containerd.kind": "sandbox"}
	compose := sampleRow("d", "compose-app", true)
	compose.Labels = map[string]string{"com.docker.compose.project": "demo", "com.docker.compose.service": "api"}
	nerdctlCompose := sampleRow("2", "nerdctl-compose-app", true)
	nerdctlCompose.Labels = map[string]string{"nerdctl/compose.project": "demo"}
	podmanCompose := sampleRow("3", "podman-compose-app", true)
	podmanCompose.Labels = map[string]string{"io.podman.compose.project": "demo"}
	svcRow := sampleRow("e", "svc-app", true)
	svcRow.IsService = true
	podRow := sampleRow("4", "pod-app", true)
	podRow.Pod = "pod-id-1"
	podNameRow := sampleRow("5", "podname-app", true)
	podNameRow.PodName = "web-pod"
	infraRow := sampleRow("6", "infra-app", true)
	infraRow.IsInfra = true
	swarmRow := sampleRow("7", "swarm-app", true)
	swarmRow.Labels = map[string]string{"com.docker.swarm.service.id": "svc123"}
	stackRow := sampleRow("8", "stack-app", true)
	stackRow.Labels = map[string]string{"com.docker.stack.namespace": "prod"}
	autoRm := sampleRow("f", "ephemeral", true)
	autoRm.AutoRemove = true
	autoRmLabel := sampleRow("1", "ephemeral-label", true)
	autoRmLabel.Labels = map[string]string{"nerdctl/auto-remove": "true"}

	testenv.WriteNerdctl(t, state,
		standalone, k8sLabel, criLabel, compose, nerdctlCompose, podmanCompose,
		svcRow, podRow, podNameRow, infraRow, swarmRow, stackRow, autoRm, autoRmLabel,
	)

	assertStandaloneLifecycle(t, cli, standalone, 14)
	assertAdmissionRefusals(t, cli, []admissionCase{
		{"k8s-label", k8sLabel, nerdctl.ErrKubernetes},
		{"cri-label", criLabel, nerdctl.ErrKubernetes},
		{"compose", compose, nerdctl.ErrCompose},
		{"nerdctl-compose", nerdctlCompose, nerdctl.ErrCompose},
		{"podman-compose", podmanCompose, nerdctl.ErrCompose},
		{"is-service", svcRow, nerdctl.ErrOrchestrated},
		{"pod", podRow, nerdctl.ErrOrchestrated},
		{"pod-name", podNameRow, nerdctl.ErrOrchestrated},
		{"is-infra", infraRow, nerdctl.ErrOrchestrated},
		{"swarm", swarmRow, nerdctl.ErrOrchestrated},
		{"stack", stackRow, nerdctl.ErrOrchestrated},
		{"auto-remove", autoRm, nerdctl.ErrAutoRemove},
		{"auto-remove-label", autoRmLabel, nerdctl.ErrAutoRemove},
	})
}

type admissionCase struct {
	name string
	row  nerdctl.Container
	want error
}

func assertStandaloneLifecycle(t *testing.T, cli nerdctl.CLI, standalone nerdctl.Container, total int) {
	t.Helper()
	got, err := cli.Inspect(context.Background(), "web")
	if err != nil || got.ID != standalone.ID || got.Target == nil || !got.Target.Valid() || got.Target.Namespace != "default" {
		t.Fatalf("Inspect standalone: got=%+v err=%v", got, err)
	}
	var stoppedEv nerdctl.Container
	if err := cli.Stop(context.Background(), got.Identity, func(c nerdctl.Container) error { stoppedEv = c; return nil }); err != nil {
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
	if err := cli.Stop(context.Background(), got.Identity, func(c nerdctl.Container) error { got.StartedAt = c.StartedAt; return nil }); err != nil {
		t.Fatalf("second Stop: %v", err)
	}
	var preIDs []string
	reclaimed, err := cli.Remove(context.Background(), got.Identity, func(ids []string) error { preIDs = ids; return nil })
	if err != nil || reclaimed || len(preIDs) != total {
		t.Fatalf("Remove standalone: reclaimed=%v preIDs=%d err=%v", reclaimed, len(preIDs), err)
	}
	if _, err := cli.Inspect(context.Background(), got.ID); !errors.Is(err, nerdctl.ErrNotFound) || !errors.Is(err, extres.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after rm, got %v", err)
	}
}

func assertAdmissionRefusals(t *testing.T, cli nerdctl.CLI, cases []admissionCase) {
	t.Helper()
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			inspected, err := cli.Inspect(context.Background(), tc.row.ID)
			if err != nil {
				t.Fatalf("inspect %s: %v", tc.name, err)
			}
			if err := cli.Stop(context.Background(), inspected.Identity, nil); !errors.Is(err, tc.want) || !errors.Is(err, nerdctl.ErrNotSent) {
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

func TestNerdctlKubernetesNamespaceRefusedAcrossLifecycle(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl executable")
	}
	exe, state, _ := testenv.FakeNerdctl(t)
	cli := nerdctl.CLI{Executable: exe}
	row := sampleRow("2", "kube-coredns", true)
	testenv.WriteNerdctl(t, state+".ns.k8s.io", row)
	t.Setenv("CONTAINERD_NAMESPACE", "k8s.io")

	inspected, err := cli.Inspect(context.Background(), "kube-coredns")
	if err != nil {
		t.Fatalf("Inspect k8s.io container: %v", err)
	}
	if !inspected.IsKubernetes() {
		t.Fatalf("expected IsKubernetes for k8s.io target: %+v", inspected)
	}
	if err := cli.Stop(context.Background(), inspected.Identity, nil); !errors.Is(err, nerdctl.ErrKubernetes) || !errors.Is(err, nerdctl.ErrNotSent) {
		t.Fatalf("Stop k8s.io: err=%v", err)
	}
	if err := cli.Start(context.Background(), inspected.Identity); !errors.Is(err, nerdctl.ErrKubernetes) {
		t.Fatalf("Start k8s.io: err=%v", err)
	}
	if _, err := cli.Remove(context.Background(), inspected.Identity, nil); !errors.Is(err, nerdctl.ErrKubernetes) {
		t.Fatalf("Remove k8s.io: err=%v", err)
	}
}

func TestNerdctlNameCollisionAndCollateralRemoval(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl executable")
	}
	exe, state, _ := testenv.FakeNerdctl(t)
	cli := nerdctl.CLI{Executable: exe}
	victim := sampleRow("1", "victim", false)
	collider := sampleRow("2", victim.ID, false)
	testenv.WriteNerdctl(t, state, victim, collider)

	got, err := cli.Inspect(context.Background(), victim.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := cli.Stop(context.Background(), got.Identity, nil); !errors.Is(err, nerdctl.ErrNameCollision) || !errors.Is(err, nerdctl.ErrNotSent) {
		t.Fatalf("expected ErrNameCollision + ErrNotSent, got %v", err)
	}
	if err := cli.Start(context.Background(), got.Identity); !errors.Is(err, nerdctl.ErrNameCollision) {
		t.Fatalf("expected ErrNameCollision on start, got %v", err)
	}
	if _, err := cli.Remove(context.Background(), got.Identity, nil); !errors.Is(err, nerdctl.ErrNameCollision) {
		t.Fatalf("expected ErrNameCollision on rm, got %v", err)
	}

	other := sampleRow("3", "neighbor", false)
	testenv.WriteNerdctl(t, state, victim, other)
	t.Setenv("OBIT_FAKE_NERDCTL_RM_REPLACE", victim.ID)
	if _, err := cli.Remove(context.Background(), got.Identity, nil); !errors.Is(err, nerdctl.ErrAmbiguousAction) || !errors.Is(err, extres.ErrAmbiguousAction) {
		t.Fatalf("expected ErrAmbiguousAction on collateral rm, got %v", err)
	}
	t.Setenv("OBIT_FAKE_NERDCTL_RM_REPLACE", "")

	// A name collision appearing after noNameCollision must be caught by afterAction as ErrAmbiguousAction.
	testenv.WriteNerdctl(t, state, victim)
	t.Setenv("OBIT_FAKE_NERDCTL_COLLIDE_AFTER_CHECK", victim.ID)
	if err := cli.Start(context.Background(), got.Identity); !errors.Is(err, nerdctl.ErrAmbiguousAction) {
		t.Fatalf("expected ErrAmbiguousAction after post-check collision, got %v", err)
	}
}

func TestNerdctlPinnedTargetNamespaceAndStartedAtDrift(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl executable")
	}
	exe, state, _ := testenv.FakeNerdctl(t)
	cli := nerdctl.CLI{Executable: exe}
	row := sampleRow("4", "pinned", false)
	testenv.WriteNerdctl(t, state, row)

	got, err := cli.Inspect(context.Background(), "pinned")
	if err != nil {
		t.Fatal(err)
	}
	// Engine identity change must fail with ErrTarget, never ErrNotFound.
	t.Setenv("OBIT_FAKE_NERDCTL_DAEMON_ID", "other-containerd-uuid")
	if _, err := cli.Inspect(nerdctl.WithTarget(context.Background(), got.Target), got.ID); !errors.Is(err, nerdctl.ErrTarget) {
		t.Fatalf("expected ErrTarget after engine switch, got %v", err)
	}
	t.Setenv("OBIT_FAKE_NERDCTL_DAEMON_ID", "")

	// Broken wrapper ignoring --namespace must fail with ErrTarget.
	t.Setenv("OBIT_FAKE_NERDCTL_FORCE_NAMESPACE", "k8s.io")
	if _, err := cli.Inspect(nerdctl.WithTarget(context.Background(), got.Target), got.ID); !errors.Is(err, nerdctl.ErrTarget) {
		t.Fatalf("expected ErrTarget after namespace drift, got %v", err)
	}
	t.Setenv("OBIT_FAKE_NERDCTL_FORCE_NAMESPACE", "")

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

func TestNerdctlNeverStartedPurgeAndReclaim(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl executable")
	}
	exe, state, _ := testenv.FakeNerdctl(t)
	cli := nerdctl.CLI{Executable: exe}
	unused := sampleRow("c", "created-only", false)
	unused.StartedAt = ""
	reclaimedRow := sampleRow("d", "created-then-started", false)
	reclaimedRow.StartedAt = ""
	testenv.WriteNerdctl(t, state, unused, reclaimedRow)

	// Never started at burial and still never started -> Remove purges cleanly.
	gotUnused, err := cli.Inspect(context.Background(), "created-only")
	if err != nil || gotUnused.StartedAt != "" {
		t.Fatalf("Inspect unused: got=%+v err=%v", gotUnused, err)
	}
	reclaimed, err := cli.Remove(context.Background(), gotUnused.Identity, nil)
	if err != nil || reclaimed {
		t.Fatalf("Remove never-started container: reclaimed=%v err=%v", reclaimed, err)
	}
	if _, err := cli.Inspect(context.Background(), gotUnused.ID); !errors.Is(err, nerdctl.ErrNotFound) {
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

func TestNerdctlUnavailableGracefulDegradation(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	cli := nerdctl.CLI{Executable: "nerdctl-definitely-missing"}
	err := cli.Available(context.Background())
	if !errors.Is(err, nerdctl.ErrUnavailable) || !errors.Is(err, extres.ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable for missing binary, got %v", err)
	}
	if diag := nerdctl.Diagnostic(exec.ErrNotFound); !strings.Contains(diag, "Install nerdctl") {
		t.Fatalf("unexpected diagnostic: %s", diag)
	}
	if diag := nerdctl.Diagnostic(context.DeadlineExceeded); !strings.Contains(diag, "timed out") {
		t.Fatalf("unexpected timeout diagnostic: %s", diag)
	}
	if diag := nerdctl.Diagnostic(errors.New("permission denied")); !strings.Contains(diag, "permissions") {
		t.Fatalf("unexpected permission diagnostic: %s", diag)
	}
}

func TestNerdctlStopWaitAndReclaimedRules(t *testing.T) {
	c := sampleRow("5", "wait", false)
	c.Target = &nerdctl.Target{Mode: "default", Namespace: "default", OSType: "linux", EngineID: "id|h|overlayfs|rootless=true|default"}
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

	neverStarted := c
	neverStarted.StartedAt = ""
	noStamp := neverStarted.Identity
	if reclaimed, err := neverStarted.Reclaimed(noStamp); reclaimed || err != nil {
		t.Fatalf("never-started container still stopped should allow purge: reclaimed=%v err=%v", reclaimed, err)
	}
	if reclaimed, err := c.Reclaimed(noStamp); !reclaimed || err != nil {
		t.Fatalf("never-started container started later must be reclaimed: reclaimed=%v err=%v", reclaimed, err)
	}
	if reclaimed, err := neverStarted.Reclaimed(c.Identity); reclaimed || err == nil {
		t.Fatalf("expected error when live StartedAt vanished: reclaimed=%v err=%v", reclaimed, err)
	}
	c.Running = true
	if reclaimed, err := c.Reclaimed(noStamp); !reclaimed || err != nil {
		t.Fatalf("running container must be reclaimed: reclaimed=%v err=%v", reclaimed, err)
	}
}

func TestNerdctlCheckRemovalDetectsCollateralDisappearance(t *testing.T) {
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	if err := nerdctl.CheckRemoval([]string{a, b}, []string{b}, a); err != nil {
		t.Fatalf("expected clean removal, got %v", err)
	}
	if err := nerdctl.CheckRemoval([]string{a, b}, []string{}, a); !errors.Is(err, nerdctl.ErrAmbiguousAction) {
		t.Fatalf("expected ErrAmbiguousAction when neighbor vanished, got %v", err)
	}
}

func TestNerdctlNotFoundStderrPrecisionAndFalsePositiveGuards(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl executable")
	}
	exe, state, _ := testenv.FakeNerdctl(t)
	cli := nerdctl.CLI{Executable: exe}
	row := sampleRow("a", "web", true)
	testenv.WriteNerdctl(t, state, row)

	otherID := strings.Repeat("9", 64)
	falsePositives := []struct {
		name   string
		stderr string
	}{
		{"task-not-found", "failed to inspect container " + row.ID + ": task " + row.ID + " not found"},
		{"snapshot-not-found", "container " + row.ID + ": snapshot \"sha256:deadbeef\" not found"},
		{"image-not-found", "container " + row.ID + ": image \"alpine:latest\" not found"},
		{"runtime-not-found", "container " + row.ID + ": runtime \"io.containerd.runc.v2\" not found"},
		{"socket-not-found", "dial unix /run/containerd/containerd.sock: socket not found while inspecting container " + row.ID},
		{"pipe-not-found", `open \\.\pipe\containerd-containerd: pipe not found while inspecting container ` + row.ID},
		{"containerd-task-in-ns", `container "` + row.ID + `" in namespace "default": task "` + row.ID + `" not found`},
		{"containerd-wrong-ref", `container "` + otherID + `" in namespace "default": not found`},
		{"exec-not-found", `exec: "nerdctl": executable file not found in $PATH for container ` + row.ID},
	}
	for _, tc := range falsePositives {
		t.Run("false-positive/"+tc.name, func(t *testing.T) {
			t.Setenv("OBIT_FAKE_NERDCTL_INSPECT_STDERR", tc.stderr)
			_, err := cli.Inspect(context.Background(), row.ID)
			if errors.Is(err, nerdctl.ErrNotFound) || errors.Is(err, extres.ErrNotFound) {
				t.Fatalf("false positive ErrNotFound for %q: %v", tc.stderr, err)
			}
			if !errors.Is(err, nerdctl.ErrUnavailable) {
				t.Fatalf("expected ErrUnavailable for %q, got %v", tc.stderr, err)
			}
		})
	}

	truePositives := []struct {
		name   string
		stderr string
	}{
		{"no-such-container", `time="2026-11-30T10:00:00Z" level=fatal msg="no such container: ` + row.ID + `"`},
		{"no-such-object", "Error: No such object: " + row.ID},
		{"no-container-found", "no container found: " + row.ID},
		{"no-container-with-name-or-id", "no container with name or id " + row.ID},
		{"containerd-raw", `container "` + row.ID + `" in namespace "default": not found`},
		{"containerd-logrus", `time="2026-11-30T10:00:00Z" level=fatal msg="container \"` + row.ID + `\" in namespace \"default\": not found"`},
	}
	for _, tc := range truePositives {
		t.Run("true-positive/"+tc.name, func(t *testing.T) {
			t.Setenv("OBIT_FAKE_NERDCTL_INSPECT_STDERR", tc.stderr)
			_, err := cli.Inspect(context.Background(), row.ID)
			if !errors.Is(err, nerdctl.ErrNotFound) || !errors.Is(err, extres.ErrNotFound) {
				t.Fatalf("expected ErrNotFound for %q, got %v", tc.stderr, err)
			}
		})
	}
}

func TestNerdctlCrossNamespaceSameNameIsolationAndBeforeSendAbort(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl executable")
	}
	exe, state, logPath := testenv.FakeNerdctl(t)
	cli := nerdctl.CLI{Executable: exe}
	defWeb := sampleRow("a", "web", true)
	defWeb.Labels = map[string]string{"nerdctl/namespace": "default"}
	devWeb := sampleRow("b", "web", true)
	devWeb.Labels = map[string]string{"nerdctl/namespace": "dev"}
	testenv.WriteNerdctl(t, state, defWeb)
	testenv.WriteNerdctl(t, state+".ns.dev", devWeb)

	gotDefault, err := cli.Inspect(context.Background(), "web")
	if err != nil || gotDefault.Target.Namespace != "default" {
		t.Fatalf("Inspect default/web: got=%+v err=%v", gotDefault, err)
	}

	// Switch ambient namespace to dev where a same-name container "web" exists.
	t.Setenv("CONTAINERD_NAMESPACE", "dev")

	// BeforeSend error must abort with ErrNotSent and never invoke nerdctl stop.
	stopsBefore := countCLIVerbs(testenv.NerdctlCalls(t, logPath), "stop")
	abortErr := errors.New("concurrent extend")
	if err := cli.Stop(context.Background(), gotDefault.Identity, func(nerdctl.Container) error { return abortErr }); !errors.Is(err, nerdctl.ErrNotSent) || !errors.Is(err, abortErr) {
		t.Fatalf("expected ErrNotSent + abortErr, got %v", err)
	}
	if stopsAfter := countCLIVerbs(testenv.NerdctlCalls(t, logPath), "stop"); stopsAfter != stopsBefore {
		t.Fatalf("Stop invoked nerdctl stop despite BeforeSend error: before=%d after=%d", stopsBefore, stopsAfter)
	}

	// Lifecycle actions on default/web while ambient env is dev must leave dev/web untouched.
	// Also pass a wrong target in outer ctx to prove Stop/Start/Remove pin ctx for afterAction too.
	wrongCtx := nerdctl.WithTarget(context.Background(), &nerdctl.Target{
		Mode: "default", Namespace: "dev", EngineID: "wrong-engine",
	})
	if err := cli.Stop(wrongCtx, gotDefault.Identity, func(c nerdctl.Container) error { gotDefault.StartedAt = c.StartedAt; return nil }); err != nil {
		t.Fatalf("Stop default/web: %v", err)
	}
	if err := cli.Start(wrongCtx, gotDefault.Identity); err != nil {
		t.Fatalf("Start default/web: %v", err)
	}
	if err := cli.Stop(wrongCtx, gotDefault.Identity, func(c nerdctl.Container) error { gotDefault.StartedAt = c.StartedAt; return nil }); err != nil {
		t.Fatalf("second Stop default/web: %v", err)
	}
	if reclaimed, err := cli.Remove(wrongCtx, gotDefault.Identity, nil); err != nil || reclaimed {
		t.Fatalf("Remove default/web: reclaimed=%v err=%v", reclaimed, err)
	}
	if _, err := cli.Inspect(nerdctl.WithTarget(context.Background(), gotDefault.Target), defWeb.ID); !errors.Is(err, nerdctl.ErrNotFound) {
		t.Fatalf("expected default/web removed, got %v", err)
	}
	gotDev, err := cli.Inspect(context.Background(), "web")
	if err != nil || gotDev.ID != devWeb.ID || !gotDev.Running || gotDev.Target.Namespace != "dev" {
		t.Fatalf("dev/web was disturbed: got=%+v err=%v", gotDev, err)
	}
}

func TestNerdctlCLIRefusesNilTargetWithoutRunningBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl executable")
	}
	exe, state, logPath := testenv.FakeNerdctl(t)
	cli := nerdctl.CLI{Executable: exe}
	row := sampleRow("a", "web", true)
	testenv.WriteNerdctl(t, state, row)

	nilTarget := row.Identity
	nilTarget.Target = nil
	if nilTarget.Valid() {
		t.Fatal("Identity with nil Target must not be Valid")
	}
	if err := cli.Stop(context.Background(), nilTarget, nil); !errors.Is(err, nerdctl.ErrIdentity) || !errors.Is(err, nerdctl.ErrNotSent) {
		t.Fatalf("Stop nil target: err=%v, want ErrIdentity+ErrNotSent", err)
	}
	if err := cli.Start(context.Background(), nilTarget); !errors.Is(err, nerdctl.ErrIdentity) {
		t.Fatalf("Start nil target: err=%v, want ErrIdentity", err)
	}
	if _, err := cli.Remove(context.Background(), nilTarget, nil); !errors.Is(err, nerdctl.ErrIdentity) {
		t.Fatalf("Remove nil target: err=%v, want ErrIdentity", err)
	}
	if calls := testenv.NerdctlCalls(t, logPath); len(calls) != 0 {
		t.Fatalf("nil-target operations invoked nerdctl: %v", calls)
	}
}

func countCLIVerbs(calls [][]string, verb string) int {
	n := 0
	for _, call := range calls {
		for _, arg := range call {
			if arg == verb {
				n++
				break
			}
		}
	}
	return n
}
