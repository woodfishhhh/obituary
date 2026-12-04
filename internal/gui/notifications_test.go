package gui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/testenv"
)

func TestNotificationsSettingsReadUpdateAndPreserveComments(t *testing.T) {
	testenv.WindowsOnly(t, "GUI settings include Windows desktop integration; POSIX ships the CLI")
	a, _ := fixture(t)
	s, err := a.Settings()
	if err != nil {
		t.Fatal(err)
	}
	wantDefault := NotificationSettings{Enabled: true, UpcomingDigest: true, AttentionAlerts: true, SpaceMilestones: true, SpaceMilestoneMB: 500}
	if s.Notifications != wantDefault {
		t.Fatalf("default notifications = %+v, want %+v", s.Notifications, wantDefault)
	}

	path := filepath.Join(a.deps.ConfigDir, "config.toml")
	original := "\xef\xbb\xbf# top comment\r\n[graveyard]\r\nretention_days = 14\r\n"
	write(t, path, original)

	next := NotificationSettings{Enabled: true, UpcomingDigest: false, AttentionAlerts: true, SpaceMilestones: false, SpaceMilestoneMB: 250}
	saved, err := a.UpdateNotifications(next)
	if err != nil || saved != next {
		t.Fatalf("UpdateNotifications: %+v %v", saved, err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(raw), "\xef\xbb\xbf# top comment") {
		t.Fatalf("lost BOM or comment: %q", string(raw))
	}
	cfg, err := config.Parse(raw, path)
	if err != nil || cfg.Graveyard.RetentionDays != 14 || cfg.Notifications.UpcomingDigest || !cfg.Notifications.AttentionAlerts || cfg.Notifications.SpaceMilestoneMB != 250 {
		t.Fatalf("parsed config mismatch: %+v %v\n%s", cfg, err, raw)
	}
	fresh, err := a.Settings()
	if err != nil || fresh.Notifications != next {
		t.Fatalf("Settings after save: %+v %v", fresh.Notifications, err)
	}

	if _, err := a.UpdateNotifications(NotificationSettings{Enabled: true, SpaceMilestoneMB: 0}); err == nil {
		t.Fatal("accepted non-positive space_milestone_mb")
	}

	write(t, path, "broken = [")
	if _, err := a.UpdateNotifications(next); err == nil {
		t.Fatal("overwrote malformed config.toml")
	}
}

func TestInitialPageAccessors(t *testing.T) {
	a, _ := fixture(t)
	if got := a.InitialPage(); got != "" {
		t.Fatalf("initial = %q, want empty", got)
	}
	a.SetInitialPage("decisions")
	if got := a.InitialPage(); got != "decisions" {
		t.Fatalf("initial = %q, want decisions", got)
	}
}
