//go:build windows || darwin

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
	"time"

	"github.com/woodfishhhh/obituary/internal/update"
	"github.com/woodfishhhh/obituary/internal/userdirs"
)

const (
	updateOrigin       = "OBIT_UPDATE_ORIGIN"
	updateReadyTimeout = 10 * time.Second
	updateExitTimeout  = 30 * time.Second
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
	worker, err := copyUpdater(home, updaterSourceCLI(exe))
	if err != nil {
		return update.ApplyResult{}, err
	}
	args := []string{"update", "--apply", "--wait-pid", strconv.Itoa(os.Getpid())}
	if relaunch {
		args = append(args, "--relaunch-gui")
	}
	cmd := exec.Command(worker, args...)
	cmd.Dir = home
	cmd.Env = append(os.Environ(), updateOrigin+"="+exe, "OBIT_HOME="+home, "OBIT_CONFIG_DIR="+config)
	prepareUpdaterCmd(cmd)
	return launchUpdater(ctx, cmd, (*exec.Cmd).Start)
}

func copyUpdater(home, exe string) (string, error) {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return "", err
	}
	source, err := os.Open(exe)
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
	path := filepath.Join(dir, updaterCopyName)
	w, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o700)
	if err != nil {
		return "", err
	}
	_, err = io.Copy(w, source)
	return path, errors.Join(err, w.Close())
}

func launchUpdater(ctx context.Context, cmd *exec.Cmd, start func(*exec.Cmd) error) (update.ApplyResult, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return update.ApplyResult{}, err
	}
	defer r.Close()
	cmd.Stdout, cmd.Stderr = w, w
	err = start(cmd)
	w.Close()
	if err != nil {
		return update.ApplyResult{}, err
	}
	defer cmd.Process.Release()
	ctx, cancel := context.WithTimeout(ctx, updateReadyTimeout)
	defer cancel()
	result, err := readUpdaterReady(ctx, r)
	if err != nil {
		if ctx.Err() != nil {
			_ = cmd.Process.Kill()
		}
		return update.ApplyResult{}, fmt.Errorf("start update helper: %w", err)
	}
	return result, nil
}

func readUpdaterReady(ctx context.Context, r io.Reader) (update.ApplyResult, error) {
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

func runUpdater(ctx context.Context, home, exe, current string, pid int, relaunch bool, out io.Writer) (err error) {
	var acknowledged bool
	defer func() {
		if err != nil && !acknowledged {
			_ = json.NewEncoder(out).Encode(struct{ Error string }{err.Error()})
		}
	}()
	if err := os.Unsetenv(updateOrigin); err != nil {
		return err
	}
	target, err := update.Target(home, exe, current)
	if err != nil {
		return err
	}
	wait, closeHandle, err := updaterWait(pid)
	if err != nil {
		return err
	}
	defer closeHandle()
	hooks := updateHooks(home, exe, relaunch, pid)
	hooks.Wait = wait
	hooks.Ready = func(result update.ApplyResult) error {
		err := json.NewEncoder(out).Encode(result)
		acknowledged = err == nil
		return err
	}
	_, err = update.Apply(ctx, home, exe, current, target, hooks)
	return err
}
