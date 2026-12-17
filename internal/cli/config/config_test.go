package config

import "github.com/woodfishhhh/obituary/internal/testenv"

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/cli/clitest"
)

func TestConfigShowsUpdateCheck(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OBIT_CONFIG_DIR", dir)
	for _, value := range []string{"true", "false"} {
		clitest.WriteFixture(t, filepath.Join(dir, "config.toml"), "[update]\ncheck="+value+"\n")
		out, _, err := clitest.Execute(t, NewCmd())
		if err != nil || !strings.Contains(out, "[update]\ncheck = "+value) {
			t.Fatalf("config: %s %v", out, err)
		}
	}
}

func TestConfigSetsLanguage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OBIT_CONFIG_DIR", dir)
	for _, language := range []string{"en", "zh-CN", "zh-TW", "ja", "auto"} {
		out, _, err := clitest.Execute(t, NewCmd(), "--language", language)
		data, readErr := os.ReadFile(filepath.Join(dir, "config.toml"))
		if err != nil || readErr != nil || !strings.Contains(string(data), "language = \""+language+"\"") || !strings.Contains(out, "language = \""+language+"\"") {
			t.Fatalf("language %s: %s %v %v", language, out, err, readErr)
		}
	}
}

func TestConfigSetsAndShowsSizeUnit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OBIT_CONFIG_DIR", dir)
	out, _, err := clitest.Execute(t, NewCmd())
	if err != nil || !strings.Contains(out, "size_unit = \"mb\"\neffective_size_unit = \"mb\"") {
		t.Fatalf("default config size_unit: %s %v", out, err)
	}
	for _, tc := range []struct{ raw, want string }{
		{"mib", "mib"}, {"decimal", "mb"}, {"binary", "mib"}, {"mb", "mb"},
	} {
		setOut, _, err := clitest.Execute(t, NewCmd(), "--size-unit", tc.raw)
		data, readErr := os.ReadFile(filepath.Join(dir, "config.toml"))
		if err != nil || readErr != nil || !strings.Contains(string(data), "size_unit = \""+tc.want+"\"") || !strings.Contains(setOut, "size_unit = \""+tc.want+"\"") {
			t.Fatalf("size-unit %s: %s %v %v", tc.raw, setOut, err, readErr)
		}
	}
	if _, _, err := clitest.Execute(t, NewCmd(), "--size-unit", "gb"); err == nil {
		t.Fatal("invalid --size-unit accepted")
	}
	if _, _, err := clitest.Execute(t, NewCmd(), "--create", "--size-unit", "mib"); err == nil {
		t.Fatal("--create --size-unit conflict accepted")
	}
	t.Setenv("OBIT_SIZE_UNIT", "mib")
	out, _, err = clitest.Execute(t, NewCmd())
	if err != nil || !strings.Contains(out, "size_unit = \"mb\"\neffective_size_unit = \"mib\"") {
		t.Fatalf("env override effective_size_unit: %s %v", out, err)
	}
}

func TestConfigTelemetrySwitch(t *testing.T) {
	t.Setenv("OBIT_CONFIG_DIR", t.TempDir())
	t.Setenv("OBIT_HOME", t.TempDir())
	for _, mode := range []string{"off", "on"} {
		if _, _, e := clitest.Execute(t, NewCmd(), "telemetry", mode); e != nil {
			t.Fatal(e)
		}
		out, _, e := clitest.Execute(t, NewCmd())
		want := "[telemetry]\nenabled = " + map[string]string{"on": "true", "off": "false"}[mode]
		if e != nil || !strings.Contains(out, want) {
			t.Fatal(out, e)
		}
	}
}

func TestConfigShowsWatchStableWindow(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OBIT_CONFIG_DIR", dir)
	for _, value := range []string{"10m", "25m"} {
		clitest.WriteFixture(t, filepath.Join(dir, "config.toml"), "[watch]\nstable_window='"+value+"'\n")
		out, _, err := clitest.Execute(t, NewCmd())
		if err != nil || !strings.Contains(out, "[watch]\nstable_window = \""+value+"\"") {
			t.Fatalf("config omitted watch stable window: %s %v", out, err)
		}
	}
}

func TestConfigShowsNotifications(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OBIT_CONFIG_DIR", dir)
	out, _, err := clitest.Execute(t, NewCmd())
	wantDefault := "[notifications]\nenabled = true\nupcoming_digest = true\nattention_alerts = true\nspace_milestones = true\nspace_milestone_mb = 500\n"
	if err != nil || !strings.Contains(out, wantDefault) {
		t.Fatalf("default config omitted notifications: %s %v", out, err)
	}
	clitest.WriteFixture(t, filepath.Join(dir, "config.toml"), "[notifications]\nenabled = false\nupcoming_digest = false\nattention_alerts = true\nspace_milestones = false\nspace_milestone_mb = 1024\n")
	out, _, err = clitest.Execute(t, NewCmd())
	wantCustom := "[notifications]\nenabled = false\nupcoming_digest = false\nattention_alerts = true\nspace_milestones = false\nspace_milestone_mb = 1024\n"
	if err != nil || !strings.Contains(out, wantCustom) {
		t.Fatalf("custom config omitted notifications: %s %v", out, err)
	}
}

func TestConfigShowsAgentShells(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("OBIT_CONFIG_DIR", dir)
	clitest.WriteFixture(t, filepath.Join(dir, "config.toml"), "codex_windows_shell = 'bash'\n[agent_shells]\nminimax-code = 'powershell'\ncodebuddy = 'bash'\ncodex = 'bash'\n")
	out, _, err := clitest.Execute(t, NewCmd())
	want := "[agent_shells]\n\"codebuddy\" = \"bash\"\n\"codex\" = \"bash\"\n\"minimax-code\" = \"powershell\"\n"
	if err != nil || !strings.Contains(out, want) || !strings.Contains(out, `codex_windows_shell = "bash"`) {
		t.Fatalf("config declarations: %s %v", out, err)
	}
	clitest.WriteFixture(t, filepath.Join(dir, "config.toml"), "codex_windows_shell = 'bash'\n[agent_shells]\ncodex = 'powershell'\n")
	if _, _, err := clitest.Execute(t, NewCmd()); err == nil || !strings.Contains(err.Error(), "conflicts") {
		t.Fatalf("config conflict was hidden: %v", err)
	}
}

func TestConfigShowsCodexWindowsShell(t *testing.T) {
	for _, value := range []string{"", "bash", "powershell"} {
		t.Run(value, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("OBIT_CONFIG_DIR", dir)
			clitest.WriteFixture(t, filepath.Join(dir, "config.toml"), "codex_windows_shell = '"+value+"'\n")
			out, _, err := clitest.Execute(t, NewCmd())
			want := "codex_windows_shell = \"" + value + "\""
			if value == "" {
				want = "# codex_windows_shell is unset"
			}
			if err != nil || !strings.Contains(out, want) || strings.Index(out, want) > strings.Index(out, "[graveyard]") {
				t.Fatalf("config declaration: %s %v", out, err)
			}
		})
	}
}

func TestConfigCreateRejectsChangedExtendedDirectory(t *testing.T) {
	testenv.WindowsOnly(t, "Win32 extended paths and Windows namespace normalization")
	neighbor := filepath.Join(t.TempDir(), "config")
	if err := os.Mkdir(neighbor, 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("OBIT_CONFIG_DIR", `\\?\`+neighbor+".")
	out, _, err := clitest.Execute(t, NewCmd(), "--create")
	if err == nil {
		t.Fatalf("config create accepted changed directory: %s", out)
	}
	if _, err := os.Stat(filepath.Join(neighbor, "config.toml")); !os.IsNotExist(err) {
		t.Fatalf("config create wrote neighboring directory: %v", err)
	}
}
