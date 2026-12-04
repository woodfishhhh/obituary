//go:build windows || ((linux || darwin) && desktop)

package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/gui"
)

func TestOnboardingResetRemovesMarkerAndRearmsWizard(t *testing.T) {
	cfgDir := t.TempDir()
	cfgPath := filepath.Join(cfgDir, "config.toml")
	if err := os.WriteFile(cfgPath, []byte("[graveyard]\nretention_days = 7\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	fake := &fakeOnboardingAPI{
		summary: gui.Summary{TrackedCount: 3},
		settings: gui.Settings{
			Autostart: true,
			Downloads: filepath.Join(t.TempDir(), "Downloads"),
		},
		watches: gui.WatchList{
			Policies: []ledger.WatchPolicy{{ID: 1, Path: "C:\\Downloads", Lifespan: "30d", Age: ledger.WatchFirstSeen}},
		},
	}
	o := newOnboarding(fake, cfgDir, false)
	o.now = func() time.Time { return time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC) }

	if err := o.Skip(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cfgDir, onboardingStateFile)); err != nil {
		t.Fatalf("expected onboarding.json after Skip: %v", err)
	}
	st, err := o.Status()
	if err != nil || st.ShouldShow {
		t.Fatalf("before reset: st=%+v err=%v", st, err)
	}

	if err := o.Reset(); err != nil {
		t.Fatalf("Reset: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cfgDir, onboardingStateFile)); !os.IsNotExist(err) {
		t.Fatalf("onboarding.json should be removed: %v", err)
	}
	if _, err := os.Stat(cfgPath); err != nil {
		t.Fatalf("config.toml should be untouched: %v", err)
	}
	st, err = o.Status()
	if err != nil {
		t.Fatal(err)
	}
	if !st.ShouldShow || !st.Forced || st.Completed {
		t.Fatalf("after reset expected ShouldShow=true Forced=true Completed=false, got %+v", st)
	}
}

func TestPlatformOptionsEnablesFileDropAndPickFiles(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"HOME", "LOCALAPPDATA", "XDG_DATA_HOME", "OBIT_CONFIG_DIR", "OBIT_USER_HOME", "OBIT_HOME"} {
		t.Setenv(key, root)
	}
	api, err := gui.Open()
	if err != nil {
		t.Fatal(err)
	}
	opts := platformOptions(api, nil, 900, 600, false)
	if opts.DragAndDrop == nil || !opts.DragAndDrop.EnableFileDrop {
		t.Fatalf("DragAndDrop.EnableFileDrop not enabled: %+v", opts.DragAndDrop)
	}
	if _, err := api.PickFiles(); err == nil || err.Error() != "window is not ready" {
		t.Fatalf("PickFiles before OnStartup = %v, want 'window is not ready'", err)
	}
}
