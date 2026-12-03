//go:build windows || ((linux || darwin) && desktop)

package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/gui"
)

type fakeOnboardingAPI struct {
	summary          gui.Summary
	settings         gui.Settings
	watches          gui.WatchList
	autostartPlanErr error
	autostartApply   bool
	watchCalled      bool
	watchPath        string
	watchLifespan    string
	watchAge         string
	watchErr         error
	watchReplyErr    string
}

func (f *fakeOnboardingAPI) Summary() (gui.Summary, error)   { return f.summary, nil }
func (f *fakeOnboardingAPI) Settings() (gui.Settings, error) { return f.settings, nil }
func (f *fakeOnboardingAPI) Watches() (gui.WatchList, error) { return f.watches, nil }
func (f *fakeOnboardingAPI) PlanAutostart(enabled bool) (gui.Plan, error) {
	if f.autostartPlanErr != nil {
		return gui.Plan{}, f.autostartPlanErr
	}
	if !enabled {
		return gui.Plan{ID: "off"}, nil
	}
	return gui.Plan{ID: "auto-1", Action: "autostart", Changes: []gui.ChangePreview{{Target: "Run", After: "obitd"}}}, nil
}
func (f *fakeOnboardingAPI) ApplyPlan(id string) (gui.PlanReceipt, error) {
	if id == "auto-1" {
		f.autostartApply = true
		f.settings.Autostart = true
		return gui.PlanReceipt{Receipt: gui.Receipt{Action: "autostart", Changed: true}}, nil
	}
	return gui.PlanReceipt{}, errors.New("unexpected plan")
}
func (f *fakeOnboardingAPI) SetWatch(path, lifespan, age string) (gui.WatchReply, error) {
	f.watchCalled = true
	f.watchPath, f.watchLifespan, f.watchAge = path, lifespan, age
	if f.watchErr != nil {
		return gui.WatchReply{}, f.watchErr
	}
	if f.watchReplyErr != "" {
		return gui.WatchReply{Error: f.watchReplyErr}, nil
	}
	policy := ledger.WatchPolicy{ID: 1, Path: path, Lifespan: lifespan, Age: age, Consent: "pending"}
	f.watches.Policies = append(f.watches.Policies, policy)
	return gui.WatchReply{Policy: policy}, nil
}

func TestOnboardingShowsForFreshUserAndAppliesDefaults(t *testing.T) {
	cfgDir := t.TempDir()
	downloads := filepath.Join(t.TempDir(), "Downloads")
	fake := &fakeOnboardingAPI{
		settings: gui.Settings{
			Capabilities: gui.Capabilities{ContextMenu: true},
			Downloads:    downloads,
			IsWindows11:  true,
		},
	}
	o := newOnboarding(fake, cfgDir, false)
	o.now = func() time.Time { return time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC) }

	st, err := o.Status()
	if err != nil {
		t.Fatal(err)
	}
	if !st.ShouldShow || !st.DefaultAutostart || !st.DefaultWatchDownloads || st.DownloadsPath != downloads {
		t.Fatalf("unexpected fresh state: %+v", st)
	}

	res, err := o.Complete(OnboardingApplyRequest{EnableAutostart: true, WatchDownloads: true})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Completed || !res.AutostartApplied || !res.DownloadsWatchApplied || !res.DownloadsNeedsApprove || len(res.Warnings) != 0 {
		t.Fatalf("unexpected complete result: %+v", res)
	}
	if !fake.autostartApply || !fake.watchCalled || fake.watchPath != downloads || fake.watchLifespan != "30d" || fake.watchAge != ledger.WatchFirstSeen {
		t.Fatalf("unexpected backend calls: autostart=%t watch=%t path=%q span=%q age=%q", fake.autostartApply, fake.watchCalled, fake.watchPath, fake.watchLifespan, fake.watchAge)
	}

	after, err := o.Status()
	if err != nil {
		t.Fatal(err)
	}
	if after.ShouldShow || !after.Completed {
		t.Fatalf("wizard should not reappear after completion: %+v", after)
	}
}

func TestOnboardingSkipsExistingUsersQuietly(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, cfgDir string, fake *fakeOnboardingAPI)
	}{
		{
			name: "existing config.toml",
			setup: func(t *testing.T, cfgDir string, _ *fakeOnboardingAPI) {
				if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte("[graveyard]\nretention_days = 7\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "existing tracked item",
			setup: func(_ *testing.T, _ string, fake *fakeOnboardingAPI) {
				fake.summary.TrackedCount = 1
			},
		},
		{
			name: "existing watch policy",
			setup: func(_ *testing.T, _ string, fake *fakeOnboardingAPI) {
				fake.watches.Policies = []ledger.WatchPolicy{{ID: 1, Path: `C:\tmp`}}
			},
		},
		{
			name: "existing autostart",
			setup: func(_ *testing.T, _ string, fake *fakeOnboardingAPI) {
				fake.settings.Autostart = true
			},
		},
		{
			name: "existing lifetime history",
			setup: func(_ *testing.T, _ string, fake *fakeOnboardingAPI) {
				fake.settings.Lifetime = &gui.Lifetime{Buried: 3}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfgDir := t.TempDir()
			fake := &fakeOnboardingAPI{}
			tc.setup(t, cfgDir, fake)

			o := newOnboarding(fake, cfgDir, false)
			st, err := o.Status()
			if err != nil {
				t.Fatal(err)
			}
			if st.ShouldShow {
				t.Fatalf("existing user (%s) should not be interrupted: %+v", tc.name, st)
			}

			forced := newOnboarding(fake, cfgDir, true)
			fst, err := forced.Status()
			if err != nil {
				t.Fatal(err)
			}
			if !fst.ShouldShow || !fst.Forced {
				t.Fatalf("--onboarding preview must show even for existing user (%s): %+v", tc.name, fst)
			}
		})
	}
}

func TestOnboardingSkipLeavesSettingsUntouchedAndPersists(t *testing.T) {
	cfgDir := t.TempDir()
	fake := &fakeOnboardingAPI{settings: gui.Settings{Downloads: `C:\Users\demo\Downloads`}}
	o := newOnboarding(fake, cfgDir, true)

	if err := o.Skip(); err != nil {
		t.Fatal(err)
	}
	if fake.autostartApply || fake.watchCalled {
		t.Fatal("Skip must not modify autostart or folder policies")
	}
	st, err := o.Status()
	if err != nil {
		t.Fatal(err)
	}
	if st.ShouldShow || !st.Completed {
		t.Fatalf("Skip must persist dismissal: %+v", st)
	}
}

func TestOnboardingCompleteRecordsWarningsWithoutBlockingCompletion(t *testing.T) {
	cfgDir := t.TempDir()
	fake := &fakeOnboardingAPI{
		settings:         gui.Settings{Downloads: `C:\Users\demo\Downloads`},
		autostartPlanErr: errors.New("registry unavailable"),
		watchReplyErr:    "cannot watch folder",
	}
	o := newOnboarding(fake, cfgDir, false)
	res, err := o.Complete(OnboardingApplyRequest{EnableAutostart: true, WatchDownloads: true})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Completed || res.AutostartApplied || res.DownloadsWatchApplied || len(res.Warnings) != 2 {
		t.Fatalf("unexpected partial warning result: %+v", res)
	}
}
