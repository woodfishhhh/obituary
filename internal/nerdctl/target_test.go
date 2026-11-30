package nerdctl_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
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

func TestNerdctlNativeInfoDockerCompatFallbackAndNamespaceVerification(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl executable")
	}
	exe, state, logPath := testenv.FakeNerdctl(t)
	cli := nerdctl.CLI{Executable: exe}

	// Native mode detects non-default wrapper namespace without CONTAINERD_NAMESPACE.
	workRow := sampleRow("1", "work-app", true)
	workRow.Labels = map[string]string{"nerdctl/namespace": "work"}
	testenv.WriteNerdctl(t, state, workRow)
	t.Setenv("OBIT_FAKE_NERDCTL_DEFAULT_NS", "work")
	gotWork, err := cli.Inspect(context.Background(), "work-app")
	if err != nil || gotWork.Target == nil || gotWork.Target.Namespace != "work" {
		t.Fatalf("native info non-default namespace: got=%+v err=%v", gotWork, err)
	}
	sawNative := false
	for _, call := range testenv.NerdctlCalls(t, logPath) {
		for i := 0; i+1 < len(call); i++ {
			if call[i] == "--mode" && call[i+1] == "native" {
				sawNative = true
			}
		}
	}
	if !sawNative {
		t.Fatalf("expected nerdctl info --mode native call, got %v", testenv.NerdctlCalls(t, logPath))
	}

	// Case-sensitive verifyTargetMatch rejects "Work" when target expects "work".
	t.Setenv("OBIT_FAKE_NERDCTL_FORCE_NAMESPACE", "Work")
	if _, err := cli.Inspect(nerdctl.WithTarget(context.Background(), gotWork.Target), gotWork.ID); !errors.Is(err, nerdctl.ErrTarget) {
		t.Fatalf("expected case-sensitive ErrTarget for Work vs work, got %v", err)
	}
	t.Setenv("OBIT_FAKE_NERDCTL_FORCE_NAMESPACE", "")
	t.Setenv("OBIT_FAKE_NERDCTL_DEFAULT_NS", "")

	// Dockercompat fallback omits Namespace from info; if live container reports a different
	// nerdctl/namespace label or row.Namespace, Inspect must fail closed instead of forging "default".
	t.Setenv("OBIT_FAKE_NERDCTL_INFO_MODE", "dockercompat")
	conflictCases := []struct {
		name string
		row  nerdctl.Container
	}{
		{"label-dev", func() nerdctl.Container {
			r := sampleRow("2", "lbl-dev", true)
			r.Labels = map[string]string{"nerdctl/namespace": "dev"}
			return r
		}()},
		{"label-case-mismatch", func() nerdctl.Container {
			r := sampleRow("3", "lbl-case", true)
			r.Labels = map[string]string{"nerdctl/namespace": "Default"}
			return r
		}()},
		{"label-k8s", func() nerdctl.Container {
			r := sampleRow("4", "lbl-k8s", true)
			r.Labels = map[string]string{"nerdctl/namespace": "k8s.io"}
			return r
		}()},
		{"row-ns-mismatch", func() nerdctl.Container {
			r := sampleRow("5", "row-ns", true)
			r.Namespace = "dev"
			return r
		}()},
		{"row-and-label-conflict", func() nerdctl.Container {
			r := sampleRow("6", "both-conflict", true)
			r.Namespace = "default"
			r.Labels = map[string]string{"nerdctl/namespace": "dev"}
			return r
		}()},
	}
	for _, tc := range conflictCases {
		t.Run(tc.name, func(t *testing.T) {
			testenv.WriteNerdctl(t, state, tc.row)
			_, err := cli.Inspect(context.Background(), tc.row.ID)
			if !errors.Is(err, nerdctl.ErrIdentity) || !errors.Is(err, nerdctl.ErrTarget) {
				t.Fatalf("expected ErrIdentity+ErrTarget for %s, got %v", tc.name, err)
			}
		})
	}
}

func TestNerdctlTomlPinningAndDriftImmunity(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl executable")
	}
	exe, state, _ := testenv.FakeNerdctl(t)
	cli := nerdctl.CLI{Executable: exe}

	defaultRow := sampleRow("1", "def-app", true)
	defaultRow.Labels = map[string]string{"nerdctl/namespace": "default"}
	testenv.WriteNerdctl(t, state, defaultRow)

	tomlDir := t.TempDir()
	customToml := filepath.Join(tomlDir, "custom.toml")
	if err := os.WriteFile(customToml, []byte("address = \"unix:///custom/from-toml.sock\"\nnamespace = \"team-a\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	evilToml := filepath.Join(tomlDir, "evil.toml")
	if err := os.WriteFile(evilToml, []byte("address = \"unix:///evil/other.sock\"\nnamespace = \"evil\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	customRow := sampleRow("2", "toml-app", true)
	customRow.Labels = map[string]string{"nerdctl/namespace": "team-a"}
	testenv.WriteNerdctl(t, state+".other.ns.team-a", customRow)

	// 1) Register default container without NERDCTL_TOML, then set outer NERDCTL_TOML=evilToml.
	gotDef, err := cli.Inspect(context.Background(), "def-app")
	if err != nil || gotDef.Target.ConfigFile != "" || gotDef.Target.Namespace != "default" {
		t.Fatalf("Inspect default: got=%+v err=%v", gotDef, err)
	}
	t.Setenv("NERDCTL_TOML", evilToml)
	if err := cli.Stop(context.Background(), gotDef.Identity, nil); err != nil {
		t.Fatalf("Stop default with outer NERDCTL_TOML must ignore ambient config: %v", err)
	}
	afterDef, err := cli.Inspect(nerdctl.WithTarget(context.Background(), gotDef.Target), gotDef.ID)
	if err != nil || afterDef.Running {
		t.Fatalf("default container not stopped on original target: got=%+v err=%v", afterDef, err)
	}

	// 2) Register container WITH NERDCTL_TOML=customToml, then point outer NERDCTL_TOML elsewhere/unset.
	t.Setenv("NERDCTL_TOML", customToml)
	gotCustom, err := cli.Inspect(context.Background(), "toml-app")
	if err != nil || gotCustom.Target.ConfigFile != customToml || gotCustom.Target.Namespace != "team-a" {
		t.Fatalf("Inspect custom TOML: got=%+v err=%v", gotCustom, err)
	}
	t.Setenv("NERDCTL_TOML", evilToml)
	if err := cli.Stop(context.Background(), gotCustom.Identity, nil); err != nil {
		t.Fatalf("Stop custom TOML with switched outer NERDCTL_TOML: %v", err)
	}
	t.Setenv("NERDCTL_TOML", "")
	if err := cli.Start(context.Background(), gotCustom.Identity); err != nil {
		t.Fatalf("Start custom TOML with unset outer NERDCTL_TOML: %v", err)
	}
}

func TestNerdctlTargetValidationAndResolveTargetGuards(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl executable")
	}
	exe, _, logPath := testenv.FakeNerdctl(t)
	cli := nerdctl.CLI{Executable: exe}

	invalidNamespaces := []string{
		"", " default", "default ", "a b", "-bad", "--ns", "a/b", "a#b", "a|b",
		`a\b`, "a..b", ".", "..", "ns\n", "ns\x1b", "ns\x00", strings.Repeat("a", 77),
	}
	for _, ns := range invalidNamespaces {
		tgt := nerdctl.Target{Mode: "default", Namespace: ns, EngineID: "eng-1"}
		if tgt.Valid() {
			t.Fatalf("Target with invalid namespace %q reported Valid()", ns)
		}
		if strings.TrimSpace(ns) != "" && !strings.ContainsRune(ns, 0) {
			t.Setenv("CONTAINERD_NAMESPACE", ns)
			if err := cli.Available(context.Background()); !errors.Is(err, nerdctl.ErrTarget) {
				t.Fatalf("CONTAINERD_NAMESPACE=%q: expected ErrTarget, got %v", ns, err)
			}
		}
	}
	t.Setenv("CONTAINERD_NAMESPACE", "")

	invalidAddresses := []string{
		"-a", "--address", " unix:///x", "unix:///x ", "unix:///a b",
		"unix:///a\nb", "unix:///a\x1bb", "unix:///a\x00b", "unix:///a#ns=k8s.io", "unix:///a|eng",
	}
	for _, addr := range invalidAddresses {
		tgt := nerdctl.Target{Mode: "explicit", Address: addr, Namespace: "default", EngineID: "eng-1"}
		if tgt.Valid() {
			t.Fatalf("Target with invalid address %q reported Valid()", addr)
		}
		if !strings.ContainsRune(addr, 0) {
			t.Setenv("CONTAINERD_ADDRESS", addr)
			if err := cli.Available(context.Background()); !errors.Is(err, nerdctl.ErrTarget) {
				t.Fatalf("CONTAINERD_ADDRESS=%q: expected ErrTarget, got %v", addr, err)
			}
		}
	}
	t.Setenv("CONTAINERD_ADDRESS", "")

	for _, cfg := range []string{" /tmp/a.toml", "/tmp/a.toml ", "/tmp/a\n.toml", "/tmp/a\x1b.toml", "/tmp/a\x00.toml"} {
		tgt := nerdctl.Target{Mode: "default", Namespace: "default", ConfigFile: cfg, EngineID: "eng-1"}
		if tgt.Valid() {
			t.Fatalf("Target with invalid configFile %q reported Valid()", cfg)
		}
		if !strings.ContainsRune(cfg, 0) {
			t.Setenv("NERDCTL_TOML", cfg)
			if err := cli.Available(context.Background()); !errors.Is(err, nerdctl.ErrTarget) {
				t.Fatalf("NERDCTL_TOML=%q: expected ErrTarget, got %v", cfg, err)
			}
		}
	}
	t.Setenv("NERDCTL_TOML", "")

	if calls := testenv.NerdctlCalls(t, logPath); len(calls) != 0 {
		t.Fatalf("invalid env targets invoked nerdctl binary: %v", calls)
	}

	validTargets := []nerdctl.Target{
		{Mode: "default", Namespace: "default", EngineID: "eng-1"},
		{Mode: "default", Namespace: "Team_1-ns.2", EngineID: "eng-1"},
		{Mode: "explicit", Address: "unix:///run/containerd/containerd.sock", Namespace: "dev", EngineID: "eng-1"},
		{Mode: "explicit", Address: `\\.\pipe\containerd-containerd`, Namespace: "dev", EngineID: "eng-1"},
	}
	for _, tgt := range validTargets {
		if !tgt.Valid() {
			t.Fatalf("expected valid target: %+v", tgt)
		}
	}
}
