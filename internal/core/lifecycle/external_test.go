package lifecycle_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/podman"
)

type podmanStub struct {
	row             podman.Container
	extraIDs        []string
	calls           []string
	changed         bool
	missing         bool
	stopErr         error
	startErr        error
	removeErr       error
	collateralAfter bool
	beforeAction    func(string)
	afterStop       func()
}

func (p *podmanStub) Inspect(context.Context, string) (podman.Container, error) {
	if p.beforeAction != nil {
		p.beforeAction("inspect")
	}
	if p.missing {
		return podman.Container{}, podman.ErrNotFound
	}
	return p.row, nil
}

func (p *podmanStub) List(context.Context) ([]podman.Container, error) {
	if p.missing {
		return nil, nil
	}
	return []podman.Container{p.row}, nil
}

func (p *podmanStub) ListIDs(context.Context) ([]string, error) {
	if p.beforeAction != nil {
		p.beforeAction("ps")
	}
	ids := append([]string(nil), p.extraIDs...)
	if !p.missing {
		ids = append(ids, p.row.ID)
	}
	return ids, nil
}

func (p *podmanStub) Stop(_ context.Context, id podman.Identity, beforeSend func(podman.Container) error) error {
	if p.beforeAction != nil {
		p.beforeAction("stop")
	}
	if !id.Same(p.row.Identity) || p.changed {
		return podman.ErrIdentity
	}
	if beforeSend != nil {
		if err := beforeSend(p.row); err != nil {
			return errors.Join(podman.ErrNotSent, err)
		}
	}
	if p.stopErr != nil {
		return p.stopErr
	}
	p.calls = append(p.calls, "stop")
	p.row.Running = false
	if p.afterStop != nil {
		p.afterStop()
	}
	return nil
}

func (p *podmanStub) Start(_ context.Context, id podman.Identity) error {
	if p.beforeAction != nil {
		p.beforeAction("start")
	}
	if !id.Same(p.row.Identity) || p.changed {
		return podman.ErrIdentity
	}
	if p.startErr != nil {
		return p.startErr
	}
	p.calls = append(p.calls, "start")
	p.row.Running = true
	return nil
}

func (p *podmanStub) Remove(_ context.Context, id podman.Identity, beforeSend func([]string) error) (bool, error) {
	if p.beforeAction != nil {
		p.beforeAction("rm")
	}
	if !id.Same(p.row.Identity) || p.changed {
		return false, podman.ErrIdentity
	}
	if p.row.Running {
		return true, nil
	}
	reclaimed, err := p.row.Reclaimed(id)
	if err != nil {
		return false, err
	}
	if reclaimed {
		return true, nil
	}
	if beforeSend != nil {
		ids := append([]string(nil), p.extraIDs...)
		ids = append(ids, p.row.ID)
		if err := beforeSend(ids); err != nil {
			return false, errors.Join(podman.ErrNotSent, err)
		}
	}
	if p.removeErr != nil {
		return false, p.removeErr
	}
	p.calls = append(p.calls, "rm")
	p.missing = true
	if p.collateralAfter {
		p.extraIDs = nil
	}
	return false, nil
}

func podmanFixture(t *testing.T) (*fixture, *podmanStub, core.Item) {
	t.Helper()
	f := newFixture(t)
	created := f.clock.Add(-time.Hour)
	stub := &podmanStub{
		row: podman.Container{
			Identity: podman.Identity{
				Target:    &podman.Target{Mode: "local", GraphRoot: "/var/lib/containers", Hostname: "host-a", Rootless: true, EngineID: "eng-a"},
				ID:        strings.Repeat("a", 64),
				ShortID:   strings.Repeat("a", 12),
				Name:      "cache",
				Created:   created,
				StartedAt: created.Format(time.RFC3339Nano),
			},
			Running: true,
		},
	}
	f.svc.Providers = map[string]extres.Provider{
		podman.KindContainer: podman.NewContainerProvider(stub),
	}
	it, err := f.svc.AddExternal(podman.KindContainer, "cache", core.AddOptions{ExpiresAt: f.clock.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	return f, stub, it
}

func TestExternalPodmanFullLifecycleAndFileIsolation(t *testing.T) {
	f, stub, it := podmanFixture(t)
	path := f.file("ordinary.txt")
	if rows, err := f.svc.Add([]string{path}, core.AddOptions{ExpiresAt: f.clock.Add(24 * time.Hour), OnlyNew: true}); err != nil || core.Failed(rows) {
		t.Fatalf("file add blocked by podman item: %+v %v", rows, err)
	}
	dir := f.dir + "/ordinary-folder"
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if rows, err := f.svc.Bury([]string{dir}, false, ""); err != nil || core.GraveFailed(rows) {
		t.Fatalf("directory bury blocked: %+v %v", rows, err)
	}

	// Unexpired sweep skips container.
	if rows, err := f.svc.Sweep(false); err != nil || len(rows) != 0 || !stub.row.Running {
		t.Fatalf("unexpired sweep touched podman container: %+v %v", rows, err)
	}

	// Expired sweep stops container and records burial.
	f.clock = f.clock.Add(2 * time.Hour)
	rows, err := f.svc.Sweep(false)
	if err != nil || len(rows) != 1 || rows[0].Action != core.ActionBuried || stub.row.Running {
		t.Fatalf("expired sweep: %+v %v", rows, err)
	}

	// Pre-retention purge must be refused.
	early, err := f.svc.PurgeRefs([]string{fmt.Sprintf("#%d", it.ID)}, false)
	if err != nil || len(early) != 1 || !strings.Contains(early[0].Error, "retention has not elapsed") {
		t.Fatalf("expected retention refusal: %+v %v", early, err)
	}

	// Resurrect restarts container.
	res, err := f.svc.Resurrect([]string{fmt.Sprintf("#%d", it.ID)})
	if err != nil || len(res) != 1 || res[0].Action != core.ActionResurrected || !stub.row.Running {
		t.Fatalf("resurrect: %+v %v", res, err)
	}

	// Re-add and manually bury with BuryTracked, then purge after retention.
	it2, err := f.svc.AddExternal(podman.KindContainer, "cache", core.AddOptions{ExpiresAt: f.clock.Add(24 * time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	buried, err := f.svc.BuryTracked([]string{fmt.Sprintf("#%d", it2.ID)})
	if err != nil || len(buried) != 1 || buried[0].Action != core.ActionBuried || buried[0].Burial.Reason != core.ReasonBury {
		t.Fatalf("BuryTracked: %+v %v", buried, err)
	}
	f.clock = f.clock.Add(8 * 24 * time.Hour)
	purged, err := f.svc.PurgeRefs([]string{fmt.Sprintf("#%d", it2.ID)}, false)
	if err != nil || len(purged) != 1 || purged[0].Action != core.ActionPurged || !stub.missing {
		t.Fatalf("post-retention purge: %+v %v", purged, err)
	}
}

func TestExternalPodmanAdmissionGuards(t *testing.T) {
	f := newFixture(t)
	now := f.clock.Add(-time.Hour)
	stub := &podmanStub{
		row: podman.Container{
			Identity: podman.Identity{
				Target:  &podman.Target{Mode: "local", GraphRoot: "/var/lib/containers", Hostname: "host-a", Rootless: true, EngineID: "eng-a"},
				ID:      strings.Repeat("b", 64),
				Name:    "pod-child",
				Created: now,
			},
			Running: true,
			Pod:     "pod-1",
		},
	}
	f.svc.Providers = map[string]extres.Provider{podman.KindContainer: podman.NewContainerProvider(stub)}
	if _, err := f.svc.AddExternal(podman.KindContainer, "pod-child", core.AddOptions{ExpiresAt: f.clock.Add(time.Hour)}); !errors.Is(err, podman.ErrPodMember) {
		t.Fatalf("expected ErrPodMember, got %v", err)
	}
	stub.row.Pod, stub.row.IsService = "", true
	if _, err := f.svc.AddExternal(podman.KindContainer, "pod-child", core.AddOptions{ExpiresAt: f.clock.Add(time.Hour)}); !errors.Is(err, podman.ErrPodMember) {
		t.Fatalf("expected ErrPodMember for IsService, got %v", err)
	}
	stub.row.IsService, stub.row.AutoRemove = false, true
	if _, err := f.svc.AddExternal(podman.KindContainer, "pod-child", core.AddOptions{ExpiresAt: f.clock.Add(time.Hour)}); !errors.Is(err, podman.ErrAutoRemove) {
		t.Fatalf("expected ErrAutoRemove, got %v", err)
	}
	stub.row.AutoRemove, stub.row.ID = false, "short"
	if _, err := f.svc.AddExternal(podman.KindContainer, "pod-child", core.AddOptions{ExpiresAt: f.clock.Add(time.Hour)}); !errors.Is(err, podman.ErrIdentity) {
		t.Fatalf("expected ErrIdentity, got %v", err)
	}
}

func TestExternalPodmanManualRestartAndDriftNeverRemoved(t *testing.T) {
	for _, tc := range []struct {
		name      string
		running   bool
		startedAt string
	}{
		{"manual-restart-running", true, ""},
		{"manual-restart-then-stopped-drift", false, "2026-11-30T15:00:00Z"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, stub, _ := podmanFixture(t)
			f.clock = f.clock.Add(2 * time.Hour)
			if rows, err := f.svc.Sweep(false); err != nil || len(rows) != 1 || rows[0].Action != core.ActionBuried {
				t.Fatalf("bury: %+v %v", rows, err)
			}
			stub.row.Running = tc.running
			if tc.startedAt != "" {
				stub.row.StartedAt = tc.startedAt
			}
			f.clock = f.clock.Add(8 * 24 * time.Hour)
			_, purged, err := f.svc.Tick()
			if err != nil || len(purged) != 1 || purged[0].Action != core.ActionResurrected || stub.missing {
				t.Fatalf("reclaimed container not preserved: purged=%+v missing=%v err=%v", purged, stub.missing, err)
			}
		})
	}
}

func TestExternalPodmanCallsReleaseLedgerLock(t *testing.T) {
	f, stub, it := podmanFixture(t)
	stub.beforeAction = func(verb string) {
		err := f.svc.Store.WithDeadline(time.Now().Add(100 * time.Millisecond)).Update(func(st *core.State) error {
			st.DataID = "concurrent-write"
			return nil
		})
		if err != nil {
			t.Errorf("podman %s held ledger lock: %v", verb, err)
		}
	}
	f.clock = f.clock.Add(2 * time.Hour)
	if _, err := f.svc.Sweep(false); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Resurrect([]string{fmt.Sprint(it.ID)}); err != nil {
		t.Fatal(err)
	}
	it2, err := f.svc.AddExternal(podman.KindContainer, "cache", core.AddOptions{ExpiresAt: f.clock.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(2 * time.Hour)
	if _, err := f.svc.Sweep(false); err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(8 * 24 * time.Hour)
	if _, err := f.svc.PurgeRefs([]string{fmt.Sprint(it2.ID)}, false); err != nil {
		t.Fatal(err)
	}
}

func TestExternalPodmanIntentRecoveryResumeAndCollateralFreeze(t *testing.T) {
	t.Run("preflight-not-sent-retries", func(t *testing.T) {
		f, stub, _ := podmanFixture(t)
		stub.stopErr = podman.ErrNotSent
		f.clock = f.clock.Add(2 * time.Hour)
		rows, err := f.svc.Sweep(false)
		st, _ := f.svc.Store.Read()
		if err != nil || len(rows) != 1 || rows[0].Action != core.ActionRetry || len(st.ExternalIntents) != 0 {
			t.Fatalf("preflight not-sent left stuck intent: rows=%+v intents=%+v err=%v", rows, st.ExternalIntents, err)
		}
	})

	t.Run("sent-stop-waits-then-clears", func(t *testing.T) {
		f, stub, _ := podmanFixture(t)
		stub.stopErr = errors.New("socket reset")
		f.clock = f.clock.Add(2 * time.Hour)
		if rows, err := f.svc.Sweep(false); err != nil || len(rows) != 1 || rows[0].Action != core.ActionRetry {
			t.Fatalf("interrupted stop: %+v %v", rows, err)
		}
		st, _ := f.svc.Store.Read()
		if len(st.ExternalIntents) != 1 || st.ExternalIntents[0].Phase != "sent" {
			t.Fatalf("expected sent intent persisted: %+v", st.ExternalIntents)
		}
		// First recovery stamps RunningSince; still held before StopWait elapses.
		if _, err := f.svc.Sweep(false); err != nil {
			t.Fatal(err)
		}
		st, _ = f.svc.Store.Read()
		if len(st.ExternalIntents) != 1 || st.ExternalIntents[0].RunningSince == nil {
			t.Fatalf("expected RunningSince stamped: %+v", st.ExternalIntents)
		}
		// Advance past StopWait (default 15s) -> intent dropped for retry.
		f.clock = f.clock.Add(20 * time.Second)
		if _, err := f.svc.Sweep(false); err != nil {
			t.Fatal(err)
		}
		st, _ = f.svc.Store.Read()
		if len(st.ExternalIntents) != 0 {
			t.Fatalf("expected sent intent cleared after grace period: %+v", st.ExternalIntents)
		}
	})

	t.Run("concurrent-extend-compensates-restart", func(t *testing.T) {
		f, stub, it := podmanFixture(t)
		stub.afterStop = func() {
			if _, err := f.svc.Extend([]string{fmt.Sprint(it.ID)}, 24*time.Hour); err != nil {
				t.Errorf("concurrent extend: %v", err)
			}
		}
		f.clock = f.clock.Add(2 * time.Hour)
		rows, err := f.svc.Sweep(false)
		if err != nil || len(rows) != 1 || rows[0].Action != core.ActionSkipped || !stub.row.Running {
			t.Fatalf("concurrent extend did not restart container: rows=%+v running=%v err=%v", rows, stub.row.Running, err)
		}
	})

	t.Run("collateral-removal-freezes-ambiguous", func(t *testing.T) {
		f, stub, it := podmanFixture(t)
		stub.extraIDs = []string{strings.Repeat("9", 64)}
		stub.collateralAfter = true
		f.clock = f.clock.Add(2 * time.Hour)
		if _, err := f.svc.Sweep(false); err != nil {
			t.Fatal(err)
		}
		f.clock = f.clock.Add(8 * 24 * time.Hour)
		purged, err := f.svc.PurgeRefs([]string{fmt.Sprintf("#%d", it.ID)}, false)
		if err != nil || len(purged) != 1 || !strings.Contains(purged[0].Error, "another container disappeared") {
			t.Fatalf("expected collateral ambiguity freeze: %+v %v", purged, err)
		}
		st, _ := f.svc.Store.Read()
		if len(st.ExternalIntents) != 1 || !strings.Contains(st.ExternalIntents[0].Diagnostic, "another container disappeared") {
			t.Fatalf("expected frozen intent with diagnostic: %+v", st.ExternalIntents)
		}
	})
}

func TestExternalPodmanLostAndApproveExternal(t *testing.T) {
	f, stub, _ := podmanFixture(t)
	stub.missing = true
	f.clock = f.clock.Add(2 * time.Hour)
	rows, err := f.svc.Sweep(false)
	if err != nil || len(rows) != 1 || rows[0].Action != core.ActionLost {
		t.Fatalf("expected ActionLost for missing podman container: %+v %v", rows, err)
	}
	st, _ := f.svc.Store.Read()
	if st.Stats.ContainersLost != 1 || len(st.Items) != 0 {
		t.Fatalf("lost stats mismatch: %+v", st)
	}

	// ApproveExternal verifies live identity via provider.
	stub.missing = false
	cred := podman.EncodeContainerCredential(stub.row.Identity)
	prop := ledger.Proposal{ID: 99, Kind: ledger.ProposalContainer, Project: f.dir, Session: "s1"}
	cand := ledger.Candidate{Kind: podman.KindContainer, External: &cred, Path: cred.Display, Lifespan: "2h", Reason: "bind mount"}
	res, retry, err := f.svc.ApproveExternal(prop, cand, "")
	if err != nil || retry || len(res) != 1 || res[0].Item == nil || res[0].Item.Kind != podman.KindContainer {
		t.Fatalf("ApproveExternal: res=%+v retry=%v err=%v", res, retry, err)
	}
}

func TestExternalPodmanRequireDueBlocksWhenRevUnchanged(t *testing.T) {
	f, stub, it := podmanFixture(t)
	dueTime := f.clock.Add(2 * time.Hour)
	calls := 0
	f.svc.Now = func() time.Time {
		calls++
		// Call 1 is sweepExternal's pre-filter (Due == true). Call 2 is
		// beginExternalIntent before UpdateGraveyard: push ExpiresAt into the
		// future WITHOUT bumping Rev so only requireDue intercepts the stop.
		if calls == 2 {
			if err := f.svc.Store.Update(func(st *core.State) error {
				if idx := st.Index(it.ID); idx >= 0 {
					st.Items[idx].ExpiresAt = dueTime.Add(24 * time.Hour)
				}
				return nil
			}); err != nil {
				t.Errorf("update ExpiresAt without Rev bump: %v", err)
			}
		}
		return dueTime
	}
	rows, err := f.svc.Sweep(false)
	if err != nil || len(rows) != 1 || rows[0].Action != core.ActionSkipped || len(stub.calls) != 0 || !stub.row.Running {
		t.Fatalf("expected requireDue skip with zero stop calls: rows=%+v calls=%v running=%v err=%v", rows, stub.calls, stub.row.Running, err)
	}
	st, err := f.svc.Store.Read()
	if err != nil || len(st.ExternalIntents) != 0 || len(st.Items) != 1 || st.Items[0].Rev != it.Rev {
		t.Fatalf("unexpected ledger state after requireDue skip: intents=%+v items=%+v err=%v", st.ExternalIntents, st.Items, err)
	}
}
