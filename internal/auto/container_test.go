package auto

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/docker"
	"github.com/woodfishhhh/obituary/internal/podman"
	"github.com/woodfishhhh/obituary/internal/testenv"
)

func TestProjectContainerNeedsProjectEvidence(t *testing.T) {
	root := t.TempDir()
	for _, row := range []docker.Container{{}, {Binds: []string{root}}, {Binds: []string{"relative"}}, {Labels: map[string]string{"com.docker.compose.project.working_dir": "."}}} {
		if owner, reason, err := projectContainer(row); owner != "" || err != nil {
			t.Fatal(row, owner, reason, err)
		}
	}
}

func TestProjectContainerUsesComposeDirectory(t *testing.T) {
	root := t.TempDir()
	row := docker.Container{Labels: map[string]string{"com.docker.compose.project.working_dir": root}, Binds: []string{t.TempDir()}}
	owner, reason, err := projectContainer(row)
	if err != nil || owner != root || reason != "compose working_dir" {
		t.Fatal(owner, reason, err)
	}
}

func TestProjectContainerFindsUniqueBindProject(t *testing.T) {
	if testing.Short() {
		t.Skip("real Git repositories")
	}
	r, other := newRepo(t), newRepo(t)
	for _, tc := range []struct {
		name  string
		binds []string
		want  string
	}{
		{"nested bind", []string{filepath.Join(r.root, "data")}, r.root},
		{"same project twice", []string{filepath.Join(r.root, "data"), r.root}, r.root},
		{"no Git", []string{t.TempDir()}, ""},
		{"multiple projects", []string{r.root, other.root}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := projectContainer(docker.Container{Binds: tc.binds})
			if err != nil || got != tc.want {
				t.Fatal(got, err)
			}
		})
	}
}

func TestContainerSessionProposals(t *testing.T) {
	if testing.Short() {
		t.Skip("real Git repository and fake Docker executable")
	}
	r := newRepo(t)
	r.ask() // exercises the proposal itself, as "ask" mode keeps it
	executable, state, _ := testenv.FakeDocker(t)
	now := time.Date(2026, 11, 11, 12, 0, 0, 0, time.UTC)
	r.engine.Svc.Now = func() time.Time { return now }
	r.engine.Svc.Docker = docker.CLI{Executable: executable}
	if err := r.engine.Snapshot(r.root, "session"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	var rows []docker.Container
	for i, name := range []string{"compose", "bind", "unattributed", "old", "elsewhere"} {
		row := docker.Container{Identity: docker.Identity{ID: strings.Repeat(fmt.Sprint(i+1), 64), Name: name, Created: now.Add(-time.Minute)}, Running: true}
		if i == 0 {
			row.Labels = map[string]string{"com.docker.compose.project.working_dir": r.root}
		}
		if i == 1 {
			row.Binds = []string{filepath.Join(r.root, "data")}
		}
		if i == 3 {
			row.Created = now.Add(-2 * time.Hour)
		}
		if i == 4 {
			row.Binds = []string{t.TempDir()}
		}
		rows = append(rows, row)
	}
	testenv.WriteDocker(t, state, rows...)
	if _, err := r.engine.Finish(r.root, "session"); err != nil {
		t.Fatal(err)
	}
	st, err := r.engine.Svc.Store.Read()
	// Only containers tied to the project are proposed, so approval is always
	// the recommended answer; unattributed ones may be the user's own.
	if err != nil || len(st.Proposals) != 1 || len(st.Items) != 0 || st.Proposals[0].Project != r.root || len(st.Proposals[0].Candidates) != 2 {
		t.Fatalf("proposals=%+v err=%v", st, err)
	}
	for _, c := range st.Proposals[0].Candidates {
		if c.Container.Name != "compose" && c.Container.Name != "bind" {
			t.Fatal(c)
		}
	}
	results, err := r.engine.Approve([]string{fmt.Sprint(st.Proposals[0].ID)})
	if err != nil || len(results) != 1 || lifecycle.Failed(results[0].Results) {
		t.Fatal(results, err)
	}
	if _, err := r.engine.Finish(r.root, "session"); err != nil {
		t.Fatal(err)
	}
	st, err = r.engine.Svc.Store.Read()
	if err != nil || len(st.Items) != 2 || len(st.Proposals) != 0 {
		t.Fatalf("decisions replayed: %+v %v", st, err)
	}
}

func TestContainerSessionsDoNotDuplicateOrOwnProjects(t *testing.T) {
	if testing.Short() {
		t.Skip("real Git repository and fake Docker executable")
	}
	r := newRepo(t)
	r.ask()
	executable, state, _ := testenv.FakeDocker(t)
	r.engine.Svc.Docker = docker.CLI{Executable: executable}
	now := time.Now()
	r.engine.Svc.Now = func() time.Time { return now }
	sessionRoot := t.TempDir()
	for _, session := range []string{"first", "second"} {
		if err := r.engine.SnapshotSession(sessionRoot, session); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(time.Hour)
	row := docker.Container{Identity: docker.Identity{ID: strings.Repeat("a", 64), Created: now.Add(-time.Minute), Name: "cache"}, Binds: []string{r.root}}
	testenv.WriteDocker(t, state, row)
	for _, session := range []string{"first", "second"} {
		if _, err := r.engine.ContainerLeftovers(sessionRoot, session); err != nil {
			t.Fatal(err)
		}
	}
	st, err := r.engine.Svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 || len(st.Proposals[0].Candidates) != 1 || st.Proposals[0].Project != r.root {
		t.Fatalf("state=%+v err=%v", st, err)
	}
}

func TestApproveContainerUnavailableKeepsProposalAndLocalizes(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	r := newEngineFixture(t)
	r.ask()
	id := docker.Identity{ID: strings.Repeat("b", 64), Name: "cache", Created: time.Now()}
	p, _, _, err := r.engine.Svc.Propose(ledger.ProposalContainer, r.root, "session", []ledger.Candidate{{Kind: ledger.KindContainer, Container: &id, Path: id.Display(), Lifespan: "1d"}})
	if err != nil {
		t.Fatal(err)
	}
	configDir := t.TempDir()
	t.Setenv("OBIT_CONFIG_DIR", configDir)
	for _, tc := range []struct{ language, want string }{{"zh-CN", "需要先启动 Docker"}, {"en", "Start Docker before"}} {
		if err := os.WriteFile(filepath.Join(configDir, "config.toml"), []byte("[ui]\nlanguage='"+tc.language+"'\n"), 0600); err != nil {
			t.Fatal(err)
		}
		rows, err := r.engine.Approve([]string{fmt.Sprint(p.ID)})
		if err == nil || !strings.Contains(err.Error(), tc.want) || len(rows) != 1 || !strings.Contains(rows[0].Results[0].Error, tc.want) {
			t.Fatal(rows, err)
		}
	}
	st, err := r.engine.Svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 || len(st.Items) != 0 {
		t.Fatal(st, err)
	}
}

func TestContainerDiscoveryUnavailable(t *testing.T) {
	if testing.Short() {
		t.Skip("real Git repository and fake Docker executable")
	}
	r := newRepo(t)
	executable, _, _ := testenv.FakeDocker(t)
	r.engine.Svc.Docker = docker.CLI{Executable: executable, Timeout: 50 * time.Millisecond}
	if err := r.engine.Snapshot(r.root, "session"); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"fail", "sleep"} {
		t.Setenv("OBIT_FAKE_DOCKER_MODE", mode)
		if rows, err := r.engine.ContainerLeftovers(r.root, "session"); err != nil || len(rows) != 0 {
			t.Fatal(rows, err)
		}
	}
}

type stubDiscovererProvider struct {
	extres.Provider
	kind       string
	candidates []extres.Candidate
	validate   func(extres.Credential) error
	calls      int
	lastWindow extres.SessionWindow
}

func (s *stubDiscovererProvider) Kind() string { return s.kind }
func (s *stubDiscovererProvider) Validate(cred extres.Credential) error {
	if s.validate != nil {
		return s.validate(cred)
	}
	return nil
}
func (s *stubDiscovererProvider) Discover(_ context.Context, w extres.SessionWindow) ([]extres.Candidate, error) {
	s.calls++
	s.lastWindow = w
	return s.candidates, nil
}

func TestFinishDispatchesCustomDiscovererAndRequiresEvidence(t *testing.T) {
	if testing.Short() {
		t.Skip("real Git repository")
	}
	r := newRepo(t)
	r.ask()
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	r.engine.Svc.Now = func() time.Time { return now }
	r.engine.Svc.Docker = nil

	if err := r.engine.Snapshot(r.root, "sess-custom"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)

	// No providers registered: Finish skips external discovery cleanly.
	if notices, err := r.engine.Finish(r.root, "sess-custom"); err != nil || len(notices) != 0 {
		t.Fatalf("no providers Finish = %+v err=%v", notices, err)
	}

	target := &docker.Target{Context: "stub", Endpoint: "memory://stub", DaemonID: "stub-d1", OSType: "linux"}
	goodID := docker.Identity{Target: target, ID: strings.Repeat("1", 64), ShortID: strings.Repeat("1", 12), Name: "attributed", Created: now.Add(-time.Minute)}
	noReasonID := docker.Identity{Target: target, ID: strings.Repeat("2", 64), ShortID: strings.Repeat("2", 12), Name: "no-reason", Created: now.Add(-time.Minute)}
	noProjectID := docker.Identity{Target: target, ID: strings.Repeat("3", 64), ShortID: strings.Repeat("3", 12), Name: "no-project", Created: now.Add(-time.Minute)}
	oldID := docker.Identity{Target: target, ID: strings.Repeat("4", 64), ShortID: strings.Repeat("4", 12), Name: "too-old", Created: now.Add(-2 * time.Hour)}
	zeroCreatedAtOldID := docker.Identity{Target: target, ID: strings.Repeat("5", 64), ShortID: strings.Repeat("5", 12), Name: "zero-createdat-old", Created: now.Add(-2 * time.Hour)}
	bothZeroID := docker.Identity{Target: target, ID: strings.Repeat("6", 64), ShortID: strings.Repeat("6", 12), Name: "both-zero"}
	relProjectID := docker.Identity{Target: target, ID: strings.Repeat("7", 64), ShortID: strings.Repeat("7", 12), Name: "relative-project", Created: now.Add(-time.Minute)}

	disc := &stubDiscovererProvider{
		kind: ledger.KindContainer,
		candidates: []extres.Candidate{
			{Credential: docker.EncodeContainerCredential(goodID), Project: r.root, Reason: "stub workspace bind", CreatedAt: goodID.Created},
			{Credential: docker.EncodeContainerCredential(noReasonID), Project: r.root, Reason: "", CreatedAt: noReasonID.Created},
			{Credential: docker.EncodeContainerCredential(noProjectID), Project: "", Reason: "missing project", CreatedAt: noProjectID.Created},
			{Credential: docker.EncodeContainerCredential(oldID), Project: r.root, Reason: "predates session", CreatedAt: oldID.Created},
			{Credential: docker.EncodeContainerCredential(zeroCreatedAtOldID), Project: r.root, Reason: "zero createdAt predates session"},
			{Credential: docker.EncodeContainerCredential(bothZeroID), Project: r.root, Reason: "both timestamps zero"},
			{Credential: docker.EncodeContainerCredential(relProjectID), Project: ".", Reason: "relative project path", CreatedAt: relProjectID.Created},
		},
	}
	nonDocker := &stubDiscovererProvider{
		kind: "podman-sandbox",
		candidates: []extres.Candidate{
			{Credential: extres.Credential{Kind: "podman-sandbox", Key: "podman:1", Display: "podman:sb"}, Project: r.root, Reason: "bind mount", CreatedAt: now.Add(-time.Minute)},
		},
	}
	r.engine.Svc.Providers = map[string]extres.Provider{
		disc.kind:      disc,
		nonDocker.kind: nonDocker,
	}

	notices, err := r.engine.Finish(r.root, "sess-custom")
	if err != nil {
		t.Fatalf("Finish with custom discoverers: %v", err)
	}
	if disc.calls != 1 || nonDocker.calls != 1 {
		t.Fatalf("expected both discoverers invoked once: disc=%d nonDocker=%d", disc.calls, nonDocker.calls)
	}
	if disc.lastWindow.Project != r.root || disc.lastWindow.Session != "sess-custom" {
		t.Fatalf("unexpected SessionWindow: %+v", disc.lastWindow)
	}
	// nonDocker candidate has empty Payload (fails ValidExternalCredential secondary guard).
	if len(notices) != 1 || len(notices[0].Proposal.Candidates) != 1 || notices[0].Proposal.Candidates[0].Container.ID != goodID.ID {
		t.Fatalf("expected only attributed in-window candidate proposed, got %+v", notices)
	}
}

func TestPodmanSessionDiscoveryAndApproval(t *testing.T) {
	if testing.Short() {
		t.Skip("real Git repository and fake Podman executable")
	}
	r := newRepo(t)
	r.ask()
	executable, state, _ := testenv.FakePodman(t)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	r.engine.Svc.Now = func() time.Time { return now }
	r.engine.Svc.Docker = nil
	r.engine.Svc.Providers = map[string]extres.Provider{
		podman.KindContainer: podman.NewContainerProvider(podman.CLI{Executable: executable}),
	}
	if err := r.engine.Snapshot(r.root, "podman-sess"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	rows := []podman.Container{
		{Identity: podman.Identity{ID: strings.Repeat("1", 64), Name: "bind-ok", Created: now.Add(-time.Minute)}, Running: true, Binds: []string{filepath.Join(r.root, "data")}},
		{Identity: podman.Identity{ID: strings.Repeat("2", 64), Name: "compose-ok", Created: now.Add(-time.Minute)}, Running: true, Labels: map[string]string{"com.docker.compose.project.working_dir": r.root}},
		{Identity: podman.Identity{ID: strings.Repeat("3", 64), Name: "pod-member", Created: now.Add(-time.Minute)}, Running: true, Pod: "pod1", Binds: []string{r.root}},
		{Identity: podman.Identity{ID: strings.Repeat("4", 64), Name: "auto-rm", Created: now.Add(-time.Minute)}, Running: true, AutoRemove: true, Binds: []string{r.root}},
		{Identity: podman.Identity{ID: strings.Repeat("5", 64), Name: "pre-session", Created: now.Add(-2 * time.Hour)}, Running: true, Binds: []string{r.root}},
		{Identity: podman.Identity{ID: strings.Repeat("6", 64), Name: "unattributed", Created: now.Add(-time.Minute)}, Running: true},
	}
	testenv.WritePodman(t, state, rows...)
	if _, err := r.engine.Finish(r.root, "podman-sess"); err != nil {
		t.Fatal(err)
	}
	st, err := r.engine.Svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 || st.Proposals[0].Kind != ledger.ProposalContainer || len(st.Proposals[0].Candidates) != 2 {
		t.Fatalf("podman proposals=%+v err=%v", st.Proposals, err)
	}
	for _, c := range st.Proposals[0].Candidates {
		if c.Kind != podman.KindContainer || c.External == nil {
			t.Fatalf("expected podman-container external candidate, got %+v", c)
		}
	}
	approved, err := r.engine.Approve([]string{fmt.Sprint(st.Proposals[0].ID)})
	if err != nil || len(approved) != 1 || lifecycle.Failed(approved[0].Results) {
		t.Fatalf("approve podman proposal: %+v %v", approved, err)
	}
	if _, err := r.engine.Finish(r.root, "podman-sess"); err != nil {
		t.Fatal(err)
	}
	st, err = r.engine.Svc.Store.Read()
	if err != nil || len(st.Items) != 2 || len(st.Proposals) != 0 {
		t.Fatalf("podman decisions replayed: items=%d proposals=%d err=%v", len(st.Items), len(st.Proposals), err)
	}
}

func TestApprovePodmanUnavailableKeepsProposalAndLocalizes(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	r := newEngineFixture(t)
	r.ask()
	cred := podman.EncodeContainerCredential(podman.Identity{
		Target:  &podman.Target{Mode: "local", GraphRoot: "/store", Hostname: "host", Rootless: true, EngineID: "eng-1"},
		ID:      strings.Repeat("b", 64),
		Name:    "cache",
		Created: time.Now().UTC(),
	})
	p, _, _, err := r.engine.Svc.Propose(ledger.ProposalContainer, r.root, "session", []ledger.Candidate{
		{Kind: podman.KindContainer, External: &cred, Path: cred.Display, Lifespan: "1d", Reason: "bind mount"},
	})
	if err != nil {
		t.Fatal(err)
	}
	configDir := t.TempDir()
	t.Setenv("OBIT_CONFIG_DIR", configDir)
	for _, tc := range []struct{ language, want string }{{"zh-CN", "需要先启动 Podman"}, {"en", "Start Podman"}} {
		if err := os.WriteFile(filepath.Join(configDir, "config.toml"), []byte("[ui]\nlanguage='"+tc.language+"'\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		rows, err := r.engine.Approve([]string{fmt.Sprint(p.ID)})
		if err == nil || !strings.Contains(err.Error(), tc.want) || len(rows) != 1 || !strings.Contains(rows[0].Results[0].Error, tc.want) {
			t.Fatalf("lang=%s rows=%+v err=%v", tc.language, rows, err)
		}
	}
	st, err := r.engine.Svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 || len(st.Items) != 0 {
		t.Fatal(st, err)
	}
}

func TestFinishExternalSecondaryGuardsRejectZeroCreatedAndRelativeProject(t *testing.T) {
	if testing.Short() {
		t.Skip("real Git repository")
	}
	r := newRepo(t)
	r.ask()
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	r.engine.Svc.Now = func() time.Time { return now }
	r.engine.Svc.Docker = nil
	if err := r.engine.Snapshot(r.root, "ext-guard"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	target := &podman.Target{Mode: "local", GraphRoot: "/store", Hostname: "host", Rootless: true, EngineID: "eng-1"}
	mkCred := func(hexChar, name string, created time.Time) extres.Credential {
		return podman.EncodeContainerCredential(podman.Identity{
			Target: target, ID: strings.Repeat(hexChar, 64), ShortID: strings.Repeat(hexChar, 12), Name: name, Created: created,
		})
	}
	good := mkCred("1", "good", now.Add(-time.Minute))
	badPayloadCred := extres.Credential{
		Kind:    podman.KindContainer,
		Key:     "podman:bad-id",
		Display: "podman:bad",
		Payload: []byte(`{"id":"not-64-hex"}`),
	}
	emptyPayloadCred := extres.Credential{
		Kind:    podman.KindContainer,
		Key:     "podman:empty",
		Display: "podman:empty",
	}
	disc := &stubDiscovererProvider{
		kind:     podman.KindContainer,
		validate: podman.NewContainerProvider(nil).Validate,
		candidates: []extres.Candidate{
			{Credential: good, Project: r.root, Reason: "bind mount", CreatedAt: now.Add(-time.Minute)},
			{Credential: badPayloadCred, Project: r.root, Reason: "bind mount", CreatedAt: now.Add(-time.Minute)},
			{Credential: emptyPayloadCred, Project: r.root, Reason: "bind mount", CreatedAt: now.Add(-time.Minute)},
			{Credential: mkCred("2", "zero-ts", now.Add(-time.Minute)), Project: r.root, Reason: "bind mount"},
			{Credential: mkCred("3", "rel-proj", now.Add(-time.Minute)), Project: ".", Reason: "bind mount", CreatedAt: now.Add(-time.Minute)},
			{Credential: mkCred("4", "no-reason", now.Add(-time.Minute)), Project: r.root, Reason: "", CreatedAt: now.Add(-time.Minute)},
			{Credential: mkCred("5", "predates", now.Add(-2*time.Hour)), Project: r.root, Reason: "bind mount", CreatedAt: now.Add(-2 * time.Hour)},
		},
	}
	r.engine.Svc.Providers = map[string]extres.Provider{podman.KindContainer: disc}
	notices, err := r.engine.Finish(r.root, "ext-guard")
	if err != nil {
		t.Fatalf("Finish: %v", err)
	}
	if len(notices) != 1 || len(notices[0].Proposal.Candidates) != 1 || notices[0].Proposal.Candidates[0].External.Key != good.Key {
		t.Fatalf("secondary guards let invalid external candidate through: %+v", notices)
	}
}

func TestApproveNerdctlUnavailableKeepsProposalAndLocalizes(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	r := newEngineFixture(t)
	r.ask()
	cred := extres.Credential{
		Kind:    "nerdctl-container",
		Key:     "nerdctl:default://ns/default/eng-1/" + strings.Repeat("b", 64),
		Display: "nerdctl:cache (bbbbbbbbbbbb)",
		Payload: []byte(`{"id":"` + strings.Repeat("b", 64) + `","name":"cache","created":"2026-11-30T10:00:00Z","target":{"mode":"default","namespace":"default","engineId":"eng-1"}}`),
	}
	p, _, _, err := r.engine.Svc.Propose(ledger.ProposalContainer, r.root, "session", []ledger.Candidate{
		{Kind: "nerdctl-container", External: &cred, Path: cred.Display, Lifespan: "1d", Reason: "bind mount in project"},
	})
	if err != nil {
		t.Fatal(err)
	}
	configDir := t.TempDir()
	t.Setenv("OBIT_CONFIG_DIR", configDir)
	for _, tc := range []struct{ language, want string }{{"zh-CN", "containerd / Rancher Desktop"}, {"en", "Start containerd / Rancher Desktop"}} {
		if err := os.WriteFile(filepath.Join(configDir, "config.toml"), []byte("[ui]\nlanguage='"+tc.language+"'\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		rows, err := r.engine.Approve([]string{fmt.Sprint(p.ID)})
		if err == nil || !strings.Contains(err.Error(), tc.want) || len(rows) != 1 || !strings.Contains(rows[0].Results[0].Error, tc.want) {
			t.Fatalf("lang=%s rows=%+v err=%v", tc.language, rows, err)
		}
	}
	st, err := r.engine.Svc.Store.Read()
	if err != nil || len(st.Proposals) != 1 || len(st.Items) != 0 {
		t.Fatal(st, err)
	}
}
