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
	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/docker"
)

type containerOnlyDockerStub struct {
	docker.Client
	inspected bool
}

func (c *containerOnlyDockerStub) Inspect(context.Context, string) (docker.Container, error) {
	c.inspected = true
	return docker.Container{}, docker.ErrNotFound
}

func TestAdaptOverriddenDockerProviderMixedOverrides(t *testing.T) {
	// 1. Default app.Open-style providers + container-only svc.Docker stub suppresses default VolumeProvider.
	f := newFixture(t)
	stub := &containerOnlyDockerStub{}
	f.svc.Docker = stub
	f.svc.Providers = map[string]extres.Provider{
		core.KindContainer:    docker.NewContainerProvider(docker.CLI{}),
		core.KindDockerVolume: docker.NewVolumeProvider(docker.CLI{}),
	}
	if _, ok := f.svc.Provider(core.KindDockerVolume); ok {
		t.Fatal("stale default VolumeProvider must be suppressed when svc.Docker lacks VolumeClient")
	}
	if _, err := f.svc.AddDockerVolume([]string{"vol"}, core.AddOptions{ExpiresAt: f.clock.Add(time.Hour)}); !errors.Is(err, docker.ErrVolumeUnavailable) {
		t.Fatalf("expected ErrVolumeUnavailable, got %v", err)
	}
	if _, err := f.svc.AddContainer("missing", core.AddOptions{ExpiresAt: f.clock.Add(time.Hour)}); !errors.Is(err, docker.ErrNotFound) || !stub.inspected {
		t.Fatalf("container provider did not adapt to overridden svc.Docker: err=%v inspected=%v", err, stub.inspected)
	}

	// 2. Explicit custom-Executable providers are preserved even when svc.Docker is zero-value docker.CLI{}.
	customContainer := docker.NewContainerProvider(docker.CLI{Executable: "custom-docker-bin"})
	customVolume := docker.NewVolumeProvider(docker.CLI{Executable: "custom-docker-bin"})
	f.svc.Docker = docker.CLI{}
	f.svc.Providers = map[string]extres.Provider{
		core.KindContainer:    customContainer,
		core.KindDockerVolume: customVolume,
	}
	gotC, ok := f.svc.Provider(core.KindContainer)
	if !ok || gotC != customContainer {
		t.Fatalf("explicit custom ContainerProvider was overwritten: %#v", gotC)
	}
	gotV, ok := f.svc.Provider(core.KindDockerVolume)
	if !ok || gotV != customVolume {
		t.Fatalf("explicit custom VolumeProvider was overwritten: %#v", gotV)
	}

	// 3. Default zero-value providers adapt when svc.Docker is overridden with a custom Executable.
	f.svc.Docker = docker.CLI{Executable: "override-docker-bin"}
	f.svc.Providers = map[string]extres.Provider{
		core.KindContainer:    docker.NewContainerProvider(docker.CLI{}),
		core.KindDockerVolume: docker.NewVolumeProvider(docker.CLI{}),
	}
	gotC, ok = f.svc.Provider(core.KindContainer)
	if !ok || gotC.(*docker.ContainerProvider).Client().(docker.CLI).Executable != "override-docker-bin" {
		t.Fatalf("ContainerProvider did not adapt to overridden CLI executable: %#v", gotC)
	}
	gotV, ok = f.svc.Provider(core.KindDockerVolume)
	if !ok || gotV.(*docker.VolumeProvider).Client().(docker.CLI).Executable != "override-docker-bin" {
		t.Fatalf("VolumeProvider did not adapt to overridden CLI executable: %#v", gotV)
	}
}

func TestVolumeDryRunRespectsRecyclePolicyAndInvalidVolumeSkipsPurgeIntent(t *testing.T) {
	f := newFixture(t)
	vol := docker.Volume{
		Name:      "dry-vol",
		Driver:    "local",
		Scope:     "local",
		CreatedAt: f.clock,
		Target:    docker.Target{Context: "stub", Endpoint: "memory://stub", DaemonID: "stub-daemon", OSType: "linux"},
	}
	stub := &memoryVolumeProvider{volume: vol, requireElapsed: false, excludeRecycle: false}
	f.svc.Docker = nil
	f.svc.Providers = map[string]extres.Provider{core.KindDockerVolume: stub}
	f.svc.Mode = core.ModeRecycle

	if _, err := f.svc.AddDockerVolume([]string{"dry-vol"}, core.AddOptions{ExpiresAt: f.clock.Add(time.Hour)}); err != nil {
		t.Fatal(err)
	}
	f.clock = f.clock.Add(2 * time.Hour)
	dry, err := f.svc.Sweep(true)
	if err != nil || len(dry) != 1 || dry[0].Action != core.ActionRefused {
		t.Fatalf("expected dry-run sweep refusal when ExcludeFromRecycleMode=false, got %+v err=%v", dry, err)
	}

	// MINOR-2: volume validation failure must be rejected before writing PurgeIntent.
	f2, client2 := volumeFixture(t)
	dec := &localArchiveDecorator{inner: docker.NewVolumeProvider(client2)}
	f2.svc.Docker = nil
	f2.svc.Providers = map[string]extres.Provider{core.KindDockerVolume: dec}
	rows, err := f2.svc.BuryDockerVolumes([]string{"cache"}, "explicit")
	if err != nil || len(rows) != 1 || rows[0].Action != core.ActionBuried {
		t.Fatalf("bury: %+v %v", rows, err)
	}
	b := rows[0].Burial
	dec.validateErr = errors.New("volume metadata rejected")
	f2.clock = f2.clock.Add(8 * 24 * time.Hour)
	purged, err := f2.svc.PurgeRefs([]string{fmt.Sprintf("#%d", b.ID)}, false)
	if err != nil || len(purged) != 1 || purged[0].Action == core.ActionPurged || !strings.Contains(purged[0].Error, "volume metadata rejected") {
		t.Fatalf("expected invalid volume purge refusal, got %+v err=%v", purged, err)
	}
	if burials := f2.burials(); len(burials) != 1 || burials[0].PurgeIntent != nil {
		t.Fatalf("invalid volume burial must not leave PurgeIntent set: %+v", burials)
	}
	if _, err := os.Stat(b.Grave); err != nil {
		t.Fatalf("archive disappeared after pre-intent refusal: %v", err)
	}
}

type localArchiveDecorator struct {
	inner       *docker.VolumeProvider
	validateErr error
}

func (d *localArchiveDecorator) Kind() string                { return d.inner.Kind() }
func (d *localArchiveDecorator) UsesLocalGraveArchive() bool { return true }
func (d *localArchiveDecorator) Validate(c extres.Credential) error {
	if d.validateErr != nil {
		return d.validateErr
	}
	return d.inner.Validate(c)
}
func (d *localArchiveDecorator) Inspect(ctx context.Context, ref string) (extres.Credential, error) {
	return d.inner.Inspect(ctx, ref)
}
func (d *localArchiveDecorator) Verify(ctx context.Context, c extres.Credential) (extres.Observation, error) {
	return d.inner.Verify(ctx, c)
}
func (d *localArchiveDecorator) Bury(ctx context.Context, c extres.Credential, h extres.MutateHooks) (extres.GraveArtifact, error) {
	return d.inner.Bury(ctx, c, h)
}
func (d *localArchiveDecorator) Resurrect(ctx context.Context, c extres.Credential, g extres.GraveArtifact, h extres.MutateHooks) error {
	return d.inner.Resurrect(ctx, c, g, h)
}
func (d *localArchiveDecorator) Purge(ctx context.Context, c extres.Credential, g extres.GraveArtifact, h extres.MutateHooks) error {
	return d.inner.Purge(ctx, c, g, h)
}

type verdictContainerProvider struct {
	memoryContainerProvider
	verdict extres.Verdict
}

func (v *verdictContainerProvider) Verify(_ context.Context, _ extres.Credential) (extres.Observation, error) {
	return extres.Observation{Verdict: v.verdict}, nil
}

func TestApproveContainerMapsVerdictWithoutError(t *testing.T) {
	f := newFixture(t)
	id := docker.Identity{
		Target:    &docker.Target{Context: "stub", Endpoint: "memory://stub", DaemonID: "stub-daemon", OSType: "linux"},
		ID:        strings.Repeat("f", 64),
		ShortID:   strings.Repeat("f", 12),
		Name:      "verdict-test",
		Created:   f.clock.Add(-time.Hour),
		StartedAt: f.clock.Add(-30 * time.Minute).Format(time.RFC3339Nano),
	}
	prov := &verdictContainerProvider{memoryContainerProvider: memoryContainerProvider{id: id}}
	f.svc.Docker = nil
	f.svc.Providers = map[string]extres.Provider{core.KindContainer: prov}
	cand := core.Candidate{Kind: core.KindContainer, Container: &id, Path: id.Display(), Lifespan: "1d"}
	for _, tc := range []struct {
		verdict extres.Verdict
		want    error
	}{
		{extres.VerdictNotFound, docker.ErrNotFound},
		{extres.VerdictIdentity, docker.ErrIdentity},
		{extres.VerdictUnavailable, docker.ErrUnavailable},
	} {
		prov.verdict = tc.verdict
		_, _, err := f.svc.ApproveContainer(core.Proposal{ID: 1, Project: f.dir}, cand, "")
		if !errors.Is(err, tc.want) {
			t.Fatalf("verdict %s: err = %v, want %v", tc.verdict, err, tc.want)
		}
	}
}

type volumeDecorator struct{ inner *docker.VolumeProvider }

func (d volumeDecorator) Kind() string                       { return d.inner.Kind() }
func (d volumeDecorator) Validate(c extres.Credential) error { return d.inner.Validate(c) }
func (d volumeDecorator) Inspect(ctx context.Context, ref string) (extres.Credential, error) {
	return d.inner.Inspect(ctx, ref)
}
func (d volumeDecorator) Verify(ctx context.Context, c extres.Credential) (extres.Observation, error) {
	return d.inner.Verify(ctx, c)
}
func (d volumeDecorator) Bury(ctx context.Context, c extres.Credential, h extres.MutateHooks) (extres.GraveArtifact, error) {
	return d.inner.Bury(ctx, c, h)
}
func (d volumeDecorator) Resurrect(ctx context.Context, c extres.Credential, g extres.GraveArtifact, h extres.MutateHooks) error {
	return d.inner.Resurrect(ctx, c, g, h)
}
func (d volumeDecorator) Purge(ctx context.Context, c extres.Credential, g extres.GraveArtifact, h extres.MutateHooks) error {
	return d.inner.Purge(ctx, c, g, h)
}

func TestWrappedVolumeProviderKeepsRootedResurrectAndPurge(t *testing.T) {
	f, client := volumeFixture(t)
	f.svc.Docker = nil
	f.svc.Providers = map[string]extres.Provider{core.KindDockerVolume: volumeDecorator{inner: docker.NewVolumeProvider(client)}}

	rows, err := f.svc.BuryDockerVolumes([]string{"cache"}, "explicit")
	if err != nil || len(rows) != 1 || rows[0].Action != core.ActionBuried {
		t.Fatalf("bury via decorator: %+v %v", rows, err)
	}
	b := rows[0].Burial

	// Decorator without UsesLocalGraveArchive still defaults to rooted os.Root purge
	// and never leaves a stuck PurgeIntent that would block resurrection.
	f.clock = f.clock.Add(8 * 24 * time.Hour)
	dry, err := f.svc.PurgeRefs([]string{fmt.Sprintf("#%d", b.ID)}, true)
	if err != nil || len(dry) != 1 || dry[0].Action != core.ActionPurged {
		t.Fatalf("expected dry-run rooted purge via decorator, got %+v err=%v", dry, err)
	}
	if burials := f.burials(); len(burials) != 1 || burials[0].PurgeIntent != nil {
		t.Fatalf("dry-run purge left PurgeIntent set: %+v", burials)
	}
	purged, err := f.svc.PurgeRefs([]string{fmt.Sprintf("#%d", b.ID)}, false)
	if err != nil || len(purged) != 1 || purged[0].Action != core.ActionPurged {
		t.Fatalf("expected rooted purge success for unadvertised decorator, got %+v err=%v", purged, err)
	}
	if _, err := os.Stat(b.Grave); !os.IsNotExist(err) {
		t.Fatalf("volume archive still present after rooted purge: stat err=%v", err)
	}
	if burials := f.burials(); len(burials) != 0 {
		t.Fatalf("expected no lingering burial or PurgeIntent after purge, got %+v", burials)
	}

	// Resurrect through a plain extres.Provider decorator still goes through lifecycle's os.Root OpenGrave hook.
	f2, client2 := volumeFixture(t)
	f2.svc.Docker = nil
	f2.svc.Providers = map[string]extres.Provider{core.KindDockerVolume: volumeDecorator{inner: docker.NewVolumeProvider(client2)}}
	rows2, err := f2.svc.BuryDockerVolumes([]string{"cache"}, "explicit")
	if err != nil || len(rows2) != 1 || rows2[0].Action != core.ActionBuried {
		t.Fatalf("bury2: %+v %v", rows2, err)
	}
	res, err := f2.svc.Resurrect([]string{fmt.Sprintf("#%d", rows2[0].Burial.ID)})
	if err != nil || len(res) != 1 || res[0].Action != core.ActionResurrected || client2.removed {
		t.Fatalf("resurrect via decorator: %+v removed=%v err=%v", res, client2.removed, err)
	}
}
