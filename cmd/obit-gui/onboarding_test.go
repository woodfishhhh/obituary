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

type fakeWatchCall struct {
	path     string
	lifespan string
	age      string
	approved bool
}

type fakeOnboardingAPI struct {
	summary            gui.Summary
	settings           gui.Settings
	watches            gui.WatchList
	autostartPlanErr   error
	autostartApply     bool
	contextMenuPlanErr error
	contextMenuApply   bool
	watchCalls         []fakeWatchCall
	watchErr           error
	watchReplyErr      string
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
func (f *fakeOnboardingAPI) PlanContextMenu(enabled bool) (gui.Plan, error) {
	if f.contextMenuPlanErr != nil {
		return gui.Plan{}, f.contextMenuPlanErr
	}
	if !enabled {
		return gui.Plan{ID: "menu-off"}, nil
	}
	return gui.Plan{ID: "menu-1", Action: "contextMenu", Changes: []gui.ChangePreview{{Target: "Menu", After: "FileTomb"}}}, nil
}
func (f *fakeOnboardingAPI) ApplyPlan(id string) (gui.PlanReceipt, error) {
	switch id {
	case "auto-1":
		f.autostartApply = true
		f.settings.Autostart = true
		return gui.PlanReceipt{Receipt: gui.Receipt{Action: "autostart", Changed: true}}, nil
	case "menu-1":
		f.contextMenuApply = true
		f.settings.ContextMenuInstalled = true
		f.settings.ContextMenuCurrent = true
		return gui.PlanReceipt{Receipt: gui.Receipt{Action: "contextMenu", Changed: true}}, nil
	default:
		return gui.PlanReceipt{}, errors.New("unexpected plan")
	}
}
func (f *fakeOnboardingAPI) SetWatch(path, lifespan, age string) (gui.WatchReply, error) {
	return f.recordWatch(path, lifespan, age, false)
}
func (f *fakeOnboardingAPI) SetWatchApproved(path, lifespan, age string) (gui.WatchReply, error) {
	return f.recordWatch(path, lifespan, age, true)
}
func (f *fakeOnboardingAPI) recordWatch(path, lifespan, age string, approved bool) (gui.WatchReply, error) {
	f.watchCalls = append(f.watchCalls, fakeWatchCall{path: path, lifespan: lifespan, age: age, approved: approved})
	if f.watchErr != nil {
		return gui.WatchReply{}, f.watchErr
	}
	if f.watchReplyErr != "" {
		return gui.WatchReply{Error: f.watchReplyErr}, nil
	}
	consent := "pending"
	var approvedRev int64
	if approved {
		consent = ledger.ConsentApproved
		approvedRev = 1
	}
	policy := ledger.WatchPolicy{ID: int64(len(f.watchCalls)), Rev: 1, ApprovedRev: approvedRev, Path: path, Lifespan: lifespan, Age: age, Consent: consent}
	f.watches.Policies = append(f.watches.Policies, policy)
	return gui.WatchReply{Policy: policy}, nil
}

func TestOnboardingShowsForFreshUserAndAppliesDefaults(t *testing.T) {
	cfgDir := t.TempDir()
	downloads := filepath.Join(t.TempDir(), "Downloads")
	desktop := filepath.Join(t.TempDir(), "Desktop")
	fake := &fakeOnboardingAPI{
		settings: gui.Settings{
			Capabilities: gui.Capabilities{ContextMenu: true},
			Downloads:    downloads,
			Desktop:      desktop,
			IsWindows11:  true,
		},
	}
	o := newOnboarding(fake, cfgDir, false)
	o.now = func() time.Time { return time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC) }

	st, err := o.Status()
	if err != nil {
		t.Fatal(err)
	}
	if !st.ShouldShow || !st.DefaultAutostart || !st.DefaultContextMenu || !st.DefaultWatchDownloads || st.DefaultWatchDesktop || st.DownloadsPath != downloads || st.DesktopPath != desktop {
		t.Fatalf("unexpected fresh state: %+v", st)
	}

	res, err := o.Complete(OnboardingApplyRequest{
		EnableAutostart:   true,
		EnableContextMenu: true,
		WatchDownloads:    true,
		WatchDesktop:      true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Completed || !res.AutostartApplied || !res.ContextMenuApplied ||
		!res.DownloadsWatchApplied || res.DownloadsNeedsApprove ||
		!res.DesktopWatchApplied || res.DesktopNeedsApprove || len(res.Warnings) != 0 {
		t.Fatalf("unexpected complete result: %+v", res)
	}
	if !fake.autostartApply || !fake.contextMenuApply || len(fake.watchCalls) != 2 {
		t.Fatalf("unexpected backend calls: autostart=%t menu=%t watches=%+v", fake.autostartApply, fake.contextMenuApply, fake.watchCalls)
	}
	if fake.watchCalls[0] != (fakeWatchCall{path: downloads, lifespan: "30d", age: ledger.WatchFirstSeen, approved: true}) ||
		fake.watchCalls[1] != (fakeWatchCall{path: desktop, lifespan: "14d", age: ledger.WatchFirstSeen, approved: true}) {
		t.Fatalf("unexpected watch calls: %+v", fake.watchCalls)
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
	if fake.autostartApply || fake.contextMenuApply || len(fake.watchCalls) != 0 {
		t.Fatal("Skip must not modify autostart, context menu or folder policies")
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
		settings: gui.Settings{
			Capabilities: gui.Capabilities{ContextMenu: true},
			Downloads:    `C:\Users\demo\Downloads`,
		},
		autostartPlanErr:   errors.New("registry unavailable"),
		contextMenuPlanErr: errors.New("shell menu unavailable"),
		watchReplyErr:      "cannot watch folder",
	}
	o := newOnboarding(fake, cfgDir, false)
	res, err := o.Complete(OnboardingApplyRequest{EnableAutostart: true, EnableContextMenu: true, WatchDownloads: true})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Completed || res.AutostartApplied || res.ContextMenuApplied || res.DownloadsWatchApplied || len(res.Warnings) != 3 {
		t.Fatalf("unexpected partial warning result: %+v", res)
	}
}
