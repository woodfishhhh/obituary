package config

import "github.com/woodfishhhh/obituary/internal/sizeunit"

// UISizeUnit resolves the active file-size display unit while keeping UI and
// CLI rendering available when configuration cannot be read.
func UISizeUnit() sizeunit.Unit {
	cfg, err := Load()
	if err != nil {
		cfg = Default()
	}
	return sizeunit.Resolve(cfg.UI.SizeUnit)
}
