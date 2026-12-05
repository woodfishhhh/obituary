//go:build windows

package app

import (
	"io"
	"log"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/winfs"
	"golang.org/x/sys/windows"
)

func TestSupervisorProblemClearsAfterSupervisedRestart(t *testing.T) {
	home := t.TempDir()
	// 1. Simulate a clean stop (e.g. obit daemon stop during installer upgrade).
	if err := ManagedTray(home, func() error { return nil }); err != nil {
		t.Fatal(err)
	}
	problem, err := SupervisorProblem(home)
	if err != nil || !strings.Contains(problem, "resident daemon was intentionally stopped") {
		t.Fatalf("stopped supervisor problem: %q %v", problem, err)
	}

	// 2. Simulate the supervisor restarting and entering an active managedAttempt.
	stop, owner, err := supervisorEvent(home, supervisorSuffix)
	if err != nil || !owner {
		t.Fatalf("create supervisor event: owner=%v err=%v", owner, err)
	}
	defer windows.CloseHandle(stop)

	started := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- superviseLoop(home, stop, func() error {
			close(started)
			<-release
			return nil
		})
	}()

	<-started
	state, err := readSupervision(home)
	if err != nil || !state.Open || state.Reason != "" {
		close(release)
		<-done
		t.Fatalf("restarted active state: %+v %v", state, err)
	}
	if problem, err := SupervisorProblem(home); err != nil || problem != "" {
		close(release)
		<-done
		t.Fatalf("active supervisor reported stale problem: %q %v", problem, err)
	}

	// 3. Stop cleanly again and confirm intentional-stop diagnosis is preserved.
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	problem, err = SupervisorProblem(home)
	if err != nil || !strings.Contains(problem, "resident daemon was intentionally stopped") {
		t.Fatalf("re-stopped supervisor problem: %q %v", problem, err)
	}
}

func TestDirectResidentStartClearsStaleStoppedReasonOnly(t *testing.T) {
	t.Run("clears stopped normally", func(t *testing.T) {
		home := t.TempDir()
		if err := recordSupervisionReason(home, "stopped normally"); err != nil {
			t.Fatal(err)
		}
		if problem, err := SupervisorProblem(home); err != nil || !strings.Contains(problem, "intentionally stopped") {
			t.Fatalf("expected stopped warning before restart: %q %v", problem, err)
		}
		r, err := NewResident(&lifecycle.Service{Store: ledger.Store{Home: home}, FS: winfs.FS{}}, log.New(io.Discard, "", 0))
		if err != nil || r == nil {
			t.Fatalf("NewResident: %v", err)
		}
		defer r.Close()
		if problem, err := SupervisorProblem(home); err != nil || problem != "" {
			t.Fatalf("stale stop reason survived direct resident start: %q %v", problem, err)
		}
	})

	t.Run("preserves abandoned crash budget", func(t *testing.T) {
		home := t.TempDir()
		now := time.Now()
		s := supervision{
			Abandoned: true,
			Failures:  []time.Time{now, now, now},
			Reason:    "exit status 1",
		}
		if err := s.save(home); err != nil {
			t.Fatal(err)
		}
		r, err := NewResident(&lifecycle.Service{Store: ledger.Store{Home: home}, FS: winfs.FS{}}, log.New(io.Discard, "", 0))
		if err != nil || r == nil {
			t.Fatalf("NewResident: %v", err)
		}
		defer r.Close()
		if problem, err := SupervisorProblem(home); err != nil || !strings.Contains(problem, "gave up after 3 failures") {
			t.Fatalf("direct resident hid abandoned supervision: %q %v", problem, err)
		}
	})
}
