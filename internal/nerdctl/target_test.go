package nerdctl_test

import (
	"context"
	"testing"

	"github.com/woodfishhhh/obituary/internal/nerdctl"
	"github.com/woodfishhhh/obituary/internal/testenv"
)

func TestNerdctlRancherDesktopImplicitAddressNeverPinnedAsFlag(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl executable")
	}
	exe, state, logPath := testenv.FakeNerdctl(t)
	// Simulate Rancher Desktop wrapper reporting an internal VM socket path in info,
	// while rejecting explicit --address flags from the host.
	t.Setenv("OBIT_FAKE_NERDCTL_IMPLICIT_ADDRESS", "unix:///run/k3s/containerd/containerd.sock")
	t.Setenv("OBIT_FAKE_NERDCTL_REJECT_ADDRESS", "1")
	t.Setenv("OBIT_FAKE_NERDCTL_HOST", "lima-rancher-desktop")

	cli := nerdctl.CLI{Executable: exe}
	row := sampleRow("7", "rancher-app", true)
	testenv.WriteNerdctl(t, state, row)

	got, err := cli.Inspect(context.Background(), "rancher-app")
	if err != nil {
		t.Fatalf("Inspect on Rancher Desktop wrapper: %v", err)
	}
	if got.Target == nil || got.Target.Mode != "default" || got.Target.Address != "" || got.Target.Namespace != "default" || !got.Target.Valid() {
		t.Fatalf("unexpected Rancher Desktop target: %+v", got.Target)
	}
	if err := cli.Stop(context.Background(), got.Identity, nil); err != nil {
		t.Fatalf("Stop on Rancher Desktop wrapper: %v", err)
	}
	if err := cli.Start(context.Background(), got.Identity); err != nil {
		t.Fatalf("Start on Rancher Desktop wrapper: %v", err)
	}
	if err := cli.Stop(context.Background(), got.Identity, func(c nerdctl.Container) error { got.StartedAt = c.StartedAt; return nil }); err != nil {
		t.Fatalf("second Stop on Rancher Desktop wrapper: %v", err)
	}
	if reclaimed, err := cli.Remove(context.Background(), got.Identity, nil); err != nil || reclaimed {
		t.Fatalf("Remove on Rancher Desktop wrapper: reclaimed=%v err=%v", reclaimed, err)
	}
	assertNoAddressFlagAndHasNamespace(t, testenv.NerdctlCalls(t, logPath), "default")
}

func assertNoAddressFlagAndHasNamespace(t *testing.T, calls [][]string, wantNS string) {
	t.Helper()
	sawNS := false
	for _, call := range calls {
		for i, arg := range call {
			if arg == "--address" || arg == "-a" {
				t.Fatalf("implicit wrapper mode must never pass %s: %v", arg, call)
			}
			if arg == "--namespace" && i+1 < len(call) && call[i+1] == wantNS {
				sawNS = true
			}
		}
	}
	if !sawNS {
		t.Fatalf("expected --namespace %s in call log: %v", wantNS, calls)
	}
}

func TestNerdctlTargetEnvStrippingAndExplicitPreservation(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl executable")
	}
	exe, state, logPath := testenv.FakeNerdctl(t)
	cli := nerdctl.CLI{Executable: exe}
	defaultRow := sampleRow("9", "default-app", false)
	devNSRow := sampleRow("a", "dev-app", false)
	explicitAddrRow := sampleRow("b", "addr-app", false)
	testenv.WriteNerdctl(t, state, defaultRow)
	testenv.WriteNerdctl(t, state+".ns.dev", devNSRow)
	testenv.WriteNerdctl(t, state+".other", explicitAddrRow)

	// Empty and whitespace CONTAINERD_ADDRESS / CONTAINERD_NAMESPACE / NERDCTL_TOML are stripped.
	for _, val := range []string{"", "   "} {
		t.Setenv("CONTAINERD_ADDRESS", val)
		t.Setenv("CONTAINERD_NAMESPACE", val)
		t.Setenv("NERDCTL_TOML", val)
		got, err := cli.Inspect(context.Background(), "default-app")
		if err != nil {
			t.Fatalf("Inspect with blank env %q failed: %v", val, err)
		}
		if got.Target == nil || got.Target.Mode != "default" || got.Target.Address != "" || got.Target.Namespace != "default" {
			t.Fatalf("expected default target with blank env %q, got %+v", val, got.Target)
		}
	}

	// Non-empty explicit CONTAINERD_NAMESPACE is pinned without --address.
	t.Setenv("CONTAINERD_ADDRESS", "")
	t.Setenv("CONTAINERD_NAMESPACE", "dev")
	gotNS, err := cli.Inspect(context.Background(), "dev-app")
	if err != nil {
		t.Fatalf("Inspect with CONTAINERD_NAMESPACE=dev: %v", err)
	}
	if gotNS.Target == nil || gotNS.Target.Mode != "default" || gotNS.Target.Address != "" || gotNS.Target.Namespace != "dev" {
		t.Fatalf("unexpected dev namespace target: %+v", gotNS.Target)
	}

	// Non-empty explicit CONTAINERD_ADDRESS is preserved as --address.
	t.Setenv("CONTAINERD_NAMESPACE", "")
	t.Setenv("CONTAINERD_ADDRESS", "unix:///custom/containerd.sock")
	gotAddr, err := cli.Inspect(context.Background(), "addr-app")
	if err != nil {
		t.Fatalf("Inspect with CONTAINERD_ADDRESS: %v", err)
	}
	if gotAddr.Target == nil || gotAddr.Target.Mode != "explicit" || gotAddr.Target.Address != "unix:///custom/containerd.sock" || gotAddr.Target.Namespace != "default" {
		t.Fatalf("unexpected explicit address target: %+v", gotAddr.Target)
	}
	assertExplicitCallsRecorded(t, testenv.NerdctlCalls(t, logPath))
}

func assertExplicitCallsRecorded(t *testing.T, calls [][]string) {
	t.Helper()
	var sawNS, sawAddr bool
	for _, call := range calls {
		for i, arg := range call {
			if arg == "--namespace" && i+1 < len(call) && call[i+1] == "dev" {
				sawNS = true
			}
			if arg == "--address" && i+1 < len(call) && call[i+1] == "unix:///custom/containerd.sock" {
				sawAddr = true
			}
		}
	}
	if !sawNS || !sawAddr {
		t.Fatalf("expected explicit --namespace dev and --address recorded: ns=%v addr=%v", sawNS, sawAddr)
	}
}
