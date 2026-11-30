package nerdctl_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/nerdctl"
)

type stubClient struct {
	rows       map[string]nerdctl.Container
	available  error
	stopErr    error
	startErr   error
	removeErr  error
	reclaimed  bool
	removedIDs []string
}

func (s *stubClient) Available(context.Context) error { return s.available }

func (s *stubClient) Inspect(_ context.Context, ref string) (nerdctl.Container, error) {
	if c, ok := s.rows[ref]; ok {
		return c, nil
	}
	for _, c := range s.rows {
		if c.Name == ref {
			return c, nil
		}
	}
	return nerdctl.Container{}, nerdctl.ErrNotFound
}

func (s *stubClient) List(context.Context) ([]nerdctl.Container, error) {
	if s.available != nil {
		return nil, s.available
	}
	var out []nerdctl.Container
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

func (s *stubClient) Stop(_ context.Context, id nerdctl.Identity, beforeSend func(nerdctl.Container) error) error {
	c, ok := s.rows[id.ID]
	if !ok {
		return nerdctl.ErrNotFound
	}
	if beforeSend != nil {
		if err := beforeSend(c); err != nil {
			return errors.Join(nerdctl.ErrNotSent, err)
		}
	}
	if s.stopErr != nil {
		return s.stopErr
	}
	c.Running = false
	s.rows[id.ID] = c
	return nil
}

func (s *stubClient) Start(_ context.Context, id nerdctl.Identity) error {
	if s.startErr != nil {
		return s.startErr
	}
	c, ok := s.rows[id.ID]
	if !ok {
		return nerdctl.ErrNotFound
	}
	c.Running = true
	c.StartedAt = time.Now().UTC().Format(time.RFC3339Nano)
	s.rows[id.ID] = c
	return nil
}

func (s *stubClient) Remove(_ context.Context, id nerdctl.Identity, beforeSend func([]string) error) (bool, error) {
	if beforeSend != nil {
		ids, _ := s.ListIDs(context.Background())
		if err := beforeSend(ids); err != nil {
			return false, errors.Join(nerdctl.ErrNotSent, err)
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

func validTarget() *nerdctl.Target {
	return &nerdctl.Target{
		Mode:      "default",
		Namespace: "default",
		Hostname:  "host",
		Driver:    "overlayfs",
		Rootless:  true,
		OSType:    "linux",
		EngineID:  "uuid-1|host|overlayfs|rootless=true|default",
	}
}

func TestContainerProviderContractAndAdmission(t *testing.T) {
	c := sampleRow("a", "app", true)
	c.Target = validTarget()
	k8sC := sampleRow("b", "k8s-pod", true)
	k8sC.Target = validTarget()
	k8sC.Labels = map[string]string{"io.kubernetes.pod.name": "web-0"}
	compC := sampleRow("c", "compose-svc", true)
	compC.Target = validTarget()
	compC.Labels = map[string]string{"com.docker.compose.project": "stack"}
	svcC := sampleRow("d", "service-box", true)
	svcC.Target = validTarget()
	svcC.IsService = true
	rmC := sampleRow("e", "rm-only", true)
	rmC.Target = validTarget()
	rmC.AutoRemove = true

	client := &stubClient{rows: map[string]nerdctl.Container{
		c.ID: c, k8sC.ID: k8sC, compC.ID: compC, svcC.ID: svcC, rmC.ID: rmC,
	}}
	prov := nerdctl.NewContainerProvider(client)

	assertProviderAdmissionChecks(t, prov, k8sC, compC, svcC, rmC)
	assertProviderLifecycleFlow(t, prov, client, c)
}

func assertProviderAdmissionChecks(t *testing.T, prov *nerdctl.ContainerProvider, k8sC, compC, svcC, rmC nerdctl.Container) {
	t.Helper()
	if prov.Kind() != nerdctl.KindContainer || !prov.RequireElapsedRetention() || !prov.ExcludeFromRecycleMode() {
		t.Fatalf("unexpected provider policy")
	}
	if err := prov.Validate(extres.Credential{Kind: nerdctl.KindContainer, Payload: []byte(`{"id":"bad"}`)}); !errors.Is(err, nerdctl.ErrIdentity) {
		t.Fatalf("expected ErrIdentity on bad payload, got %v", err)
	}
	// Validate also rejects k8s.io target namespace in memory.
	k8sTargetCred := nerdctl.EncodeContainerCredential(nerdctl.Identity{
		Target:  &nerdctl.Target{Mode: "default", Namespace: "k8s.io", EngineID: "eng-k8s"},
		ID:      strings.Repeat("9", 64),
		Name:    "kube",
		Created: time.Now().UTC(),
	})
	if err := prov.Validate(k8sTargetCred); !errors.Is(err, nerdctl.ErrKubernetes) {
		t.Fatalf("expected ErrKubernetes on k8s.io target credential, got %v", err)
	}
	if _, err := prov.Inspect(context.Background(), "k8s-pod"); !errors.Is(err, nerdctl.ErrKubernetes) {
		t.Fatalf("expected ErrKubernetes on k8s container, got %v", err)
	}
	if _, err := prov.Inspect(context.Background(), "compose-svc"); !errors.Is(err, nerdctl.ErrCompose) {
		t.Fatalf("expected ErrCompose on compose container, got %v", err)
	}
	if _, err := prov.Inspect(context.Background(), "service-box"); !errors.Is(err, nerdctl.ErrOrchestrated) {
		t.Fatalf("expected ErrOrchestrated on IsService container, got %v", err)
	}
	if _, err := prov.Verify(context.Background(), nerdctl.EncodeContainerCredential(svcC.Identity)); !errors.Is(err, nerdctl.ErrOrchestrated) {
		t.Fatalf("expected ErrOrchestrated on Verify of IsService container, got %v", err)
	}
	if _, err := prov.Verify(context.Background(), nerdctl.EncodeContainerCredential(compC.Identity)); !errors.Is(err, nerdctl.ErrCompose) {
		t.Fatalf("expected ErrCompose on Verify of compose container, got %v", err)
	}
	if _, err := prov.Verify(context.Background(), nerdctl.EncodeContainerCredential(k8sC.Identity)); !errors.Is(err, nerdctl.ErrKubernetes) {
		t.Fatalf("expected ErrKubernetes on Verify of k8s container, got %v", err)
	}
	if _, err := prov.Inspect(context.Background(), "rm-only"); !errors.Is(err, nerdctl.ErrAutoRemove) {
		t.Fatalf("expected ErrAutoRemove on --rm container, got %v", err)
	}
}

func assertProviderLifecycleFlow(t *testing.T, prov *nerdctl.ContainerProvider, client *stubClient, c nerdctl.Container) {
	t.Helper()
	cred, err := prov.Inspect(context.Background(), "app")
	if err != nil || prov.Validate(cred) != nil {
		t.Fatalf("Inspect/Validate app: cred=%+v err=%v", cred, err)
	}
	if prov.AvailabilityScope(cred) != c.Target.ScopeKey() {
		t.Fatalf("AvailabilityScope = %q, want %q", prov.AvailabilityScope(cred), c.Target.ScopeKey())
	}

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
	drifted.StartedAt = time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	client.rows[c.ID] = drifted
	obs, err := prov.Verify(context.Background(), *gotEv.Updated)
	if err != nil || obs.Verdict != extres.VerdictReclaimed {
		t.Fatalf("expected VerdictReclaimed on StartedAt drift, got obs=%+v err=%v", obs, err)
	}
	zeroID := c.Identity
	zeroID.StartedAt = ""
	obs, err = prov.Verify(context.Background(), nerdctl.EncodeContainerCredential(zeroID))
	if err != nil || obs.Verdict != extres.VerdictReclaimed {
		t.Fatalf("expected VerdictReclaimed when never-started burial gained StartedAt, got obs=%+v err=%v", obs, err)
	}
	drifted.StartedAt = ""
	client.rows[c.ID] = drifted
	obs, err = prov.Verify(context.Background(), nerdctl.EncodeContainerCredential(zeroID))
	if err != nil || obs.Verdict != extres.VerdictPresent {
		t.Fatalf("expected VerdictPresent when never-started burial remains unstarted, got obs=%+v err=%v", obs, err)
	}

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
	if err := prov.CheckRemoval(context.Background(), cred, append(rmEv.IDs, strings.Repeat("f", 64))); !errors.Is(err, nerdctl.ErrAmbiguousAction) {
		t.Fatalf("expected ErrAmbiguousAction when extra ID missing, got %v", err)
	}
}
