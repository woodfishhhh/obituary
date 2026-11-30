// Fake Podman accepts only the standalone container commands used by Obituary.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

type container struct {
	ID        string `json:"Id"`
	Created   time.Time
	Name      string
	Pod       string
	PodName   string
	IsInfra   bool
	IsService bool
	State     struct {
		Running   bool
		StartedAt time.Time
	}
	Config struct {
		Labels      map[string]string
		StopTimeout *int
	}
	HostConfig struct{ AutoRemove bool }
	Mounts     []struct{ Type, Source, Name string }
	// PendingStop models engine stop work surviving CLI termination.
	PendingStop time.Time `json:",omitempty"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(125)
	}
}

func run() error {
	if logPath := os.Getenv("OBIT_FAKE_PODMAN_LOG"); logPath != "" {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		err = json.NewEncoder(f).Encode(os.Args[1:])
		f.Close()
		if err != nil {
			return err
		}
	}
	switch os.Getenv("OBIT_FAKE_PODMAN_MODE") {
	case "fail":
		return fmt.Errorf("cannot connect to Podman")
	case "sleep":
		time.Sleep(8 * time.Second)
		return nil
	}
	args, conn, url, err := commandArgs(os.Args[1:])
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return fmt.Errorf("missing command")
	}
	if url != "" && os.Getenv("OBIT_FAKE_PODMAN_REJECT_URL") == "1" {
		return fmt.Errorf("cannot connect to Podman via --url %s: ssh identity required", url)
	}
	if os.Getenv("OBIT_FAKE_PODMAN_AFTER_STOP_HANG") == args[0] {
		if _, err := os.Stat(os.Getenv("OBIT_FAKE_PODMAN_STATE") + ".stopped"); err == nil {
			time.Sleep(30 * time.Second)
		}
	}
	if args[0] == "info" {
		return emitInfo(conn, url)
	}
	if len(args) >= 3 && args[0] == "system" && args[1] == "connection" && args[2] == "list" {
		return emitConnections()
	}
	path := statePath(conn, url)
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var rows []container
	if err := json.Unmarshal(data, &rows); err != nil {
		return err
	}
	for i := range rows {
		if !rows[i].PendingStop.IsZero() && !time.Now().Before(rows[i].PendingStop) {
			rows[i].State.Running = false
			rows[i].PendingStop = time.Time{}
			if err := save(path, rows); err != nil {
				return err
			}
		}
	}
	if args[0] == "ps" {
		return list(path, rows)
	}
	return action(path, args, rows)
}

func commandArgs(args []string) (rest []string, conn, url string, err error) {
	if v, ok := os.LookupEnv("CONTAINER_CONNECTION"); ok {
		if strings.TrimSpace(v) == "" {
			return nil, "", "", fmt.Errorf("cannot connect to Podman: empty CONTAINER_CONNECTION triggers remote mode")
		}
		conn = v
	}
	if v, ok := os.LookupEnv("CONTAINER_HOST"); ok {
		if strings.TrimSpace(v) == "" {
			return nil, "", "", fmt.Errorf("cannot connect to Podman: empty CONTAINER_HOST triggers remote mode")
		}
		url = v
	}
	for len(args) >= 2 {
		switch args[0] {
		case "--connection":
			conn, url = args[1], ""
			args = args[2:]
		case "--url":
			url, conn = args[1], ""
			args = args[2:]
		default:
			return args, conn, url, nil
		}
	}
	return args, conn, url, nil
}

func emitConnections() error {
	if os.Getenv("OBIT_FAKE_PODMAN_CONNECTIONS_FAIL") != "" {
		return fmt.Errorf("system connection list unavailable")
	}
	raw := os.Getenv("OBIT_FAKE_PODMAN_CONNECTIONS")
	if raw == "" {
		raw = "[]"
	}
	_, err := fmt.Fprintln(os.Stdout, raw)
	return err
}

func statePath(conn, url string) string {
	path := os.Getenv("OBIT_FAKE_PODMAN_STATE")
	defaultConn := os.Getenv("OBIT_FAKE_PODMAN_DEFAULT_CONN")
	if (conn != "" && conn != defaultConn) || url != "" {
		return path + ".other"
	}
	return path
}

func emitInfo(conn, url string) error {
	graphRoot := os.Getenv("OBIT_FAKE_PODMAN_GRAPHROOT")
	if graphRoot == "" {
		graphRoot = "/var/tmp/fake-podman-storage"
	}
	defaultConn := os.Getenv("OBIT_FAKE_PODMAN_DEFAULT_CONN")
	if conn != "" && conn != defaultConn {
		graphRoot = "/remote/" + conn
	} else if url != "" {
		graphRoot = "/remote/" + url
	}
	host := os.Getenv("OBIT_FAKE_PODMAN_HOST")
	if host == "" {
		host = "fake-podman-host"
	}
	remoteSocket := url
	if remoteSocket == "" {
		remoteSocket = os.Getenv("OBIT_FAKE_PODMAN_REMOTE_SOCKET")
	}
	serviceIsRemote := conn != "" || url != "" || os.Getenv("OBIT_FAKE_PODMAN_SERVICE_IS_REMOTE") == "1"
	reply := map[string]any{
		"host": map[string]any{
			"hostname":        host,
			"os":              "linux",
			"serviceIsRemote": serviceIsRemote,
			"remoteSocket":    map[string]any{"path": remoteSocket},
			"security":        map[string]any{"rootless": true},
		},
		"store": map[string]any{
			"graphRoot": graphRoot,
		},
	}
	return json.NewEncoder(os.Stdout).Encode(reply)
}

func list(path string, rows []container) error {
	if target := os.Getenv("OBIT_FAKE_PODMAN_COLLIDE_AFTER_CHECK"); target != "" {
		if _, err := os.Stat(path + ".collided"); os.IsNotExist(err) {
			if i := resolve(rows, target); i >= 0 {
				rows[i].Name = target
				rows[i].ID = strings.Repeat("f", 64)
				if err := save(path, rows); err != nil {
					return err
				}
				_ = os.WriteFile(path+".collided", nil, 0600)
			}
		}
	}
	out := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		out = append(out, map[string]any{
			"Id":    row.ID,
			"Names": []string{strings.TrimPrefix(row.Name, "/")},
		})
	}
	return json.NewEncoder(os.Stdout).Encode(out)
}

func resolve(rows []container, ref string) int {
	for i, row := range rows {
		if row.ID == ref {
			return i
		}
	}
	for i, row := range rows {
		if strings.TrimPrefix(row.Name, "/") == strings.TrimPrefix(ref, "/") {
			return i
		}
	}
	match := -1
	for i, row := range rows {
		if strings.HasPrefix(row.ID, ref) {
			if match >= 0 {
				return -1
			}
			match = i
		}
	}
	return match
}

func action(path string, args []string, rows []container) error {
	if len(args) > 2 && args[0] == "container" && args[1] == "inspect" && args[2] == "--" {
		return inspect(path, args[3:], rows)
	}
	ref := args[len(args)-1]
	if args[0] == "rm" && os.Getenv("OBIT_FAKE_PODMAN_RM_REPLACE") == ref {
		if i := resolve(rows, ref); i >= 0 {
			rows = append(rows[:i], rows[i+1:]...)
		}
		if len(rows) > 0 {
			rows[0].Name = ref
		}
	}
	i := resolve(rows, ref)
	if i < 0 {
		return fmt.Errorf("Error: no container with name or ID %q found: no such container", ref)
	}
	if len(args) != 3 || args[1] != "--" {
		return fmt.Errorf("unsafe command %v", args)
	}
	switch args[0] {
	case "stop":
		if err := stop(path, rows, i); err != nil {
			return err
		}
		rows[i].State.Running = false
		if err := os.WriteFile(path+".stopped", nil, 0600); err != nil {
			return err
		}
	case "start":
		rows[i].State.StartedAt = time.Now().UTC()
		rows[i].State.Running = true
	case "rm":
		if rows[i].State.Running {
			return fmt.Errorf("cannot remove container %s as it is running", rows[i].ID)
		}
		rows = append(rows[:i], rows[i+1:]...)
	default:
		return fmt.Errorf("unsupported %v", args)
	}
	return save(path, rows)
}

func stop(path string, rows []container, i int) error {
	if delay := os.Getenv("OBIT_FAKE_PODMAN_STOP_DELAY"); delay != "" {
		d, err := time.ParseDuration(delay)
		if err != nil {
			return err
		}
		if os.Getenv("OBIT_FAKE_PODMAN_BACKEND_STOP") != "" {
			rows[i].PendingStop = time.Now().Add(d)
			if err := save(path, rows); err != nil {
				return err
			}
		}
		if p := os.Getenv("OBIT_FAKE_PODMAN_ENTERED"); p != "" {
			if err := os.WriteFile(p, []byte("stop"), 0600); err != nil {
				return err
			}
		}
		time.Sleep(d)
	}
	return nil
}

func save(path string, rows []container) error {
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

func inspect(path string, refs []string, rows []container) error {
	var found []container
	var missing []string
	for _, ref := range refs {
		i := resolve(rows, ref)
		if i < 0 {
			missing = append(missing, ref)
			continue
		}
		row := rows[i]
		if os.Getenv("OBIT_FAKE_PODMAN_MODE") == "wrong-id" {
			row.ID = strings.Repeat("b", 64)
		}
		if os.Getenv("OBIT_FAKE_PODMAN_DISAPPEAR_AFTER_INSPECT") == ref {
			rows = append(rows[:i], rows[i+1:]...)
			if err := save(path, rows); err != nil {
				return err
			}
		}
		found = append(found, row)
	}
	if err := json.NewEncoder(os.Stdout).Encode(found); err != nil {
		return err
	}
	if len(missing) > 0 {
		return fmt.Errorf("Error: no container with name or ID %q found: no such container", strings.Join(missing, ", "))
	}
	return nil
}
