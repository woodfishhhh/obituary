//go:build windows

package app

import (
	"context"
	"errors"
	"io"
	"log"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/winfs"
	"golang.org/x/sys/windows"
)

func TestPendingFolderDecisionHasZeroCommitsAndWakeups(t *testing.T) {
	home := t.TempDir()
	var notifications atomic.Int32
	svc := &lifecycle.Service{Store: ledger.Store{Home: home}, FS: winfs.FS{}, AfterChange: func(*lifecycle.Service) { notifications.Add(1) }}
	id := corefs.Identity{Serial: 42}
	if err := svc.Store.Update(func(st *ledger.State) error {
		st.Items = []ledger.Item{{ID: 1, Rev: 1, Identity: &id, Source: "watch", WatchID: 3, IsDir: true, Path: filepath.Join(home, "pending"), ExpiresAt: time.Now().Add(-time.Hour)}}
		st.Proposals = []ledger.Proposal{{ID: 2, Kind: ledger.ProposalWatchBurial, WatchID: 3, WatchBurial: &ledger.WatchBurialReview{ItemID: 1, ItemRev: 1, Identity: id}}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r, err := NewResident(svc, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	before := svc.Store.ModTime()
	if _, _, err := r.step(Interval); err != nil {
		t.Fatal(err)
	}
	// The first tick may label the ledger change made above, once; the idle
	// window below must not notify again.
	if n := notifications.Load(); n > 1 {
		t.Fatalf("first tick notified %d times", n)
	}
	notifications.Store(0)
	ctx, cancel := context.WithTimeout(t.Context(), 250*time.Millisecond)
	defer cancel()
	wakeups := 0
	for ctx.Err() == nil {
		if err := r.wait(ctx, time.Hour); errors.Is(err, context.DeadlineExceeded) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		wakeups++
		if _, _, err := r.step(Interval); err != nil {
			t.Fatal(err)
		}
	}
	commits := 0
	if !svc.Store.ModTime().Equal(before) {
		commits++
	}
	if commits != 0 || wakeups != 0 || notifications.Load() != 0 {
		t.Fatalf("250ms idle: commits=%d wakeups=%d AfterChange=%d", commits, wakeups, notifications.Load())
	}
	t.Logf("250ms idle: commits=%d wakeups=%d AfterChange=%d", commits, wakeups, notifications.Load())
}

// A hook that cannot take store.lock queues its write and leaves the replay to
// the resident, which must wake for it without any ledger commit.
func TestQueuedObservationWakesTheResident(t *testing.T) {
	home := t.TempDir()
	upgraded(t, home)
	svc := &lifecycle.Service{Store: ledger.Store{Home: home}, FS: winfs.FS{}}
	r, err := NewResident(svc, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if _, _, err := r.step(Interval); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "debug.log")
	if err := os.WriteFile(path, []byte("queued"), 0o600); err != nil {
		t.Fatal(err)
	}
	id, err := (winfs.FS{}).Identify(path)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	go func() { done <- r.wait(ctx, time.Hour) }()
	time.Sleep(100 * time.Millisecond) // the wait is listening
	if err := svc.Store.DeferObservations([]ledger.Observation{{Token: "queued", Session: "s1", ObservedAt: time.Now(), Path: path, Identity: &id}}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("a queued write did not wake the resident: %v", err)
	}
}

func TestIdleResidentSleepsUntilMaintenance(t *testing.T) {
	svc := &lifecycle.Service{Store: ledger.Store{Home: t.TempDir()}, FS: winfs.FS{}}
	r := resident(svc, log.New(io.Discard, "", 0))
	// The delay counts down from when the step began, so allow for the time
	// the step itself took on a busy machine.
	start := time.Now()
	delay, stop, err := r.step(Interval)
	if err != nil || stop || delay < Interval-time.Since(start)-time.Second {
		t.Fatalf("idle delay %v after %v, stop %v, err %v", delay, time.Since(start), stop, err)
	}
}

func TestResidentWakesOnLedgerReplacement(t *testing.T) {
	svc := &lifecycle.Service{Store: ledger.Store{Home: t.TempDir()}, FS: winfs.FS{}}
	r, err := NewResident(svc, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := svc.Store.Update(func(st *ledger.State) error { st.NextID = 40; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := r.wait(ctx, time.Hour); err != nil {
		t.Fatalf("missed ledger replacement: %v", err)
	}
}

func TestResidentSeparatesHomesAndCanonicalizesAliases(t *testing.T) {
	home := t.TempDir()
	r, err := NewResident(&lifecycle.Service{Store: ledger.Store{Home: home}}, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if !Running(filepath.Join(home, ".")) {
		t.Fatal("canonical alias missed instance")
	}
	other, err := NewResident(&lifecycle.Service{Store: ledger.Store{Home: t.TempDir()}}, log.New(io.Discard, "", 0))
	if err != nil || other == nil {
		t.Fatalf("other home blocked: %v", err)
	}
	other.Close()
}

func TestResidentReapsAnExpiryAddedWhileIdle(t *testing.T) {
	root := t.TempDir()
	svc := &lifecycle.Service{Store: ledger.Store{Home: filepath.Join(root, "data")}, FS: winfs.FS{}}
	r, err := NewResident(svc, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
		r.Close()
	})
	path := filepath.Join(root, "due.txt")
	if err := os.WriteFile(path, []byte("new expiry"), 0600); err != nil {
		t.Fatal(err)
	}
	// A separate service is the CLI writer; the resident must notice the commit.
	writer := &lifecycle.Service{Store: svc.Store, FS: winfs.FS{}}
	if rows, err := writer.Add([]string{path}, lifecycle.AddOptions{ExpiresAt: time.Now().Add(250 * time.Millisecond)}); err != nil || lifecycle.Failed(rows) {
		t.Fatalf("add %v %v", rows, err)
	}
	if err := waitFor(func() bool {
		state, err := svc.Store.Read()
		return err == nil && len(state.Burials) == 1 && len(state.Items) == 0
	}, 5*time.Second, "resident missed a new expiry"); err != nil {
		t.Fatal(err)
	}
}

func TestResidentAcceptsStopRequestBeforeWriterCloses(t *testing.T) {
	home := t.TempDir()
	name, err := windows.UTF16PtrFromString(stopPath(home))
	if err != nil {
		t.Fatal(err)
	}
	// A directory create event arrives before os.WriteFile closes its handle.
	writer, err := windows.CreateFile(name, windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, nil, windows.CREATE_NEW, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(writer)
	r := resident(&lifecycle.Service{Store: ledger.Store{Home: home}}, log.New(io.Discard, "", 0))
	if _, stop, err := r.step(Interval); !stop || err != nil {
		t.Fatalf("stop request rejected while writer closes: stop=%v err=%v", stop, err)
	}
}

// runResident runs r until the test ends and counts its steps.
func runResident(t *testing.T, r *Resident) *atomic.Int32 {
	t.Helper()
	var steps atomic.Int32
	r.Changed = func() { steps.Add(1) }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- r.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
		r.Close()
	})
	if err := waitFor(func() bool { return steps.Load() == 1 }, 5*time.Second, "no first step"); err != nil {
		t.Fatal(err)
	}
	return &steps
}

// An idle resident wakes for nothing: not for the commits of its own tick,
// and not for the other files Obituary writes in the data directory.
func TestIdleResidentHasZeroWakeups(t *testing.T) {
	if testing.Short() {
		t.Skip("waits out several settle windows")
	}
	root := t.TempDir()
	svc := &lifecycle.Service{Store: ledger.Store{Home: filepath.Join(root, "data")}, FS: winfs.FS{}}
	due := filepath.Join(root, "due.txt")
	if err := os.WriteFile(due, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if rows, err := svc.Add([]string{due}, lifecycle.AddOptions{ExpiresAt: time.Now().Add(50 * time.Millisecond)}); err != nil || lifecycle.Failed(rows) {
		t.Fatalf("add %v %v", rows, err)
	}
	time.Sleep(100 * time.Millisecond)
	r, err := NewResident(svc, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	steps := runResident(t, r) // its first tick buries due.txt: its own commits
	if st, err := svc.Store.Read(); err != nil || len(st.Burials) != 1 {
		t.Fatalf("first tick did not bury: %v %+v", err, st)
	}
	for _, name := range []string{"hook.log", "audit.jsonl", "notification-state.json"} {
		if err := os.WriteFile(filepath.Join(svc.Store.Home, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(2 * settleMax)
	if n := steps.Load(); n != 1 {
		t.Fatalf("idle resident stepped %d times", n)
	}
}

func TestExternalExplorerJSONWakesResidentOnce(t *testing.T) {
	if testing.Short() {
		t.Skip("waits out settle windows")
	}
	home := t.TempDir()
	svc := &lifecycle.Service{Store: ledger.Store{Home: home}, FS: winfs.FS{}}
	r, err := NewResident(svc, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	steps := runResident(t, r)
	// External GUI process updates explorer.json (e.g., DismissPermissionConflict).
	if err := os.WriteFile(filepath.Join(home, "explorer.json"), []byte(`{"d1":{"path":"C:\\locked","permissionError":"denied","failureCount":1}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := waitFor(func() bool { return steps.Load() >= 2 }, 5*time.Second, "explorer.json update did not wake resident"); err != nil {
		t.Fatal(err)
	}
	// Once read, the resident must return to idle with zero further wakeups.
	settled := steps.Load()
	time.Sleep(2 * settleMax)
	if got := steps.Load(); got != settled {
		t.Fatalf("idle resident kept waking after explorer.json read: %d -> %d", settled, got)
	}
}

// A burst of ledger commits, as from an agent writing many files, costs a
// step or two, not one per commit.
func TestResidentCoalescesACommitBurst(t *testing.T) {
	if testing.Short() {
		t.Skip("writes a thousand ledger commits")
	}
	// A busy machine can stall one commit; widen the windows so the count
	// depends on coalescing, not on scheduling.
	quiet, latest := settleQuiet, settleMax
	settleQuiet, settleMax = 2*time.Second, time.Minute
	t.Cleanup(func() { settleQuiet, settleMax = quiet, latest })
	svc := &lifecycle.Service{Store: ledger.Store{Home: t.TempDir()}, FS: winfs.FS{}}
	r, err := NewResident(svc, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	steps := runResident(t, r)
	writer := ledger.Store{Home: svc.Store.Home} // another process's commits
	for i := range 1000 {
		if err := writer.Update(func(st *ledger.State) error { st.NextID = int64(100 + i); return nil }); err != nil {
			t.Fatal(err)
		}
	}
	if err := waitFor(func() bool { return steps.Load() > 1 }, 5*time.Second, "burst never woke the resident"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * settleQuiet)
	if n := steps.Load(); n > 3 {
		t.Fatalf("1000 commits cost %d steps", n)
	}
	t.Logf("1000 commits: %d steps", steps.Load())
	if r.hot == nil || r.hot.NextID != 1099 {
		t.Fatal("the last step did not read the final ledger")
	}
}

// Windows drops events when a burst overflows its buffer; the resident steps
// instead of exiting.
func TestResidentSurvivesLostEvents(t *testing.T) {
	r, err := NewResident(&lifecycle.Service{Store: ledger.Store{Home: t.TempDir()}, FS: winfs.FS{}}, log.New(io.Discard, "", 0))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	go func() { r.watcher.Errors <- fsnotify.ErrEventOverflow }()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := r.wait(ctx, time.Hour); err != nil {
		t.Fatalf("lost events ended the wait: %v", err)
	}
}

// A step decodes the graveyard snapshot only when the hot ledger names a new
// one, and then sees the new graves and their purge times at once.
func TestResidentRereadsTheGraveyardOnlyWhenItChanges(t *testing.T) {
	root := t.TempDir()
	svc := &lifecycle.Service{Store: ledger.Store{Home: filepath.Join(root, "data")}, FS: winfs.FS{}}
	bury := func(name string) {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if rows, err := svc.Add([]string{path}, lifecycle.AddOptions{ExpiresAt: time.Now().Add(50 * time.Millisecond)}); err != nil || lifecycle.Failed(rows) {
			t.Fatalf("add %v %v", rows, err)
		}
		time.Sleep(100 * time.Millisecond)
		if _, _, err := svc.Tick(); err != nil {
			t.Fatal(err)
		}
	}
	bury("first.txt")
	r := resident(svc, log.New(io.Discard, "", 0))
	if _, _, err := r.step(Interval); err != nil {
		t.Fatal(err)
	}
	first := r.graves
	if first == nil || first.count != 1 || !first.has {
		t.Fatalf("first step missed the grave: %+v", first)
	}
	if err := svc.Store.Update(func(st *ledger.State) error { st.NextID += 10; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, _, err := r.step(Interval); err != nil {
		t.Fatal(err)
	}
	if r.graves != first {
		t.Fatal("a commit that left the graveyard alone decoded it again")
	}
	bury("second.txt")
	if _, _, err := r.step(Interval); err != nil {
		t.Fatal(err)
	}
	st, err := svc.Store.Read()
	if err != nil {
		t.Fatal(err)
	}
	want, _ := st.NextDue()
	if got, has := r.nextDue(*r.hot); r.graves == first || r.graves.count != 2 || !has || !got.Equal(want) {
		t.Fatalf("new grave missed: %+v next %v, want %v", r.graves, got, want)
	}
}

func TestPendingQuotaDecisionDoesNotMaskNextDueOrSpin(t *testing.T) {
	home := t.TempDir()
	cfgDir := t.TempDir()
	t.Setenv("OBIT_CONFIG_DIR", cfgDir)
	if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte("[graveyard]\nmax_size = \"5000\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := &lifecycle.Service{Store: ledger.Store{Home: home}, FS: winfs.FS{}, GraveyardMaxBytes: 5000}
	idA := corefs.Identity{Serial: 7, FileID: "1"}
	idB := corefs.Identity{Serial: 7, FileID: "2"}
	dueB := time.Now().Add(time.Minute)
	if err := svc.Store.Update(func(st *ledger.State) error {
		st.Items = []ledger.Item{
			{ID: 1, Rev: 1, Identity: &idA, Path: filepath.Join(home, "huge.bin"), ExpiresAt: time.Now().Add(-time.Hour)},
			{ID: 2, Rev: 1, Identity: &idB, Path: filepath.Join(home, "later.bin"), ExpiresAt: dueB},
		}
		st.Proposals = []ledger.Proposal{{
			ID: 3, Kind: ledger.ProposalGraveyardQuota,
			QuotaReview: &ledger.QuotaBurialReview{ItemID: 1, ItemRev: 1, Identity: idA, ItemBytes: 8000, MaxBytes: 5000},
		}}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r := resident(svc, log.New(io.Discard, "", 0))
	st, ok := r.readState()
	if !ok {
		t.Fatal("readState failed")
	}
	next, has := r.nextDue(st)
	if !has || next.Sub(dueB).Abs() > time.Second {
		t.Fatalf("resident nextDue = (%v, %v), want ~%v (pending quota item must not mask item B)", next, has, dueB)
	}
}
