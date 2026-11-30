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
	autoRm := sampleRow("e", "ephemeral", true)
	autoRm.AutoRemove = true

	testenv.WritePodman(t, state, standalone, podMember, podNamed, podInfra, autoRm)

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
	if err != nil || reclaimed || len(preIDs) != 5 {
		t.Fatalf("Remove standalone: reclaimed=%v preIDs=%d err=%v", reclaimed, len(preIDs), err)
	}
	if _, err := cli.Inspect(context.Background(), got.ID); !errors.Is(err, podman.ErrNotFound) || !errors.Is(err, extres.ErrNotFound) {
		t.Fatalf("expected ErrNotFound after rm, got %v", err)
	}

	// Refuse Pod members and AutoRemove containers on Stop/Start/Remove.
	for _, tc := range []struct {
		name string
		row  podman.Container
		want error
	}{
		{"pod-id", podMember, podman.ErrPodMember},
		{"pod-name", podNamed, podman.ErrPodMember},
		{"pod-infra", podInfra, podman.ErrPodMember},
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

	// Missing StartedAt refuses deletion conservatively.
	noStamp := c.Identity
	noStamp.StartedAt = ""
	if reclaimed, err := c.Reclaimed(noStamp); reclaimed || err == nil {
		t.Fatalf("expected error when burial StartedAt missing: reclaimed=%v err=%v", reclaimed, err)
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
