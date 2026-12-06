package testenv

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/docker"
	"github.com/woodfishhhh/obituary/internal/nerdctl"
	"github.com/woodfishhhh/obituary/internal/podman"
)

// Tests must never reach a real container engine. Put a refusing stub first on
// PATH before any application service opens, instead of removing directories
// that contain system tools.
func isolateDocker(scratch string) error  { return isolateContainerCLI(scratch, "docker", 1) }
func isolatePodman(scratch string) error  { return isolateContainerCLI(scratch, "podman", 125) }
func isolateNerdctl(scratch string) error { return isolateContainerCLI(scratch, "nerdctl", 1) }

func isolateContainerCLI(scratch, tool string, exitCode int) error {
	dir := filepath.Join(scratch, "no-"+tool)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	name := tool
	script := fmt.Sprintf("#!/bin/sh\necho '%s is disabled in Obituary tests' >&2\nexit %d\n", tool, exitCode)
	mode := os.FileMode(0o700)
	if runtime.GOOS == "windows" {
		name = tool + ".cmd"
		script = fmt.Sprintf("@echo %s is disabled in Obituary tests 1>&2\r\n@exit /b %d\r\n", tool, exitCode)
		mode = 0o600
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte(script), mode); err != nil {
		return err
	}
	return os.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

type dockerBuildError struct {
	error
	output string
}

func (e *dockerBuildError) Error() string { return e.error.Error() + ": " + e.output }

func fakeContainerImage(tool string) func() (string, error) {
	return sync.OnceValues(func() (string, error) {
		_, source, _, _ := runtime.Caller(0)
		image := filepath.Join(fakeClaudeScratch, "fake-"+tool+".exe")
		cmd := exec.Command("go", "build", "-o", image, filepath.Join(filepath.Dir(source), "..", tool, "testdata", "main.go"))
		out, err := cmd.CombinedOutput()
		if err != nil {
			return "", &dockerBuildError{err, string(out)}
		}
		return image, nil
	})
}

var (
	dockerImage  = fakeContainerImage("docker")
	podmanImage  = fakeContainerImage("podman")
	nerdctlImage = fakeContainerImage("nerdctl")
)

func containerMounts(binds, volumes []string) []map[string]string {
	mounts := []map[string]string{}
	for _, source := range binds {
		mounts = append(mounts, map[string]string{"Type": "bind", "Source": source})
	}
	for _, name := range volumes {
		mounts = append(mounts, map[string]string{"Type": "volume", "Name": name})
	}
	return mounts
}

func writeJSONState(t *testing.T, path string, rows []map[string]any) {
	t.Helper()
	data, err := json.Marshal(rows)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func WriteDocker(t *testing.T, path string, rows ...docker.Container) {
	t.Helper()
	var output []map[string]any
	for _, row := range rows {
		output = append(output, map[string]any{
			"Id": row.ID, "Created": row.Created, "Name": "/" + row.Name,
			"State":      map[string]bool{"Running": row.Running},
			"Config":     map[string]any{"Labels": row.Labels, "StopTimeout": row.StopTimeout},
			"HostConfig": map[string]bool{"AutoRemove": row.AutoRemove},
			"Mounts":     containerMounts(row.Binds, row.Volumes),
		})
	}
	writeJSONState(t, path, output)
}

// WritePodman persists fake Podman container rows into statePath.
func WritePodman(t *testing.T, statePath string, rows ...podman.Container) {
	t.Helper()
	output := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		stateObj := map[string]any{"Running": row.Running}
		if row.StartedAt != "" {
			if ts, err := time.Parse(time.RFC3339Nano, row.StartedAt); err == nil {
				stateObj["StartedAt"] = ts
			}
		}
		output = append(output, map[string]any{
			"Id": row.ID, "Created": row.Created, "Name": row.Name,
			"Pod": row.Pod, "PodName": row.PodName, "IsInfra": row.IsInfra, "IsService": row.IsService,
			"State": stateObj, "Config": map[string]any{"Labels": row.Labels, "StopTimeout": row.StopTimeout},
			"HostConfig": map[string]bool{"AutoRemove": row.AutoRemove},
			"Mounts":     containerMounts(row.Binds, row.Volumes),
		})
	}
	writeJSONState(t, statePath, output)
}

// WriteNerdctl persists fake nerdctl container rows into statePath.
func WriteNerdctl(t *testing.T, statePath string, rows ...nerdctl.Container) {
	t.Helper()
	output := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		status := "exited"
		if row.Running {
			status = "running"
		}
		created := ""
		if !row.Created.IsZero() {
			created = row.Created.UTC().Format(time.RFC3339Nano)
		}
		output = append(output, map[string]any{
			"Id": row.ID, "Created": created, "Name": row.Name, "Namespace": row.Namespace,
			"Pod": row.Pod, "PodName": row.PodName, "IsInfra": row.IsInfra, "IsService": row.IsService,
			"State":      map[string]any{"Running": row.Running, "Status": status, "StartedAt": row.StartedAt},
			"Config":     map[string]any{"Labels": row.Labels, "StopTimeout": row.StopTimeout},
			"HostConfig": map[string]bool{"AutoRemove": row.AutoRemove},
			"Mounts":     containerMounts(row.Binds, row.Volumes),
		})
	}
	writeJSONState(t, statePath, output)
}

// DockerCommand returns the subcommand after an explicitly pinned global target.
func DockerCommand(args []string) []string {
	if len(args) > 2 && (args[0] == "--host" || args[0] == "--context") {
		return args[2:]
	}
	return args
}

func DockerCalls(t *testing.T, path string) [][]string  { return readCallLog(t, path) }
func PodmanCalls(t *testing.T, path string) [][]string  { return readCallLog(t, path) }
func NerdctlCalls(t *testing.T, path string) [][]string { return readCallLog(t, path) }

func readCallLog(t *testing.T, path string) [][]string {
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

func fakeContainerCLI(t *testing.T, tool, envPrefix string, imageFn func() (string, error), clearEnv ...string) (executable, state, log string) {
	t.Helper()
	image, err := imageFn()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	bin := tool
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	executable, state, log = filepath.Join(dir, bin), filepath.Join(dir, "state.json"), filepath.Join(dir, "calls.jsonl")
	if err := os.Link(image, executable); err != nil {
		if err := copyFakeClaude(image, executable); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(envPrefix+"_STATE", state)
	t.Setenv(envPrefix+"_LOG", log)
	t.Setenv(envPrefix+"_MODE", "")
	for _, k := range clearEnv {
		t.Setenv(k, "")
	}
	return executable, state, log
}

// FakeDocker compiles the standalone JSON fixture once per test package.
func FakeDocker(t *testing.T) (executable, state, log string) {
	t.Helper()
	return fakeContainerCLI(t, "docker", "OBIT_FAKE_DOCKER", dockerImage, "DOCKER_CONTEXT", "DOCKER_HOST")
}

// FakePodman compiles the standalone JSON Podman fixture once per test package.
func FakePodman(t *testing.T) (executable, state, log string) {
	t.Helper()
	return fakeContainerCLI(t, "podman", "OBIT_FAKE_PODMAN", podmanImage, "CONTAINER_CONNECTION", "CONTAINER_HOST")
}

// FakeNerdctl compiles the standalone JSON nerdctl fixture once per test package.
func FakeNerdctl(t *testing.T) (executable, state, log string) {
	t.Helper()
	return fakeContainerCLI(t, "nerdctl", "OBIT_FAKE_NERDCTL", nerdctlImage, "CONTAINERD_ADDRESS", "CONTAINERD_NAMESPACE", "NERDCTL_TOML")
}
