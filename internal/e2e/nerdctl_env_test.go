package e2e_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/auto"
	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/nerdctl"
	"github.com/woodfishhhh/obituary/internal/rules"
	"github.com/woodfishhhh/obituary/internal/testenv"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

type fakeNerdctlFixture struct {
	t      *testing.T
	exe    string
	state  string
	log    string
	home   string
	now    time.Time
	cli    nerdctl.CLI
	svc    *lifecycle.Service
	engine *auto.Engine
	rows   []nerdctl.Container
}

func newFakeNerdctlFixture(t *testing.T) *fakeNerdctlFixture {
	t.Helper()
	exe, state, logPath := testenv.FakeNerdctl(t)
	home := t.TempDir()
	t.Setenv("OBIT_HOME", home)
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(home, "config"))
	t.Setenv("OBIT_USER_HOME", home)
	t.Setenv("DO_NOT_TRACK", "1")
	t.Setenv("OBIT_TELEMETRY", "0")
	f := &fakeNerdctlFixture{
		t:     t,
		exe:   exe,
		state: state,
		log:   logPath,
		home:  home,
		now:   time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC),
		cli:   nerdctl.CLI{Executable: exe},
	}
	f.rebuildService(f.cli)
	return f
}

func (f *fakeNerdctlFixture) rebuildService(cli nerdctl.CLI) {
	f.cli = cli
	f.svc = &lifecycle.Service{
		Providers: map[string]extres.Provider{
			nerdctl.KindContainer: nerdctl.NewContainerProvider(cli),
		},
		Store:        ledger.Store{Home: f.home},
		FS:           winfs.FS{},
		Retention:    lifecycle.DefaultRetention,
		ProposalMode: lifecycle.ProposalsAsk,
		Now:          func() time.Time { return f.now },
	}
	f.engine = &auto.Engine{
		Svc:   f.svc,
		Trust: rules.TrustStore{Path: filepath.Join(f.home, "trusted_rules.json")},
	}
}

func (f *fakeNerdctlFixture) newContainer(hexChar, name string, created time.Time, running bool) nerdctl.Container {
	id := strings.Repeat(hexChar, 64)
	started := ""
	if running {
		started = created.Add(time.Second).UTC().Format(time.RFC3339Nano)
	}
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

func (f *fakeNerdctlFixture) write(rows ...nerdctl.Container) {
	f.t.Helper()
	f.rows = append([]nerdctl.Container(nil), rows...)
	testenv.WriteNerdctl(f.t, f.state, rows...)
}

func (f *fakeNerdctlFixture) inspect(ref string) (nerdctl.Container, error) {
	return f.cli.Inspect(context.Background(), ref)
}

func (f *fakeNerdctlFixture) running(ref string) bool {
	f.t.Helper()
	got, err := f.inspect(ref)
	if err != nil {
		f.t.Fatalf("inspect %s: %v", ref, err)
	}
	return got.Running
}

func initNerdctlTempGitRepo(t *testing.T) string {
	t.Helper()
	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(repo, 0o700); err != nil {
		t.Fatal(err)
	}
	testenv.InitRepo(t, repo)
	return repo
}

func removeContainerFromFakeState(t *testing.T, statePath, id string, replacement *nerdctl.Container) {
	t.Helper()
	data, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}
	var raw []map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		t.Fatal(err)
	}
	var kept []map[string]any
	for _, row := range raw {
		if row["Id"] != id {
			kept = append(kept, row)
		}
	}
	if replacement != nil {
		tmp := filepath.Join(t.TempDir(), "rep.json")
		testenv.WriteNerdctl(t, tmp, *replacement)
		repData, err := os.ReadFile(tmp)
		if err != nil {
			t.Fatal(err)
		}
		var repRows []map[string]any
		if err := json.Unmarshal(repData, &repRows); err != nil {
			t.Fatal(err)
		}
		kept = append(kept, repRows...)
	}
	out, err := json.Marshal(kept)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, out, 0o600); err != nil {
		t.Fatal(err)
	}
}
