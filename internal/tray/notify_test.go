//go:build windows || ((darwin || linux) && desktop)

package tray

import "testing"

func TestNormalizeNotificationPageAllowlist(t *testing.T) {
	for _, tc := range []struct {
		raw  string
		want string
	}{
		{"upcoming", "upcoming"},
		{"  GRAVEYARD \t", "graveyard"},
		{"Decisions", "decisions"},
		{"settings", "settings"},
		{"", ""},
		{"radar", ""},
		{"../evil", ""},
		{"--flag", ""},
		{"upcoming;rm", ""},
	} {
		if got := normalizeNotificationPage(tc.raw); got != tc.want {
			t.Fatalf("normalizeNotificationPage(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
}

func TestFormatTrayBadge(t *testing.T) {
	for _, tc := range []struct {
		total int
		want  string
	}{
		{-1, ""},
		{0, ""},
		{1, "· 1"},
		{7, "· 7"},
		{99, "· 99"},
		{100, "· 99+"},
	} {
		if got := formatTrayBadge(tc.total); got != tc.want {
			t.Fatalf("formatTrayBadge(%d) = %q, want %q", tc.total, got, tc.want)
		}
	}
}
