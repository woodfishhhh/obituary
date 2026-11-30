//go:build podman_e2e

package e2e

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/podman"
)

func TestPodmanContainerRealEngine(t *testing.T) {
	env := setupIsolatedPodman(t)
	t.Run("1_OwnershipFullIDAndExpiryStop", func(t *testing.T) { testPodmanOwnershipAndExpiryStop(t, env) })
	t.Run("2_LosslessResurrectWithinRetention", func(t *testing.T) { testPodmanResurrectWithinRetention(t, env) })
	t.Run("3_PurgePreservesVolumeAndImage", func(t *testing.T) { testPodmanPurgePreservesVolumeAndImage(t, env) })
	t.Run("4_ManualRestartDriftAndSameNameProtected", func(t *testing.T) { testPodmanManualRestartAndSameNameProtected(t, env) })
	t.Run("5_RefusesPodMemberAndAutoRemove", func(t *testing.T) { testPodmanRefusesPodMemberAndAutoRemove(t, env) })
}

func testPodmanOwnershipAndExpiryStop(t *testing.T, env *isolatedPodmanEnv) {
	f := newRealPodmanFixture(t, env)
	repo := initPodmanTempGitRepo(t)
	preID := f.startContainer(f.nextName("pre"), "", "--mount", "type=bind,source="+repo+",destination=/work")
	preCreated := f.createdAt(preID)
	f.now = preCreated.Add(50 * time.Millisecond)
	for !time.Now().UTC().After(f.now) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := f.engine.Snapshot(repo, "sess-podman"); err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	bindID := f.startContainer(f.nextName("bind"), "", "--mount", "type=bind,source="+repo+",destination=/work")
	composeID := f.startContainer(f.nextName("compose"), "", "--label", "com.docker.compose.project.working_dir="+repo)
	unattrID := f.startContainer(f.nextName("unattr"), "")

	f.now = time.Now().UTC().Add(2 * time.Second)
	if _, err := f.engine.Finish(repo, "sess-podman"); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	gotIDs, propID := readProposedPodmanIDs(t, f, env.graphRoot)
	wantIDs := []string{bindID, composeID}
	slices.Sort(wantIDs)
	if !slices.Equal(gotIDs, wantIDs) {
		t.Fatalf("proposed IDs=%v want=%v (pre=%s unattr=%s)", gotIDs, wantIDs, preID, unattrID)
	}
	approved, err := f.engine.Approve([]string{fmt.Sprintf("#%d", propID)})
	if err != nil || len(approved) != 1 || lifecycle.Failed(approved[0].Results) {
		t.Fatalf("approve: %+v %v", approved, err)
	}
	// Approved container proposals use LeftoverLifespan (7d); advance past 7d to trigger expiry stop.
	f.now = f.now.Add(8 * 24 * time.Hour)
	rows, err := f.svc.Sweep(false)
	if err != nil || len(rows) != 2 || rows[0].Action != lifecycle.ActionBuried || rows[1].Action != lifecycle.ActionBuried {
		t.Fatalf("expired sweep: %+v %v", rows, err)
	}
	if f.running(bindID) || f.running(composeID) || !f.running(unattrID) {
		t.Fatalf("running states wrong after sweep")
	}
	early, err := f.svc.PurgeRefs([]string{fmt.Sprintf("#%d", rows[0].Burial.ID)}, false)
	if err != nil || len(early) != 1 || !strings.Contains(early[0].Error, "retention has not elapsed") {
		t.Fatalf("expected retention refusal: %+v %v", early, err)
	}
}

func readProposedPodmanIDs(t *testing.T, f *realPodmanFixture, graphRoot string) ([]string, int64) {
	t.Helper()
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 || st.Proposals[0].Kind != ledger.ProposalContainer {
		t.Fatalf("expected 1 container proposal, got %+v err=%v", st.Proposals, err)
	}
	var ids []string
	for _, c := range st.Proposals[0].Candidates {
		if c.Kind != podman.KindContainer || c.External == nil {
			t.Fatalf("invalid podman candidate: %+v", c)
		}
		id, err := podman.DecodeContainerCredential(*c.External)
		if err != nil || !id.Valid() || id.Target == nil || !strings.Contains(id.Target.GraphRoot, filepath.Base(graphRoot)) {
			t.Fatalf("invalid decoded podman credential: %+v err=%v", id, err)
		}
		ids = append(ids, id.ID)
	}
	slices.Sort(ids)
	return ids, st.Proposals[0].ID
}

func testPodmanResurrectWithinRetention(t *testing.T, env *isolatedPodmanEnv) {
	f := newRealPodmanFixture(t, env)
	name := f.nextName("resurrect")
	id := f.startContainer(name, "podman-layer-190")
	item, err := f.svc.AddExternal(podman.KindContainer, name, lifecycle.AddOptions{ExpiresAt: f.now.Add(time.Hour)})
	if err != nil || item.External == nil {
		t.Fatalf("AddExternal: %+v %v", item, err)
	}
	f.now = f.now.Add(2 * time.Hour)
	if rows, err := f.svc.Sweep(false); err != nil || len(rows) != 1 || rows[0].Action != lifecycle.ActionBuried {
		t.Fatalf("sweep: %+v %v", rows, err)
	}
	if f.running(id) {
		t.Fatalf("container %s still running after burial", id)
	}
	res, err := f.svc.Resurrect([]string{fmt.Sprintf("#%d", item.ID)})
	if err != nil || len(res) != 1 || res[0].Action != lifecycle.ActionResurrected {
		t.Fatalf("resurrect: %+v %v", res, err)
	}
	if !f.running(id) {
		t.Fatalf("resurrected container %s not running", id)
	}
	if got := env.run(t, "exec", id, "cat", "/tmp/obit-layer.txt"); got != "podman-layer-190" {
		t.Fatalf("writable layer corrupted after resurrect: %q", got)
	}
}

func testPodmanPurgePreservesVolumeAndImage(t *testing.T, env *isolatedPodmanEnv) {
	f := newRealPodmanFixture(t, env)
	volName := f.nextName("vol")
	f.createVolume(volName, "podman-vol-sentinel")
	imageBefore := env.run(t, "image", "inspect", "--format", "{{.Id}}", "--", podmanTestImage)

	cName := f.nextName("purge")
	cID := f.startContainer(cName, "", "--mount", "type=volume,source="+volName+",destination=/data")
	if _, err := f.svc.AddExternal(podman.KindContainer, cName, lifecycle.AddOptions{ExpiresAt: f.now.Add(time.Hour)}); err != nil {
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
	if _, err := env.runAllowFailure("container", "inspect", "--", cID); err == nil {
		t.Fatalf("container %s still exists after purge", cID)
	}
	if _, err := env.runAllowFailure("volume", "inspect", "--", volName); err != nil {
		t.Fatalf("named volume %s removed by purge: %v", volName, err)
	}
	gotVol := env.run(t, "run", "--rm", "--network=none", "--mount", "type=volume,source="+volName+",destination=/data", podmanTestImage, "cat", "/data/sentinel.txt")
	if gotVol != "podman-vol-sentinel" {
		t.Fatalf("volume sentinel corrupted: %q", gotVol)
	}
	imageAfter := env.run(t, "image", "inspect", "--format", "{{.Id}}", "--", podmanTestImage)
	if imageBefore != imageAfter {
		t.Fatalf("base image changed: before=%s after=%s", imageBefore, imageAfter)
	}
}

func testPodmanManualRestartAndSameNameProtected(t *testing.T, env *isolatedPodmanEnv) {
	f := newRealPodmanFixture(t, env)
	nameRun, nameDrift, nameSwap := f.nextName("restart-run"), f.nextName("restart-drift"), f.nextName("swap")
	idRun := f.startContainer(nameRun, "")
	idDrift := f.startContainer(nameDrift, "")
	idSwap1 := f.startContainer(nameSwap, "")
	for _, name := range []string{nameRun, nameDrift, nameSwap} {
		if _, err := f.svc.AddExternal(podman.KindContainer, name, lifecycle.AddOptions{ExpiresAt: f.now.Add(time.Hour)}); err != nil {
			t.Fatal(err)
		}
	}
	f.now = f.now.Add(2 * time.Hour)
	if rows, err := f.svc.Sweep(false); err != nil || len(rows) != 3 {
		t.Fatalf("sweep: %+v %v", rows, err)
	}
	// Manually restart idRun; restart+stop idDrift (StartedAt drift); replace nameSwap with a fresh container.
	env.run(t, "start", "--", idRun)
	env.run(t, "start", "--", idDrift)
	time.Sleep(200 * time.Millisecond)
	env.run(t, "stop", "--", idDrift)
	env.run(t, "rm", "-f", "--", idSwap1)
	idSwap2 := f.startContainer(nameSwap, "")

	f.now = f.now.Add(8 * 24 * time.Hour)
	_, purged, err := f.svc.Tick()
	if err != nil || len(purged) != 3 {
		t.Fatalf("tick after manual restart/swap: purged=%+v err=%v", purged, err)
	}
	reconciled, lost := 0, 0
	for _, r := range purged {
		switch r.Action {
		case lifecycle.ActionResurrected:
			reconciled++
		case lifecycle.ActionLost:
			lost++
		default:
			t.Fatalf("unexpected action for protected container: %+v", r)
		}
	}
	if reconciled != 2 || lost != 1 {
		t.Fatalf("expected 2 resurrected + 1 lost, got %+v", purged)
	}
	if !f.running(idRun) || f.running(idDrift) || !f.running(idSwap2) {
		t.Fatalf("protected container states violated")
	}
	if _, err := env.runAllowFailure("container", "inspect", "--", idDrift); err != nil {
		t.Fatalf("restarted+stopped container %s was removed: %v", idDrift, err)
	}
}

func testPodmanRefusesPodMemberAndAutoRemove(t *testing.T, env *isolatedPodmanEnv) {
	f := newRealPodmanFixture(t, env)
	repo := initPodmanTempGitRepo(t)
	if err := f.engine.Snapshot(repo, "sess-refuse"); err != nil {
		t.Fatalf("snapshot: %v", err)
	}

	podName := f.nextName("pod")
	env.run(t, "pod", "create", "--network=none", "--name", podName)
	t.Cleanup(func() { _, _ = env.runAllowFailure("pod", "rm", "-f", "--", podName) })

	memberName := f.nextName("member")
	_, _ = env.runAllowFailure("rm", "-f", "--", memberName)
	t.Cleanup(func() { _, _ = env.runAllowFailure("rm", "-f", "--", memberName) })
	env.run(t, "run", "-d", "--pod", podName, "--stop-signal=SIGKILL", "--name", memberName, "--mount", "type=bind,source="+repo+",destination=/work", podmanTestImage, "sleep", "600")

	autoRmName := f.nextName("autorm")
	f.startContainer(autoRmName, "", "--rm", "--mount", "type=bind,source="+repo+",destination=/work")

	if _, err := f.svc.AddExternal(podman.KindContainer, memberName, lifecycle.AddOptions{ExpiresAt: f.now.Add(time.Hour)}); !errors.Is(err, podman.ErrPodMember) {
		t.Fatalf("expected ErrPodMember for pod member %s, got %v", memberName, err)
	}
	if _, err := f.svc.AddExternal(podman.KindContainer, autoRmName, lifecycle.AddOptions{ExpiresAt: f.now.Add(time.Hour)}); !errors.Is(err, podman.ErrAutoRemove) {
		t.Fatalf("expected ErrAutoRemove for --rm container %s, got %v", autoRmName, err)
	}
	f.now = time.Now().UTC().Add(2 * time.Second)
	if _, err := f.engine.Finish(repo, "sess-refuse"); err != nil {
		t.Fatalf("Finish: %v", err)
	}
	st, err := f.svc.Store.Read()
	if err != nil || len(st.Proposals) != 0 || len(st.Items) != 0 {
		t.Fatalf("pod member or --rm container leaked into proposals/items: %+v err=%v", st, err)
	}
}
