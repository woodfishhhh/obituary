//go:build windows || ((linux || darwin) && desktop)

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/gui"
)

type countingOnboardingAPI struct {
	fakeOnboardingAPI
	settingsCalls int
	summaryCalls  int
	watchesCalls  int
}

func (c *countingOnboardingAPI) Settings() (gui.Settings, error) {
	c.settingsCalls++
	return c.fakeOnboardingAPI.Settings()
}

func (c *countingOnboardingAPI) Summary() (gui.Summary, error) {
	c.summaryCalls++
	return c.fakeOnboardingAPI.Summary()
}

func (c *countingOnboardingAPI) Watches() (gui.WatchList, error) {
	c.watchesCalls++
	return c.fakeOnboardingAPI.Watches()
}

func TestColdStartOnboardingFastPathSkipsHeavyBackendCalls(t *testing.T) {
	t.Run("completed onboarding record", func(t *testing.T) {
		cfgDir := t.TempDir()
		counted := &countingOnboardingAPI{}
		o := newOnboarding(counted, cfgDir, false)
		if err := o.Skip(); err != nil {
			t.Fatal(err)
		}
		st, err := o.Status()
		if err != nil {
			t.Fatal(err)
		}
		if st.ShouldShow || !st.Completed {
			t.Fatalf("unexpected status: %+v", st)
		}
		if counted.settingsCalls != 0 || counted.summaryCalls != 0 || counted.watchesCalls != 0 {
			t.Fatalf("fast path must skip heavy calls: settings=%d summary=%d watches=%d",
				counted.settingsCalls, counted.summaryCalls, counted.watchesCalls)
		}
	})

	t.Run("existing config.toml without onboarding record", func(t *testing.T) {
		cfgDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte("[graveyard]\nretention_days = 7\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		counted := &countingOnboardingAPI{}
		o := newOnboarding(counted, cfgDir, false)
		st, err := o.Status()
		if err != nil {
			t.Fatal(err)
		}
		if st.ShouldShow || st.Completed {
			t.Fatalf("unexpected status: %+v", st)
		}
		if counted.settingsCalls != 0 || counted.summaryCalls != 0 || counted.watchesCalls != 0 {
			t.Fatalf("config fast path must skip heavy calls: settings=%d summary=%d watches=%d",
				counted.settingsCalls, counted.summaryCalls, counted.watchesCalls)
		}
	})

	t.Run("forced preview still inspects full state", func(t *testing.T) {
		cfgDir := t.TempDir()
		counted := &countingOnboardingAPI{}
		o := newOnboarding(counted, cfgDir, true)
		st, err := o.Status()
		if err != nil {
			t.Fatal(err)
		}
		if !st.ShouldShow || !st.Forced {
			t.Fatalf("expected forced preview: %+v", st)
		}
		if counted.settingsCalls != 1 || counted.summaryCalls != 1 || counted.watchesCalls != 1 {
			t.Fatalf("forced preview must inspect backend: settings=%d summary=%d watches=%d",
				counted.settingsCalls, counted.summaryCalls, counted.watchesCalls)
		}
	})
}

func isolateStartupBenchEnv(b *testing.B) (home, cfgDir string) {
	b.Helper()
	root := b.TempDir()
	home = filepath.Join(root, "home")
	cfgDir = filepath.Join(root, "config")
	b.Setenv("OBIT_HOME", home)
	b.Setenv("OBIT_CONFIG_DIR", cfgDir)
	b.Setenv("OBIT_USER_HOME", filepath.Join(root, "user"))
	if err := os.MkdirAll(home, 0o700); err != nil {
		b.Fatal(err)
	}
	if err := os.MkdirAll(cfgDir, 0o700); err != nil {
		b.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cfgDir, "onboarding.json"), []byte(`{"version":1,"completed":true,"skipped":false}`), 0o600); err != nil {
		b.Fatal(err)
	}
	return home, cfgDir
}

func BenchmarkColdStartOnboardingFastPath(b *testing.B) {
	_, cfgDir := isolateStartupBenchEnv(b)
	fake := &countingOnboardingAPI{}
	o := newOnboarding(fake, cfgDir, false)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		st, err := o.Status()
		if err != nil || st.ShouldShow {
			b.Fatalf("Status: %+v %v", st, err)
		}
	}
}

func BenchmarkColdStartBootstrap(b *testing.B) {
	_, cfgDir := isolateStartupBenchEnv(b)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		api, err := gui.Open()
		if err != nil {
			b.Fatal(err)
		}
		onboarding := newOnboarding(api, cfgDir, false)
		opts, err := windowOptions(api, onboarding, 1040, 700, false)
		if err != nil || opts == nil {
			b.Fatalf("windowOptions: %v", err)
		}
		if _, err := api.Summary(); err != nil {
			b.Fatal(err)
		}
		if st, err := onboarding.Status(); err != nil || st.ShouldShow {
			b.Fatalf("onboarding status: %+v %v", st, err)
		}
	}
}

func BenchmarkColdStartMonthlyReview(b *testing.B) {
	home, _ := isolateStartupBenchEnv(b)
	// Seed 200 synthetic audit records across two months to benchmark local scan overhead.
	var raw []byte
	base := time.Date(2026, 11, 1, 8, 0, 0, 0, time.UTC)
	for i := range 200 {
		line, err := json.Marshal(ledger.Event{
			Time:   base.Add(time.Duration(i) * 4 * time.Hour),
			Action: ledger.ActionPurged,
			ID:     int64(i + 1),
			Path:   filepath.Join(home, "Downloads", "sample.tmp"),
		})
		if err != nil {
			b.Fatal(err)
		}
		raw = append(raw, line...)
		raw = append(raw, '\n')
	}
	if err := os.WriteFile(filepath.Join(home, "audit.jsonl"), raw, 0o600); err != nil {
		b.Fatal(err)
	}
	api, err := gui.Open()
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := api.LatestMonthlyReview(); err != nil {
			b.Fatal(err)
		}
	}
}
