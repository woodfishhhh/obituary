package gui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/userdirs"
)

const monthlyReviewPrefsFile = "monthly-review.json"

var monthKeyPattern = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// MonthlyReviewState pairs one redacted MonthlyReview with the local quiet
// monthly banner preference state.
type MonthlyReviewState struct {
	Review           lifecycle.MonthlyReview `json:"review"`
	ReminderEnabled  bool                    `json:"reminderEnabled"`
	DismissedMonth   string                  `json:"dismissedMonth,omitempty"`
	BannerMonthKey   string                  `json:"bannerMonthKey,omitempty"`
	ShouldShowBanner bool                    `json:"shouldShowBanner"`
}

type monthlyReviewPrefs struct {
	Version         int       `json:"version"`
	ReminderEnabled bool      `json:"reminderEnabled"`
	DismissedMonth  string    `json:"dismissedMonth,omitempty"`
	UpdatedAt       time.Time `json:"updatedAt,omitzero"`
}

// MonthlyReview returns purely local, redacted cleanup statistics for year and month.
func (a *API) MonthlyReview(year, month int) (MonthlyReviewState, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	svc := a.monthlyService()
	hints := a.monthlyCategoryHints()
	review, err := svc.MonthlyReview(year, month, hints)
	if err != nil {
		return MonthlyReviewState{}, err
	}
	prev, err := svc.PreviousMonthReview(hints)
	if err != nil {
		return MonthlyReviewState{}, err
	}
	prefs, err := a.readMonthlyPrefs()
	if err != nil {
		return MonthlyReviewState{}, err
	}
	return buildMonthlyReviewState(review, prev, prefs), nil
}

// LatestMonthlyReview returns the previous completed month when it has
// activity, otherwise the current month, along with quiet banner state.
func (a *API) LatestMonthlyReview() (MonthlyReviewState, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.latestMonthlyReviewLocked()
}

// DismissMonthlyBanner quietly dismisses the in-window monthly recap banner
// for monthKey (YYYY-MM). Passing an empty string dismisses the previous month.
func (a *API) DismissMonthlyBanner(monthKey string) (MonthlyReviewState, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	key := strings.TrimSpace(monthKey)
	if key == "" {
		prev, err := a.monthlyService().PreviousMonthReview(a.monthlyCategoryHints())
		if err != nil {
			return MonthlyReviewState{}, err
		}
		key = prev.MonthKey
	}
	if !monthKeyPattern.MatchString(key) {
		return MonthlyReviewState{}, fmt.Errorf("invalid month key %q (expected YYYY-MM)", key)
	}
	prefs, err := a.readMonthlyPrefs()
	if err != nil {
		return MonthlyReviewState{}, err
	}
	prefs.DismissedMonth = key
	prefs.UpdatedAt = a.deps.Now().UTC()
	if err := a.writeMonthlyPrefs(prefs); err != nil {
		return MonthlyReviewState{}, err
	}
	return a.latestMonthlyReviewLocked()
}

// SetMonthlyReminderEnabled turns the quiet once-per-month recap banner on or
// off permanently without affecting manual access to the monthly review dialog.
func (a *API) SetMonthlyReminderEnabled(enabled bool) (MonthlyReviewState, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	prefs, err := a.readMonthlyPrefs()
	if err != nil {
		return MonthlyReviewState{}, err
	}
	prefs.ReminderEnabled = enabled
	prefs.UpdatedAt = a.deps.Now().UTC()
	if err := a.writeMonthlyPrefs(prefs); err != nil {
		return MonthlyReviewState{}, err
	}
	return a.latestMonthlyReviewLocked()
}

func (a *API) latestMonthlyReviewLocked() (MonthlyReviewState, error) {
	svc := a.monthlyService()
	hints := a.monthlyCategoryHints()
	prev, err := svc.PreviousMonthReview(hints)
	if err != nil {
		return MonthlyReviewState{}, err
	}
	review := prev
	if prev.IsEmpty {
		now := svc.Now()
		review, err = svc.MonthlyReview(now.Year(), int(now.Month()), hints)
		if err != nil {
			return MonthlyReviewState{}, err
		}
	}
	prefs, err := a.readMonthlyPrefs()
	if err != nil {
		return MonthlyReviewState{}, err
	}
	return buildMonthlyReviewState(review, prev, prefs), nil
}

func buildMonthlyReviewState(review, prev lifecycle.MonthlyReview, prefs monthlyReviewPrefs) MonthlyReviewState {
	bannerMonth := ""
	shouldShow := false
	if !prev.IsEmpty {
		bannerMonth = prev.MonthKey
		shouldShow = prefs.ReminderEnabled && prefs.DismissedMonth != prev.MonthKey
	}
	return MonthlyReviewState{
		Review:           review,
		ReminderEnabled:  prefs.ReminderEnabled,
		DismissedMonth:   prefs.DismissedMonth,
		BannerMonthKey:   bannerMonth,
		ShouldShowBanner: shouldShow,
	}
}

func (a *API) monthlyService() *lifecycle.Service {
	cp := *a.deps.Service
	if cp.Now == nil {
		cp.Now = a.deps.Now
	}
	return &cp
}

func (a *API) monthlyCategoryHints() lifecycle.CategoryHints {
	hints := lifecycle.CategoryHints{}
	if dir, err := userdirs.Downloads(); err == nil {
		hints.DownloadsDir = dir
	}
	if dir, err := userdirs.Desktop(); err == nil {
		hints.DesktopDir = dir
	}
	if dir, err := userdirs.Screenshots(); err == nil {
		hints.ScreenshotsDir = dir
	}
	if tmp := strings.TrimSpace(os.TempDir()); tmp != "" {
		hints.TempDirs = []string{tmp}
	}
	return hints
}

func (a *API) monthlyPrefsPath() string {
	return filepath.Join(a.deps.ConfigDir, monthlyReviewPrefsFile)
}

func (a *API) readMonthlyPrefs() (monthlyReviewPrefs, error) {
	def := monthlyReviewPrefs{Version: 1, ReminderEnabled: true}
	data, err := os.ReadFile(a.monthlyPrefsPath())
	if errors.Is(err, os.ErrNotExist) {
		return def, nil
	}
	if err != nil {
		return def, err
	}
	prefs := def
	if err := json.Unmarshal(data, &prefs); err != nil {
		// Corrupted or truncated preference JSON degrades gracefully to defaults
		// so monthly review reads never break and subsequent writes self-heal.
		return def, nil
	}
	if prefs.Version == 0 {
		prefs.Version = 1
	}
	if prefs.DismissedMonth != "" && !monthKeyPattern.MatchString(prefs.DismissedMonth) {
		prefs.DismissedMonth = ""
	}
	return prefs, nil
}

func (a *API) writeMonthlyPrefs(prefs monthlyReviewPrefs) error {
	if prefs.Version == 0 {
		prefs.Version = 1
	}
	data, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(a.monthlyPrefsPath(), append(data, '\n'))
}
