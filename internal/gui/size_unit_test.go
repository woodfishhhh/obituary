package gui

import (
	"testing"

	"github.com/woodfishhhh/obituary/internal/sizeunit"
)

func TestSettingsSizeUnitDefaultAndSwitch(t *testing.T) {
	api, _ := fixture(t)
	s, err := api.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if s.SizeUnit != string(sizeunit.MB) || s.EffectiveSizeUnit != sizeunit.MB {
		t.Fatalf("default size unit = (%q, %q), want (mb, mb)", s.SizeUnit, s.EffectiveSizeUnit)
	}

	plan, err := api.PlanSizeUnit("mib")
	if err != nil || plan.Action != "sizeUnit" || len(plan.Changes) != 1 {
		t.Fatalf("PlanSizeUnit(mib) = %+v, err=%v", plan, err)
	}
	receipt, err := api.ApplyPlan(plan.ID)
	if err != nil || !receipt.Changed {
		t.Fatalf("ApplyPlan = %+v, err=%v", receipt, err)
	}
	s, err = api.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if s.SizeUnit != string(sizeunit.MiB) || s.EffectiveSizeUnit != sizeunit.MiB {
		t.Fatalf("switched size unit = (%q, %q), want (mib, mib)", s.SizeUnit, s.EffectiveSizeUnit)
	}

	// Switching to the same unit is a no-op plan.
	noop, err := api.PlanSizeUnit("binary")
	if err != nil || len(noop.Changes) != 0 {
		t.Fatalf("same-unit alias should be noop: %+v, err=%v", noop, err)
	}

	// Environment override wins for effectiveSizeUnit without changing saved config.
	t.Setenv(sizeunit.EnvVar, "mb")
	s, err = api.Settings()
	if err != nil {
		t.Fatal(err)
	}
	if s.SizeUnit != string(sizeunit.MiB) || s.EffectiveSizeUnit != sizeunit.MB {
		t.Fatalf("env override = (%q, %q), want (mib, mb)", s.SizeUnit, s.EffectiveSizeUnit)
	}

	if _, err := api.PlanSizeUnit("gb"); err == nil {
		t.Fatal("invalid size unit unexpectedly accepted")
	}
}
