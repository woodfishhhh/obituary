package app

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/explorer"
	"github.com/woodfishhhh/obituary/internal/i18n"
	"github.com/woodfishhhh/obituary/internal/rules"
	"github.com/woodfishhhh/obituary/internal/sizeunit"
)

const (
	notificationStateFile    = "notification-state.json"
	notificationStateTemp    = "notification-state.json.tmp"
	notificationStateLock    = "notification-state.lock"
	notificationStateVersion = 1
	upcomingCooldownFull     = 24 * time.Hour
	upcomingCooldownCrossDay = 18 * time.Hour
	milestoneCooldown        = 24 * time.Hour
	clockRollbackResetWindow = 5 * time.Minute
	maxNotificationWalkEntry = 5000
	attentionMaxSeenEntries  = 2000
)

// NotificationKind identifies which gentle reminder category triggered.
type NotificationKind string

const (
	NotifyAttention NotificationKind = "attention"
	NotifyUpcoming  NotificationKind = "upcoming"
	NotifyMilestone NotificationKind = "milestone"
)

// Notification describes one silent, privacy-preserving reminder.
type Notification struct {
	Kind  NotificationKind
	Title string
	Body  string
	Page  string
}

// Notifier delivers gentle desktop notifications without blocking Tick.
type Notifier interface {
	Notify(Notification) error
}

// NotifyFunc adapts a plain function to Notifier.
type NotifyFunc func(Notification) error

// Notify invokes f(n).
func (f NotifyFunc) Notify(n Notification) error { return f(n) }

var (
	notifierMu                sync.RWMutex
	activeNotifier            Notifier
	supportsNotificationClick = runtime.GOOS == "windows" || runtime.GOOS == "darwin"
)

// SetNotifier registers the process-wide desktop notifier (typically by tray).
func SetNotifier(n Notifier) {
	notifierMu.Lock()
	activeNotifier = n
	notifierMu.Unlock()
}

func currentNotifier() Notifier {
	notifierMu.RLock()
	defer notifierMu.RUnlock()
	return activeNotifier
}

// AttentionSummary describes pending user decisions and recovery diagnostics.
type AttentionSummary struct {
	Decisions    int
	Diagnostics  int
	Fingerprints []string
}

// Total returns the combined pending decision and diagnostic count.
func (a AttentionSummary) Total() int { return a.Decisions + a.Diagnostics }

type notificationState struct {
	Version                int              `json:"version"`
	LastUpcomingAt         time.Time        `json:"lastUpcomingAt,omitzero"`
	SeenAttention          map[string]int64 `json:"seenAttention,omitempty"`
	MilestoneInitialized   bool             `json:"milestoneInitialized"`
	MilestoneBaselineBytes int64            `json:"milestoneBaselineBytes"`
	LastMilestoneAt        time.Time        `json:"lastMilestoneAt,omitzero"`
}

func notifyTick(svc *lifecycle.Service, cfg config.Config) {
	n := currentNotifier()
	if n == nil {
		return
	}
	now := time.Now()
	if svc.Now != nil {
		now = svc.Now()
	}
	_ = EvaluateAndNotify(svc, cfg, now, n)
}

// AttentionCounts reports pending decisions and recovery diagnostics for the tray.
func (r *Resident) AttentionCounts() (decisions, diagnostics int, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	state, _, err := r.view()
	if err != nil {
		return 0, 0, err
	}
	summary, _ := collectAttention(r.Service, state)
	return summary.Decisions, summary.Diagnostics, nil
}

// EvaluateAndNotify evaluates gentle reminder rules in strict priority order,
// delivering at most one notification per call and persisting deduplication state.
func EvaluateAndNotify(svc *lifecycle.Service, cfg config.Config, now time.Time, notifier Notifier) error {
	if !cfg.Notifications.Enabled || notifier == nil {
		return nil
	}
	state, err := svc.Store.Inspect()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(svc.Store.Home, 0o700); err != nil {
		return err
	}
	release, err := ledger.LockFile(filepath.Join(svc.Store.Home, notificationStateLock), true)
	if err != nil {
		return err
	}
	defer release()
	return evaluateLocked(svc, cfg, state, now, notifier)
}

func evaluateLocked(svc *lifecycle.Service, cfg config.Config, state ledger.State, now time.Time, notifier Notifier) error {
	ns, dirty := loadNotificationState(svc.Store.Home)
	if clampFutureTimestamps(&ns, now) {
		dirty = true
	}
	if syncMilestoneBaseline(&ns, state.Stats.PurgedBytes) {
		dirty = true
	}
	lang := i18n.Resolve(cfg.UI.Language, i18n.SystemLanguage)
	unit := sizeunit.Resolve(cfg.UI.SizeUnit)
	sent, nextDirty, notifyErr := dispatchHighestPriority(svc, cfg, state, &ns, now, lang, unit, notifier)
	if nextDirty {
		dirty = true
	}
	if dirty || sent {
		if saveErr := saveNotificationState(svc.Store.Home, ns); saveErr != nil {
			return errors.Join(notifyErr, saveErr)
		}
	}
	return notifyErr
}

func dispatchHighestPriority(svc *lifecycle.Service, cfg config.Config, state ledger.State, ns *notificationState, now time.Time, lang i18n.Language, unit sizeunit.Unit, notifier Notifier) (sent, dirty bool, err error) {
	if cfg.Notifications.AttentionAlerts {
		sent, dirty, err = tryAttentionNotification(svc, state, ns, now, lang, notifier)
		if sent || err != nil {
			return sent, dirty, err
		}
	}
	if cfg.Notifications.UpcomingDigest {
		sent, err = tryUpcomingNotification(state, ns, now, lang, unit, notifier)
		if sent || err != nil {
			return sent, dirty, err
		}
	}
	if cfg.Notifications.SpaceMilestones {
		sent, err = tryMilestoneNotification(cfg, state.Stats.PurgedBytes, ns, now, lang, unit, notifier)
		if sent || err != nil {
			return sent, dirty, err
		}
	}
	return false, dirty, nil
}

func tryAttentionNotification(svc *lifecycle.Service, state ledger.State, ns *notificationState, now time.Time, lang i18n.Language, notifier Notifier) (sent, dirty bool, err error) {
	att, complete := collectAttention(svc, state)
	if hasUnseenFingerprint(ns.SeenAttention, att.Fingerprints) {
		notif := buildAttentionNotification(lang, att.Total())
		if err := notifier.Notify(notif); err != nil {
			return false, false, err
		}
		recordAttentionFingerprints(ns, att.Fingerprints, now, complete)
		return true, true, nil
	}
	if complete && pruneSeenAttention(ns, att.Fingerprints) {
		return false, true, nil
	}
	return false, false, nil
}

func tryUpcomingNotification(state ledger.State, ns *notificationState, now time.Time, lang i18n.Language, unit sizeunit.Unit, notifier Notifier) (bool, error) {
	if !upcomingDigestDue(ns.LastUpcomingAt, now) {
		return false, nil
	}
	count, totalBytes := summarizeUpcoming24h(state.Items, now)
	if count == 0 {
		return false, nil
	}
	if err := notifier.Notify(buildUpcomingNotification(lang, unit, count, totalBytes)); err != nil {
		return false, err
	}
	ns.LastUpcomingAt = now.UTC()
	return true, nil
}

func tryMilestoneNotification(cfg config.Config, purgedBytes int64, ns *notificationState, now time.Time, lang i18n.Language, unit sizeunit.Unit, notifier Notifier) (bool, error) {
	mb := cfg.Notifications.SpaceMilestoneMB
	if mb < 1 || mb > config.MaxNotificationMilestoneMB {
		return false, nil
	}
	threshold := int64(mb) << 20
	delta := purgedBytes - ns.MilestoneBaselineBytes
	if delta < threshold || !milestoneDue(ns.LastMilestoneAt, now) {
		return false, nil
	}
	if err := notifier.Notify(buildMilestoneNotification(lang, unit, delta)); err != nil {
		return false, err
	}
	ns.MilestoneBaselineBytes = purgedBytes
	ns.LastMilestoneAt = now.UTC()
	return true, nil
}

func collectAttention(svc *lifecycle.Service, state ledger.State) (AttentionSummary, bool) {
	var out AttentionSummary
	complete := true
	for _, p := range lifecycle.ExistingProposals(state.Proposals) {
		out.Decisions++
		out.Fingerprints = append(out.Fingerprints, fmt.Sprintf("proposal:%d:%s", p.ID, p.Kind))
	}
	for _, it := range state.Items {
		if it.Stuck() {
			out.Decisions++
			out.Fingerprints = append(out.Fingerprints, fmt.Sprintf("stuck:%d", it.ID))
		}
	}
	if svc != nil && svc.FS != nil {
		graves, graveErr := svc.DiagnosePendingGraves()
		if graveErr != nil {
			complete = false
		}
		for _, g := range graves {
			out.Diagnostics++
			out.Fingerprints = append(out.Fingerprints, fmt.Sprintf("grave:%d:%s", g.ID, g.Kind))
		}
	}
	conflicts, expErr := explorer.DiagnosePermissions(svc)
	if expErr != nil {
		complete = false
	}
	for _, c := range conflicts {
		out.Diagnostics++
		out.Fingerprints = append(out.Fingerprints, "explorer:"+hashDirectory(c.Directory))
	}
	if !collectPendingRules(svc, state, &out) {
		complete = false
	}
	return out, complete
}

func collectPendingRules(svc *lifecycle.Service, state ledger.State, out *AttentionSummary) bool {
	if svc == nil || svc.Store.Home == "" {
		return true
	}
	trust := Engine(svc).Trust
	seen := map[string]bool{}
	var projects []os.FileInfo
	complete := true
	for _, root := range attentionProjectRoots(state) {
		file, err := trust.Check(filepath.Join(root, ".obitrules"))
		if err != nil {
			complete = false
			continue
		}
		if file.Status == rules.Absent || seen[file.Path] || sameRuleDir(&projects, root) {
			continue
		}
		seen[file.Path] = true
		if file.Status == rules.Untrusted || file.Status == rules.Changed || file.Status == rules.Missing {
			out.Decisions++
			out.Fingerprints = append(out.Fingerprints, fmt.Sprintf("rule:%s:%s:%s", hashDirectory(file.Path), file.Status, file.SHA256))
		}
	}
	return complete
}

func sameRuleDir(projects *[]os.FileInfo, root string) bool {
	info, err := os.Stat(root)
	if err != nil {
		return false
	}
	if slices.ContainsFunc(*projects, func(known os.FileInfo) bool { return os.SameFile(info, known) }) {
		return true
	}
	*projects = append(*projects, info)
	return false
}

func attentionProjectRoots(state ledger.State) []string {
	var roots []string
	for root := range state.Projects {
		roots = append(roots, root)
	}
	for _, p := range state.Proposals {
		roots = append(roots, p.Project)
	}
	for _, it := range state.Items {
		roots = append(roots, it.Project)
	}
	for _, b := range state.Burials {
		roots = append(roots, b.Project)
	}
	for _, w := range state.Watches {
		roots = append(roots, w.Project)
	}
	slices.Sort(roots)
	return slices.DeleteFunc(slices.Compact(roots), func(root string) bool { return root == "" })
}

func hashDirectory(dir string) string {
	sum := sha256.Sum256([]byte(strings.ToLower(filepath.Clean(dir))))
	return hex.EncodeToString(sum[:12])
}

func summarizeUpcoming24h(items []ledger.Item, now time.Time) (count int, totalBytes int64) {
	cutoff := now.Add(24 * time.Hour)
	for _, it := range items {
		if it.Stuck() || it.ExpiresAt.After(cutoff) {
			continue
		}
		count++
		if it.IsFile() {
			totalBytes += measurePathBounded(it.Path)
		}
	}
	return count, totalBytes
}

func measurePathBounded(path string) int64 {
	info, err := os.Lstat(path)
	if err != nil {
		return 0
	}
	if !info.IsDir() {
		if info.Mode().IsRegular() {
			return info.Size()
		}
		return 0
	}
	var total int64
	entries := 0
	_ = filepath.WalkDir(path, func(_ string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		entries++
		if entries > maxNotificationWalkEntry {
			return fs.SkipAll
		}
		if d.Type().IsRegular() {
			if fi, err := d.Info(); err == nil {
				total += fi.Size()
			}
		}
		return nil
	})
	return total
}

func upcomingDigestDue(lastSent, now time.Time) bool {
	if lastSent.IsZero() {
		return true
	}
	if now.Before(lastSent) {
		return false
	}
	elapsed := now.Sub(lastSent)
	if elapsed >= upcomingCooldownFull {
		return true
	}
	if elapsed >= upcomingCooldownCrossDay && !sameLocalDay(lastSent, now) {
		return true
	}
	return false
}

func milestoneDue(lastSent, now time.Time) bool {
	if lastSent.IsZero() {
		return true
	}
	if now.Before(lastSent) {
		return false
	}
	return now.Sub(lastSent) >= milestoneCooldown
}

func sameLocalDay(a, b time.Time) bool {
	loc := b.Location()
	ay, am, ad := a.In(loc).Date()
	by, bm, bd := b.Date()
	return ay == by && am == bm && ad == bd
}

func clampFutureTimestamps(ns *notificationState, now time.Time) bool {
	changed := false
	if !ns.LastUpcomingAt.IsZero() && ns.LastUpcomingAt.Sub(now) > clockRollbackResetWindow {
		ns.LastUpcomingAt = now.UTC()
		changed = true
	}
	if !ns.LastMilestoneAt.IsZero() && ns.LastMilestoneAt.Sub(now) > clockRollbackResetWindow {
		ns.LastMilestoneAt = now.UTC()
		changed = true
	}
	return changed
}

func syncMilestoneBaseline(ns *notificationState, purgedBytes int64) bool {
	if !ns.MilestoneInitialized || purgedBytes < ns.MilestoneBaselineBytes {
		ns.MilestoneInitialized = true
		ns.MilestoneBaselineBytes = purgedBytes
		return true
	}
	return false
}

func hasUnseenFingerprint(seen map[string]int64, current []string) bool {
	for _, fp := range current {
		if _, ok := seen[fp]; !ok {
			return true
		}
	}
	return false
}

func recordAttentionFingerprints(ns *notificationState, current []string, now time.Time, complete bool) {
	if ns.SeenAttention == nil {
		ns.SeenAttention = map[string]int64{}
	}
	ts := now.UTC().Unix()
	for _, fp := range current {
		if _, ok := ns.SeenAttention[fp]; !ok {
			ns.SeenAttention[fp] = ts
		}
	}
	if complete {
		pruneSeenAttention(ns, current)
	}
	trimSeenAttention(ns)
}

func pruneSeenAttention(ns *notificationState, current []string) bool {
	if len(ns.SeenAttention) == 0 {
		return false
	}
	active := make(map[string]struct{}, len(current))
	for _, fp := range current {
		active[fp] = struct{}{}
	}
	changed := false
	for fp := range ns.SeenAttention {
		if _, ok := active[fp]; !ok {
			delete(ns.SeenAttention, fp)
			changed = true
		}
	}
	return changed
}

func trimSeenAttention(ns *notificationState) {
	if len(ns.SeenAttention) <= attentionMaxSeenEntries {
		return
	}
	keys := make([]string, 0, len(ns.SeenAttention))
	for k := range ns.SeenAttention {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		return cmp.Compare(ns.SeenAttention[a], ns.SeenAttention[b])
	})
	for _, k := range keys[:len(keys)-attentionMaxSeenEntries] {
		delete(ns.SeenAttention, k)
	}
}

func loadNotificationState(home string) (notificationState, bool) {
	fresh := notificationState{Version: notificationStateVersion, SeenAttention: map[string]int64{}}
	root, err := os.OpenRoot(home)
	if err != nil {
		return fresh, false
	}
	defer root.Close()
	data, err := root.ReadFile(notificationStateFile)
	if err != nil || len(data) == 0 {
		return fresh, false
	}
	var ns notificationState
	if err := json.Unmarshal(data, &ns); err != nil {
		return fresh, true // recover from corrupt file cleanly
	}
	if ns.Version == 0 {
		ns.Version = notificationStateVersion
	}
	if ns.SeenAttention == nil {
		ns.SeenAttention = map[string]int64{}
	}
	return ns, false
}

func saveNotificationState(home string, ns notificationState) error {
	root, err := os.OpenRoot(home)
	if err != nil {
		return err
	}
	defer root.Close()
	ns.Version = notificationStateVersion
	data, err := json.Marshal(ns)
	if err != nil {
		return err
	}
	if err := root.WriteFile(notificationStateTemp, data, 0o600); err != nil {
		return err
	}
	return root.Rename(notificationStateTemp, notificationStateFile)
}

func buildAttentionNotification(lang i18n.Language, count int) Notification {
	switch lang {
	case i18n.Chinese:
		return Notification{
			Kind:  NotifyAttention,
			Title: "文件墓碑 · 需要确认",
			Body:  fmt.Sprintf("有 %d 项需要你确认或处理", count),
			Page:  "decisions",
		}
	case i18n.TraditionalChinese:
		return Notification{
			Kind:  NotifyAttention,
			Title: "文件墓碑 · 需要確認",
			Body:  fmt.Sprintf("有 %d 項需要你確認或處理", count),
			Page:  "decisions",
		}
	case i18n.Japanese:
		return Notification{
			Kind:  NotifyAttention,
			Title: "FileTomb · 確認が必要です",
			Body:  fmt.Sprintf("確認・対応が必要な項目が %d 件あります", count),
			Page:  "decisions",
		}
	}
	body := fmt.Sprintf("%d items need your confirmation or attention", count)
	if count == 1 {
		body = "1 item needs your confirmation or attention"
	}
	return Notification{
		Kind:  NotifyAttention,
		Title: "FileTomb · Needs attention",
		Body:  body,
		Page:  "decisions",
	}
}

func buildUpcomingNotification(lang i18n.Language, unit sizeunit.Unit, count int, totalBytes int64) Notification {
	size := sizeunit.Format(totalBytes, unit)
	switch lang {
	case i18n.Chinese:
		action := "可在托盘打开文件墓碑查看或续命"
		if supportsNotificationClick {
			action = "点击查看或续命"
		}
		return Notification{
			Kind:  NotifyUpcoming,
			Title: "文件墓碑 · 即将移入墓地",
			Body:  fmt.Sprintf("未来 24 小时有 %d 项（共 %s）将移入墓地，%s", count, size, action),
			Page:  "upcoming",
		}
	case i18n.TraditionalChinese:
		action := "可在系統匣開啟文件墓碑檢視或續命"
		if supportsNotificationClick {
			action = "點擊檢視或續命"
		}
		return Notification{
			Kind:  NotifyUpcoming,
			Title: "文件墓碑 · 即將移入墓地",
			Body:  fmt.Sprintf("未來 24 小時有 %d 項（共 %s）將移入墓地，%s", count, size, action),
			Page:  "upcoming",
		}
	case i18n.Japanese:
		action := "トレイから FileTomb を開いて確認・延長できます"
		if supportsNotificationClick {
			action = "クリックして確認または延長"
		}
		return Notification{
			Kind:  NotifyUpcoming,
			Title: "FileTomb · まもなく墓地へ移動",
			Body:  fmt.Sprintf("24 時間以内に %d 件（合計 %s）が墓地へ移動します。%s", count, size, action),
			Page:  "upcoming",
		}
	}
	action := "Open FileTomb from the tray to review or extend."
	if supportsNotificationClick {
		action = "Click to review or extend."
	}
	body := fmt.Sprintf("%d items (%s) will move to the graveyard within 24 hours. %s", count, size, action)
	if count == 1 {
		body = fmt.Sprintf("1 item (%s) will move to the graveyard within 24 hours. %s", size, action)
	}
	return Notification{
		Kind:  NotifyUpcoming,
		Title: "FileTomb · Expiring soon",
		Body:  body,
		Page:  "upcoming",
	}
}

func buildMilestoneNotification(lang i18n.Language, unit sizeunit.Unit, freedBytes int64) Notification {
	size := sizeunit.Format(freedBytes, unit)
	switch lang {
	case i18n.Chinese:
		return Notification{
			Kind:  NotifyMilestone,
			Title: "文件墓碑 · 空间已释放",
			Body:  fmt.Sprintf("近期已帮你自动释放 %s（可在墓地找回最近文件）", size),
			Page:  "graveyard",
		}
	case i18n.TraditionalChinese:
		return Notification{
			Kind:  NotifyMilestone,
			Title: "文件墓碑 · 空間已釋放",
			Body:  fmt.Sprintf("近期已自動幫你釋放 %s（可在墓地找回最近檔案）", size),
			Page:  "graveyard",
		}
	case i18n.Japanese:
		return Notification{
			Kind:  NotifyMilestone,
			Title: "FileTomb · 容量を解放しました",
			Body:  fmt.Sprintf("最近 %s の容量を自動解放しました（直近のファイルは墓地から復元できます）", size),
			Page:  "graveyard",
		}
	}
	return Notification{
		Kind:  NotifyMilestone,
		Title: "FileTomb · Space freed",
		Body:  fmt.Sprintf("Automatically freed %s recently (recent files can still be restored from the graveyard)", size),
		Page:  "graveyard",
	}
}
