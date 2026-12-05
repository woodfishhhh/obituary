package gui

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
)

func TestMonthlyReviewAPIBannerLifecycleAndRedaction(t *testing.T) {
	a, _ := fixture(t)
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	a.deps.Now = func() time.Time { return now }
	a.deps.Service.Now = a.deps.Now

	// Empty state: quiet banner must stay hidden and no prefs file created.
	empty, err := a.LatestMonthlyReview()
	if err != nil {
		t.Fatalf("LatestMonthlyReview empty: %v", err)
	}
	if !empty.Review.IsEmpty || empty.ShouldShowBanner || !empty.ReminderEnabled {
		t.Fatalf("unexpected empty monthly state: %+v", empty)
	}
	if _, err := os.Stat(a.monthlyPrefsPath()); !os.IsNotExist(err) {
		t.Fatalf("read-only LatestMonthlyReview must not create prefs file: %v", err)
	}

	// Seed previous completed month (2026-11) with sensitive paths.
	evLine, err := json.Marshal(ledger.Event{
		Time:   time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC),
		Action: ledger.ActionPurged,
		ID:     7,
		Path:   `C:\Users\secret_owner\Downloads\tax-return-2026.pdf`,
	})
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(a.deps.Service.Store.Home, "audit.jsonl"), string(evLine)+"\n")
	if err := a.deps.Service.Store.Update(func(st *ledger.State) error {
		st.Stats.Purged = 1
		st.Stats.PurgedBytes = 128 << 20
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	latest, err := a.LatestMonthlyReview()
	if err != nil {
		t.Fatalf("LatestMonthlyReview populated: %v", err)
	}
	if latest.Review.MonthKey != "2026-11" || latest.Review.PurgedCount != 1 || latest.Review.FreedBytes != 128<<20 {
		t.Fatalf("unexpected populated review: %+v", latest.Review)
	}
	if !latest.ShouldShowBanner || latest.BannerMonthKey != "2026-11" {
		t.Fatalf("expected quiet banner for completed previous month: %+v", latest)
	}

	// Verify serialized response contains zero local paths or filenames.
	raw, err := json.Marshal(latest)
	if err != nil {
		t.Fatal(err)
	}
	lower := strings.ToLower(string(raw))
	for _, secret := range []string{"secret_owner", "tax-return", `c:\`, "c:/"} {
		if strings.Contains(lower, secret) {
			t.Fatalf("GUI monthly review leaked %q: %s", secret, lower)
		}
	}

	// Dismissing this month hides the banner while keeping reminders enabled for future months.
	dismissed, err := a.DismissMonthlyBanner("2026-11")
	if err != nil {
		t.Fatalf("DismissMonthlyBanner: %v", err)
	}
	if dismissed.ShouldShowBanner || dismissed.DismissedMonth != "2026-11" || !dismissed.ReminderEnabled {
		t.Fatalf("expected dismissed state: %+v", dismissed)
	}

	// Next month (2027-01 with Dec activity) would re-enable banner unless permanently muted.
	muted, err := a.SetMonthlyReminderEnabled(false)
	if err != nil {
		t.Fatalf("SetMonthlyReminderEnabled(false): %v", err)
	}
	if muted.ReminderEnabled || muted.ShouldShowBanner {
		t.Fatalf("expected muted state: %+v", muted)
	}

	// Specific month lookup still works even when reminders are muted.
	nov, err := a.MonthlyReview(2026, 11)
	if err != nil {
		t.Fatalf("MonthlyReview(2026, 11): %v", err)
	}
	if nov.Review.MonthKey != "2026-11" || nov.Review.FreedBytes != 128<<20 || nov.ReminderEnabled {
		t.Fatalf("unexpected explicit month state: %+v", nov)
	}

	// Re-enabling reminders persists cleanly.
	unmuted, err := a.SetMonthlyReminderEnabled(true)
	if err != nil {
		t.Fatalf("SetMonthlyReminderEnabled(true): %v", err)
	}
	if !unmuted.ReminderEnabled || unmuted.ShouldShowBanner {
		t.Fatalf("re-enabling should keep already-dismissed month hidden: %+v", unmuted)
	}
}

func TestDismissMonthlyBannerRejectsInvalidMonthKey(t *testing.T) {
	a, _ := fixture(t)
	for _, bad := range []string{"2026-00", "2026-13", "nov-2026", "../2026-11"} {
		if _, err := a.DismissMonthlyBanner(bad); err == nil {
			t.Fatalf("accepted invalid month key %q", bad)
		}
	}
}
