// Package app wires the core service to Windows and controls the obitd daemon.
package app

import (
	"errors"
	"path/filepath"
	"time"

	"github.com/woodfishhhh/obituary/internal/auto"
	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/core/extres"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/docker"
	"github.com/woodfishhhh/obituary/internal/integrate"
	"github.com/woodfishhhh/obituary/internal/nerdctl"
	"github.com/woodfishhhh/obituary/internal/podman"
	"github.com/woodfishhhh/obituary/internal/rules"
	"github.com/woodfishhhh/obituary/internal/sizeunit"
	"github.com/woodfishhhh/obituary/internal/userdirs"
	"github.com/woodfishhhh/obituary/internal/watch"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

// DefaultProviders returns the built-in external-resource providers without
// touching configuration or the data directory, so read-only callers such as
// `obit doctor` can still run provider diagnostics when config or OBIT_HOME fails.
func DefaultProviders() map[string]extres.Provider {
	dockerClient := docker.CLI{}
	podmanClient := podman.CLI{}
	nerdctlClient := nerdctl.CLI{}
	return map[string]extres.Provider{
		ledger.KindContainer:    docker.NewContainerProvider(dockerClient),
		ledger.KindDockerVolume: docker.NewVolumeProvider(dockerClient),
		podman.KindContainer:    podman.NewContainerProvider(podmanClient),
		nerdctl.KindContainer:   nerdctl.NewContainerProvider(nerdctlClient),
	}
}

// Open builds the service for the current user's data directory.
func Open() (*lifecycle.Service, error) {
	return openService(true)
}

// OpenReadOnly builds a lightweight service without resolving Windows Known
// Folders or container providers, suitable for read-only commands (list, stats,
// graveyard).
func OpenReadOnly() (*lifecycle.Service, error) {
	return openService(false)
}

func openService(withGuard bool) (*lifecycle.Service, error) {
	home, err := userdirs.Data()
	if err != nil {
		return nil, err
	}
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	svc := &lifecycle.Service{
		Store: ledger.Store{Home: home}, FS: winfs.FS{},
		Mode: cfg.Graveyard.Mode, Retention: cfg.Graveyard.Retention(), GraveyardMaxBytes: cfg.Graveyard.MaxBytes(),
		SizeUnit:          sizeunit.Resolve(cfg.UI.SizeUnit),
		WatchStableWindow: cfg.Watch.Stability(), WatchFileProposals: cfg.Watch.FileExpiry == "propose", SessionSummary: cfg.Hooks.SessionSummary,
		SessionCleanup: cfg.Hooks.SessionCleanup, ProposalMode: cfg.Proposals.Mode,
	}
	svc.AfterChange = syncCurrentExplorer
	if withGuard {
		svc.Docker = docker.CLI{}
		svc.Providers = DefaultProviders()
		svc.Guard = Guard(home)
		svc.Owner = auto.Owner
		svc.OwnerBatch = auto.OwnerBatch
		svc.PrepareOwners = auto.PrepareOwners
		svc.Recheck = Engine(svc).RecheckRules
	}
	return svc, nil
}

// Engine wraps the service with rule-based registration; trusted project
// rules are pinned in the data directory so edits require renewed consent.
func Engine(svc *lifecycle.Service) *auto.Engine {
	return &auto.Engine{Svc: svc, Trust: rules.TrustStore{Path: filepath.Join(svc.Store.Home, "trusted_rules.json")}}
}

// Configured takes one fresh configuration snapshot, as long-lived processes
// (resident, MCP, GUI) can outlive a configuration edit, without mutating the
// shared service. A malformed configuration stops the work.
func Configured(svc *lifecycle.Service) (*lifecycle.Service, config.Config, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, cfg, err
	}
	svc = svc.WithContext(svc.Store.Context())
	svc.Mode, svc.Retention = cfg.Graveyard.Mode, cfg.Graveyard.Retention()
	svc.GraveyardMaxBytes = cfg.Graveyard.MaxBytes()
	svc.SizeUnit = sizeunit.Resolve(cfg.UI.SizeUnit)
	svc.WatchStableWindow = cfg.Watch.Stability()
	svc.WatchFileProposals = cfg.Watch.FileExpiry == "propose"
	svc.SessionSummary = cfg.Hooks.SessionSummary
	svc.SessionCleanup = cfg.Hooks.SessionCleanup
	svc.ProposalMode = cfg.Proposals.Mode
	return svc, cfg, nil
}

func currentGraveyardMaxBytes(svc *lifecycle.Service) int64 {
	if cfg, err := config.Load(); err == nil {
		return cfg.Graveyard.MaxBytes()
	}
	return svc.GraveyardMaxBytes
}

// ReplayObservations absorbs the writes hooks queued while the ledger was
// busy, without the rest of a tick.
func ReplayObservations(svc *lifecycle.Service) error {
	svc, _, err := Configured(svc)
	if err != nil {
		return err
	}
	return Engine(svc).ReplayObservations()
}

// Tick drains hook writes before reaping, in both resident and one-shot runs.
func Tick(svc *lifecycle.Service) ([]lifecycle.Outcome, []lifecycle.GraveResult, error) {
	paused, err := Paused(svc.Store.Home)
	if err != nil || paused {
		return nil, nil, err
	}
	// Before the configuration is read: it may switch automatic registration off.
	migrateErr := migrateAutoOff(svc)
	svc, cfg, err := Configured(svc)
	if err != nil {
		return nil, nil, err
	}
	// Hooks and other processes commit ledger changes and defer the Explorer
	// refresh to this tick, whose own sweep may change nothing. Notify once
	// when the ledger or language differs from what Explorer labels were last synced
	// against; an idle tick stays silent.
	defer func() {
		if svc.AfterChange != nil && svc.Store.Context().Err() == nil && explorerStale(svc.Store.Home, cfg.UI.Language) {
			svc.AfterChange(svc)
		}
	}()
	queuedErr := Engine(svc).ReplayObservations()
	proposalErr := Engine(svc).RefreshProposals()
	// Defer Explorer refresh to svc.Tick() or this tick's trailing explorerStale
	// check so newly discovered already-expired items are not labelled and then
	// immediately unlabelled in the same tick.
	reconcileSvc := *svc
	reconcileSvc.AfterChange = nil
	watchErr := watch.Reconcile(&reconcileSvc)
	outcomes, purged, err := svc.Tick()
	if errors.Is(err, lifecycle.ErrSweepBusy) {
		err = nil // another worker owns this round; callers must not log an error
	}
	vanished, vanishedErr := svc.SettleVanished()
	if errors.Is(vanishedErr, lifecycle.ErrSweepBusy) {
		vanishedErr = nil
	}
	outcomes = append(outcomes, vanished...)
	diagnostics, diagnosticErr := svc.RegistrationLocationDiagnostics()
	diagnosticErr = errors.Join(diagnosticErr, svc.Store.Record(diagnostics...))
	// Obituary's own backups in the data directory, which nothing can bury.
	backupErr := errors.Join(svc.Store.PruneMigrationBackups(time.Now()), integrate.PruneBackups(svc.Store.Home, time.Now()))
	notifyTick(svc, cfg)
	return outcomes, purged, joinTickErrors(proposalErr, migrateErr, queuedErr, watchErr, err, vanishedErr, diagnosticErr, backupErr)
}
