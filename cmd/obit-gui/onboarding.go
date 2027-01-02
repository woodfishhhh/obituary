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
	PlanContextMenu(enabled bool) (gui.Plan, error)
	ApplyPlan(id string) (gui.PlanReceipt, error)
	SetWatch(path, lifespan, age string) (gui.WatchReply, error)
	SetWatchApproved(path, lifespan, age string) (gui.WatchReply, error)
}

type onboardingRecord struct {
	Version        int       `json:"version"`
	Completed      bool      `json:"completed"`
	Skipped        bool      `json:"skipped"`
	CompletedAt    time.Time `json:"completedAt"`
	Autostart      bool      `json:"autostart"`
	ContextMenu    bool      `json:"contextMenu,omitempty"`
	WatchDownloads bool      `json:"watchDownloads"`
	WatchDesktop   bool      `json:"watchDesktop,omitempty"`
}

// OnboardingState describes whether the first-run 30-second wizard should open
// and provides prefilled defaults plus right-click menu readiness.
type OnboardingState struct {
	Platform              string `json:"platform,omitempty"`
	ShouldShow            bool   `json:"shouldShow"`
	Forced                bool   `json:"forced"`
	Completed             bool   `json:"completed"`
	DownloadsPath         string `json:"downloadsPath,omitempty"`
	DesktopPath           string `json:"desktopPath,omitempty"`
	DefaultAutostart      bool   `json:"defaultAutostart"`
	DefaultContextMenu    bool   `json:"defaultContextMenu"`
	DefaultWatchDownloads bool   `json:"defaultWatchDownloads"`
	DefaultWatchDesktop   bool   `json:"defaultWatchDesktop"`
	AutostartEnabled      bool   `json:"autostartEnabled"`
	DownloadsWatchExists  bool   `json:"downloadsWatchExists"`
	DesktopWatchExists    bool   `json:"desktopWatchExists"`
	ContextMenuSupported  bool   `json:"contextMenuSupported"`
	ContextMenuInstalled  bool   `json:"contextMenuInstalled"`
	ContextMenuMode       string `json:"contextMenuMode,omitempty"`
	IsWindows11           bool   `json:"isWindows11"`
	DeveloperMode         bool   `json:"developerMode"`
	ShellExtPresent       bool   `json:"shellExtPresent"`
}

// OnboardingApplyRequest holds the user's chosen first-run options.
type OnboardingApplyRequest struct {
	EnableAutostart   bool `json:"enableAutostart"`
	EnableContextMenu bool `json:"enableContextMenu"`
	WatchDownloads    bool `json:"watchDownloads"`
	WatchDesktop      bool `json:"watchDesktop"`
}

// OnboardingApplyResult reports what was applied and any non-fatal warnings.
type OnboardingApplyResult struct {
	Completed             bool     `json:"completed"`
	AutostartApplied      bool     `json:"autostartApplied"`
	ContextMenuApplied    bool     `json:"contextMenuApplied"`
	DownloadsWatchApplied bool     `json:"downloadsWatchApplied"`
	DownloadsNeedsApprove bool     `json:"downloadsNeedsApprove"`
	DesktopWatchApplied   bool     `json:"desktopWatchApplied"`
	DesktopNeedsApprove   bool     `json:"desktopNeedsApprove"`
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
// Returning users who already completed onboarding or have an existing
// config.toml return immediately without triggering Settings/Summary/Watches
// I/O on cold start.
func (o *Onboarding) Status() (OnboardingState, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	rec, hasRecord, err := o.readRecord()
	if err != nil {
		return OnboardingState{}, err
	}
	if fast, ok := o.fastSkipStatus(rec, hasRecord); ok {
		return fast, nil
	}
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
	return o.buildOnboardingState(rec, hasRecord, settings, summary, watches.Policies), nil
}

func (o *Onboarding) buildOnboardingState(rec onboardingRecord, hasRecord bool, settings gui.Settings, summary gui.Summary, policies []ledger.WatchPolicy) OnboardingState {
	downloads := strings.TrimSpace(settings.Downloads)
	desktop := strings.TrimSpace(settings.Desktop)
	existingUser := o.isExistingUser(settings, summary, policies)
	shouldShow := o.forced || (!hasRecord && !existingUser)
	if hasRecord && rec.Completed && !o.forced {
		shouldShow = false
	}
	return OnboardingState{
		Platform:              settings.Capabilities.Platform,
		ShouldShow:            shouldShow,
		Forced:                o.forced,
		Completed:             hasRecord && rec.Completed,
		DownloadsPath:         downloads,
		DesktopPath:           desktop,
		DefaultAutostart:      true,
		DefaultContextMenu:    settings.Capabilities.ContextMenu,
		DefaultWatchDownloads: downloads != "",
		DefaultWatchDesktop:   false,
		AutostartEnabled:      settings.Autostart,
		DownloadsWatchExists:  hasWatchForPath(policies, downloads),
		DesktopWatchExists:    hasWatchForPath(policies, desktop),
		ContextMenuSupported:  settings.Capabilities.ContextMenu,
		ContextMenuInstalled:  settings.ContextMenuInstalled,
		ContextMenuMode:       string(settings.ContextMenuMode),
		IsWindows11:           settings.IsWindows11,
		DeveloperMode:         settings.DeveloperMode,
		ShellExtPresent:       settings.ShellExtPresent,
	}
}

func (o *Onboarding) fastSkipStatus(rec onboardingRecord, hasRecord bool) (OnboardingState, bool) {
	if o.forced {
		return OnboardingState{}, false
	}
	if hasRecord && rec.Completed {
		return OnboardingState{ShouldShow: false, Completed: true}, true
	}
	if !hasRecord && o.hasConfigFile() {
		return OnboardingState{ShouldShow: false, Completed: false}, true
	}
	return OnboardingState{}, false
}

func (o *Onboarding) hasConfigFile() bool {
	if o.configDir == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(o.configDir, "config.toml"))
	return err == nil && info.Mode().IsRegular()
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
	res := o.applyOnboardingChoices(req, settings, watches.Policies)
	rec := onboardingRecord{
		Version:        1,
		Completed:      true,
		Skipped:        false,
		CompletedAt:    o.now().UTC(),
		Autostart:      req.EnableAutostart,
		ContextMenu:    req.EnableContextMenu,
		WatchDownloads: req.WatchDownloads,
		WatchDesktop:   req.WatchDesktop,
	}
	if err := o.writeRecord(rec); err != nil {
		return res, err
	}
	o.forced = false
	res.Completed = true
	return res, nil
}

func (o *Onboarding) applyOnboardingChoices(req OnboardingApplyRequest, settings gui.Settings, policies []ledger.WatchPolicy) OnboardingApplyResult {
	res := OnboardingApplyResult{}
	if req.EnableAutostart && !settings.Autostart {
		if warn := o.enableAutostart(); warn != "" {
			res.Warnings = append(res.Warnings, warn)
		} else {
			res.AutostartApplied = true
		}
	}
	if req.EnableContextMenu && settings.Capabilities.ContextMenu && (!settings.ContextMenuInstalled || !settings.ContextMenuCurrent) {
		if warn := o.enableContextMenu(); warn != "" {
			res.Warnings = append(res.Warnings, warn)
		} else {
			res.ContextMenuApplied = true
		}
	}
	res.DownloadsWatchApplied, res.DownloadsNeedsApprove = o.applyOnboardingWatch(req.WatchDownloads, settings.Downloads, "30d", policies, &res.Warnings)
	res.DesktopWatchApplied, res.DesktopNeedsApprove = o.applyOnboardingWatch(req.WatchDesktop, settings.Desktop, "14d", policies, &res.Warnings)
	return res
}

func (o *Onboarding) applyOnboardingWatch(enabled bool, rawPath, lifespan string, policies []ledger.WatchPolicy, warnings *[]string) (applied, needsApprove bool) {
	path := strings.TrimSpace(rawPath)
	if !enabled || path == "" || hasWatchForPath(policies, path) {
		return false, false
	}
	applied, needsApprove, warn := o.watchApproved(path, lifespan)
	if warn != "" {
		*warnings = append(*warnings, warn)
	}
	return applied, needsApprove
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

func (o *Onboarding) enableContextMenu() string {
	plan, err := o.api.PlanContextMenu(true)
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

func (o *Onboarding) watchApproved(path, lifespan string) (applied, needsApprove bool, warning string) {
	reply, err := o.api.SetWatchApproved(path, lifespan, ledger.WatchFirstSeen)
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
