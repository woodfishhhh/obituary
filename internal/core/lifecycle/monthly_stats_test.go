package lifecycle_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/ledger"
	core "github.com/woodfishhhh/obituary/internal/core/lifecycle"
)

func TestMonthlyReviewReadOnlyOnMissingHome(t *testing.T) {
	home := filepath.Join(t.TempDir(), "never-created")
	now := time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)
	svc := &core.Service{
		Store: ledger.Store{Home: home},
		Now:   func() time.Time { return now },
	}

	rev, err := svc.MonthlyReview(2026, 11, core.CategoryHints{})
	if err != nil {
		t.Fatalf("MonthlyReview on missing home: %v", err)
	}
	if !rev.IsEmpty || rev.MonthKey != "2026-11" || rev.NextMonthKey != "2026-12" || rev.PrevMonthKey != "2026-10" {
		t.Fatalf("unexpected empty review: %+v", rev)
	}
	if len(rev.Categories) != 0 {
		t.Fatalf("expected empty categories, got %+v", rev.Categories)
	}
	if _, err := os.Stat(home); !os.IsNotExist(err) {
		t.Fatalf("MonthlyReview must stay strictly read-only and never create home, stat err=%v", err)
	}
}

func TestMonthlyReviewAggregatesAuditAndStateStrictlyRedacted(t *testing.T) {
	home := t.TempDir()
	loc := time.UTC
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, loc)
	svc := &core.Service{
		Store: ledger.Store{Home: home},
		Now:   func() time.Time { return now },
	}

	// Write rotated audit.jsonl.1 (earlier November events) and audit.jsonl (later November + December + October).
	rotated := []ledger.Event{
		{Time: time.Date(2026, 10, 31, 23, 59, 0, 0, loc), Action: ledger.ActionAdded, ID: 1, Path: `C:\Users\alice_secret\Downloads\oct-only.zip`},
		{Time: time.Date(2026, 11, 2, 9, 0, 0, 0, loc), Action: ledger.ActionAdded, ID: 10, Path: `C:\Users\alice_secret\Downloads\invoice-confidential.pdf`},
		{Time: time.Date(2026, 11, 4, 10, 0, 0, 0, loc), Action: ledger.ActionBuried, ID: 10, Path: `C:\Users\alice_secret\Downloads\invoice-confidential.pdf`},
		{Time: time.Date(2026, 11, 11, 10, 0, 0, 0, loc), Action: ledger.ActionPurged, ID: 10, Path: `C:\Users\alice_secret\Downloads\invoice-confidential.pdf`},
	}
	current := []ledger.Event{
		{Time: time.Date(2026, 11, 12, 11, 0, 0, 0, loc), Action: ledger.ActionAdded, ID: 11, Path: `C:\Users\alice_secret\Desktop\salary-draft.xlsx`},
		{Time: time.Date(2026, 11, 12, 12, 0, 0, 0, loc), Action: ledger.ActionCanceled, ID: 11, Path: `C:\Users\alice_secret\Desktop\salary-draft.xlsx`},
		{Time: time.Date(2026, 11, 15, 15, 0, 0, 0, loc), Action: ledger.ActionBuried, ID: 12, Path: `C:\Users\alice_secret\Pictures\Screenshots\private-shot.png`},
		{Time: time.Date(2026, 11, 16, 15, 0, 0, 0, loc), Action: ledger.ActionResurrected, ID: 12, Path: `C:\Users\alice_secret\Pictures\Screenshots\private-shot.png`},
		{Time: time.Date(2026, 11, 20, 8, 0, 0, 0, loc), Action: ledger.ActionAdded, ID: 13, Path: `docker:secret-db-dev (abcdef123456)`},
		{Time: time.Date(2026, 11, 20, 9, 0, 0, 0, loc), Action: ledger.ActionExtended, ID: 13, Path: `docker:secret-db-dev (abcdef123456)`},
		{Time: time.Date(2026, 12, 1, 0, 0, 0, 0, loc), Action: ledger.ActionAdded, ID: 20, Path: `D:\PrivateVault\dec-item.txt`},
	}
	writeAuditFile(t, filepath.Join(home, "audit.jsonl.1"), rotated)
	writeAuditFile(t, filepath.Join(home, "audit.jsonl"), current)

	// Persist ledger snapshot with lifetime purged stats and one active item + one November burial not yet in audit.
	err := svc.Store.Update(func(st *ledger.State) error {
		st.Stats.Purged = 2
		st.Stats.PurgedBytes = 200 << 20 // 200 MiB total across 2 lifetime purges -> 1 in Nov = 100 MiB estimated
		st.Items = []ledger.Item{
			{ID: 13, Path: `docker:secret-db-dev (abcdef123456)`, CreatedAt: time.Date(2026, 11, 20, 8, 0, 0, 0, loc)}, // already counted via audit
			{ID: 14, Path: `D:\PrivateVault\project-alpha\scratch\build.tmp`, CreatedAt: time.Date(2026, 11, 25, 8, 0, 0, 0, loc)},
		}
		st.Burials = []ledger.Burial{
			{ID: 15, Path: `C:\Users\alice_secret\Downloads\archive.tar.gz`, Size: 50 << 20, BuriedAt: time.Date(2026, 11, 28, 8, 0, 0, 0, loc)},
		}
		return nil
	})
	if err != nil {
		t.Fatalf("seed ledger: %v", err)
	}

	hints := core.CategoryHints{
		DownloadsDir:   `C:\Users\alice_secret\Downloads`,
		DesktopDir:     `C:\Users\alice_secret\Desktop`,
		ScreenshotsDir: `C:\Users\alice_secret\Pictures\Screenshots`,
		TempDirs:       []string{`D:\PrivateVault\project-alpha\scratch`},
	}

	rev, err := svc.MonthlyReview(2026, 11, hints)
	if err != nil {
		t.Fatalf("MonthlyReview: %v", err)
	}
	if rev.IsEmpty {
		t.Fatal("expected non-empty November review")
	}
	// Tracked: IDs 10, 11, 13 (from audit) + 14 (from state, not in audit) = 4
	if rev.TrackedCount != 4 {
		t.Fatalf("TrackedCount=%d, want 4", rev.TrackedCount)
	}
	// Buried: IDs 10, 12 (from audit) + 15 (from state, not in audit) = 3
	if rev.BuriedCount != 3 {
		t.Fatalf("BuriedCount=%d, want 3", rev.BuriedCount)
	}
	if rev.PurgedCount != 1 || rev.SparedCount != 1 || rev.ResurrectedCount != 1 || rev.ExtendedCount != 1 {
		t.Fatalf("unexpected action counts: %+v", rev)
	}
	if rev.RecoverableBytes != 50<<20 {
		t.Fatalf("RecoverableBytes=%d, want %d", rev.RecoverableBytes, 50<<20)
	}
	if !rev.FreedBytesEstimated || rev.FreedBytes != 100<<20 {
		t.Fatalf("FreedBytes=%d estimated=%t, want 100MiB estimated", rev.FreedBytes, rev.FreedBytesEstimated)
	}
	if rev.LifetimeFreedBytes != 200<<20 {
		t.Fatalf("LifetimeFreedBytes=%d, want 200MiB", rev.LifetimeFreedBytes)
	}
	if len(rev.Categories) == 0 || rev.Categories[0].Key != core.CategoryDownloads {
		t.Fatalf("expected downloads as top category, got %+v", rev.Categories)
	}

	// Strict redaction check on serialized JSON: zero paths, usernames, filenames, or secret folder names.
	raw, err := json.Marshal(rev)
	if err != nil {
		t.Fatal(err)
	}
	payload := strings.ToLower(string(raw))
	for _, forbidden := range []string{
		"alice_secret", "invoice", "confidential", "salary", "private-shot",
		"secret-db", "privatevault", "project-alpha", "archive.tar", `c:\`, `d:\`, "c:/", "d:/",
	} {
		if strings.Contains(payload, forbidden) {
			t.Fatalf("MonthlyReview leaked sensitive token %q in JSON: %s", forbidden, payload)
		}
	}

	// LatestMonthlyReview should prefer completed previous month (2026-11) when non-empty.
	latest, err := svc.LatestMonthlyReview(hints)
	if err != nil {
		t.Fatalf("LatestMonthlyReview: %v", err)
	}
	if latest.MonthKey != "2026-11" {
		t.Fatalf("LatestMonthlyReview chose %q, want 2026-11", latest.MonthKey)
	}
}

func TestLatestMonthlyReviewFallsBackToCurrentMonthWhenPreviousEmpty(t *testing.T) {
	home := t.TempDir()
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC)
	svc := &core.Service{
		Store: ledger.Store{Home: home},
		Now:   func() time.Time { return now },
	}
	writeAuditFile(t, filepath.Join(home, "audit.jsonl"), []ledger.Event{
		{Time: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC), Action: ledger.ActionPurged, ID: 1, Path: `/tmp/demo.log`},
	})
	if err := svc.Store.Update(func(st *ledger.State) error {
		st.Stats.Purged = 1
		st.Stats.PurgedBytes = 42 << 20
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	latest, err := svc.LatestMonthlyReview(core.CategoryHints{})
	if err != nil {
		t.Fatalf("LatestMonthlyReview: %v", err)
	}
	if latest.MonthKey != "2026-12" || latest.IsEmpty || latest.FreedBytes != 42<<20 || latest.FreedBytesEstimated {
		t.Fatalf("expected exact current-month fallback, got %+v", latest)
	}
	if latest.NextMonthKey != "" {
		t.Fatalf("current month must not expose a future NextMonthKey, got %q", latest.NextMonthKey)
	}
}

func TestMonthlyReviewRejectsInvalidDates(t *testing.T) {
	svc := &core.Service{Store: ledger.Store{Home: t.TempDir()}}
	for _, tc := range [][2]int{{2026, 0}, {2026, 13}, {1969, 12}} {
		if _, err := svc.MonthlyReview(tc[0], tc[1], core.CategoryHints{}); err == nil {
			t.Fatalf("expected error for %d-%d", tc[0], tc[1])
		}
	}
}

func writeAuditFile(t *testing.T, path string, events []ledger.Event) {
	t.Helper()
	var buf strings.Builder
	for _, ev := range events {
		b, err := json.Marshal(ev)
		if err != nil {
			t.Fatal(err)
		}
		buf.Write(b)
		buf.WriteByte('\n')
	}
	if err := os.WriteFile(path, []byte(buf.String()), 0o600); err != nil {
		t.Fatal(err)
	}
}
