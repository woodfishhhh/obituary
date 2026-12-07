package userdirs

import (
	"path/filepath"
	"testing"
)

// Property: Under an isolated temporary HOME/OBIT_HOME/OBIT_CONFIG_DIR, every
// registered table-driven agent directory resolves to a clean absolute path, and
// traversal / separator injections in profile or suffix arguments are rejected.
func TestPropertyAgentDirsAnd1xEnvCompatibility(t *testing.T) {
	obitHome, obitCfg := setupIsolatedUserEnv(t)
	if got, err := Data(); err != nil || filepath.Clean(got) != filepath.Clean(obitHome) {
		t.Fatalf("Data() = (%q, %v), want %q", got, err, obitHome)
	}
	if got, err := Config(); err != nil || filepath.Clean(got) != filepath.Clean(obitCfg) {
		t.Fatalf("Config() = (%q, %v), want %q", got, err, obitCfg)
	}
	names := registeredAgentDirNames()
	if len(names) < 25 {
		t.Fatalf("expected >= 25 registered agent directories, got %d", len(names))
	}
	for _, name := range names {
		dir, err := AgentDir(name)
		if err != nil {
			t.Errorf("agent %q AgentDir() error: %v", name, err)
			continue
		}
		if !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
			t.Errorf("agent %q returned non-canonical path %q", name, dir)
		}
	}
	for _, bad := range []string{"../escape", `a\b`, "a/b", "c:drive", "..", "."} {
		if _, err := DeepSeekProfileDir(bad); err == nil {
			t.Errorf("DeepSeekProfileDir(%q) accepted traversal/separator", bad)
		}
	}
	for _, bad := range []string{"../escape", `a\b`, "a/b", "bad.", "bad ", "a\x00b"} {
		if _, err := MiniMaxProfileDir(bad); err == nil {
			t.Errorf("MiniMaxProfileDir(%q) accepted unsafe profile", bad)
		}
	}
}

func setupIsolatedUserEnv(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	obitHome := filepath.Join(home, "obit-data")
	obitCfg := filepath.Join(home, "obit-cfg")
	t.Setenv("OBIT_USER_HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "LocalAppData"))
	t.Setenv("APPDATA", filepath.Join(home, "RoamingAppData"))
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	t.Setenv("OBIT_HOME", obitHome)
	t.Setenv("OBIT_CONFIG_DIR", obitCfg)
	t.Setenv("MINIMAX_DATA_DIR", "")
	t.Setenv("MAVIS_DATA_DIR", "")
	return obitHome, obitCfg
}

func registeredAgentDirNames() []string {
	agentDirectories.RLock()
	defer agentDirectories.RUnlock()
	names := make([]string, 0, len(agentDirectories.byName))
	for name := range agentDirectories.byName {
		names = append(names, name)
	}
	return names
}
