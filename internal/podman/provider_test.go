package podman_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/podman"
)

type stubClient struct {
	rows       map[string]podman.Container
	available  error
	stopErr    error
	startErr   error
	removeErr  error
	reclaimed  bool
	removedIDs []string
}

func (s *stubClient) Available(context.Context) error { return s.available }

func (s *stubClient) Inspect(_ context.Context, ref string) (podman.Container, error) {
	if c, ok := s.rows[ref]; ok {
		return c, nil
	}
	for _, c := range s.rows {
		if c.Name == ref {
			return c, nil
		}
	}
	return podman.Container{}, podman.ErrNotFound
}

func (s *stubClient) List(context.Context) ([]podman.Container, error) {
	if s.available != nil {
		return nil, s.available
	}
	var out []podman.Container
	for _, c := range s.rows {
		out = append(out, c)
	}
	return out, nil
}

func (s *stubClient) ListIDs(context.Context) ([]string, error) {
	if s.available != nil {
		return nil, s.available
	}
	var ids []string
	for id := range s.rows {
		ids = append(ids, id)
	}
	return ids, nil
}

func (s *stubClient) Stop(_ context.Context, id podman.Identity, beforeSend func(podman.Container) error) error {
	c, ok := s.rows[id.ID]
	if !ok {
		return podman.ErrNotFound
	}
	if beforeSend != nil {
		if err := beforeSend(c); err != nil {
			return errors.Join(podman.ErrNotSent, err)
		}
	}
	if s.stopErr != nil {
		return s.stopErr
	}
	c.Running = false
	s.rows[id.ID] = c
	return nil
}

func (s *stubClient) Start(_ context.Context, id podman.Identity) error {
	if s.startErr != nil {
		return s.startErr
	}
	c, ok := s.rows[id.ID]
	if !ok {
		return podman.ErrNotFound
	}
	c.Running = true
	c.StartedAt = time.Now().UTC().Format(time.RFC3339Nano)
	s.rows[id.ID] = c
	return nil
}

func (s *stubClient) Remove(_ context.Context, id podman.Identity, beforeSend func([]string) error) (bool, error) {
	if beforeSend != nil {
		ids, _ := s.ListIDs(context.Background())
		if err := beforeSend(ids); err != nil {
			return false, errors.Join(podman.ErrNotSent, err)
		}
	}
	if s.removeErr != nil {
		return false, s.removeErr
	}
	if s.reclaimed {
		return true, nil
	}
	delete(s.rows, id.ID)
	s.removedIDs = append(s.removedIDs, id.ID)
	return false, nil
}

func validTarget() *podman.Target {
	return &podman.Target{Mode: "local", GraphRoot: "/iso/storage", Hostname: "host", Rootless: true, OSType: "linux", EngineID: "local|host|rootless=true|/iso/storage"}
}

func TestContainerProviderContractAndAdmission(t *testing.T) {
	c := sampleRow("a", "app", true)
	c.Target = validTarget()
	podC := sampleRow("b", "pod-member", true)
	podC.Target = validTarget()
	podC.Pod = strings.Repeat("9", 64)
	svcC := sampleRow("d", "kube-service", true)
	svcC.Target = validTarget()
	svcC.IsService = true
	rmC := sampleRow("c", "rm-only", true)
	rmC.Target = validTarget()
	rmC.AutoRemove = true

	client := &stubClient{rows: map[string]podman.Container{c.ID: c, podC.ID: podC, svcC.ID: svcC, rmC.ID: rmC}}
	prov := podman.NewContainerProvider(client)

	if prov.Kind() != podman.KindContainer || !prov.RequireElapsedRetention() || !prov.ExcludeFromRecycleMode() {
		t.Fatalf("unexpected provider policy")
	}
	if err := prov.Validate(extres.Credential{Kind: podman.KindContainer, Payload: []byte(`{"id":"bad"}`)}); !errors.Is(err, podman.ErrIdentity) {
		t.Fatalf("expected ErrIdentity on bad payload, got %v", err)
	}
	if _, err := prov.Inspect(context.Background(), "pod-member"); !errors.Is(err, podman.ErrPodMember) {
		t.Fatalf("expected ErrPodMember on Pod container, got %v", err)
	}
	if _, err := prov.Inspect(context.Background(), "kube-service"); !errors.Is(err, podman.ErrPodMember) {
		t.Fatalf("expected ErrPodMember on IsService container, got %v", err)
	}
	if _, err := prov.Verify(context.Background(), podman.EncodeContainerCredential(svcC.Identity)); !errors.Is(err, podman.ErrPodMember) {
		t.Fatalf("expected ErrPodMember on Verify of IsService container, got %v", err)
	}
	if _, err := prov.Inspect(context.Background(), "rm-only"); !errors.Is(err, podman.ErrAutoRemove) {
		t.Fatalf("expected ErrAutoRemove on --rm container, got %v", err)
	}

	cred, err := prov.Inspect(context.Background(), "app")
	if err != nil || prov.Validate(cred) != nil {
		t.Fatalf("Inspect/Validate app: cred=%+v err=%v", cred, err)
	}
	if prov.AvailabilityScope(cred) != c.Target.ScopeKey() {
		t.Fatalf("AvailabilityScope = %q, want %q", prov.AvailabilityScope(cred), c.Target.ScopeKey())
	}

	// Bury passes StopEvidence with Updated credential carrying StartedAt.
	var gotEv extres.StopEvidence
	_, err = prov.Bury(context.Background(), cred, extres.MutateHooks{
		BeforeSend: func(phase string, raw json.RawMessage) error {
			if phase != "stop" {
				t.Fatalf("phase = %q, want stop", phase)
			}
			return json.Unmarshal(raw, &gotEv)
		},
	})
	if err != nil || !gotEv.Running || gotEv.StartedAt == "" || gotEv.Updated == nil || !prov.SameIdentity(cred, *gotEv.Updated) {
		t.Fatalf("Bury evidence = %+v err=%v", gotEv, err)
	}

	// Verify detects reclaimed when StartedAt drifts, including from zero StartedAt.
	drifted := client.rows[c.ID]
	drifted.StartedAt = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	client.rows[c.ID] = drifted
	obs, err := prov.Verify(context.Background(), *gotEv.Updated)
	if err != nil || obs.Verdict != extres.VerdictReclaimed {
		t.Fatalf("expected VerdictReclaimed on StartedAt drift, got obs=%+v err=%v", obs, err)
	}
	zeroID := c.Identity
	zeroID.StartedAt = ""
	obs, err = prov.Verify(context.Background(), podman.EncodeContainerCredential(zeroID))
	if err != nil || obs.Verdict != extres.VerdictReclaimed {
		t.Fatalf("expected VerdictReclaimed when never-started burial gained StartedAt, got obs=%+v err=%v", obs, err)
	}
	drifted.StartedAt = ""
	client.rows[c.ID] = drifted
	obs, err = prov.Verify(context.Background(), podman.EncodeContainerCredential(zeroID))
	if err != nil || obs.Verdict != extres.VerdictPresent {
		t.Fatalf("expected VerdictPresent when never-started burial remains unstarted, got obs=%+v err=%v", obs, err)
	}

	// Resurrect & Purge.
	if err := prov.Resurrect(context.Background(), cred, extres.GraveArtifact{}, extres.MutateHooks{}); err != nil {
		t.Fatalf("Resurrect: %v", err)
	}
	var rmEv extres.RemovalEvidence
	if err := prov.Purge(context.Background(), cred, extres.GraveArtifact{}, extres.MutateHooks{
		BeforeSend: func(phase string, raw json.RawMessage) error {
			if phase != "rm" {
				t.Fatalf("phase = %q, want rm", phase)
			}
			return json.Unmarshal(raw, &rmEv)
		},
	}); err != nil || len(rmEv.IDs) == 0 {
		t.Fatalf("Purge: ev=%+v err=%v", rmEv, err)
	}
	if err := prov.CheckRemoval(context.Background(), cred, rmEv.IDs); err != nil {
		t.Fatalf("CheckRemoval after clean rm: %v", err)
	}
	// Collateral disappearance check.
	if err := prov.CheckRemoval(context.Background(), cred, append(rmEv.IDs, strings.Repeat("f", 64))); !errors.Is(err, podman.ErrAmbiguousAction) {
		t.Fatalf("expected ErrAmbiguousAction when extra ID missing, got %v", err)
	}
}
