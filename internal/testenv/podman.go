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

	"github.com/woodfishhhh/obituary/internal/podman"
)

// isolatePodman places a refusing podman stub first on PATH so unit tests
// never contact a host Podman engine or storage root.
func isolatePodman(scratch string) error {
	dir := filepath.Join(scratch, "no-podman")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	name, script, mode := "podman", "#!/bin/sh\necho 'podman is disabled in Obituary tests' >&2\nexit 125\n", os.FileMode(0o700)
	if runtime.GOOS == "windows" {
		name, script, mode = "podman.cmd", "@echo podman is disabled in Obituary tests 1>&2\r\n@exit /b 125\r\n", 0o600
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), mode); err != nil {
		return err
	}
	return os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

var podmanImage = sync.OnceValues(func() (string, error) {
	_, source, _, _ := runtime.Caller(0)
	image := filepath.Join(fakeClaudeScratch, "fake-podman.exe")
	cmd := exec.Command("go", "build", "-o", image, filepath.Join(filepath.Dir(source), "..", "podman", "testdata", "main.go"))
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", &dockerBuildError{err, string(out)}
	}
	return image, nil
})

// WritePodman persists fake Podman container rows into statePath.
func WritePodman(t *testing.T, statePath string, rows ...podman.Container) {
	t.Helper()
	output := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		mounts := []map[string]string{}
		for _, source := range row.Binds {
			mounts = append(mounts, map[string]string{"Type": "bind", "Source": source})
		}
		for _, name := range row.Volumes {
			mounts = append(mounts, map[string]string{"Type": "volume", "Name": name})
		}
		stateObj := map[string]any{"Running": row.Running}
		if row.StartedAt != "" {
			if ts, err := time.Parse(time.RFC3339Nano, row.StartedAt); err == nil {
				stateObj["StartedAt"] = ts
			}
		}
		output = append(output, map[string]any{
			"Id":         row.ID,
			"Created":    row.Created,
			"Name":       row.Name,
			"Pod":        row.Pod,
			"PodName":    row.PodName,
			"IsInfra":    row.IsInfra,
			"IsService":  row.IsService,
			"State":      stateObj,
			"Config":     map[string]any{"Labels": row.Labels, "StopTimeout": row.StopTimeout},
			"HostConfig": map[string]bool{"AutoRemove": row.AutoRemove},
			"Mounts":     mounts,
		})
	}
	data, err := json.Marshal(output)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// PodmanCalls reads the JSONL call trace recorded by FakePodman.
func PodmanCalls(t *testing.T, path string) [][]string {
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

// FakePodman compiles the standalone JSON Podman fixture once per test package.
func FakePodman(t *testing.T) (executable, state, log string) {
	t.Helper()
	image, err := podmanImage()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	executable, state, log = filepath.Join(dir, "podman.exe"), filepath.Join(dir, "state.json"), filepath.Join(dir, "calls.jsonl")
	if runtime.GOOS != "windows" {
		executable = filepath.Join(dir, "podman")
	}
	if err := os.Link(image, executable); err != nil {
		if err := copyFakeClaude(image, executable); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("OBIT_FAKE_PODMAN_STATE", state)
	t.Setenv("OBIT_FAKE_PODMAN_LOG", log)
	t.Setenv("OBIT_FAKE_PODMAN_MODE", "")
	t.Setenv("CONTAINER_CONNECTION", "")
	t.Setenv("CONTAINER_HOST", "")
	return executable, state, log
}
