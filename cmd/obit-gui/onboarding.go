//go:build windows || ((linux || darwin) && desktop)

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/gui"
)

const onboardingStateFile = "onboarding.json"

type onboardingAPI interface {
	Summary() (gui.Summary, error)
	Settings() (gui.Settings, error)
	Watches() (gui.WatchList, error)
	PlanAutostart(enabled bool) (gui.Plan, error)
	ApplyPlan(id string) (gui.PlanReceipt, error)
	SetWatch(path, lifespan, age string) (gui.WatchReply, error)
}

type onboardingRecord struct {
	Version        int       `json:"version"`
	Completed      bool      `json:"completed"`
	Skipped        bool      `json:"skipped"`
	CompletedAt    time.Time `json:"completedAt"`
	Autostart      bool      `json:"autostart"`
	WatchDownloads bool      `json:"watchDownloads"`
}

// OnboardingState describes whether the first-run 30-second wizard should open
// and provides prefilled defaults plus right-click menu readiness.
type OnboardingState struct {
	ShouldShow            bool   `json:"shouldShow"`
	Forced                bool   `json:"forced"`
	Completed             bool   `json:"completed"`
	DownloadsPath         string `json:"downloadsPath,omitempty"`
	DefaultAutostart      bool   `json:"defaultAutostart"`
	DefaultWatchDownloads bool   `json:"defaultWatchDownloads"`
	AutostartEnabled      bool   `json:"autostartEnabled"`
	DownloadsWatchExists  bool   `json:"downloadsWatchExists"`
	ContextMenuSupported  bool   `json:"contextMenuSupported"`
	ContextMenuInstalled  bool   `json:"contextMenuInstalled"`
	ContextMenuMode       string `json:"contextMenuMode,omitempty"`
	IsWindows11           bool   `json:"isWindows11"`
	DeveloperMode         bool   `json:"developerMode"`
	ShellExtPresent       bool   `json:"shellExtPresent"`
}

// OnboardingApplyRequest holds the user's chosen first-run options.
type OnboardingApplyRequest struct {
	EnableAutostart bool `json:"enableAutostart"`
	WatchDownloads  bool `json:"watchDownloads"`
}

// OnboardingApplyResult reports what was applied and any non-fatal warnings.
type OnboardingApplyResult struct {
	Completed             bool     `json:"completed"`
	AutostartApplied      bool     `json:"autostartApplied"`
	DownloadsWatchApplied bool     `json:"downloadsWatchApplied"`
	DownloadsNeedsApprove bool     `json:"downloadsNeedsApprove"`
	Warnings              []string `json:"warnings,omitempty"`
}

// Onboarding exposes first-run wizard state and one-click apply to Wails.
type Onboarding struct {
	api       onboardingAPI
	configDir string
	now       func() time.Time
	mu        sync.Mutex
	forced    bool
}

func newOnboarding(api onboardingAPI, configDir string, forced bool) *Onboarding {
	return &Onboarding{
		api:       api,
		configDir: configDir,
		now:       time.Now,
		forced:    forced,
	}
}

// Status reports whether the onboarding wizard should show and its defaults.
func (o *Onboarding) Status() (OnboardingState, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	settings, err := o.api.Settings()
	if err != nil {
		return OnboardingState{}, err
	}
	summary, err := o.api.Summary()
	if err != nil {
		return OnboardingState{}, err
	}
	watches, err := o.api.Watches()
	if err != nil {
		return OnboardingState{}, err
	}
	rec, hasRecord, err := o.readRecord()
	if err != nil {
		return OnboardingState{}, err
	}
	downloads := strings.TrimSpace(settings.Downloads)
	watchExists := hasWatchForPath(watches.Policies, downloads)
	existingUser := o.isExistingUser(settings, summary, watches.Policies)
	shouldShow := o.forced || (!hasRecord && !existingUser)
	if hasRecord && rec.Completed && !o.forced {
		shouldShow = false
	}
	return OnboardingState{
		ShouldShow:            shouldShow,
		Forced:                o.forced,
		Completed:             hasRecord && rec.Completed,
		DownloadsPath:         downloads,
		DefaultAutostart:      true,
		DefaultWatchDownloads: downloads != "",
		AutostartEnabled:      settings.Autostart,
		DownloadsWatchExists:  watchExists,
		ContextMenuSupported:  settings.Capabilities.ContextMenu,
		ContextMenuInstalled:  settings.ContextMenuInstalled,
		ContextMenuMode:       string(settings.ContextMenuMode),
		IsWindows11:           settings.IsWindows11,
		DeveloperMode:         settings.DeveloperMode,
		ShellExtPresent:       settings.ShellExtPresent,
	}, nil
}

// Complete applies the user's selected first-run choices and persists completion.
func (o *Onboarding) Complete(req OnboardingApplyRequest) (OnboardingApplyResult, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	settings, err := o.api.Settings()
	if err != nil {
		return OnboardingApplyResult{}, err
	}
	watches, err := o.api.Watches()
	if err != nil {
		return OnboardingApplyResult{}, err
	}
	res := OnboardingApplyResult{}
	if req.EnableAutostart && !settings.Autostart {
		if warn := o.enableAutostart(); warn != "" {
			res.Warnings = append(res.Warnings, warn)
		} else {
			res.AutostartApplied = true
		}
	}
	downloads := strings.TrimSpace(settings.Downloads)
	if req.WatchDownloads && downloads != "" && !hasWatchForPath(watches.Policies, downloads) {
		applied, pending, warn := o.watchDownloads(downloads)
		res.DownloadsWatchApplied = applied
		res.DownloadsNeedsApprove = pending
		if warn != "" {
			res.Warnings = append(res.Warnings, warn)
		}
	}
	rec := onboardingRecord{
		Version:        1,
		Completed:      true,
		Skipped:        false,
		CompletedAt:    o.now().UTC(),
		Autostart:      req.EnableAutostart,
		WatchDownloads: req.WatchDownloads,
	}
	if err := o.writeRecord(rec); err != nil {
		return res, err
	}
	o.forced = false
	res.Completed = true
	return res, nil
}

// Skip dismisses onboarding without changing any system or folder settings.
func (o *Onboarding) Skip() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	rec := onboardingRecord{
		Version:     1,
		Completed:   true,
		Skipped:     true,
		CompletedAt: o.now().UTC(),
	}
	if err := o.writeRecord(rec); err != nil {
		return err
	}
	o.forced = false
	return nil
}

func (o *Onboarding) enableAutostart() string {
	plan, err := o.api.PlanAutostart(true)
	if err != nil {
		return err.Error()
	}
	if len(plan.Changes) == 0 {
		return ""
	}
	receipt, err := o.api.ApplyPlan(plan.ID)
	if err != nil {
		return err.Error()
	}
	return receipt.Error
}

func (o *Onboarding) watchDownloads(path string) (applied, needsApprove bool, warning string) {
	reply, err := o.api.SetWatch(path, "30d", ledger.WatchFirstSeen)
	if err != nil {
		return false, false, err.Error()
	}
	if reply.Error != "" {
		return false, false, reply.Error
	}
	return true, reply.Policy.Consent != ledger.ConsentApproved, ""
}

func (o *Onboarding) isExistingUser(s gui.Settings, sum gui.Summary, policies []ledger.WatchPolicy) bool {
	if sum.TrackedCount > 0 || sum.GraveCount > 0 || sum.PendingGraveCount > 0 || sum.DecisionCount > 0 {
		return true
	}
	if len(policies) > 0 || s.Autostart {
		return true
	}
	if s.Lifetime != nil && (s.Lifetime.Buried > 0 || s.Lifetime.Resurrected > 0) {
		return true
	}
	if o.configDir != "" {
		if info, err := os.Stat(filepath.Join(o.configDir, "config.toml")); err == nil && info.Mode().IsRegular() {
			return true
		}
	}
	return false
}

func (o *Onboarding) recordPath() string {
	return filepath.Join(o.configDir, onboardingStateFile)
}

func (o *Onboarding) readRecord() (onboardingRecord, bool, error) {
	if o.configDir == "" {
		return onboardingRecord{}, false, nil
	}
	data, err := os.ReadFile(o.recordPath())
	if errors.Is(err, os.ErrNotExist) {
		return onboardingRecord{}, false, nil
	}
	if err != nil {
		return onboardingRecord{}, false, err
	}
	var rec onboardingRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return onboardingRecord{}, false, nil
	}
	return rec, true, nil
}

func (o *Onboarding) writeRecord(rec onboardingRecord) error {
	if o.configDir == "" {
		return fmt.Errorf("onboarding config directory is empty")
	}
	if err := os.MkdirAll(o.configDir, 0o700); err != nil {
		return err
	}
	payload, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	payload = append(payload, '\n')
	tmp, err := os.CreateTemp(o.configDir, "onboarding-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(payload); err != nil {
		tmp.Close()
		os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, o.recordPath()); err != nil {
		os.Remove(tmpPath)
		return err
	}
	return nil
}

func hasWatchForPath(policies []ledger.WatchPolicy, target string) bool {
	if target == "" {
		return false
	}
	cleanTarget := strings.ToLower(filepath.Clean(target))
	for _, p := range policies {
		if strings.ToLower(filepath.Clean(p.Path)) == cleanTarget {
			return true
		}
		for _, alias := range p.Aliases {
			if strings.ToLower(filepath.Clean(alias)) == cleanTarget {
				return true
			}
		}
	}
	return false
}
