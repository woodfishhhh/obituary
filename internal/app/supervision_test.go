package app

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSupervisionCrashWindow(t *testing.T) {
	home, now := t.TempDir(), time.Unix(1700000000, 0)
	failure := errors.New("startup failed")
	attempt := func(at time.Time, run func() error) error {
		return managedAttempt(home, func() time.Time { return at }, run)
	}
	for i := range 3 {
		if err := attempt(now.Add(time.Duration(i)*time.Minute), func() error { return failure }); !errors.Is(err, failure) {
			t.Fatal(err)
		}
	}
	if err := attempt(now.Add(3*time.Minute), func() error { t.Fatal("fourth tray entered"); return nil }); err != nil {
		t.Fatal(err)
	}
	state, err := readSupervision(home)
	if err != nil || !state.Abandoned || len(state.Failures) != 3 {
		t.Fatal(state, err)
	}
	ran := false
	if err := attempt(now.Add(15*time.Minute), func() error { ran = true; return nil }); err != nil || !ran {
		t.Fatal(ran, err)
	}
}

func TestMissingTrayDoesNotConsumeCrashBudget(t *testing.T) {
	home := t.TempDir()
	missing := filepath.Join(home, "missing-obitd")
	err := managedAttempt(home, time.Now, func() error { return runTrayProcess(exec.Command(missing)) })
	if err == nil {
		t.Fatal("missing executable reported success")
	}
	s, e := readSupervision(home)
	if e != nil || len(s.Failures) != 0 || s.Open || !s.LaunchFailed || s.LastExitCode != nil || s.LastAttempt.IsZero() || s.Reason == "" {
		t.Fatalf("missing executable counted as a crash or lost its diagnostic: %+v %v", s, e)
	}
}

func TestThirdCrashInsideAndOutsideWindow(t *testing.T) {
	for _, tc := range []struct {
		name      string
		offset    time.Duration
		abandoned bool
	}{
		{"inside", -time.Nanosecond, true}, {"boundary", 0, false}, {"outside", time.Nanosecond, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			home, base := t.TempDir(), time.Unix(1700000000, 0)
			failure := errors.New("tray exited unexpectedly")
			for _, delay := range []time.Duration{0, time.Minute, 15*time.Minute + tc.offset} {
				if err := managedAttempt(home, func() time.Time { return base.Add(delay) }, func() error { return failure }); !errors.Is(err, failure) {
					t.Fatal(err)
				}
			}
			s, err := readSupervision(home)
			if err != nil || s.Abandoned != tc.abandoned {
				t.Fatalf("third exit: %+v %v", s, err)
			}
		})
	}
}

func TestSupervisionCountsUnclosedReceiptOnce(t *testing.T) {
	home := t.TempDir()
	func() {
		defer func() { _ = recover() }()
		_ = managedAttempt(home, time.Now, func() error { panic("killed") })
	}()
	for range 4 {
		if err := managedAttempt(home, time.Now, func() error {
			return managedAttempt(home, time.Now, func() error { t.Fatal("concurrent tray"); return nil })
		}); err != nil {
			t.Fatal(err)
		}
	}
	s, err := readSupervision(home)
	if err != nil || s.Open || s.Abandoned || len(s.Failures) != 1 {
		t.Fatal(s, err)
	}
}

func TestSupervisionClearsStaleReasonOnRestart(t *testing.T) {
	for _, tc := range []struct {
		reason      string
		wantProblem string
	}{
		{"stopped normally", "resident daemon was intentionally stopped"},
		{"stopped intentionally", "resident daemon was intentionally stopped"},
		{"paused", "resident supervision is paused"},
	} {
		t.Run(tc.reason, func(t *testing.T) {
			home := t.TempDir()
			if tc.reason == "stopped normally" {
				if err := ManagedTray(home, func() error { return nil }); err != nil {
					t.Fatal(err)
				}
			} else if err := recordSupervisionReason(home, tc.reason); err != nil {
				t.Fatal(err)
			}
			stopped, err := readSupervision(home)
			if err != nil || stopped.Open || stopped.Reason != tc.reason {
				t.Fatalf("stopped state: %+v %v", stopped, err)
			}
			if problem, err := SupervisorProblem(home); err != nil || (tc.reason == "stopped normally" && !strings.Contains(problem, tc.wantProblem)) {
				t.Fatalf("stopped problem: %q %v", problem, err)
			}

			checked := false
			err = managedAttempt(home, time.Now, func() error {
				active, readErr := readSupervision(home)
				if readErr != nil {
					return readErr
				}
				if !active.Open || active.Reason != "" {
					t.Fatalf("stale reason persisted into active attempt: %+v", active)
				}
				// Concurrent trailing reason write while attempt lock is held must not overwrite active state.
				if err := recordSupervisionReason(home, tc.reason); err != nil {
					t.Fatalf("concurrent reason write failed: %v", err)
				}
				afterRace, readErr := readSupervision(home)
				if readErr != nil {
					return readErr
				}
				if !afterRace.Open || afterRace.Reason != "" {
					t.Fatalf("concurrent reason write clobbered active state: %+v", afterRace)
				}
				checked = true
				return nil
			})
			if err != nil || !checked {
				t.Fatalf("restart attempt: checked=%v err=%v", checked, err)
			}
		})
	}
}
