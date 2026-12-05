package lifecycle

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Privacy-safe directory category keys for MonthlyReview. Raw local paths,
// user names, and file names are never emitted in monthly summaries.
const (
	CategoryDownloads   = "downloads"
	CategoryDesktop     = "desktop"
	CategoryScreenshots = "screenshots"
	CategoryTemp        = "temp"
	CategoryContainers  = "containers"
	CategoryOther       = "other"
)

const (
	monthlyAuditLineLimit = 1 << 20
	maxAvailableMonths    = 24
)

// CategoryHints supplies known local folder roots strictly in-memory so paths
// can be mapped onto generic buckets without exposing any path in output.
type CategoryHints struct {
	DownloadsDir   string
	DesktopDir     string
	ScreenshotsDir string
	TempDirs       []string
}

// MonthlyCategory reports a redacted event count for one generic category.
type MonthlyCategory struct {
	Key     string `json:"key"`
	Count   int    `json:"count"`
	Percent int    `json:"percent"`
}

// MonthlyReview holds purely local, redacted cleanup statistics for one
// calendar month. No file names, local paths, or user names appear anywhere.
type MonthlyReview struct {
	Year                int               `json:"year"`
	Month               int               `json:"month"`
	MonthKey            string            `json:"monthKey"`
	IsEmpty             bool              `json:"isEmpty"`
	TrackedCount        int               `json:"trackedCount"`
	BuriedCount         int               `json:"buriedCount"`
	PurgedCount         int               `json:"purgedCount"`
	SparedCount         int               `json:"sparedCount"`
	ResurrectedCount    int               `json:"resurrectedCount"`
	ExtendedCount       int               `json:"extendedCount"`
	FreedBytes          int64             `json:"freedBytes"`
	FreedBytesEstimated bool              `json:"freedBytesEstimated,omitempty"`
	RecoverableBytes    int64             `json:"recoverableBytes"`
	LifetimeFreedBytes  int64             `json:"lifetimeFreedBytes"`
	Categories          []MonthlyCategory `json:"categories"`
	AvailableMonths     []string          `json:"availableMonths"`
	PrevMonthKey        string            `json:"prevMonthKey,omitempty"`
	NextMonthKey        string            `json:"nextMonthKey,omitempty"`
}

// MonthlyReview aggregates purely local, read-only cleanup metrics for year and
// month in the service clock's location. It never writes to disk.
func (s *Service) MonthlyReview(year, month int, hints CategoryHints) (MonthlyReview, error) {
	if year < 1970 || year > 9999 || month < 1 || month > 12 {
		return MonthlyReview{}, fmt.Errorf("invalid month %04d-%02d", year, month)
	}
	now := s.now()
	loc := now.Location()
	start := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, loc)
	end := start.AddDate(0, 1, 0)

	state, err := s.Store.Inspect()
	if err != nil {
		return MonthlyReview{}, err
	}
	acc := newMonthlyAccumulator(start, end, loc, normalizeCategoryHints(hints))
	if err := acc.scanAuditFiles(s.Store.Home); err != nil {
		return MonthlyReview{}, err
	}
	acc.applyState(state)
	return acc.finish(year, month, now, state.Stats), nil
}

// LatestMonthlyReview returns the previous completed calendar month when it has
// activity, otherwise the current calendar month.
func (s *Service) LatestMonthlyReview(hints CategoryHints) (MonthlyReview, error) {
	prev, err := s.PreviousMonthReview(hints)
	if err != nil {
		return MonthlyReview{}, err
	}
	if !prev.IsEmpty {
		return prev, nil
	}
	now := s.now()
	return s.MonthlyReview(now.Year(), int(now.Month()), hints)
}

// PreviousMonthReview returns the completed calendar month immediately before now.
func (s *Service) PreviousMonthReview(hints CategoryHints) (MonthlyReview, error) {
	now := s.now()
	prev := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()).AddDate(0, -1, 0)
	return s.MonthlyReview(prev.Year(), int(prev.Month()), hints)
}

type normalizedHints struct {
	downloads   string
	desktop     string
	screenshots string
	temps       []string
}

func normalizeCategoryHints(h CategoryHints) normalizedHints {
	out := normalizedHints{
		downloads:   normalizeMatchPath(h.DownloadsDir),
		desktop:     normalizeMatchPath(h.DesktopDir),
		screenshots: normalizeMatchPath(h.ScreenshotsDir),
	}
	for _, dir := range h.TempDirs {
		if norm := normalizeMatchPath(dir); norm != "" {
			out.temps = append(out.temps, norm)
		}
	}
	return out
}

func normalizeMatchPath(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	cleaned := strings.ReplaceAll(trimmed, "\\", "/")
	for strings.Contains(cleaned, "//") {
		cleaned = strings.ReplaceAll(cleaned, "//", "/")
	}
	cleaned = strings.TrimRight(cleaned, "/")
	return strings.ToLower(cleaned)
}

type exactAuditKey struct {
	action   string
	id       int64
	timeNano int64
	path     string
	detail   string
}

type itemActionKey struct {
	id     int64
	action string
}

type monthlyAccumulator struct {
	start, end       time.Time
	loc              *time.Location
	hints            normalizedHints
	trackedCount     int
	buriedCount      int
	purgedCount      int
	sparedCount      int
	resurrectedCount int
	extendedCount    int
	recoverableBytes int64
	seenExact        map[exactAuditKey]bool
	seenItemActions  map[itemActionKey]bool
	seenTrackedIDs   map[int64]bool
	seenBuriedIDs    map[int64]bool
	categories       map[string]int
	months           map[string]struct{}
}

func newMonthlyAccumulator(start, end time.Time, loc *time.Location, hints normalizedHints) *monthlyAccumulator {
	return &monthlyAccumulator{
		start:           start,
		end:             end,
		loc:             loc,
		hints:           hints,
		seenExact:       make(map[exactAuditKey]bool),
		seenItemActions: make(map[itemActionKey]bool),
		seenTrackedIDs:  make(map[int64]bool),
		seenBuriedIDs:   make(map[int64]bool),
		categories:      make(map[string]int),
		months:          make(map[string]struct{}),
	}
}

func (a *monthlyAccumulator) scanAuditFiles(home string) error {
	if home == "" {
		return nil
	}
	for _, name := range []string{"audit.jsonl.1", "audit.jsonl"} {
		if err := a.scanOneAuditFile(filepath.Join(home, name)); err != nil {
			return err
		}
	}
	return nil
}

func (a *monthlyAccumulator) scanOneAuditFile(path string) error {
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64<<10), monthlyAuditLineLimit)
	for scanner.Scan() {
		var ev Event
		if json.Unmarshal(scanner.Bytes(), &ev) == nil {
			a.consumeEvent(ev)
		}
	}
	return scanner.Err()
}

func (a *monthlyAccumulator) isDuplicateEvent(ev Event) bool {
	exact := exactAuditKey{
		action:   ev.Action,
		id:       ev.ID,
		timeNano: ev.Time.UTC().UnixNano(),
		path:     ev.Path,
		detail:   ev.Detail,
	}
	if a.seenExact[exact] {
		return true
	}
	a.seenExact[exact] = true
	if ev.ID == 0 || ev.Action == ActionExtended {
		return false
	}
	normAction := ev.Action
	if normAction == ActionRecycled {
		normAction = ActionBuried
	}
	key := itemActionKey{id: ev.ID, action: normAction}
	if a.seenItemActions[key] {
		return true
	}
	a.seenItemActions[key] = true
	return false
}

func (a *monthlyAccumulator) consumeEvent(ev Event) {
	if ev.Time.IsZero() || !isMonthlyAction(ev.Action) {
		return
	}
	at := ev.Time.In(a.loc)
	a.months[formatMonthKey(at.Year(), int(at.Month()))] = struct{}{}
	if at.Before(a.start) || !at.Before(a.end) || a.isDuplicateEvent(ev) {
		return
	}
	cat := classifyMonthlyCategory(ev.Path, a.hints)
	switch ev.Action {
	case ActionAdded:
		a.trackedCount++
		if ev.ID != 0 {
			a.seenTrackedIDs[ev.ID] = true
		}
		a.categories[cat]++
	case ActionBuried, ActionRecycled:
		a.buriedCount++
		if ev.ID != 0 {
			a.seenBuriedIDs[ev.ID] = true
		}
		a.categories[cat]++
	case ActionPurged:
		a.purgedCount++
		a.categories[cat]++
	case ActionResurrected:
		a.resurrectedCount++
		a.categories[cat]++
	case ActionCanceled:
		a.sparedCount++
		a.categories[cat]++
	case ActionExtended:
		a.extendedCount++
	}
}

func (a *monthlyAccumulator) applyState(state State) {
	for _, it := range state.Items {
		if it.CreatedAt.IsZero() {
			continue
		}
		ct := it.CreatedAt.In(a.loc)
		a.months[formatMonthKey(ct.Year(), int(ct.Month()))] = struct{}{}
		if !ct.Before(a.start) && ct.Before(a.end) && !a.seenTrackedIDs[it.ID] {
			a.trackedCount++
			a.categories[classifyMonthlyCategory(it.Path, a.hints)]++
		}
	}
	for _, b := range state.Burials {
		if b.BuriedAt.IsZero() {
			continue
		}
		bt := b.BuriedAt.In(a.loc)
		a.months[formatMonthKey(bt.Year(), int(bt.Month()))] = struct{}{}
		if bt.Before(a.start) || !bt.Before(a.end) {
			continue
		}
		if b.Size > 0 {
			a.recoverableBytes += b.Size
		}
		if !a.seenBuriedIDs[b.ID] {
			a.buriedCount++
			a.categories[classifyMonthlyCategory(b.Path, a.hints)]++
		}
	}
}

func (a *monthlyAccumulator) finish(year, month int, now time.Time, stats Stats) MonthlyReview {
	freed, estimated := estimateMonthlyFreedBytes(a.purgedCount, stats)
	key := formatMonthKey(year, month)
	prev := a.start.AddDate(0, -1, 0)
	next := a.start.AddDate(0, 1, 0)
	currentStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, a.loc)
	nextKey := ""
	if !next.After(currentStart) {
		nextKey = formatMonthKey(next.Year(), int(next.Month()))
	}
	isEmpty := a.trackedCount == 0 && a.buriedCount == 0 && a.purgedCount == 0 &&
		a.sparedCount == 0 && a.resurrectedCount == 0 && a.extendedCount == 0 &&
		a.recoverableBytes == 0
	return MonthlyReview{
		Year:                year,
		Month:               month,
		MonthKey:            key,
		IsEmpty:             isEmpty,
		TrackedCount:        a.trackedCount,
		BuriedCount:         a.buriedCount,
		PurgedCount:         a.purgedCount,
		SparedCount:         a.sparedCount,
		ResurrectedCount:    a.resurrectedCount,
		ExtendedCount:       a.extendedCount,
		FreedBytes:          freed,
		FreedBytesEstimated: estimated,
		RecoverableBytes:    a.recoverableBytes,
		LifetimeFreedBytes:  max(int64(0), stats.PurgedBytes),
		Categories:          buildMonthlyCategories(a.categories),
		AvailableMonths:     buildAvailableMonths(a.months, currentStart),
		PrevMonthKey:        formatMonthKey(prev.Year(), int(prev.Month())),
		NextMonthKey:        nextKey,
	}
}

func estimateMonthlyFreedBytes(purgedCount int, stats Stats) (int64, bool) {
	if purgedCount <= 0 || stats.PurgedBytes <= 0 {
		return 0, false
	}
	if stats.Purged <= 0 || int64(purgedCount) >= stats.Purged {
		return stats.PurgedBytes, false
	}
	share := float64(stats.PurgedBytes) * (float64(purgedCount) / float64(stats.Purged))
	est := int64(math.Round(share))
	if est < 0 {
		return 0, true
	}
	if est > stats.PurgedBytes {
		return stats.PurgedBytes, true
	}
	return est, true
}

func buildMonthlyCategories(counts map[string]int) []MonthlyCategory {
	total := 0
	for _, n := range counts {
		total += n
	}
	if total == 0 {
		return []MonthlyCategory{}
	}
	out := make([]MonthlyCategory, 0, len(counts))
	for key, n := range counts {
		if n <= 0 {
			continue
		}
		pct := max(1, int(math.Round(float64(n)*100.0/float64(total))))
		out = append(out, MonthlyCategory{Key: key, Count: n, Percent: pct})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Count != out[j].Count {
			return out[i].Count > out[j].Count
		}
		return categoryOrder(out[i].Key) < categoryOrder(out[j].Key)
	})
	return out
}

func buildAvailableMonths(seen map[string]struct{}, currentStart time.Time) []string {
	merged := make(map[string]struct{}, len(seen)+2)
	for k := range seen {
		merged[k] = struct{}{}
	}
	prev := currentStart.AddDate(0, -1, 0)
	merged[formatMonthKey(currentStart.Year(), int(currentStart.Month()))] = struct{}{}
	merged[formatMonthKey(prev.Year(), int(prev.Month()))] = struct{}{}

	list := make([]string, 0, len(merged))
	for k := range merged {
		list = append(list, k)
	}
	sort.Slice(list, func(i, j int) bool { return list[i] > list[j] })
	if len(list) > maxAvailableMonths {
		list = list[:maxAvailableMonths]
	}
	return list
}

func isMonthlyAction(action string) bool {
	switch action {
	case ActionAdded, ActionBuried, ActionRecycled, ActionPurged, ActionResurrected, ActionCanceled, ActionExtended:
		return true
	}
	return false
}

func formatMonthKey(year, month int) string {
	return fmt.Sprintf("%04d-%02d", year, month)
}

func categoryOrder(key string) int {
	switch key {
	case CategoryDownloads:
		return 0
	case CategoryDesktop:
		return 1
	case CategoryScreenshots:
		return 2
	case CategoryTemp:
		return 3
	case CategoryContainers:
		return 4
	default:
		return 5
	}
}

func classifyMonthlyCategory(rawPath string, hints normalizedHints) string {
	lower := strings.ToLower(strings.TrimSpace(rawPath))
	if strings.HasPrefix(lower, "docker:") || strings.HasPrefix(lower, "podman:") || strings.HasPrefix(lower, "nerdctl:") {
		return CategoryContainers
	}
	norm := normalizeMatchPath(rawPath)
	if norm == "" {
		return CategoryOther
	}
	if matchHintPrefix(norm, hints.screenshots) {
		return CategoryScreenshots
	}
	if matchHintPrefix(norm, hints.downloads) {
		return CategoryDownloads
	}
	if matchHintPrefix(norm, hints.desktop) {
		return CategoryDesktop
	}
	for _, tempDir := range hints.temps {
		if matchHintPrefix(norm, tempDir) {
			return CategoryTemp
		}
	}
	return classifyByPathSegments(norm)
}

func matchHintPrefix(normPath, normRoot string) bool {
	if normRoot == "" {
		return false
	}
	return normPath == normRoot || strings.HasPrefix(normPath, normRoot+"/")
}

func classifyByPathSegments(normPath string) string {
	for _, seg := range strings.Split(normPath, "/") {
		switch seg {
		case "screenshots", "screenshot", "截图", "截圖", "スクリーンショット":
			return CategoryScreenshots
		case "downloads", "download", "下载", "下載":
			return CategoryDownloads
		case "desktop", "桌面":
			return CategoryDesktop
		case "temp", "tmp", "cache", ".cache", "scratch":
			return CategoryTemp
		}
	}
	return CategoryOther
}
