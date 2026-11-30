// Fake nerdctl accepts only the standalone container commands used by Obituary.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type container struct {
	ID        string            `json:"Id"`
	Created   string            `json:"Created"`
	Name      string            `json:"Name"`
	Namespace string            `json:"Namespace,omitempty"`
	Pod       string            `json:"Pod,omitempty"`
	PodName   string            `json:"PodName,omitempty"`
	IsInfra   bool              `json:"IsInfra,omitempty"`
	IsService bool              `json:"IsService,omitempty"`
	Labels    map[string]string `json:"Labels,omitempty"`
	State     struct {
		Status    string `json:"Status,omitempty"`
		Running   bool   `json:"Running"`
		StartedAt string `json:"StartedAt"`
	} `json:"State"`
	Config struct {
		Labels      map[string]string `json:"Labels,omitempty"`
		StopTimeout *int              `json:"StopTimeout,omitempty"`
	} `json:"Config"`
	HostConfig struct {
		AutoRemove bool     `json:"AutoRemove"`
		Binds      []string `json:"Binds,omitempty"`
	} `json:"HostConfig"`
	Mounts []struct {
		Type   string `json:"Type"`
		Source string `json:"Source,omitempty"`
		Name   string `json:"Name,omitempty"`
	} `json:"Mounts,omitempty"`
	// PendingStop models engine stop work surviving CLI termination.
	PendingStop time.Time `json:"PendingStop,omitempty"`
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	if err := recordInvocation(); err != nil {
		return err
	}
	if err := checkMode(); err != nil {
		return err
	}
	args, addr, ns, err := commandArgs(os.Args[1:])
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return fmt.Errorf("missing command")
	}
	if addr != "" && os.Getenv("OBIT_FAKE_NERDCTL_REJECT_ADDRESS") == "1" {
		return fmt.Errorf("cannot connect to containerd via --address %s: wrapper manages socket internally", addr)
	}
	maybeHangAfterStop(args[0])
	if args[0] == "info" {
		return emitInfo(addr, ns)
	}
	path := statePath(addr, ns)
	rows, err := loadAndSettle(path)
	if err != nil {
		return err
	}
	if args[0] == "ps" {
		return list(path, rows)
	}
	return action(path, args, rows)
}

func recordInvocation() error {
	if logPath := os.Getenv("OBIT_FAKE_NERDCTL_LOG"); logPath != "" {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		err = json.NewEncoder(f).Encode(os.Args[1:])
		f.Close()
		if err != nil {
			return err
		}
	}
	if parents := os.Getenv("OBIT_FAKE_NERDCTL_PARENTS"); parents != "" {
		f, err := os.OpenFile(parents, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(f, strconv.Itoa(os.Getppid()))
		f.Close()
		return err
	}
	return nil
}

func checkMode() error {
	switch os.Getenv("OBIT_FAKE_NERDCTL_MODE") {
	case "fail":
		return fmt.Errorf("cannot connect to containerd")
	case "sleep":
		time.Sleep(8 * time.Second)
	}
	return nil
}

func maybeHangAfterStop(verb string) {
	if os.Getenv("OBIT_FAKE_NERDCTL_AFTER_STOP_HANG") != verb {
		return
	}
	if _, err := os.Stat(os.Getenv("OBIT_FAKE_NERDCTL_STATE") + ".stopped"); err == nil {
		time.Sleep(30 * time.Second)
	}
}

func commandArgs(args []string) (rest []string, addr, ns string, err error) {
	if addr, err = lookupNonEmptyEnv("CONTAINERD_ADDRESS"); err != nil {
		return nil, "", "", err
	}
	if ns, err = lookupNonEmptyEnv("CONTAINERD_NAMESPACE"); err != nil {
		return nil, "", "", err
	}
	if _, err = lookupNonEmptyEnv("NERDCTL_TOML"); err != nil {
		return nil, "", "", err
	}
	for len(args) >= 2 {
		switch args[0] {
		case "--address", "-a":
			addr = args[1]
			args = args[2:]
		case "--namespace", "-n":
			ns = args[1]
			args = args[2:]
		default:
			return args, addr, ns, nil
		}
	}
	return args, addr, ns, nil
}

func lookupNonEmptyEnv(key string) (string, error) {
	v, ok := os.LookupEnv(key)
	if !ok {
		return "", nil
	}
	if strings.TrimSpace(v) == "" {
		return "", fmt.Errorf("nerdctl failed: empty %s environment variable is invalid", key)
	}
	return v, nil
}

func statePath(addr, ns string) string {
	path := os.Getenv("OBIT_FAKE_NERDCTL_STATE")
	defaultNS := os.Getenv("OBIT_FAKE_NERDCTL_DEFAULT_NS")
	if defaultNS == "" {
		defaultNS = "default"
	}
	if addr != "" {
		return path + ".other"
	}
	if ns != "" && ns != defaultNS {
		return path + ".ns." + ns
	}
	return path
}

func emitInfo(addr, ns string) error {
	daemonID := os.Getenv("OBIT_FAKE_NERDCTL_DAEMON_ID")
	if daemonID == "" {
		daemonID = "fake-containerd-uuid-1"
	}
	if addr != "" {
		daemonID = "remote-containerd-" + addr
	}
	host := os.Getenv("OBIT_FAKE_NERDCTL_HOST")
	if host == "" {
		host = "fake-nerdctl-host"
	}
	driver := os.Getenv("OBIT_FAKE_NERDCTL_DRIVER")
	if driver == "" {
		driver = "overlayfs"
	}
	activeNS := resolveInfoNamespace(ns)
	clientInfo := map[string]any{"Snapshotter": driver}
	if os.Getenv("OBIT_FAKE_NERDCTL_OMIT_CLIENT_NS") != "1" {
		clientInfo["Namespace"] = activeNS
	}
	if implicit := os.Getenv("OBIT_FAKE_NERDCTL_IMPLICIT_ADDRESS"); implicit != "" {
		clientInfo["Address"] = implicit
	}
	secOpts := []string{}
	if os.Getenv("OBIT_FAKE_NERDCTL_ROOTLESS") == "1" {
		secOpts = append(secOpts, "name=rootless")
	}
	reply := map[string]any{
		"ID":              daemonID,
		"Name":            host,
		"OSType":          "linux",
		"Driver":          driver,
		"ContainerdRoot":  os.Getenv("OBIT_FAKE_NERDCTL_ROOT"),
		"SecurityOptions": secOpts,
		"Client":          clientInfo,
	}
	return json.NewEncoder(os.Stdout).Encode(reply)
}

func resolveInfoNamespace(ns string) string {
	if forced := os.Getenv("OBIT_FAKE_NERDCTL_FORCE_NAMESPACE"); forced != "" {
		return forced
	}
	if ns != "" {
		return ns
	}
	if def := os.Getenv("OBIT_FAKE_NERDCTL_DEFAULT_NS"); def != "" {
		return def
	}
	return "default"
}

func loadAndSettle(path string) ([]container, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows []container
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	changed := false
	for i := range rows {
		if !rows[i].PendingStop.IsZero() && !time.Now().Before(rows[i].PendingStop) {
			rows[i].State.Running = false
			rows[i].State.Status = "exited"
			rows[i].PendingStop = time.Time{}
			changed = true
		}
	}
	if changed {
		if err := save(path, rows); err != nil {
			return nil, err
		}
	}
	return rows, nil
}

func list(path string, rows []container) error {
	if target := os.Getenv("OBIT_FAKE_NERDCTL_COLLIDE_AFTER_CHECK"); target != "" {
		if _, err := os.Stat(path + ".collided"); os.IsNotExist(err) {
			if i := resolve(rows, target); i >= 0 {
				rows[i].Name = target
				rows[i].ID = strings.Repeat("f", 64)
				if err := save(path, rows); err != nil {
					return err
				}
				_ = os.WriteFile(path+".collided", nil, 0o600)
			}
		}
	}
	if os.Getenv("OBIT_FAKE_NERDCTL_PS_FORMAT") == "array" {
		out := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			out = append(out, map[string]any{"Id": row.ID, "Names": []string{strings.TrimPrefix(row.Name, "/")}})
		}
		return json.NewEncoder(os.Stdout).Encode(out)
	}
	enc := json.NewEncoder(os.Stdout)
	for _, row := range rows {
		if err := enc.Encode(map[string]any{"ID": row.ID, "Names": strings.TrimPrefix(row.Name, "/")}); err != nil {
			return err
		}
	}
	return nil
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
	if args[0] == "rm" && os.Getenv("OBIT_FAKE_NERDCTL_RM_REPLACE") == ref {
		if i := resolve(rows, ref); i >= 0 {
			rows = append(rows[:i], rows[i+1:]...)
		}
		if len(rows) > 0 {
			rows[0].Name = ref
		}
	}
	i := resolve(rows, ref)
	if i < 0 {
		return fmt.Errorf(`time=%q level=fatal msg="no such container: %s"`, time.Now().UTC().Format(time.RFC3339), ref)
	}
	if len(args) != 3 || args[1] != "--" {
		return fmt.Errorf("unsafe command %v", args)
	}
	return applyMutation(path, args[0], rows, i)
}

func applyMutation(path, verb string, rows []container, i int) error {
	switch verb {
	case "stop":
		if err := stop(path, rows, i); err != nil {
			return err
		}
		rows[i].State.Running = false
		rows[i].State.Status = "exited"
		if err := os.WriteFile(path+".stopped", nil, 0o600); err != nil {
			return err
		}
	case "start":
		rows[i].State.StartedAt = time.Now().UTC().Format(time.RFC3339Nano)
		rows[i].State.Running = true
		rows[i].State.Status = "running"
	case "rm":
		if rows[i].State.Running {
			return fmt.Errorf("cannot remove container %s as it is running", rows[i].ID)
		}
		rows = append(rows[:i], rows[i+1:]...)
	default:
		return fmt.Errorf("unsupported %s", verb)
	}
	return save(path, rows)
}

func stop(path string, rows []container, i int) error {
	delay := os.Getenv("OBIT_FAKE_NERDCTL_STOP_DELAY")
	if delay == "" {
		return nil
	}
	d, err := time.ParseDuration(delay)
	if err != nil {
		return err
	}
	if os.Getenv("OBIT_FAKE_NERDCTL_BACKEND_STOP") != "" {
		rows[i].PendingStop = time.Now().Add(d)
		if err := save(path, rows); err != nil {
			return err
		}
	}
	if p := os.Getenv("OBIT_FAKE_NERDCTL_ENTERED"); p != "" {
		if err := os.WriteFile(p, []byte("stop"), 0o600); err != nil {
			return err
		}
	}
	time.Sleep(d)
	return nil
}

func save(path string, rows []container) error {
	data, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o600)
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
		if os.Getenv("OBIT_FAKE_NERDCTL_MODE") == "wrong-id" {
			row.ID = strings.Repeat("b", 64)
		}
		if row.State.StartedAt == "" && os.Getenv("OBIT_FAKE_NERDCTL_EMPTY_STARTED_AT") != "1" {
			row.State.StartedAt = "0001-01-01T00:00:00Z"
		}
		if os.Getenv("OBIT_FAKE_NERDCTL_DISAPPEAR_AFTER_INSPECT") == ref {
			rows = append(rows[:i], rows[i+1:]...)
			if err := save(path, rows); err != nil {
				return err
			}
		}
		found = append(found, row)
	}
	if len(found) == 1 && os.Getenv("OBIT_FAKE_NERDCTL_INSPECT_SINGLE") == "1" {
		if err := json.NewEncoder(os.Stdout).Encode(found[0]); err != nil {
			return err
		}
	} else if err := json.NewEncoder(os.Stdout).Encode(found); err != nil {
		return err
	}
	if len(missing) > 0 {
		return fmt.Errorf(`time=%q level=fatal msg="no such container: %s"`, time.Now().UTC().Format(time.RFC3339), strings.Join(missing, ", "))
	}
	return nil
}
