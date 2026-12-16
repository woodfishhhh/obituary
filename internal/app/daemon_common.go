package app

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/woodfishhhh/obituary/internal/runkey"
	"github.com/woodfishhhh/obituary/internal/userdirs"
)

const quietPeriod = 10 * time.Minute // repeat an unchanged error at most this often

type RunRegistry = runkey.Registry

func stopPath(home string) string { return filepath.Join(home, "obitd.stop") }

// StopRequested reports whether the stop marker file exists for home.
func StopRequested(home string) bool {
	if home == "" {
		return false
	}
	_, err := os.Stat(stopPath(home))
	return err == nil
}

func clearStopRequest(home string) error {
	// The watcher can see creation before WriteFile closes its handle. The
	// writer removes the request after the resident exits, avoiding a Windows
	// sharing violation in the resident's shutdown path.
	err := os.Remove(stopPath(home))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

// daemonArgs pins what obitd must serve: the data directory and the
// configuration directory as this process resolved them, so a runner started
// from a shell with OBIT_HOME or OBIT_CONFIG_DIR set keeps using them.
func daemonArgs(home string) []string {
	args := []string{"--home", home}
	if dir, err := userdirs.Config(); err == nil {
		args = append(args, "--config-dir", dir)
	}
	return args
}

// RunOnce starts a detached `obitd --once` that does one round of work for
// home and exits. It does not wait.
func RunOnce(home string) error {
	return runDaemonFlag(home, "--once")
}

func runDaemonFlag(home, flag string) error {
	path, err := DaemonPath()
	if err != nil {
		return err
	}
	if err := spawnDetached(path, append([]string{flag}, daemonArgs(home)...)...); err != nil {
		return fmt.Errorf("start %s: %w", path, err)
	}
	return nil
}

// SpawnSelf starts this executable again, detached and without a window,
// with args; hooks use it to hand slow work to the background.
func SpawnSelf(args ...string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return spawnDetached(exe, args...)
}

func waitFor(cond func() bool, limit time.Duration, msg string) error {
	for deadline := time.Now().Add(limit); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if cond() {
			return nil
		}
	}
	return errors.New(msg)
}

// errorLog repeats an unchanged message at most once per quietPeriod.
type errorLog struct {
	logger *log.Logger
	last   map[string]string
	at     map[string]time.Time
}

func (e *errorLog) report(key string, err error) {
	msg := err.Error()
	if e.last[key] == msg && time.Since(e.at[key]) < quietPeriod {
		return
	}
	e.last[key], e.at[key] = msg, time.Now()
	e.logger.Printf("%s: %v", key, err)
}

func (e *errorLog) clear(key string) { delete(e.last, key) }
