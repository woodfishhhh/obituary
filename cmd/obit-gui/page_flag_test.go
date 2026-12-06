//go:build windows || ((linux || darwin) && desktop)

package main

import (
	"bytes"
	"context"
	"flag"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/woodfishhhh/obituary/internal/gui"
)

func TestNormalizeAndParsePageFlag(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"upcoming", "upcoming"},
		{"GRAVEYARD", "graveyard"},
		{" decisions ", "decisions"},
		{"Settings", "settings"},
		{"radar", "radar"},
		{" RADAR ", "radar"},
		{"", ""},
		{"unknown", ""},
		{"logs", ""},
		{"../settings", ""},
	} {
		if got := normalizePageFlag(tc.raw); got != tc.want {
			t.Fatalf("normalizePageFlag(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"obit-gui.exe", "--page", "decisions"}, "decisions"},
		{[]string{"obit-gui.exe", "--page=upcoming"}, "upcoming"},
		{[]string{"obit-gui.exe", "-page=graveyard"}, "graveyard"},
		{[]string{"obit-gui.exe", "-page", "settings"}, "settings"},
		{[]string{"obit-gui.exe", "--page", "radar"}, "radar"},
		{[]string{"obit-gui.exe", "--page=RADAR"}, "radar"},
		{[]string{"obit-gui.exe", "--page", "bogus"}, ""},
		{[]string{"obit-gui.exe", "--", "--page", "settings"}, ""},
		{[]string{"obit-gui.exe", "--page"}, ""},
		{nil, ""},
	} {
		if got := parsePageFromArgs(tc.args); got != tc.want {
			t.Fatalf("parsePageFromArgs(%v) = %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestPageFlagRegisteredInHelpAndRun(t *testing.T) {
	flags := flag.NewFlagSet("obit-gui", flag.ContinueOnError)
	var help bytes.Buffer
	flags.SetOutput(&help)
	_ = registerPageFlag(flags)
	flags.PrintDefaults()
	if !strings.Contains(help.String(), "-page") || !strings.Contains(help.String(), "decisions") || !strings.Contains(help.String(), "radar") {
		t.Fatalf("missing --page help text: %s", help.String())
	}

	root := t.TempDir()
	t.Setenv("OBIT_HOME", filepath.Join(root, "home"))
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(root, "config"))
	var out bytes.Buffer
	if err := run([]string{"--smoke", "--page", "decisions"}, &out); err != nil {
		t.Fatalf("run with valid --page failed: %v", err)
	}
	if err := run([]string{"--smoke", "--page", "invalid-tab"}, &out); err != nil {
		t.Fatalf("run with invalid --page should fall back safely, got: %v", err)
	}
}

func TestSecondInstanceUpdatesInitialPageWithoutWindow(t *testing.T) {
	root := t.TempDir()
	t.Setenv("OBIT_HOME", filepath.Join(root, "home"))
	t.Setenv("OBIT_CONFIG_DIR", filepath.Join(root, "config"))
	a, err := gui.Open()
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var win context.Context
	onSecondInstance(&mu, &win, a, options.SecondInstanceData{Args: []string{"obit-gui.exe", "--page", "settings"}})
	if got := a.InitialPage(); got != "settings" {
		t.Fatalf("InitialPage = %q, want settings", got)
	}
	onSecondInstance(&mu, &win, a, options.SecondInstanceData{Args: []string{"obit-gui.exe", "--page", "invalid"}})
	if got := a.InitialPage(); got != "settings" {
		t.Fatalf("invalid page overwrote valid page: %q", got)
	}
	onSecondInstance(&mu, &win, a, options.SecondInstanceData{Args: []string{"obit-gui.exe", "--page", "radar"}})
	if got := a.InitialPage(); got != "radar" {
		t.Fatalf("InitialPage = %q, want radar", got)
	}
}
