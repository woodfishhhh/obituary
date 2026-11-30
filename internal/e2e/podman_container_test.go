//go:build podman_e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/auto"
	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/podman"
	"github.com/woodfishhhh/obituary/internal/rules"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

const podmanTestImage = "docker.io/library/busybox:1.36"

type isolatedPodmanEnv struct {
	binary    string
	root      string
	graphRoot string
	runRoot   string
	cmdEnv    []string
}

func setupIsolatedPodman(t *testing.T) *isolatedPodmanEnv {
	t.Helper()
	bin, err := exec.LookPath("podman")
	if err != nil {
		t.Fatalf("podman is required for the podman_e2e job: %v", err)
	}
	root, err := os.MkdirTemp("", "obit-podman-e2e-*")
	if err != nil {
		t.Fatal(err)
	}
	env := &isolatedPodmanEnv{
		binary:    bin,
		root:      root,
		graphRoot: filepath.Join(root, "graphroot"),
		runRoot:   filepath.Join(root, "runroot"),
	}
	configureIsolatedPodmanEnv(t, env)
	t.Cleanup(func() { cleanupIsolatedPodman(env) })
	verifyIsolatedGraphRoot(t, env)
	env.run(t, "pull", podmanTestImage)
	return env
}

func configureIsolatedPodmanEnv(t *testing.T, env *isolatedPodmanEnv) {
	t.Helper()
	xdgData := filepath.Join(env.root, "xdg-data")
	xdgConfig := filepath.Join(env.root, "xdg-config")
	xdgRun := filepath.Join(env.root, "xdg-run")
	for _, dir := range []string{xdgData, xdgConfig, xdgRun, env.graphRoot, env.runRoot} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	storageConf := filepath.Join(env.root, "storage.conf")
	storageBody := fmt.Sprintf("[storage]\nrunroot = %q\ngraphroot = %q\n", env.runRoot, env.graphRoot)
	if err := os.WriteFile(storageConf, []byte(storageBody), 0o600); err != nil {
		t.Fatal(err)
	}
	containersConf := filepath.Join(env.root, "containers.conf")
	containersBody := "[containers]\ncgroups = \"disabled\"\n\n[engine]\nevents_logger = \"file\"\n"
	if err := os.WriteFile(containersConf, []byte(containersBody), 0o600); err != nil {
		t.Fatal(err)
	}
	overrides := map[string]string{
		"XDG_DATA_HOME":           xdgData,
		"XDG_CONFIG_HOME":         xdgConfig,
		"XDG_RUNTIME_DIR":         xdgRun,
		"CONTAINERS_STORAGE_CONF": storageConf,
		"CONTAINERS_CONF":         containersConf,
		"CONTAINER_CONNECTION":    "",
		"CONTAINER_HOST":          "",
	}
	for k, v := range overrides {
		t.Setenv(k, v)
	}
	env.cmdEnv = buildIsolatedEnv(overrides)
}

func buildIsolatedEnv(overrides map[string]string) []string {
	var out []string
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if _, replaced := overrides[key]; replaced {
			continue
		}
		out = append(out, entry)
	}
	for k, v := range overrides {
		if v != "" {
			out = append(out, k+"="+v)
		}
	}
	return out
}

func verifyIsolatedGraphRoot(t *testing.T, env *isolatedPodmanEnv) {
	t.Helper()
	raw := env.run(t, "info", "--format", "json")
	var info struct {
		Store struct {
			GraphRoot string `json:"graphRoot"`
		} `json:"store"`
	}
	if err := json.Unmarshal([]byte(raw), &info); err != nil {
		t.Fatalf("parse podman info: %v\n%s", err, raw)
	}
	got, _ := filepath.EvalSymlinks(info.Store.GraphRoot)
	want, _ := filepath.EvalSymlinks(env.graphRoot)
	if got == "" {
		got = filepath.Clean(info.Store.GraphRoot)
	}
	if want == "" {
		want = filepath.Clean(env.graphRoot)
	}
	if got != want {
		t.Fatalf("podman storage is NOT isolated: got graphRoot=%q want=%q", got, want)
	}
}

func cleanupIsolatedPodman(env *isolatedPodmanEnv) {
	_, _ = env.runAllowFailure("rm", "-af")
	_, _ = env.runAllowFailure("pod", "rm", "-af")
	_, _ = env.runAllowFailure("volume", "rm", "-af")
	_, _ = env.runAllowFailure("system", "reset", "--force")
	_, _ = env.runAllowFailure("unshare", "rm", "-rf", env.graphRoot, env.runRoot)
	_ = os.RemoveAll(env.root)
}

func (e *isolatedPodmanEnv) run(t *testing.T, args ...string) string {
	t.Helper()
	out, err := e.runAllowFailure(args...)
	if err != nil {
		t.Fatalf("podman %v: %v\n%s", args, err, out)
	}
	return out
}

func (e *isolatedPodmanEnv) runAllowFailure(args ...string) (string, error) {
	cmd := exec.Command(e.binary, args...)
	cmd.Env = e.cmdEnv
	out, err := cmd.CombinedOutput()
	return string(bytes.TrimSpace(out)), err
}

type realPodmanFixture struct {
	t      *testing.T
	env    *isolatedPodmanEnv
	prefix string
	home   string
	now    time.Time
	svc    *lifecycle.Service
	engine *auto.Engine
	seq    int
}

func newRealPodmanFixture(t *testing.T, env *isolatedPodmanEnv) *realPodmanFixture {
	t.Helper()
	home := t.TempDir()
	t.Setenv("OBIT_HOME", home)
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(home, "config"))
	t.Setenv("OBIT_USER_HOME", home)
	t.Setenv("DO_NOT_TRACK", "1")
	t.Setenv("OBIT_TELEMETRY", "0")
	f := &realPodmanFixture{
		t:      t,
		env:    env,
		prefix: fmt.Sprintf("obit-e2e-p-%d", time.Now().UnixNano()),
		home:   home,
		now:    time.Now().UTC(),
	}
	cli := podman.CLI{Executable: env.binary}
	f.svc = &lifecycle.Service{
		Providers: map[string]extres.Provider{
			podman.KindContainer: podman.NewContainerProvider(cli),
		},
		Store:        ledger.Store{Home: home},
		FS:           winfs.FS{},
		Retention:    lifecycle.DefaultRetention,
		ProposalMode: lifecycle.ProposalsAsk,
		Now:          func() time.Time { return f.now },
	}
	f.engine = &auto.Engine{
		Svc:   f.svc,
		Trust: rules.TrustStore{Path: filepath.Join(home, "trusted_rules.json")},
	}
	return f
}

func (f *realPodmanFixture) nextName(tag string) string {
	f.seq++
	return fmt.Sprintf("%s-%s-%d", f.prefix, tag, f.seq)
}

func (f *realPodmanFixture) startContainer(name, sentinel string, extraArgs ...string) string {
	f.t.Helper()
	_, _ = f.env.runAllowFailure("rm", "-f", "--", name)
	f.t.Cleanup(func() { _, _ = f.env.runAllowFailure("rm", "-f", "--", name) })
	args := []string{"run", "-d", "--network=none", "--stop-signal=SIGKILL", "--name", name}
	args = append(args, extraArgs...)
	args = append(args, podmanTestImage, "sleep", "600")
	id := f.env.run(f.t, args...)
	if len(id) != 64 {
		f.t.Fatalf("expected 64-char container ID for %s, got %q", name, id)
	}
	if sentinel != "" {
		f.env.run(f.t, "exec", id, "sh", "-c", `printf "%s" "$1" > /tmp/obit-layer.txt`, "_", sentinel)
	}
	return id
}

func (f *realPodmanFixture) createVolume(name, sentinel string) {
	f.t.Helper()
	_, _ = f.env.runAllowFailure("volume", "rm", "-f", "--", name)
	f.t.Cleanup(func() { _, _ = f.env.runAllowFailure("volume", "rm", "-f", "--", name) })
	f.env.run(f.t, "volume", "create", "--", name)
	f.env.run(f.t, "run", "--rm", "--network=none", "--mount", "type=volume,source="+name+",destination=/data", podmanTestImage, "sh", "-c", `printf "%s" "$1" > /data/sentinel.txt`, "_", sentinel)
}

func (f *realPodmanFixture) running(ref string) bool {
	f.t.Helper()
	return f.env.run(f.t, "container", "inspect", "--format", "{{.State.Running}}", "--", ref) == "true"
}

func (f *realPodmanFixture) createdAt(ref string) time.Time {
	f.t.Helper()
	raw := f.env.run(f.t, "container", "inspect", "--format", "{{.Created}}", "--", ref)
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999 -0700 MST"} {
		if ts, err := time.Parse(layout, raw); err == nil {
			return ts.UTC()
		}
	}
	out := f.env.run(f.t, "container", "inspect", "--", ref)
	var rows []struct {
		Created time.Time `json:"Created"`
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 1 || rows[0].Created.IsZero() {
		f.t.Fatalf("parse podman created %q: %v", raw, err)
	}
	return rows[0].Created.UTC()
}

func initPodmanTempGitRepo(t *testing.T) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"config", "user.name", "obit-podman-e2e"},
		{"config", "user.email", "obit-podman-e2e@example.invalid"},
	} {
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return repo
}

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
	// Expiry stops both containers (not rm); pre-retention purge is refused.
	f.now = f.now.Add(48 * time.Hour)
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
