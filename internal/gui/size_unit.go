package gui

import (
	"fmt"
	"path/filepath"

	"github.com/woodfishhhh/obituary/internal/integrate"
	"github.com/woodfishhhh/obituary/internal/sizeunit"
)

// PlanSizeUnit previews saving [ui] size_unit; applying it updates config.toml
// and immediately updates the live service's display unit.
func (a *API) PlanSizeUnit(raw string) (Plan, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	unit, ok := sizeunit.Parse(raw)
	if !ok {
		return Plan{}, fmt.Errorf("ui.size_unit must be %q or %q", sizeunit.MB, sizeunit.MiB)
	}
	path := filepath.Join(a.deps.ConfigDir, "config.toml")
	old, err := a.readConfig()
	if err != nil {
		return Plan{}, err
	}
	if old.UI.SizeUnit == string(unit) {
		return a.savePlan("sizeUnit", []ChangePreview{}, func() error { return nil }), nil
	}
	change, err := integrate.PlanSizeUnitConfig(path, string(unit))
	if err != nil {
		return Plan{}, err
	}
	preview := []ChangePreview{{
		Target: path,
		Before: fmt.Sprintf("size_unit=%s", old.UI.SizeUnit),
		After:  fmt.Sprintf("size_unit=%s", unit),
	}}
	return a.savePlan("sizeUnit", preview, func() error {
		if err := integrate.Apply([]integrate.Change{change}); err != nil {
			return err
		}
		cfg, err := a.readConfig()
		if err == nil {
			a.deps.Service.SizeUnit = sizeunit.Resolve(cfg.UI.SizeUnit)
		}
		return err
	}), nil
}
