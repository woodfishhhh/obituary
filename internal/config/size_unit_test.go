package config

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/woodfishhhh/obituary/internal/sizeunit"
)

func TestUISizeUnitConfigAndEnv(t *testing.T) {
	// Missing file / old config without size_unit defaults to decimal MB.
	for _, text := range []string{"", Template, "[ui]\nlanguage = 'zh-CN'\n"} {
		cfg, err := Parse([]byte(text), "fixture.toml")
		if err != nil || cfg.UI.SizeUnit != string(sizeunit.MB) {
			t.Fatalf("default size_unit: %+v %v", cfg.UI, err)
		}
	}
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"mb", "mb"}, {"MB", "mb"}, {"decimal", "mb"}, {"si", "mb"}, {"1000", "mb"},
		{"mib", "mib"}, {"MiB", "mib"}, {"binary", "mib"}, {"iec", "mib"}, {"1024", "mib"},
	} {
		cfg, err := Parse(fmt.Appendf(nil, "[ui]\nsize_unit = %q\n", tc.raw), "fixture.toml")
		if err != nil || cfg.UI.SizeUnit != tc.want {
			t.Fatalf("size_unit %q: got %q, err %v, want %q", tc.raw, cfg.UI.SizeUnit, err, tc.want)
		}
	}
	for _, bad := range []string{"", "gb", "auto", "invalid"} {
		if _, err := Parse(fmt.Appendf(nil, "[ui]\nsize_unit = %q\n", bad), "fixture.toml"); err == nil {
			t.Fatalf("invalid size_unit %q unexpectedly accepted", bad)
		}
	}
	if _, err := Parse([]byte("[ui]\nsize_unit = 1000\n"), "fixture.toml"); err == nil {
		t.Fatal("non-string size_unit accepted")
	}

	dir := t.TempDir()
	t.Setenv("OBIT_CONFIG_DIR", dir)
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("[ui]\nsize_unit = \"mib\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := UISizeUnit(); got != sizeunit.MiB {
		t.Fatalf("UISizeUnit from config = %q, want %q", got, sizeunit.MiB)
	}
	t.Setenv(sizeunit.EnvVar, "mb")
	if got := UISizeUnit(); got != sizeunit.MB {
		t.Fatalf("OBIT_SIZE_UNIT override = %q, want %q", got, sizeunit.MB)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("broken = ["), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(sizeunit.EnvVar, "")
	if got := UISizeUnit(); got != sizeunit.MB {
		t.Fatalf("unreadable config fallback = %q, want %q", got, sizeunit.MB)
	}
}
