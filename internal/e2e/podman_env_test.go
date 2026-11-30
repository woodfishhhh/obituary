//go:build podman_e2e

package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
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

var podmanBinaryCandidates = []string{"/usr/bin/podman", "/usr/local/bin/podman", "/opt/homebrew/bin/podman"}

type isolatedPodmanEnv struct {
	binary    string
	root      string
	graphRoot string
	runRoot   string
	cmdEnv    []string
}

func resolveRealPodmanBinary(t *testing.T) string {
	t.Helper()
	if override := strings.TrimSpace(os.Getenv("OBIT_E2E_PODMAN_BIN")); override != "" {
		if info, err := os.Stat(override); err == nil && !info.IsDir() {
			return override
		}
		t.Fatalf("OBIT_E2E_PODMAN_BIN=%q not found", override)
	}
	for _, candidate := range podmanBinaryCandidates {
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	t.Fatal("real podman binary is required for the podman_e2e job (expected /usr/bin/podman)")
	return ""
}

func setupIsolatedPodman(t *testing.T) *isolatedPodmanEnv {
	t.Helper()
	bin := resolveRealPodmanBinary(t)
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
	storageBody := fmt.Sprintf("[storage]\ndriver = \"overlay\"\nrunroot = %q\ngraphroot = %q\n", env.runRoot, env.graphRoot)
	if err := os.WriteFile(storageConf, []byte(storageBody), 0o600); err != nil {
		t.Fatal(err)
	}
	containersConf := filepath.Join(env.root, "containers.conf")
	containersBody := "[containers]\ncgroups = \"disabled\"\n\n[engine]\ncgroup_manager = \"cgroupfs\"\nevents_logger = \"file\"\n"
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
		if v == "" {
			unsetEnv(t, k)
		} else {
			t.Setenv(k, v)
		}
	}
	env.cmdEnv = buildIsolatedEnv(overrides)
}

func unsetEnv(t *testing.T, key string) {
	t.Helper()
	prev, had := os.LookupEnv(key)
	_ = os.Unsetenv(key)
	t.Cleanup(func() {
		if had {
			_ = os.Setenv(key, prev)
		} else {
			_ = os.Unsetenv(key)
		}
	})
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
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	out := string(bytes.TrimSpace(stdout.Bytes()))
	if err != nil && stderr.Len() > 0 {
		msg := strings.TrimSpace(stderr.String())
		if out != "" {
			return out + "\n" + msg, err
		}
		return msg, err
	}
	return out, err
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
	out := f.env.run(f.t, "container", "inspect", "--", ref)
	var rows []struct {
		Created time.Time `json:"Created"`
	}
	if err := json.Unmarshal([]byte(out), &rows); err != nil || len(rows) != 1 || rows[0].Created.IsZero() {
		f.t.Fatalf("parse podman created from inspect: %v\n%s", err, out)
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
