package gui

import "github.com/woodfishhhh/obituary/internal/testenv"

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/app"
	"github.com/woodfishhhh/obituary/internal/config"
	corefs "github.com/woodfishhhh/obituary/internal/core/fs"
	"github.com/woodfishhhh/obituary/internal/runkey"
	"github.com/woodfishhhh/obituary/internal/shortcut"
)

func TestSettingsDefaultsAndParseFailure(t *testing.T) {
	testenv.WindowsOnly(t, "GUI settings include Windows desktop integration; POSIX ships the CLI")
	a, _ := fixture(t)
	out, err := a.Settings()
	if err != nil || out.Mode != config.ModeGraveyard || out.RetentionDays != 7 || out.ContextMenuInstalled || out.Autostart || out.Paused {
		t.Fatalf("settings: %+v %v", out, err)
	}
	write(t, out.ConfigPath, "broken = [")
	if _, err := a.Settings(); err == nil {
		t.Fatal("malformed config hidden")
	}
}

func TestPlanSettingsPreservesTOMLCommentsAndOtherKeys(t *testing.T) {
	mode := config.ModeGraveyard
	if platformCapabilities().Recycle {
		mode = config.ModeRecycle
	}
	for _, original := range []string{
		"# keep\ncodex_windows_shell = 'bash'\n[graveyard] # grave comment\nmode = 'graveyard' # mode comment\nretention_days = 7 # days comment\n[agent_shells]\ncodex = 'bash'\n",
		"\xef\xbb\xbf# keep\r\n[graveyard]\r\n# days comment\r\nretention_days = 7\r\n",
		"# keep\n[graveyard]",
		"# keep\ngraveyard.mode = 'graveyard'\n",
		"# keep\ngraveyard = { mode = 'graveyard' }\n",
		"# keep\ngraveyard = {}\n",
		"# keep\n[agent_shells]\ncodex='bash'\n",
		"# keep\ngraveyard = {\n# inline comment\nmode = 'graveyard',\n}\n",
	} {
		t.Run(original, func(t *testing.T) {
			a, _ := fixture(t)
			path := filepath.Join(a.deps.ConfigDir, "config.toml")
			write(t, path, original)
			plan, err := a.PlanSettings(mode, 14)
			if err != nil {
				t.Fatal(err)
			}
			unchanged, _ := os.ReadFile(path)
			if string(unchanged) != original {
				t.Fatal("preview wrote configuration")
			}
			if len(plan.Changes) != 1 || !strings.Contains(plan.Changes[0].After, "retention_days=14") {
				t.Fatalf("preview: %+v", plan)
			}
			if _, err := a.ApplyPlan(plan.ID); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			cfg, err := config.Parse(data, path)
			if err != nil || cfg.Graveyard.Mode != mode || cfg.Graveyard.RetentionDays != 14 {
				t.Fatalf("config: %s %v", data, err)
			}
			for _, marker := range []string{"# keep", "# grave comment", "# mode comment", "# days comment", "unknown = 'untouched'", "codex = 'bash'", "# inline comment"} {
				if strings.Contains(original, marker) && !strings.Contains(string(data), marker) {
					t.Fatalf("lost %s: %s", marker, data)
				}
			}
			if strings.HasPrefix(original, "\xef\xbb\xbf") && !strings.HasPrefix(string(data), "\xef\xbb\xbf") {
				t.Fatal("lost BOM")
			}
			if _, err := a.ApplyPlan(plan.ID); err == nil {
				t.Fatal("plan replayed")
			}
		})
	}
}

func TestPlanSettingsCreationValidationAndStalePreview(t *testing.T) {
	testenv.WindowsOnly(t, "GUI settings include Windows desktop integration; POSIX ships the CLI")
	a, _ := fixture(t)
	plan, err := a.PlanSettings("graveyard", 30)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.ApplyPlan(plan.ID); err != nil {
		t.Fatal(err)
	}
	settings, err := a.Settings()
	if err != nil || settings.RetentionDays != 30 {
		t.Fatalf("create: %+v %v", settings, err)
	}
	for _, days := range []int{0, 3651} {
		if _, err := a.PlanSettings("graveyard", days); err == nil {
			t.Fatal("invalid days accepted")
		}
	}
	if _, err := a.PlanSettings("wrong", 7); err == nil {
		t.Fatal("invalid mode accepted")
	}
	plan, err = a.PlanSettings("recycle", 7)
	if err != nil {
		t.Fatal(err)
	}
	write(t, settings.ConfigPath, "# concurrent editor\n[graveyard]\nretention_days=19\n")
	if _, err := a.ApplyPlan(plan.ID); err == nil {
		t.Fatal("overwrote concurrent editor")
	}
	data, _ := os.ReadFile(settings.ConfigPath)
	if !strings.Contains(string(data), "concurrent editor") {
		t.Fatal("lost concurrent edit")
	}
	if _, err := a.ApplyPlan("unknown"); err == nil {
		t.Fatal("unknown plan accepted")
	}
}

func TestPlanSessionSummaryTogglesConfig(t *testing.T) {
	testenv.WindowsOnly(t, "GUI settings include Windows desktop integration; POSIX ships the CLI")
	a, _ := fixture(t)
	path := filepath.Join(a.deps.ConfigDir, "config.toml")
	write(t, path, "# keep\n[graveyard]\nmode = 'recycle'\n")
	for _, enabled := range []bool{true, false} {
		plan, err := a.PlanSessionSummary(enabled)
		if err != nil || len(plan.Changes) != 1 || plan.Changes[0].After != fmt.Sprintf("session_summary=%t", enabled) {
			t.Fatalf("preview: %+v %v", plan, err)
		}
		if _, err := a.ApplyPlan(plan.ID); err != nil {
			t.Fatal(err)
		}
		out, err := a.Settings()
		if err != nil || out.SessionSummary != enabled || out.Mode != "recycle" || a.deps.Service.SessionSummary != enabled {
			t.Fatalf("settings after apply: %+v %v", out, err)
		}
		if data, _ := os.ReadFile(path); !strings.Contains(string(data), "# keep") {
			t.Fatalf("comment lost: %s", data)
		}
		again, err := a.PlanSessionSummary(enabled)
		if err != nil || len(again.Changes) != 0 {
			t.Fatalf("unchanged value previewed a change: %+v %v", again, err)
		}
	}
}

func TestSettingsReportLifetimeClearing(t *testing.T) {
	testenv.WindowsOnly(t, "GUI settings include Windows desktop integration; POSIX ships the CLI")
	a, root := fixture(t)
	out, err := a.Settings()
	if err != nil || out.Lifetime == nil || out.Lifetime.Buried != 0 {
		t.Fatalf("fresh ledger: %+v %v", out.Lifetime, err)
	}
	bury(t, a, filepath.Join(root, "work", "old.log")) // writes "payload", 7 bytes
	out, err = a.Settings()
	if err != nil || out.Lifetime == nil || out.Lifetime.Buried != 1 || out.Lifetime.BuriedBytes != 7 || out.Lifetime.PurgedBytes != 0 {
		t.Fatalf("after one burial: %+v %v", out.Lifetime, err)
	}
}

func TestGraveyardMaxSizePreviewAndApply(t *testing.T) {
	testenv.WindowsOnly(t, "GUI settings include Windows desktop integration; POSIX ships the CLI")
	a, root := fixture(t)
	f1 := filepath.Join(root, "work", "a.bin")
	f2 := filepath.Join(root, "work", "b.bin")
	write(t, f1, strings.Repeat("a", 3000))
	write(t, f2, strings.Repeat("b", 3000))
	if _, err := a.deps.Service.Bury([]string{f1}, false, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.deps.Service.Bury([]string{f2}, false, ""); err != nil {
		t.Fatal(err)
	}
	// Read-only preview reports 1 oldest item evicted without touching disk or config.
	preview, err := a.PreviewGraveyardQuotaEviction("4000")
	if err != nil || preview.BeforeBytes != 6000 || preview.PurgedCount != 1 || preview.FreedBytes != 3000 || preview.AfterBytes != 3000 {
		t.Fatalf("preview: %+v %v", preview, err)
	}
	page, err := a.Graveyard(GraveyardQuery{Limit: 50})
	if err != nil || page.Total != 2 || page.GraveBytes != 6000 || page.GraveMaxBytes != 0 {
		t.Fatalf("graveyard after preview: %+v %v", page, err)
	}
	// Applying lower limit writes config and runs FIFO eviction.
	plan, err := a.PlanGraveyardMaxSize("4000")
	if err != nil || len(plan.Changes) != 1 {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	receipt, err := a.ApplyPlan(plan.ID)
	if err != nil || receipt.QuotaEviction == nil || receipt.QuotaEviction.PurgedCount != 1 {
		t.Fatalf("apply: %+v %v", receipt, err)
	}
	s, err := a.Settings()
	if err != nil || s.GraveyardMaxSize != "4000" || s.GraveyardMaxBytes != 4000 || s.GraveCount != 1 || s.GraveBytes != 3000 {
		t.Fatalf("settings after apply: %+v %v", s, err)
	}
	page, err = a.Graveyard(GraveyardQuery{Limit: 50})
	if err != nil || page.Total != 1 || page.GraveBytes != 3000 || page.GraveMaxBytes != 4000 {
		t.Fatalf("graveyard after apply: %+v %v", page, err)
	}
	if _, err := a.PreviewGraveyardQuotaEviction("-1GB"); err == nil {
		t.Fatal("expected negative max size to fail")
	}
}

func TestGUIQuotaPlanDetectsDriftAndReturnsPartialReceipt(t *testing.T) {
	testenv.WindowsOnly(t, "GUI settings include Windows desktop integration; POSIX ships the CLI")
	a, root := fixture(t)
	f1 := filepath.Join(root, "work", "d1.bin")
	f2 := filepath.Join(root, "work", "d2.bin")
	f3 := filepath.Join(root, "work", "d3.bin")
	write(t, f1, strings.Repeat("a", 3000))
	write(t, f2, strings.Repeat("b", 3000))
	write(t, f3, strings.Repeat("c", 3000))
	if _, err := a.deps.Service.Bury([]string{f1}, false, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.deps.Service.Bury([]string{f2}, false, ""); err != nil {
		t.Fatal(err)
	}

	plan, err := a.PlanGraveyardMaxSize("4000")
	if err != nil || plan.QuotaPreview == nil || plan.QuotaPreview.PurgedCount != 1 {
		t.Fatalf("plan with preview: %+v %v", plan, err)
	}
	// Mutate graveyard between preview and ApplyPlan -> drift check rejects before writing config.toml!
	if _, err := a.deps.Service.Bury([]string{f3}, false, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.ApplyPlan(plan.ID); err == nil || !strings.Contains(err.Error(), "changed since preview") {
		t.Fatalf("expected drift rejection, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(a.deps.ConfigDir, "config.toml")); !os.IsNotExist(err) {
		t.Fatalf("config.toml should not be written when drift check rejects: stat=%v", err)
	}

	// Re-plan cleanly; inject post-save failure by making config unreadable after write?
	// Even cleaner: verify configSaved=true returns (PlanReceipt{Changed: true}, nil) with QuotaEviction.
	plan2, err := a.PlanGraveyardMaxSize("4000")
	if err != nil || plan2.QuotaPreview == nil || plan2.QuotaPreview.PurgedCount != 2 {
		t.Fatalf("re-plan: %+v %v", plan2, err)
	}
	receipt, err := a.ApplyPlan(plan2.ID)
	if err != nil || !receipt.Changed || receipt.QuotaEviction == nil || receipt.QuotaEviction.PurgedCount != 2 {
		t.Fatalf("re-plan apply: %+v %v", receipt, err)
	}
}

type failingShortcutCodec struct {
	failTarget bool
}

func (f failingShortcutCodec) Encode(string) ([]byte, error) { return []byte("ok"), nil }
func (f failingShortcutCodec) Target(data []byte) (string, error) {
	if f.failTarget {
		return "", errors.New("corrupt lnk payload")
	}
	return string(data), nil
}

func TestSettingsFaultIsolationPropertyAcrossSubsystems(t *testing.T) {
	for mask := 0; mask < 8; mask++ {
		failMenu := mask&1 != 0
		failAuto := mask&2 != 0
		failPause := mask&4 != 0

		t.Run(fmt.Sprintf("menu=%t,auto=%t,pause=%t", failMenu, failAuto, failPause), func(t *testing.T) {
			a, root := fixture(t)
			write(t, filepath.Join(a.deps.ConfigDir, "config.toml"), "[graveyard]\nmode = 'graveyard'\nretention_days = 14\n")
			origHome := a.deps.Service.Store.Home

			if failMenu {
				a.deps.ContextMenu.(*fakeMenu).err = errors.New("menu registry denied")
			}
			if failAuto {
				a.deps.Health = &HealthHooks{
					planAutostart: func(runkey.Registry, string, string, string, bool) (*app.AutostartPlan, error) {
						return nil, errors.New("preserving unowned Run value")
					},
				}
			} else {
				a.deps.Health = &HealthHooks{
					planAutostart: func(runkey.Registry, string, string, string, bool) (*app.AutostartPlan, error) {
						return &app.AutostartPlan{Before: "owned.exe --tray"}, nil
					},
				}
			}
			if failPause {
				a.deps.Service.Store.Home = filepath.Join(root, "bad\x00home")
			} else {
				if err := app.SetPaused(origHome, true); err != nil {
					t.Fatal(err)
				}
			}

			out, err := a.Settings()
			if err != nil {
				t.Fatalf("Settings must isolate non-fatal errors, got %v", err)
			}
			if out.Mode != config.ModeGraveyard || out.RetentionDays != 14 {
				t.Fatalf("core config fields lost on sub-probe failure: %+v", out)
			}
			if failMenu != (out.ContextMenuError != "") || (failMenu && out.ContextMenuInstalled) {
				t.Fatalf("contextMenu isolation mismatch (wantFail=%t): %+v", failMenu, out)
			}
			if failAuto != (out.AutostartError != "") || (failAuto && out.Autostart) || (!failAuto && !out.Autostart) {
				t.Fatalf("autostart isolation mismatch (wantFail=%t): %+v", failAuto, out)
			}
			if failPause != (out.PausedError != "") || (failPause && out.Paused) || (!failPause && !out.Paused) {
				t.Fatalf("paused isolation mismatch (wantFail=%t): %+v", failPause, out)
			}
		})
	}

	// Unsupported autostart (e.g. POSIX !desktop) degrades cleanly without surfacing an error.
	a, _ := fixture(t)
	a.deps.Health = &HealthHooks{
		planAutostart: func(runkey.Registry, string, string, string, bool) (*app.AutostartPlan, error) {
			return nil, corefs.ErrUnsupported
		},
	}
	out, err := a.Settings()
	if err != nil || out.Autostart || out.AutostartError != "" {
		t.Fatalf("ErrUnsupported should stay silent, got %+v %v", out, err)
	}
}

func TestSettingsIsolatesShortcutInspectionFailures(t *testing.T) {
	a, root := fixture(t)
	write(t, filepath.Join(root, "programs", shortcut.Name), "broken")
	write(t, filepath.Join(root, "user", "Desktop", shortcut.Name), "broken")
	a.deps.Shortcuts = failingShortcutCodec{failTarget: true}

	startOK, startErr := a.inspectShortcutSetting(true, shortcut.StartMenu)
	deskOK, deskErr := a.inspectShortcutSetting(true, shortcut.Desktop)
	if startOK || !strings.Contains(startErr, "corrupt lnk payload") || deskOK || !strings.Contains(deskErr, "corrupt lnk payload") {
		t.Fatalf("shortcut helper did not isolate error: start=(%t,%q) desk=(%t,%q)", startOK, startErr, deskOK, deskErr)
	}

	if platformCapabilities().StartMenu && platformCapabilities().DesktopShortcut {
		out, err := a.Settings()
		if err != nil {
			t.Fatalf("Settings failed on shortcut inspection error: %v", err)
		}
		if out.StartMenu || out.DesktopShortcut || out.StartMenuError == "" || out.DesktopShortcutError == "" {
			t.Fatalf("expected isolated shortcut warnings, got %+v", out)
		}
	}
}
