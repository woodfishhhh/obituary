package e2e_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/cli/clitest"
	nerdctlcmd "github.com/woodfishhhh/obituary/internal/cli/nerdctl"
	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/nerdctl"
	"github.com/woodfishhhh/obituary/internal/testenv"
)

func TestNerdctlContainerSubprocessContracts(t *testing.T) {
	if testing.Short() {
		t.Skip("fake nerdctl subprocess contract E2E suite")
	}
	t.Run("1_OwnershipFullIDAndExpiryStop", testNerdctlOwnershipAndExpiryStop)
	t.Run("2_LosslessResurrectWithinRetention", testNerdctlResurrectWithinRetention)
	t.Run("3_PurgePreservesVolumeAndImage", testNerdctlPurgePreservesVolumeAndImage)
	t.Run("4_ManualRestartDriftAndSameNameProtected", testNerdctlManualRestartAndSameNameProtected)
	t.Run("5_RefusesKubernetesComposeServiceAndAutoRemove", testNerdctlRefusesNonStandalone)
	t.Run("6_IntentRecoveryAndLockIsolation", testNerdctlIntentRecoveryAndLockIsolation)
	t.Run("7_CrossNamespaceIsolationAndDryRunPurgeGuard", testNerdctlCrossNamespaceIsolationAndDryRunPurgeGuard)
}

func testNerdctlOwnershipAndExpiryStop(t *testing.T) {
	f := newFakeNerdctlFixture(t)
	repo := initNerdctlTempGitRepo(t)
	pre := f.newContainer("1", "pre-session", f.now.Add(-5*time.Minute), true)
	pre.Binds = []string{repo}

	if err := f.engine.Snapshot(repo, "sess-nerdctl"); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	inWindow := f.now.Add(10 * time.Minute)
	bind := f.newContainer("2", "standalone-bind", inWindow, true)
	bind.Binds = []string{filepath.Join(repo, "work")}
	compose := f.newContainer("3", "compose-svc", inWindow, true)
	compose.Binds = []string{repo}
	compose.Labels = map[string]string{"com.docker.compose.project": "demo", "com.docker.compose.project.working_dir": repo}
	k8s := f.newContainer("4", "k8s-worker", inWindow, true)
	k8s.Binds = []string{repo}
	k8s.Labels = map[string]string{"io.kubernetes.pod.name": "web-0"}
	unattr := f.newContainer("5", "unattributed", inWindow, true)
	f.write(pre, bind, compose, k8s, unattr)

	f.now = inWindow.Add(time.Minute)
	if _, err := f.engine.Finish(repo, "sess-nerdctl"); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	gotIDs, propID := readProposedNerdctlIDs(t, f)
	if !slices.Equal(gotIDs, []string{bind.ID}) {
		t.Fatalf("proposed IDs=%v want=[%s]", gotIDs, bind.ID)
	}
	approved, err := f.engine.Approve([]string{fmt.Sprintf("#%d", propID)})
	if err != nil || len(approved) != 1 || lifecycle.Failed(approved[0].Results) {
		t.Fatalf("approve: %+v %v", approved, err)
	}
	f.now = f.now.Add(8 * 24 * time.Hour)
	rows, err := f.svc.Sweep(false)
	if err != nil || len(rows) != 1 || rows[0].Action != lifecycle.ActionBuried {
		t.Fatalf("expired sweep: %+v %v", rows, err)
	}
	if f.running(bind.ID) || !f.running(unattr.ID) || !f.running(compose.ID) || !f.running(k8s.ID) {
		t.Fatalf("running states wrong after sweep")
	}
	early, err := f.svc.PurgeRefs([]string{fmt.Sprintf("#%d", rows[0].Burial.ID)}, false)
	if err != nil || len(early) != 1 || !strings.Contains(early[0].Error, "retention has not elapsed") {
		t.Fatalf("expected retention refusal: %+v %v", early, err)
	}
}

func readProposedNerdctlIDs(t *testing.T, f *fakeNerdctlFixture) ([]string, int64) {
	t.Helper()
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 || st.Proposals[0].Kind != ledger.ProposalContainer {
		t.Fatalf("expected 1 container proposal, got %+v err=%v", st.Proposals, err)
	}
	var ids []string
	for _, c := range st.Proposals[0].Candidates {
		if c.Kind != nerdctl.KindContainer || c.External == nil {
			t.Fatalf("invalid nerdctl candidate: %+v", c)
		}
		id, err := nerdctl.DecodeContainerCredential(*c.External)
		if err != nil || !id.Valid() || id.Target == nil || id.Target.Namespace != "default" {
			t.Fatalf("invalid decoded nerdctl credential: %+v err=%v", id, err)
		}
		ids = append(ids, id.ID)
	}
	slices.Sort(ids)
	return ids, st.Proposals[0].ID
}

func testNerdctlResurrectWithinRetention(t *testing.T) {
	clitest.IsolateRunner(t)
	f := newFakeNerdctlFixture(t)
	row := f.newContainer("a", "resurrect-app", f.now.Add(-time.Hour), true)
	f.write(row)

	out, _, err := clitest.Execute(t, nerdctlcmd.NewCmd(), "add", "resurrect-app", "2h", "--json")
	if err != nil {
		t.Fatalf("obit nerdctl add: %s %v", out, err)
	}
	var item ledger.Item
	if err := json.Unmarshal([]byte(out), &item); err != nil || item.Kind != nerdctl.KindContainer || item.External == nil {
		t.Fatalf("decoded CLI item: %s %v", out, err)
	}
	listOut, _, err := clitest.Execute(t, nerdctlcmd.NewCmd(), "list", "--json")
	if err != nil || !strings.Contains(listOut, row.ShortID) {
		t.Fatalf("obit nerdctl list: %s %v", listOut, err)
	}

	f.now = item.ExpiresAt.Add(time.Hour)
	if rows, err := f.svc.Sweep(false); err != nil || len(rows) != 1 || rows[0].Action != lifecycle.ActionBuried {
		t.Fatalf("sweep: %+v %v", rows, err)
	}
	if f.running(row.ID) {
		t.Fatalf("container %s still running after burial", row.ID)
	}
	res, err := f.svc.Resurrect([]string{fmt.Sprintf("#%d", item.ID)})
	if err != nil || len(res) != 1 || res[0].Action != lifecycle.ActionResurrected {
		t.Fatalf("resurrect: %+v %v", res, err)
	}
	if !f.running(row.ID) {
		t.Fatalf("resurrected container %s not running", row.ID)
	}
}

func testNerdctlPurgePreservesVolumeAndImage(t *testing.T) {
	f := newFakeNerdctlFixture(t)
	target := f.newContainer("b", "purge-me", f.now.Add(-time.Hour), true)
	target.Volumes = []string{"keep-data-vol"}
	neighbor := f.newContainer("c", "keep-neighbor", f.now.Add(-time.Hour), true)
	f.write(target, neighbor)

	if _, err := f.svc.AddExternal(nerdctl.KindContainer, "purge-me", lifecycle.AddOptions{ExpiresAt: f.now.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(2 * time.Hour)
	if rows, err := f.svc.Sweep(false); err != nil || len(rows) != 1 || rows[0].Action != lifecycle.ActionBuried {
		t.Fatalf("sweep before purge: %+v %v", rows, err)
	}
	f.now = f.now.Add(8 * 24 * time.Hour)
	_, purged, err := f.svc.Tick()
	if err != nil || len(purged) != 1 || purged[0].Action != lifecycle.ActionPurged {
		t.Fatalf("tick purge after retention: %+v %v", purged, err)
	}
	if _, err := f.inspect(target.ID); !errors.Is(err, nerdctl.ErrNotFound) {
		t.Fatalf("expected target removed after purge, got %v", err)
	}
	if !f.running(neighbor.ID) {
		t.Fatalf("neighbor container disturbed by purge")
	}
	assertNoUnsafeRmFlags(t, testenv.NerdctlCalls(t, f.log), target.ID)
}

func assertNoUnsafeRmFlags(t *testing.T, calls [][]string, targetID string) {
	t.Helper()
	sawRm := false
	for _, call := range calls {
		if !slices.Contains(call, "rm") {
			continue
		}
		sawRm = true
		for _, arg := range call {
			if arg == "-v" || arg == "--volumes" || arg == "-f" || arg == "--force" {
				t.Fatalf("rm passed unsafe flag %s: %v", arg, call)
			}
		}
		if call[len(call)-1] != targetID {
			t.Fatalf("rm did not target full container ID %s: %v", targetID, call)
		}
	}
	if !sawRm {
		t.Fatal("expected nerdctl rm call in trace")
	}
}

func testNerdctlManualRestartAndSameNameProtected(t *testing.T) {
	f := newFakeNerdctlFixture(t)
	created := f.now.Add(-time.Hour)
	runC := f.newContainer("1", "restart-run", created, true)
	driftC := f.newContainer("2", "restart-drift", created, true)
	swap1 := f.newContainer("3", "swap", created, true)
	neverStarted := f.newContainer("4", "never-started", created, false)
	f.write(runC, driftC, swap1, neverStarted)

	for _, name := range []string{"restart-run", "restart-drift", "swap", "never-started"} {
		if _, err := f.svc.AddExternal(nerdctl.KindContainer, name, lifecycle.AddOptions{ExpiresAt: f.now.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	f.now = f.now.Add(2 * time.Hour)
	if rows, err := f.svc.Sweep(false); err != nil || len(rows) != 4 {
		t.Fatalf("sweep: %+v %v", rows, err)
	}
	gotRun, _ := f.inspect(runC.ID)
	gotDrift, _ := f.inspect(driftC.ID)
	if err := f.cli.Start(context.Background(), gotRun.Identity); err != nil {
		t.Fatal(err)
	}
	if err := f.cli.Start(context.Background(), gotDrift.Identity); err != nil {
		t.Fatal(err)
	}
	if err := f.cli.Stop(context.Background(), gotDrift.Identity, nil); err != nil {
		t.Fatal(err)
	}
	swap2 := f.newContainer("5", "swap", f.now, true)
	removeContainerFromFakeState(t, f.state, swap1.ID, &swap2)

	f.now = f.now.Add(8 * 24 * time.Hour)
	_, purged, err := f.svc.Tick()
	if err != nil || len(purged) != 4 {
		t.Fatalf("tick after manual restart/swap: purged=%+v err=%v", purged, err)
	}
	assertProtectionOutcomes(t, f, purged, runC.ID, driftC.ID, swap2.ID, neverStarted.ID)
}

func assertProtectionOutcomes(t *testing.T, f *fakeNerdctlFixture, purged []lifecycle.GraveResult, runID, driftID, swap2ID, neverStartedID string) {
	t.Helper()
	counts := map[string]int{}
	for _, r := range purged {
		counts[r.Action]++
	}
	if counts[lifecycle.ActionResurrected] != 2 || counts[lifecycle.ActionLost] != 1 || counts[lifecycle.ActionPurged] != 1 {
		t.Fatalf("expected 2 resurrected + 1 lost + 1 purged, got %+v (%+v)", counts, purged)
	}
	if !f.running(runID) || f.running(driftID) || !f.running(swap2ID) {
		t.Fatalf("protected container states violated")
	}
	if _, err := f.inspect(driftID); err != nil {
		t.Fatalf("restarted+stopped container %s was removed: %v", driftID, err)
	}
	if _, err := f.inspect(neverStartedID); !errors.Is(err, nerdctl.ErrNotFound) {
		t.Fatalf("never-started container %s was not purged: %v", neverStartedID, err)
	}
}

func testNerdctlRefusesNonStandalone(t *testing.T) {
	f := newFakeNerdctlFixture(t)
	repo := initNerdctlTempGitRepo(t)
	if err := f.engine.Snapshot(repo, "sess-refuse"); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	inWindow := f.now.Add(5 * time.Minute)
	k8sLbl := f.newContainer("1", "k8s-lbl", inWindow, true)
	k8sLbl.Labels = map[string]string{"io.kubernetes.pod.name": "pod-a"}
	k8sLbl.Binds = []string{repo}
	comp := f.newContainer("2", "compose-app", inWindow, true)
	comp.Labels = map[string]string{"com.docker.compose.project": "stack-a"}
	comp.Binds = []string{repo}
	svc := f.newContainer("3", "svc-app", inWindow, true)
	svc.IsService = true
	svc.Binds = []string{repo}
	autoRm := f.newContainer("4", "autorm-app", inWindow, true)
	autoRm.AutoRemove = true
	autoRm.Binds = []string{repo}
	autoRmLbl := f.newContainer("5", "autorm-lbl", inWindow, true)
	autoRmLbl.Labels = map[string]string{"nerdctl/auto-remove": "true"}
	autoRmLbl.Binds = []string{repo}
	f.write(k8sLbl, comp, svc, autoRm, autoRmLbl)

	for _, tc := range []struct {
		name string
		want error
	}{
		{"k8s-lbl", nerdctl.ErrKubernetes},
		{"compose-app", nerdctl.ErrCompose},
		{"svc-app", nerdctl.ErrOrchestrated},
		{"autorm-app", nerdctl.ErrAutoRemove},
		{"autorm-lbl", nerdctl.ErrAutoRemove},
	} {
		if _, err := f.svc.AddExternal(nerdctl.KindContainer, tc.name, lifecycle.AddOptions{ExpiresAt: f.now.Add(time.Hour)}); !errors.Is(err, tc.want) {
			t.Fatalf("AddExternal %s: err=%v want %v", tc.name, err, tc.want)
		}
	}
	f.now = inWindow.Add(time.Minute)
	if _, err := f.engine.Finish(repo, "sess-refuse"); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if st, err := f.svc.Store.Read(); err != nil || len(st.Proposals) != 0 || len(st.Items) != 0 {
		t.Fatalf("non-standalone containers leaked into ledger: %+v err=%v", st, err)
	}

	// k8s.io namespace is refused even without io.kubernetes.* labels.
	kubeNS := f.newContainer("6", "kube-ns-box", inWindow, true)
	testenv.WriteNerdctl(t, f.state+".ns.k8s.io", kubeNS)
	t.Setenv("CONTAINERD_NAMESPACE", "k8s.io")
	if _, err := f.svc.AddExternal(nerdctl.KindContainer, "kube-ns-box", lifecycle.AddOptions{ExpiresAt: f.now.Add(time.Hour)}); !errors.Is(err, nerdctl.ErrKubernetes) {
		t.Fatalf("expected ErrKubernetes in k8s.io namespace, got %v", err)
	}
}

func testNerdctlIntentRecoveryAndLockIsolation(t *testing.T) {
	t.Run("lock-free-stop-allows-concurrent-extend-and-resumes", func(t *testing.T) {
		f := newFakeNerdctlFixture(t)
		row := f.newContainer("a", "concurrent-app", f.now.Add(-time.Hour), true)
		f.write(row)
		item, err := f.svc.AddExternal(nerdctl.KindContainer, "concurrent-app", lifecycle.AddOptions{ExpiresAt: f.now.Add(time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
		entered := filepath.Join(t.TempDir(), "entered")
		t.Setenv("OBIT_FAKE_NERDCTL_STOP_DELAY", "400ms")
		t.Setenv("OBIT_FAKE_NERDCTL_ENTERED", entered)
		f.now = f.now.Add(2 * time.Hour)

		done := make(chan error, 1)
		go func() {
			_, sweepErr := f.svc.Sweep(false)
			done <- sweepErr
		}()
		waitForFile(t, entered, 5*time.Second)

		// store.lock MUST NOT be held while nerdctl stop is executing: Extend succeeds immediately.
		extRows, err := f.svc.Extend([]string{fmt.Sprintf("#%d", item.ID)}, 24*time.Hour)
		if err != nil || len(extRows) != 1 || extRows[0].Error != "" {
			t.Fatalf("concurrent Extend blocked or failed while nerdctl stop ran: %+v %v", extRows, err)
		}
		if err := <-done; err != nil {
			t.Fatalf("Sweep after concurrent Extend: %v", err)
		}
		if !f.running(row.ID) {
			t.Fatalf("container was not compensated back to running after concurrent Extend")
		}
		st, err := f.svc.Store.Read()
		if err != nil || len(st.Items) != 1 || len(st.Burials) != 0 || len(st.ExternalIntents) != 0 {
			t.Fatalf("unexpected ledger after resume compensation: items=%d burials=%d intents=%d err=%v", len(st.Items), len(st.Burials), len(st.ExternalIntents), err)
		}
	})

	t.Run("timeout-persists-intent-and-recovers-without-resending-stop", func(t *testing.T) {
		f := newFakeNerdctlFixture(t)
		row := f.newContainer("b", "recover-app", f.now.Add(-time.Hour), true)
		f.write(row)
		if _, err := f.svc.AddExternal(nerdctl.KindContainer, "recover-app", lifecycle.AddOptions{ExpiresAt: f.now.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
		f.rebuildService(nerdctl.CLI{Executable: f.exe, Timeout: 150 * time.Millisecond})
		t.Setenv("OBIT_FAKE_NERDCTL_STOP_DELAY", "350ms")
		t.Setenv("OBIT_FAKE_NERDCTL_BACKEND_STOP", "1")
		f.now = f.now.Add(2 * time.Hour)

		rows, err := f.svc.Sweep(false)
		if err != nil || len(rows) != 1 || rows[0].Action != lifecycle.ActionRetry {
			t.Fatalf("expected ActionRetry on stop timeout, got %+v err=%v", rows, err)
		}
		st, err := f.svc.Store.Read()
		if err != nil || len(st.ExternalIntents) != 1 || st.ExternalIntents[0].Phase != "sent" {
			t.Fatalf("expected persisted sent ExternalIntent, got %+v err=%v", st.ExternalIntents, err)
		}
		stopsBefore := countVerbCalls(testenv.NerdctlCalls(t, f.log), "stop")

		time.Sleep(450 * time.Millisecond)
		t.Setenv("OBIT_FAKE_NERDCTL_STOP_DELAY", "")
		t.Setenv("OBIT_FAKE_NERDCTL_BACKEND_STOP", "")
		f.rebuildService(nerdctl.CLI{Executable: f.exe})

		rows, err = f.svc.Sweep(false)
		if err != nil || len(rows) != 1 || rows[0].Action != lifecycle.ActionBuried {
			t.Fatalf("expected intent recovery to commit burial, got %+v err=%v", rows, err)
		}
		if stopsAfter := countVerbCalls(testenv.NerdctlCalls(t, f.log), "stop"); stopsAfter != stopsBefore {
			t.Fatalf("intent recovery re-sent stop: before=%d after=%d", stopsBefore, stopsAfter)
		}
		if st, err := f.svc.Store.Read(); err != nil || len(st.Burials) != 1 || len(st.ExternalIntents) != 0 {
			t.Fatalf("unexpected ledger after intent recovery: burials=%d intents=%d err=%v", len(st.Burials), len(st.ExternalIntents), err)
		}
	})

	t.Run("before-send-concurrent-extend-and-spare-abort-without-sending-stop", func(t *testing.T) {
		for _, mode := range []string{"extend", "spare"} {
			t.Run(mode, func(t *testing.T) {
				f := newFakeNerdctlFixture(t)
				row := f.newContainer("c", "abort-"+mode, f.now.Add(-time.Hour), true)
				f.write(row)
				item, err := f.svc.AddExternal(nerdctl.KindContainer, row.Name, lifecycle.AddOptions{ExpiresAt: f.now.Add(time.Hour)})
				if err != nil {
					t.Fatal(err)
				}
				ref := fmt.Sprintf("#%d", item.ID)
				raceClient := &beforeSendRaceNerdctlClient{
					CLI: f.cli,
					onBeforeSend: func() {
						if mode == "extend" {
							if res, err := f.svc.Extend([]string{ref}, 24*time.Hour); err != nil || len(res) != 1 || res[0].Error != "" {
								t.Errorf("Extend in BeforeSend: %+v %v", res, err)
							}
						} else {
							if res, err := f.svc.Cancel([]string{ref}); err != nil || len(res) != 1 || res[0].Error != "" {
								t.Errorf("Cancel/Spare in BeforeSend: %+v %v", res, err)
							}
						}
					},
				}
				f.svc.Providers = map[string]extres.Provider{
					nerdctl.KindContainer: nerdctl.NewContainerProvider(raceClient),
				}
				f.now = f.now.Add(2 * time.Hour)

				rows, err := f.svc.Sweep(false)
				if err != nil || len(rows) != 1 || rows[0].Action != lifecycle.ActionSkipped {
					t.Fatalf("Sweep (%s): rows=%+v err=%v, want ActionSkipped", mode, rows, err)
				}
				if stops := countVerbCalls(testenv.NerdctlCalls(t, f.log), "stop"); stops != 0 {
					t.Fatalf("nerdctl stop was launched %d times despite pre-send %s abort", stops, mode)
				}
				if !f.running(row.ID) {
					t.Fatalf("container %s stopped despite pre-send %s abort", row.ID, mode)
				}
				st, err := f.svc.Store.Read()
				if err != nil || len(st.Burials) != 0 || len(st.ExternalIntents) != 0 {
					t.Fatalf("unexpected ledger after %s abort: burials=%d intents=%d err=%v", mode, len(st.Burials), len(st.ExternalIntents), err)
				}
				if mode == "extend" && len(st.Items) != 1 {
					t.Fatalf("expected extended item preserved, got %d", len(st.Items))
				}
				if mode == "spare" && len(st.Items) != 0 {
					t.Fatalf("expected spared item removed, got %d", len(st.Items))
				}
			})
		}
	})
}

type beforeSendRaceNerdctlClient struct {
	nerdctl.CLI
	once         sync.Once
	onBeforeSend func()
}

func (c *beforeSendRaceNerdctlClient) Stop(ctx context.Context, want nerdctl.Identity, beforeSend func(nerdctl.Container) error) error {
	return c.CLI.Stop(ctx, want, func(got nerdctl.Container) error {
		c.once.Do(c.onBeforeSend)
		if beforeSend != nil {
			return beforeSend(got)
		}
		return nil
	})
}

func testNerdctlCrossNamespaceIsolationAndDryRunPurgeGuard(t *testing.T) {
	t.Run("cross-namespace-same-name-sweep-resurrect-purge-isolation", func(t *testing.T) {
		f := newFakeNerdctlFixture(t)
		created := f.now.Add(-time.Hour)
		defWeb := f.newContainer("a", "web", created, true)
		defWeb.Labels = map[string]string{"nerdctl/namespace": "default"}
		devWeb := f.newContainer("b", "web", created, true)
		devWeb.Labels = map[string]string{"nerdctl/namespace": "dev"}
		f.write(defWeb)
		testenv.WriteNerdctl(t, f.state+".ns.dev", devWeb)

		item, err := f.svc.AddExternal(nerdctl.KindContainer, "web", lifecycle.AddOptions{ExpiresAt: f.now.Add(time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
		// Switch active namespace to dev where same-name "web" lives.
		t.Setenv("CONTAINERD_NAMESPACE", "dev")

		f.now = f.now.Add(2 * time.Hour)
		rows, err := f.svc.Sweep(false)
		if err != nil || len(rows) != 1 || rows[0].Action != lifecycle.ActionBuried {
			t.Fatalf("Sweep default/web from dev env: %+v %v", rows, err)
		}
		if !f.running(devWeb.ID) {
			t.Fatal("dev/web was stopped when sweeping default/web")
		}
		f.now = f.now.Add(8 * 24 * time.Hour)
		purged, err := f.svc.PurgeRefs([]string{fmt.Sprintf("#%d", item.ID)}, false)
		if err != nil || len(purged) != 1 || purged[0].Action != lifecycle.ActionPurged {
			t.Fatalf("Purge default/web from dev env: %+v %v", purged, err)
		}
		devGot, err := f.inspect("web")
		if err != nil || devGot.ID != devWeb.ID || !devGot.Running {
			t.Fatalf("dev/web disturbed after purging default/web: got=%+v err=%v", devGot, err)
		}
	})

	t.Run("purge-dry-run-refuses-unverifiable-started-at", func(t *testing.T) {
		f := newFakeNerdctlFixture(t)
		row := f.newContainer("d", "vanished-start", f.now.Add(-time.Hour), true)
		f.write(row)
		item, err := f.svc.AddExternal(nerdctl.KindContainer, row.Name, lifecycle.AddOptions{ExpiresAt: f.now.Add(time.Hour)})
		if err != nil {
			t.Fatal(err)
		}
		f.now = f.now.Add(2 * time.Hour)
		if rows, err := f.svc.Sweep(false); err != nil || len(rows) != 1 || rows[0].Action != lifecycle.ActionBuried {
			t.Fatalf("Sweep: %+v %v", rows, err)
		}
		// Simulate broken engine omitting StartedAt on live stopped container.
		stopped := row
		stopped.Running = false
		stopped.StartedAt = ""
		f.write(stopped)
		t.Setenv("OBIT_FAKE_NERDCTL_EMPTY_STARTED_AT", "1")
		f.now = f.now.Add(8 * 24 * time.Hour)

		dry, err := f.svc.PurgeRefs([]string{fmt.Sprintf("#%d", item.ID)}, true)
		if err != nil || len(dry) != 1 || dry[0].Action == lifecycle.ActionPurged || dry[0].Error == "" {
			t.Fatalf("purge --dry-run must not report ActionPurged when StartedAt cannot be verified: %+v err=%v", dry, err)
		}
	})
}

func waitForFile(t *testing.T, path string, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(15 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", path)
}

func countVerbCalls(calls [][]string, verb string) int {
	n := 0
	for _, call := range calls {
		if slices.Contains(call, verb) {
			n++
		}
	}
	return n
}
