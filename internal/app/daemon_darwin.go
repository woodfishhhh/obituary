//go:build darwin && desktop

package app

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/userdirs"
)

func DesktopSession() bool {
	return os.Getenv("SSH_CONNECTION") == "" && userTrayLaunchctl("print", trayLaunchdDomain()) == nil
}

func ResidentEnabled(home string) bool {
	config, err := userdirs.Config()
	if err != nil {
		return false
	}
	daemon, err := DaemonPath()
	if err != nil {
		return false
	}
	dir, err := userdirs.LaunchAgents()
	if err != nil {
		return false
	}
	data, err := readTrayLaunchd(filepath.Join(dir, trayTaskName+".plist"))
	if err != nil {
		return false
	}
	want, err := trayLaunchdContent(daemon, home, config)
	return err == nil && string(want) == data
}

func Start(home string) error {
	if Running(home) {
		return nil
	}
	path, err := DaemonPath()
	if err != nil {
		return err
	}
	return startAt(home, path)
}

var (
	darwinManagedStartTimeout = 5 * time.Second
	darwinDirectStartTimeout  = 5 * time.Second
	darwinRunningCheck        = Running
	darwinLaunchDirectTray    = launchDirectTrayDarwin
)

func startAt(home, path string) error {
	if darwinRunningCheck(home) {
		return nil
	}
	if target := managedAutostartFor(home); target != "" {
		if err := startManagedTrayDarwin(home, target); err == nil {
			return nil
		} else {
			logSupervisionFailure(home, fmt.Errorf("launchd tray start failed; falling back to direct tray launch: %w", err))
		}
	}
	return startDirectTrayDarwin(home, path)
}

func managedAutostartFor(home string) string {
	target := Autostart()
	if target == "" {
		return ""
	}
	cfg, err := userdirs.Config()
	if err != nil {
		return ""
	}
	data, err := readTrayLaunchd(target)
	if err != nil || !trayLaunchdOwnedFor(data, home, cfg) {
		return ""
	}
	return target
}

func startManagedTrayDarwin(home, target string) error {
	if err := userTrayLaunchctl("print", trayLaunchdService()); err != nil {
		var status *exec.ExitError
		if !errors.As(err, &status) || status.ExitCode() != 113 {
			return err
		}
		if err := userTrayLaunchctl("bootstrap", trayLaunchdDomain(), target); err != nil {
			return err
		}
	} else if err := userTrayLaunchctl("kickstart", trayLaunchdService()); err != nil {
		return err
	}
	return waitFor(func() bool { return darwinRunningCheck(home) }, darwinManagedStartTimeout, "managed tray did not start")
}

func startDirectTrayDarwin(home, path string) error {
	if err := darwinLaunchDirectTray(home, path); err != nil {
		return err
	}
	return waitFor(func() bool { return darwinRunningCheck(home) }, darwinDirectStartTimeout, "daemon did not start")
}

func launchDirectTrayDarwin(home, path string) error {
	cmd := exec.Command(path, append([]string{"--tray"}, daemonArgs(home)...)...)
	detach(cmd)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("start %s: %w", path, err)
	}
	return cmd.Process.Release()
}

func cancelPendingRestart(home string) error {
	if Running(home) {
		return nil
	}
	dir, err := userdirs.LaunchAgents()
	if err != nil {
		return err
	}
	before, err := readTrayLaunchd(filepath.Join(dir, trayTaskName+".plist"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	config, err := userdirs.Config()
	if err != nil {
		return err
	}
	if !trayLaunchdOwnedFor(before, home, config) {
		return errors.New("preserving tray agent bound to another installation")
	}
	return unloadTrayLaunchd()
}

func DaemonPath() (string, error) {
	path, err := daemonPathUnix()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

type AutostartPlan struct {
	Name, Before, After string
	path                string
	content             string
	enabled             bool
}

func (p *AutostartPlan) Pending() bool { return p.Before != p.After }

func (p *AutostartPlan) Apply() error {
	current, err := readTrayLaunchd(p.path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if current != p.Before {
		return fmt.Errorf("launchd tray agent changed since planning")
	}
	if !p.Pending() {
		return nil
	}
	if p.enabled {
		if err := os.MkdirAll(filepath.Dir(p.path), 0o700); err != nil {
			return err
		}
	}
	if err := unloadTrayLaunchd(); err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(p.path))
	if err != nil {
		return err
	}
	defer root.Close()
	if current, err = readTrayLaunchdRoot(root); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	} else if current != p.Before {
		return fmt.Errorf("launchd tray agent changed while unloading")
	}
	if !p.enabled {
		if err := root.Remove(filepath.Base(p.path)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return syncTrayLaunchdDirectory(root)
	}
	if err := writeTrayLaunchd(root, []byte(p.After)); err != nil {
		return err
	}
	if err := userTrayLaunchctl("enable", trayLaunchdService()); err != nil {
		return err
	}
	return userTrayLaunchctl("bootstrap", trayLaunchdDomain(), p.path)
}

func PlanAutostart(_ RunRegistry, daemon, home, config string, enabled bool) (*AutostartPlan, error) {
	dir, err := userdirs.LaunchAgents()
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, trayTaskName+".plist")
	before, err := readTrayLaunchd(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	content, err := trayLaunchdContent(daemon, home, config)
	if err != nil {
		return nil, err
	}
	after := ""
	if enabled {
		after = string(content)
	}
	if before != "" && !trayLaunchdOwnedFor(before, home, config) {
		return nil, fmt.Errorf("autostart entry is not managed by FileTomb: %s", path)
	}
	return &AutostartPlan{Name: path, Before: before, After: after, path: path, content: string(content), enabled: enabled}, nil
}

func migrateAutostartIfOwned(home, daemon string) error {
	config, err := userdirs.Config()
	if err != nil {
		return err
	}
	dir, err := userdirs.LaunchAgents()
	if err != nil {
		return err
	}
	before, err := readTrayLaunchd(filepath.Join(dir, trayTaskName+".plist"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil || !trayLaunchdOwnedFor(before, home, config) {
		return nil
	}
	plan, err := PlanAutostart(nil, daemon, home, config, true)
	if err != nil || !plan.Pending() {
		return err
	}
	return plan.Apply()
}

func readTrayLaunchd(path string) (string, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("preserving non-regular tray job: %s", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	if err := verifyTrayLaunchd(data); err != nil {
		return "", err
	}
	return string(data), nil
}

func readTrayLaunchdRoot(root *os.Root) (string, error) {
	data, err := root.ReadFile(trayTaskName + ".plist")
	if err != nil {
		return "", err
	}
	if err := verifyTrayLaunchd(data); err != nil {
		return "", err
	}
	return string(data), nil
}

func trayLaunchdDomain() string  { return "gui/" + strconv.Itoa(os.Getuid()) }
func trayLaunchdService() string { return trayLaunchdDomain() + "/" + trayTaskName }

var trayLaunchctlExecutable = "launchctl"

func userTrayLaunchctl(args ...string) error {
	out, err := exec.Command(trayLaunchctlExecutable, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("launchctl %s: %s: %w", strings.Join(args, " "), strings.TrimSpace(string(out)), err)
	}
	return nil
}

func unloadTrayLaunchd() error {
	err := userTrayLaunchctl("print", trayLaunchdService())
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 113 {
		return nil
	}
	if err != nil {
		return err
	}
	return userTrayLaunchctl("bootout", trayLaunchdService())
}

func writeTrayLaunchd(root *os.Root, data []byte) error {
	name := trayTaskName + ".plist"
	tmp := name + ".tmp"
	f, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer root.Remove(tmp)
	_, writeErr := f.Write(data)
	if err := errors.Join(writeErr, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := root.Rename(tmp, name); err != nil {
		return err
	}
	return syncTrayLaunchdDirectory(root)
}

func syncTrayLaunchdDirectory(root *os.Root) error {
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	return errors.Join(dir.Sync(), dir.Close())
}

func SetAutostart(home string, enabled bool) error {
	daemon, err := DaemonPath()
	if err != nil {
		return err
	}
	config, err := userdirs.Config()
	if err != nil {
		return err
	}
	plan, err := PlanAutostart(nil, daemon, home, config, enabled)
	if err != nil {
		return err
	}
	return plan.Apply()
}

func Autostart() string {
	dir, err := userdirs.LaunchAgents()
	if err != nil {
		return ""
	}
	path := filepath.Join(dir, trayTaskName+".plist")
	if _, err := readTrayLaunchd(path); err != nil {
		return ""
	}
	return path
}
