//go:build darwin

package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/woodfishhhh/obituary/internal/update"
	"github.com/woodfishhhh/obituary/internal/userdirs"
)

const (
	darwinUpdateOrigin       = "OBIT_UPDATE_ORIGIN"
	darwinUpdateReadyTimeout = 10 * time.Second
	darwinUpdateExitTimeout  = 30 * time.Second
)

func StartUpdater(ctx context.Context, exe, current string, relaunch bool) (update.ApplyResult, error) {
	home, err := userdirs.Data()
	if err != nil {
		return update.ApplyResult{}, err
	}
	if _, err := update.Target(home, exe, current); err != nil {
		return update.ApplyResult{}, err
	}
	config, err := userdirs.Config()
	if err != nil {
		return update.ApplyResult{}, err
	}
	worker, err := copyDarwinUpdater(home, darwinUpdaterCLI(exe))
	if err != nil {
		return update.ApplyResult{}, err
	}
	args := []string{"update", "--apply", "--wait-pid", strconv.Itoa(os.Getpid())}
	if relaunch {
		args = append(args, "--relaunch-gui")
	}
	cmd := exec.Command(worker, args...)
	cmd.Dir = home
	cmd.Env = append(os.Environ(), darwinUpdateOrigin+"="+exe, "OBIT_HOME="+home, "OBIT_CONFIG_DIR="+config)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	return launchDarwinUpdater(ctx, cmd)
}

func copyDarwinUpdater(home, cli string) (string, error) {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return "", err
	}
	source, err := os.Open(cli)
	if err != nil {
		return "", err
	}
	defer source.Close()
	service, err := Open()
	if err != nil {
		return "", err
	}
	dir, _, err := Engine(service).MkTemp(2*time.Hour, "obit-update", home, "")
	if err != nil {
		return "", fmt.Errorf("prepare updater copy: %w", err)
	}
	path := filepath.Join(dir, "obit")
	w, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(w, source)
	return path, errors.Join(err, w.Close())
}

func launchDarwinUpdater(ctx context.Context, cmd *exec.Cmd) (update.ApplyResult, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return update.ApplyResult{}, err
	}
	defer r.Close()
	cmd.Stdout, cmd.Stderr = w, w
	err = cmd.Start()
	w.Close()
	if err != nil {
		return update.ApplyResult{}, err
	}
	defer cmd.Process.Release()
	ctx, cancel := context.WithTimeout(ctx, darwinUpdateReadyTimeout)
	defer cancel()
	result, err := readDarwinUpdaterReady(ctx, r)
	if err != nil {
		if ctx.Err() != nil {
			_ = cmd.Process.Kill()
		}
		return update.ApplyResult{}, fmt.Errorf("start update helper: %w", err)
	}
	return result, nil
}

func readDarwinUpdaterReady(ctx context.Context, r io.Reader) (update.ApplyResult, error) {
	type reply struct {
		result update.ApplyResult
		err    error
	}
	ready := make(chan reply, 1)
	go func() {
		var message struct {
			update.ApplyResult
			Error string
		}
		err := json.NewDecoder(io.LimitReader(r, 8192)).Decode(&message)
		if err == nil && message.Error != "" {
			err = errors.New(message.Error)
		}
		if err == nil && (message.TargetVersion == "" || message.LogPath == "") {
			err = errors.New("missing update handoff receipt")
		}
		ready <- reply{message.ApplyResult, err}
	}()
	select {
	case msg := <-ready:
		return msg.result, msg.err
	case <-ctx.Done():
		return update.ApplyResult{}, ctx.Err()
	}
}

func ApplyUpdate(ctx context.Context, home, exe, current string, waitPID int, relaunch bool, out io.Writer) error {
	if origin := os.Getenv(darwinUpdateOrigin); origin != "" && waitPID > 0 {
		return runDarwinUpdater(ctx, home, origin, current, waitPID, relaunch, out)
	}
	if waitPID > 0 {
		if err := waitDarwinProcess(waitPID); err != nil {
			return err
		}
	}
	if relaunch {
		result, err := StartUpdater(ctx, exe, current, true)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "Update to %s scheduled; progress log: %s\n", result.TargetVersion, result.LogPath)
		return err
	}
	target, err := update.Target(home, exe, current)
	if err != nil {
		return err
	}
	result, err := update.Apply(ctx, home, exe, current, target, darwinUpdateHooks(home, exe, false, 0))
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "Updated to %s; log: %s\n", result.Version, result.LogPath)
	return err
}

func runDarwinUpdater(ctx context.Context, home, exe, current string, pid int, relaunch bool, out io.Writer) (err error) {
	var acknowledged bool
	defer func() {
		if err != nil && !acknowledged {
			_ = json.NewEncoder(out).Encode(struct{ Error string }{err.Error()})
		}
	}()
	if err := os.Unsetenv(darwinUpdateOrigin); err != nil {
		return err
	}
	target, err := update.Target(home, exe, current)
	if err != nil {
		return err
	}
	hooks := darwinUpdateHooks(home, exe, relaunch, pid)
	hooks.Wait = func() error { return waitDarwinProcess(pid) }
	hooks.Ready = func(result update.ApplyResult) error {
		err := json.NewEncoder(out).Encode(result)
		acknowledged = err == nil
		return err
	}
	_, err = update.Apply(ctx, home, exe, current, target, hooks)
	return err
}

func darwinUpdateHooks(home, original string, relaunch bool, pid int) update.ApplyHooks {
	var restart bool
	hooks := update.ApplyHooks{
		Retire: retireUpdateFiles,
		Stop: func() error {
			if !Running(home) {
				return nil
			}
			if err := Stop(home); err != nil {
				return err
			}
			restart = true
			return nil
		},
		Restart: func(exe string) error {
			daemon := resolveUpdatedDarwinDaemon(exe, original)
			migErr := errors.Join(
				migrateAutostartIfOwned(home, daemon),
				migrateScheduleIfOwned(home, daemon),
			)
			if !restart {
				return migErr
			}
			restart = false
			return errors.Join(migErr, startAt(home, daemon))
		},
	}
	if relaunch {
		hooks.Relaunch = func(exe string) error {
			if pid > 0 && darwinProcessAlive(pid) {
				return nil
			}
			return relaunchDarwinGUI(exe, original)
		}
	}
	return hooks
}

func resolveUpdatedDarwinDaemon(preferred, original string) string {
	path := darwinBundleDaemon(preferred)
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	fallback := darwinBundleDaemon(original)
	if real, err := filepath.EvalSymlinks(fallback); err == nil {
		return real
	}
	return fallback
}

func relaunchDarwinGUI(preferred, original string) error {
	if bundle := darwinBundleRoot(preferred); bundle != "" {
		cmd := exec.Command("/usr/bin/open", "-n", bundle)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("relaunch app bundle: %w", err)
		}
		return cmd.Process.Release()
	}
	if bundle := darwinBundleRoot(original); bundle != "" {
		cmd := exec.Command("/usr/bin/open", "-n", bundle)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("relaunch app bundle: %w", err)
		}
		return cmd.Process.Release()
	}
	return nil
}

func darwinProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	err := syscall.Kill(pid, 0)
	return err == nil || errors.Is(err, syscall.EPERM)
}

func waitDarwinProcess(pid int) error {
	if pid <= 0 || pid == os.Getpid() {
		return fmt.Errorf("invalid update wait PID %d", pid)
	}
	deadline := time.Now().Add(darwinUpdateExitTimeout)
	for time.Now().Before(deadline) {
		if !darwinProcessAlive(pid) {
			return nil
		}
		time.Sleep(100 * time.Millisecond)
	}
	return fmt.Errorf("process %d did not exit within %s", pid, darwinUpdateExitTimeout)
}
