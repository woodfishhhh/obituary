package testenv

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/nerdctl"
)

// isolateNerdctl places a refusing nerdctl stub first on PATH so unit tests
// never contact a host containerd daemon or Rancher Desktop runtime.
func isolateNerdctl(scratch string) error {
	dir := filepath.Join(scratch, "no-nerdctl")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	name, script, mode := "nerdctl", "#!/bin/sh\necho 'nerdctl is disabled in Obituary tests' >&2\nexit 1\n", os.FileMode(0o700)
	if runtime.GOOS == "windows" {
		name, script, mode = "nerdctl.cmd", "@echo nerdctl is disabled in Obituary tests 1>&2\r\n@exit /b 1\r\n", 0o600
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), mode); err != nil {
		return err
	}
	return os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

var nerdctlImage = sync.OnceValues(func() (string, error) {
	_, source, _, _ := runtime.Caller(0)
	image := filepath.Join(fakeClaudeScratch, "fake-nerdctl.exe")
	cmd := exec.Command("go", "build", "-o", image, filepath.Join(filepath.Dir(source), "..", "nerdctl", "testdata", "main.go"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", &dockerBuildError{err, string(out)}
	}
	return image, nil
})

// WriteNerdctl persists fake nerdctl container rows into statePath.
func WriteNerdctl(t *testing.T, statePath string, rows ...nerdctl.Container) {
	t.Helper()
	output := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		output = append(output, encodeNerdctlRow(row))
	}
	data, err := json.Marshal(output)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func encodeNerdctlRow(row nerdctl.Container) map[string]any {
	mounts := []map[string]string{}
	for _, source := range row.Binds {
		mounts = append(mounts, map[string]string{"Type": "bind", "Source": source})
	}
	for _, name := range row.Volumes {
		mounts = append(mounts, map[string]string{"Type": "volume", "Name": name})
	}
	status := "exited"
	if row.Running {
		status = "running"
	}
	stateObj := map[string]any{"Running": row.Running, "Status": status, "StartedAt": row.StartedAt}
	created := ""
	if !row.Created.IsZero() {
		created = row.Created.UTC().Format(time.RFC3339Nano)
	}
	return map[string]any{
		"Id":         row.ID,
		"Created":    created,
		"Name":       row.Name,
		"Namespace":  row.Namespace,
		"Pod":        row.Pod,
		"PodName":    row.PodName,
		"IsInfra":    row.IsInfra,
		"IsService":  row.IsService,
		"State":      stateObj,
		"Config":     map[string]any{"Labels": row.Labels, "StopTimeout": row.StopTimeout},
		"HostConfig": map[string]any{"AutoRemove": row.AutoRemove},
		"Mounts":     mounts,
	}
}

// NerdctlCalls reads the JSONL call trace recorded by FakeNerdctl.
func NerdctlCalls(t *testing.T, path string) [][]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	var rows [][]string
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var args []string
		if err := json.Unmarshal([]byte(line), &args); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, args)
	}
	return rows
}

// FakeNerdctl compiles the standalone JSON nerdctl fixture once per test package.
func FakeNerdctl(t *testing.T) (executable, state, log string) {
	t.Helper()
	image, err := nerdctlImage()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	executable, state, log = filepath.Join(dir, "nerdctl.exe"), filepath.Join(dir, "state.json"), filepath.Join(dir, "calls.jsonl")
	if runtime.GOOS != "windows" {
		executable = filepath.Join(dir, "nerdctl")
	}
	if err := os.Link(image, executable); err != nil {
		if err := copyFakeClaude(image, executable); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("OBIT_FAKE_NERDCTL_STATE", state)
	t.Setenv("OBIT_FAKE_NERDCTL_LOG", log)
	t.Setenv("OBIT_FAKE_NERDCTL_MODE", "")
	t.Setenv("CONTAINERD_ADDRESS", "")
	t.Setenv("CONTAINERD_NAMESPACE", "")
	t.Setenv("NERDCTL_TOML", "")
	return executable, state, log
}
