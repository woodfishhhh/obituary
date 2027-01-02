package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/woodfishhhh/obituary/internal/config"
	"github.com/woodfishhhh/obituary/internal/core/ledger"
	"github.com/woodfishhhh/obituary/internal/core/lifecycle"
	"github.com/woodfishhhh/obituary/internal/sizeunit"
	"github.com/woodfishhhh/obituary/internal/winfs"
)

type spyNotifier struct {
	sent []Notification
	err  error
}

func (s *spyNotifier) Notify(n Notification) error {
	if s.err != nil {
		return s.err
	}
	s.sent = append(s.sent, n)
	return nil
}

func newNotificationFixture(t *testing.T, stats ledger.Stats, items []ledger.Item, proposals []ledger.Proposal) *lifecycle.Service {
	t.Helper()
	home := filepath.Join(t.TempDir(), "home")
	svc := &lifecycle.Service{Store: ledger.Store{Home: home}, FS: winfs.FS{}}
	if err := svc.Store.Update(func(st *ledger.State) error {
		st.Stats = stats
		st.Items = items
		st.Proposals = proposals
		if st.NextID < 100 {
			st.NextID = 100
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return svc
}

func defaultNotifyConfig(lang string) config.Config {
	cfg := config.Default()
	cfg.UI.Language = lang
	return cfg
}

func TestNotificationsDisabledAndPerCategorySwitches(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.Local)
	file := filepath.Join(t.TempDir(), "soon.bin")
	if err := os.WriteFile(file, make([]byte, 2048), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := newNotificationFixture(t,
		ledger.Stats{},
		[]ledger.Item{{ID: 1, Path: file, ExpiresAt: now.Add(2 * time.Hour)}},
		[]ledger.Proposal{{ID: 2, Kind: ledger.ProposalOnboard, Candidates: []ledger.Candidate{{Path: file, Lifespan: "1d"}}}},
	)
	spy := &spyNotifier{}
	cfg := defaultNotifyConfig("zh-CN")
	cfg.Notifications.Enabled = false
	if err := EvaluateAndNotify(svc, cfg, now, spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 0 {
		t.Fatalf("disabled master switch still notified: %+v", spy.sent)
	}

	cfg.Notifications.Enabled = true
	cfg.Notifications.AttentionAlerts = false
	cfg.Notifications.UpcomingDigest = false
	if err := EvaluateAndNotify(svc, cfg, now, spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 0 {
		t.Fatalf("disabled category switches still notified: %+v", spy.sent)
	}
}

func TestUpcomingDigestRateLimitAndCrossDayRule(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	now := time.Date(2026, 12, 4, 22, 0, 0, 0, time.Local)
	file := filepath.Join(t.TempDir(), "temp-pack.zip")
	if err := os.WriteFile(file, make([]byte, 4096), 0o600); err != nil {
		t.Fatal(err)
	}
	far := filepath.Join(t.TempDir(), "later.txt")
	if err := os.WriteFile(far, make([]byte, 8192), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := newNotificationFixture(t, ledger.Stats{}, []ledger.Item{
		{ID: 1, Path: file, ExpiresAt: now.Add(4 * time.Hour)},
		{ID: 2, Path: far, ExpiresAt: now.Add(48 * time.Hour)},
	}, nil)
	spy := &spyNotifier{}
	cfg := defaultNotifyConfig("zh-CN")

	if err := EvaluateAndNotify(svc, cfg, now, spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 1 || spy.sent[0].Kind != NotifyUpcoming || spy.sent[0].Page != "upcoming" {
		t.Fatalf("first upcoming digest: %+v", spy.sent)
	}
	// Same day / < 18h across day boundary must stay silent.
	for _, delta := range []time.Duration{time.Hour, 12 * time.Hour, 17*time.Hour + 59*time.Minute} {
		if err := EvaluateAndNotify(svc, cfg, now.Add(delta), spy); err != nil {
			t.Fatal(err)
		}
		if len(spy.sent) != 1 {
			t.Fatalf("re-notified too early at +%s: %+v", delta, spy.sent)
		}
	}
	// Crossed local calendar day (22:00 -> next day 16:30, elapsed = 18h30m >= 18h).
	if err := EvaluateAndNotify(svc, cfg, now.Add(18*time.Hour+30*time.Minute), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 2 {
		t.Fatalf("expected cross-day >=18h digest, got %d", len(spy.sent))
	}

	// Same calendar day (16:30 -> 23:00 = 6.5h) must wait full 24h.
	second := now.Add(18*time.Hour + 30*time.Minute)
	if err := EvaluateAndNotify(svc, cfg, second.Add(6*time.Hour), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 2 {
		t.Fatalf("fired too soon on same day: %+v", spy.sent)
	}
	if err := EvaluateAndNotify(svc, cfg, second.Add(24*time.Hour), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 3 {
		t.Fatalf("expected 24h cooldown digest, got %d", len(spy.sent))
	}
}

func TestLegacyBaselinePreventsSurpriseMilestoneAndRespectsCooldown(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	now := time.Date(2026, 12, 4, 9, 0, 0, 0, time.Local)
	const existingBytes = int64(2) << 30 // 2 GiB already purged in prior versions
	svc := newNotificationFixture(t, ledger.Stats{PurgedBytes: existingBytes}, nil, nil)
	spy := &spyNotifier{}
	cfg := defaultNotifyConfig("en")

	// First run initializes baseline to existing PurgedBytes and stays silent.
	if err := EvaluateAndNotify(svc, cfg, now, spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 0 {
		t.Fatalf("legacy baseline triggered surprise milestone: %+v", spy.sent)
	}

	// +499 MiB stays below 500 MiB threshold.
	setPurged := func(n int64) {
		if err := svc.Store.Update(func(st *ledger.State) error { st.Stats.PurgedBytes = n; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	setPurged(existingBytes + (499 << 20))
	if err := EvaluateAndNotify(svc, cfg, now.Add(time.Hour), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 0 {
		t.Fatalf("below-threshold milestone fired: %+v", spy.sent)
	}

	// Reaching +500 MiB triggers milestone.
	setPurged(existingBytes + (500 << 20))
	if err := EvaluateAndNotify(svc, cfg, now.Add(2*time.Hour), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 1 || spy.sent[0].Kind != NotifyMilestone || spy.sent[0].Page != "graveyard" {
		t.Fatalf("expected milestone notification, got %+v", spy.sent)
	}

	// Another +700 MiB within 24h must wait; after 24h it fires once.
	setPurged(existingBytes + (1200 << 20))
	if err := EvaluateAndNotify(svc, cfg, now.Add(20*time.Hour), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 1 {
		t.Fatalf("milestone violated 24h cooldown: %+v", spy.sent)
	}
	if err := EvaluateAndNotify(svc, cfg, now.Add(26*time.Hour), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 2 {
		t.Fatalf("expected second milestone after 24h, got %d", len(spy.sent))
	}
}

func TestSingleNotificationPerTickPriorityOrder(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	now := time.Date(2026, 12, 4, 8, 0, 0, 0, time.Local)
	candidate := filepath.Join(t.TempDir(), "big.bin")
	if err := os.WriteFile(candidate, make([]byte, 1024), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := newNotificationFixture(t,
		ledger.Stats{PurgedBytes: 0},
		[]ledger.Item{{ID: 10, Path: candidate, ExpiresAt: now.Add(3 * time.Hour)}},
		[]ledger.Proposal{{ID: 20, Kind: ledger.ProposalLarge, Candidates: []ledger.Candidate{{Path: candidate, Lifespan: "1d"}}}},
	)
	spy := &spyNotifier{}
	cfg := defaultNotifyConfig("zh-CN")

	// Tick 1: baseline initializes at 0, and ONLY Attention fires (highest priority).
	if err := EvaluateAndNotify(svc, cfg, now, spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 1 || spy.sent[0].Kind != NotifyAttention {
		t.Fatalf("tick 1 want attention only, got %+v", spy.sent)
	}

	// Increase purged bytes past milestone before Tick 2.
	if err := svc.Store.Update(func(st *ledger.State) error { st.Stats.PurgedBytes = 600 << 20; return nil }); err != nil {
		t.Fatal(err)
	}
	// Tick 2: Attention already seen, so ONLY Upcoming fires.
	if err := EvaluateAndNotify(svc, cfg, now.Add(5*time.Minute), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 2 || spy.sent[1].Kind != NotifyUpcoming {
		t.Fatalf("tick 2 want upcoming only, got %+v", spy.sent)
	}

	// Tick 3: Attention seen and Upcoming on cooldown, so ONLY Milestone fires.
	if err := EvaluateAndNotify(svc, cfg, now.Add(10*time.Minute), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 3 || spy.sent[2].Kind != NotifyMilestone {
		t.Fatalf("tick 3 want milestone only, got %+v", spy.sent)
	}

	// Tick 4: Nothing new -> silent.
	if err := EvaluateAndNotify(svc, cfg, now.Add(15*time.Minute), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 3 {
		t.Fatalf("tick 4 should be silent, got %+v", spy.sent)
	}
}

func TestAttentionFingerprintDeduplicationAcrossRestartsAndErrors(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.Local)
	p1 := filepath.Join(t.TempDir(), "a.tmp")
	p2 := filepath.Join(t.TempDir(), "b.tmp")
	for _, p := range []string{p1, p2} {
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	svc := newNotificationFixture(t, ledger.Stats{}, []ledger.Item{
		{ID: 1, Path: p1, ExpiresAt: now.Add(-time.Hour), NextAttempt: ledger.RetryStopped},
	}, []ledger.Proposal{
		{ID: 2, Kind: ledger.ProposalGraveyardQuota, Candidates: []ledger.Candidate{{Path: p2, Lifespan: "7d"}}},
	})
	cfg := defaultNotifyConfig("en")

	// Delivery failure must NOT mark fingerprints as seen.
	failing := &spyNotifier{err: errors.New("desktop session unavailable")}
	if err := EvaluateAndNotify(svc, cfg, now, failing); err == nil {
		t.Fatal("expected delivery error")
	}

	// Retry succeeds once.
	spy := &spyNotifier{}
	if err := EvaluateAndNotify(svc, cfg, now.Add(time.Minute), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 1 {
		t.Fatalf("want 1 alert after recovery, got %+v", spy.sent)
	}

	// Simulated daemon restart (fresh Service instance pointing at same Home).
	restarted := &lifecycle.Service{Store: ledger.Store{Home: svc.Store.Home}, FS: winfs.FS{}}
	if err := EvaluateAndNotify(restarted, cfg, now.Add(10*time.Minute), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 1 {
		t.Fatalf("restarted daemon duplicated alert: %+v", spy.sent)
	}

	// New Explorer permission conflict triggers a single new alert.
	expDir := filepath.Join(t.TempDir(), "protected-folder")
	if err := os.MkdirAll(expDir, 0o700); err != nil {
		t.Fatal(err)
	}
	expJSON := `{"dir-1":{"path":` + mustJSON(t, expDir) + `,"permissionError":"access denied","failureCount":2}}`
	if err := os.WriteFile(filepath.Join(svc.Store.Home, "explorer.json"), []byte(expJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EvaluateAndNotify(restarted, cfg, now.Add(20*time.Minute), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 2 {
		t.Fatalf("new explorer conflict should trigger once, got %+v", spy.sent)
	}
	// Repeating again stays silent.
	if err := EvaluateAndNotify(restarted, cfg, now.Add(25*time.Minute), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 2 {
		t.Fatalf("explorer conflict repeated: %+v", spy.sent)
	}
}

func TestNotificationTextContainsNoSensitivePathsOrFilenames(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	dir := filepath.Join(t.TempDir(), "AlicePrivateFolder")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	secret1 := filepath.Join(dir, "secret-payroll-2026.xlsx")
	secret2 := filepath.Join(dir, "id_rsa_prod.pem")
	for _, p := range []string{secret1, secret2} {
		if err := os.WriteFile(p, make([]byte, 4096), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Date(2026, 12, 4, 14, 0, 0, 0, time.Local)
	svc := newNotificationFixture(t,
		ledger.Stats{PurgedBytes: 0},
		[]ledger.Item{
			{ID: 1, Path: secret1, ExpiresAt: now.Add(2 * time.Hour)},
			{ID: 2, Path: secret2, ExpiresAt: now.Add(-time.Hour), NextAttempt: ledger.RetryStopped},
		},
		[]ledger.Proposal{
			{ID: 3, Kind: ledger.ProposalLarge, Project: dir, Candidates: []ledger.Candidate{{Path: secret1, Lifespan: "1d"}}},
		},
	)
	expJSON := `{"dir-1":{"path":` + mustJSON(t, dir) + `,"permissionError":"denied","failureCount":1}}`
	if err := os.WriteFile(filepath.Join(svc.Store.Home, "explorer.json"), []byte(expJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	spy := &spyNotifier{}
	for _, lang := range []string{"zh-CN", "en"} {
		cfg := defaultNotifyConfig(lang)
		// Trigger all 3 types over consecutive ticks.
		if err := EvaluateAndNotify(svc, cfg, now, spy); err != nil {
			t.Fatal(err)
		}
		if err := EvaluateAndNotify(svc, cfg, now.Add(time.Minute), spy); err != nil {
			t.Fatal(err)
		}
		if err := svc.Store.Update(func(st *ledger.State) error { st.Stats.PurgedBytes += 600 << 20; return nil }); err != nil {
			t.Fatal(err)
		}
		if err := EvaluateAndNotify(svc, cfg, now.Add(25*time.Hour), spy); err != nil {
			t.Fatal(err)
		}
		now = now.Add(48 * time.Hour)
		// Reset state between languages for clean coverage.
		_ = os.Remove(filepath.Join(svc.Store.Home, notificationStateFile))
	}
	if len(spy.sent) < 6 {
		t.Fatalf("expected all 6 notifications across languages, got %d", len(spy.sent))
	}
	forbidden := []string{"AlicePrivateFolder", "secret-payroll-2026", "id_rsa_prod", ".xlsx", ".pem", `:\`, "/tmp/"}
	for _, n := range spy.sent {
		combined := n.Title + "\n" + n.Body
		for _, tok := range forbidden {
			if strings.Contains(combined, tok) {
				t.Fatalf("notification leaked sensitive path/filename %q in %+v", tok, n)
			}
		}
	}
}

func TestClockRollbackAndCorruptStateResilience(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	now := time.Date(2026, 12, 4, 15, 0, 0, 0, time.Local)
	file := filepath.Join(t.TempDir(), "item.bin")
	if err := os.WriteFile(file, make([]byte, 1024), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := newNotificationFixture(t, ledger.Stats{PurgedBytes: 900 << 20}, []ledger.Item{{ID: 1, Path: file, ExpiresAt: now.Add(3 * time.Hour)}}, nil)
	spy := &spyNotifier{}
	cfg := defaultNotifyConfig("zh-CN")

	if err := EvaluateAndNotify(svc, cfg, now, spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 1 {
		t.Fatalf("initial upcoming: %+v", spy.sent)
	}
	// Small rollback (1 minute) must not re-fire.
	if err := EvaluateAndNotify(svc, cfg, now.Add(-time.Minute), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 1 {
		t.Fatalf("small rollback re-fired: %+v", spy.sent)
	}
	// Large rollback (30 days back) resets future timestamp; 24h later it recovers cleanly.
	rolledBack := now.Add(-30 * 24 * time.Hour)
	if err := svc.Store.Update(func(st *ledger.State) error {
		st.Items = append(st.Items, ledger.Item{ID: 2, Path: file, ExpiresAt: rolledBack.Add(27 * time.Hour)})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := EvaluateAndNotify(svc, cfg, rolledBack, spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 1 {
		t.Fatalf("large rollback fired immediately: %+v", spy.sent)
	}
	if err := EvaluateAndNotify(svc, cfg, rolledBack.Add(25*time.Hour), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 2 {
		t.Fatalf("failed to recover after clock rollback: %+v", spy.sent)
	}

	// Corrupt state file recovers cleanly without falsely firing a milestone for existing 900 MiB.
	if err := os.WriteFile(filepath.Join(svc.Store.Home, notificationStateFile), []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg.Notifications.UpcomingDigest = false
	if err := EvaluateAndNotify(svc, cfg, now.Add(48*time.Hour), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 2 {
		t.Fatalf("corrupt state recovery falsely fired milestone: %+v", spy.sent)
	}
}

func TestTickHookAndResidentAttentionCounts(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	cfgDir := t.TempDir()
	t.Setenv("OBIT_CONFIG_DIR", cfgDir)
	if err := os.WriteFile(filepath.Join(cfgDir, "config.toml"), []byte("[ui]\nlanguage='zh-CN'\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 4, 16, 0, 0, 0, time.Local)
	file := filepath.Join(t.TempDir(), "soon.log")
	if err := os.WriteFile(file, make([]byte, 512), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := newNotificationFixture(t, ledger.Stats{}, []ledger.Item{
		{ID: 1, Path: file, ExpiresAt: now.Add(2 * time.Hour)},
		{ID: 2, Path: file, ExpiresAt: now.Add(-time.Hour), NextAttempt: ledger.RetryStopped},
	}, nil)
	svc.Now = func() time.Time { return now }

	spy := &spyNotifier{}
	SetNotifier(spy)
	t.Cleanup(func() { SetNotifier(nil) })

	if _, _, err := Tick(svc); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 1 || spy.sent[0].Kind != NotifyAttention {
		t.Fatalf("Tick did not trigger notification hook: %+v", spy.sent)
	}

	r := &Resident{Service: svc}
	decisions, diagnostics, err := r.AttentionCounts()
	if err != nil || decisions != 1 || diagnostics != 0 {
		t.Fatalf("AttentionCounts = (%d, %d, %v)", decisions, diagnostics, err)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestUntrustedRulesCountedAndDeduplicated(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	now := time.Date(2026, 12, 4, 17, 0, 0, 0, time.Local)
	proj := filepath.Join(t.TempDir(), "proj")
	if err := os.MkdirAll(proj, 0o700); err != nil {
		t.Fatal(err)
	}
	rulesPath := filepath.Join(proj, ".obitrules")
	if err := os.WriteFile(rulesPath, []byte("*.tmp 1d\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := newNotificationFixture(t, ledger.Stats{}, []ledger.Item{
		{ID: 1, Path: filepath.Join(proj, "keep.txt"), Project: proj, ExpiresAt: now.Add(72 * time.Hour)},
	}, nil)
	r := &Resident{Service: svc}
	decisions, diagnostics, err := r.AttentionCounts()
	if err != nil || decisions != 1 || diagnostics != 0 {
		t.Fatalf("AttentionCounts with untrusted .obitrules = (%d, %d, %v)", decisions, diagnostics, err)
	}

	spy := &spyNotifier{}
	cfg := defaultNotifyConfig("en")
	if err := EvaluateAndNotify(svc, cfg, now, spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 1 || spy.sent[0].Kind != NotifyAttention {
		t.Fatalf("expected attention alert for untrusted rules, got %+v", spy.sent)
	}
	// Repeating without rule changes stays silent.
	if err := EvaluateAndNotify(svc, cfg, now.Add(time.Minute), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 1 {
		t.Fatalf("untrusted rule alert repeated: %+v", spy.sent)
	}
	// Modifying .obitrules changes SHA256 and triggers once for the new revision.
	if err := os.WriteFile(rulesPath, []byte("*.tmp 2d\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := EvaluateAndNotify(svc, cfg, now.Add(2*time.Minute), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 2 {
		t.Fatalf("modified rule did not alert once: %+v", spy.sent)
	}
}

func TestMissingTrustedRulesCountedAndClearedAfterUntrust(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	now := time.Date(2026, 12, 4, 17, 30, 0, 0, time.Local)
	proj := filepath.Join(t.TempDir(), "proj-missing")
	if err := os.MkdirAll(proj, 0o700); err != nil {
		t.Fatal(err)
	}
	rulesPath := filepath.Join(proj, ".obitrules")
	if err := os.WriteFile(rulesPath, []byte("*.tmp 1d\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := newNotificationFixture(t, ledger.Stats{}, []ledger.Item{
		{ID: 1, Path: filepath.Join(proj, "keep.txt"), Project: proj, ExpiresAt: now.Add(72 * time.Hour)},
	}, nil)
	trust := Engine(svc).Trust
	if _, err := trust.Trust(rulesPath, ""); err != nil {
		t.Fatal(err)
	}
	r := &Resident{Service: svc}
	if decisions, diagnostics, err := r.AttentionCounts(); err != nil || decisions != 0 || diagnostics != 0 {
		t.Fatalf("AttentionCounts while trusted = (%d, %d, %v); want (0, 0, nil)", decisions, diagnostics, err)
	}
	if err := os.RemoveAll(proj); err != nil {
		t.Fatal(err)
	}
	if decisions, diagnostics, err := r.AttentionCounts(); err != nil || decisions != 1 || diagnostics != 0 {
		t.Fatalf("AttentionCounts with missing-trusted .obitrules = (%d, %d, %v); want (1, 0, nil)", decisions, diagnostics, err)
	}
	spy := &spyNotifier{}
	cfg := defaultNotifyConfig("en")
	if err := EvaluateAndNotify(svc, cfg, now, spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 1 || spy.sent[0].Kind != NotifyAttention {
		t.Fatalf("expected attention alert for missing-trusted rules, got %+v", spy.sent)
	}
	if err := EvaluateAndNotify(svc, cfg, now.Add(time.Minute), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 1 {
		t.Fatalf("missing-trusted rule alert repeated: %+v", spy.sent)
	}
	if was, err := trust.Untrust(rulesPath); err != nil || !was {
		t.Fatalf("Untrust(missing) = (%v, %v); want (true, nil)", was, err)
	}
	if decisions, diagnostics, err := r.AttentionCounts(); err != nil || decisions != 0 || diagnostics != 0 {
		t.Fatalf("AttentionCounts after Untrust = (%d, %d, %v); want (0, 0, nil)", decisions, diagnostics, err)
	}
}

func TestMilestoneOverflowBoundAndClickabilityCopy(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	now := time.Date(2026, 12, 4, 18, 0, 0, 0, time.Local)
	file := filepath.Join(t.TempDir(), "soon.bin")
	if err := os.WriteFile(file, make([]byte, 1024), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := newNotificationFixture(t, ledger.Stats{PurgedBytes: 0}, []ledger.Item{
		{ID: 1, Path: file, ExpiresAt: now.Add(2 * time.Hour)},
	}, nil)
	spy := &spyNotifier{}
	cfg := defaultNotifyConfig("zh-CN")
	cfg.Notifications.UpcomingDigest = false
	cfg.Notifications.SpaceMilestoneMB = config.MaxNotificationMilestoneMB + 1

	// Initialize baseline then jump PurgedBytes; out-of-range threshold must not overflow or fire.
	if err := EvaluateAndNotify(svc, cfg, now, spy); err != nil {
		t.Fatal(err)
	}
	if err := svc.Store.Update(func(st *ledger.State) error { st.Stats.PurgedBytes = 10 << 30; return nil }); err != nil {
		t.Fatal(err)
	}
	if err := EvaluateAndNotify(svc, cfg, now.Add(time.Hour), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 0 {
		t.Fatalf("out-of-range milestone fired: %+v", spy.sent)
	}

	// Verify platform-honest copy when notification clicks are supported vs unsupported.
	prevClick := supportsNotificationClick
	t.Cleanup(func() { supportsNotificationClick = prevClick })
	if want := runtime.GOOS == "windows" || runtime.GOOS == "darwin"; prevClick != want {
		t.Fatalf("default supportsNotificationClick on %s = %v, want %v", runtime.GOOS, prevClick, want)
	}
	supportsNotificationClick = true
	if n := buildUpcomingNotification("zh-CN", sizeunit.MB, 2, 2048); !strings.Contains(n.Body, "点击查看或续命") || !strings.Contains(n.Body, "2.0 KB") {
		t.Fatalf("clickable zh-CN copy = %q", n.Body)
	}
	if n := buildUpcomingNotification("en", sizeunit.MB, 2, 2048); !strings.Contains(n.Body, "Click to review or extend.") || !strings.Contains(n.Body, "2.0 KB") {
		t.Fatalf("clickable en copy = %q", n.Body)
	}
	supportsNotificationClick = false
	if n := buildUpcomingNotification("zh-CN", sizeunit.MiB, 2, 2048); strings.Contains(n.Body, "点击查看") || !strings.Contains(n.Body, "托盘") || !strings.Contains(n.Body, "2.0 KiB") {
		t.Fatalf("non-clickable zh-CN copy must not promise click: %q", n.Body)
	}
	if n := buildUpcomingNotification("en", sizeunit.MiB, 2, 2048); strings.Contains(n.Body, "Click to") || !strings.Contains(n.Body, "tray") || !strings.Contains(n.Body, "2.0 KiB") {
		t.Fatalf("non-clickable en copy must not promise click: %q", n.Body)
	}
}

func TestNotificationSizeUnitDefaultMBAndSwitchMiB(t *testing.T) {
	t.Setenv("OBIT_LANG", "")
	// 566,755,328 bytes == 540.5 MiB == 566.8 MB.
	const sampleBytes = int64(566_755_328)
	if n := buildUpcomingNotification("zh-CN", sizeunit.MB, 5, sampleBytes); !strings.Contains(n.Body, "共 566.8 MB") {
		t.Fatalf("default MB upcoming copy = %q", n.Body)
	}
	if n := buildUpcomingNotification("zh-CN", sizeunit.MiB, 5, sampleBytes); !strings.Contains(n.Body, "共 540.5 MiB") {
		t.Fatalf("MiB upcoming copy = %q", n.Body)
	}
	if n := buildMilestoneNotification("zh-CN", sizeunit.MB, 540_500_000); !strings.Contains(n.Body, "540.5 MB") {
		t.Fatalf("default MB milestone copy = %q", n.Body)
	}
	if n := buildMilestoneNotification("zh-CN", sizeunit.MiB, sampleBytes); !strings.Contains(n.Body, "540.5 MiB") {
		t.Fatalf("MiB milestone copy = %q", n.Body)
	}

	// End-to-end EvaluateAndNotify respects cfg.UI.SizeUnit and OBIT_SIZE_UNIT.
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.Local)
	file := filepath.Join(t.TempDir(), "soon.bin")
	if err := os.WriteFile(file, make([]byte, 2000), 0o600); err != nil {
		t.Fatal(err)
	}
	svc := newNotificationFixture(t, ledger.Stats{}, []ledger.Item{{ID: 1, Path: file, ExpiresAt: now.Add(2 * time.Hour)}}, nil)
	spy := &spyNotifier{}
	cfg := defaultNotifyConfig("zh-CN")
	if err := EvaluateAndNotify(svc, cfg, now, spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 1 || !strings.Contains(spy.sent[0].Body, "2.0 KB") {
		t.Fatalf("default upcoming notification should use decimal KB: %+v", spy.sent)
	}
	cfg.UI.SizeUnit = string(sizeunit.MiB)
	if err := EvaluateAndNotify(svc, cfg, now.Add(25*time.Hour), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 2 || !strings.Contains(spy.sent[1].Body, "2.0 KiB") {
		t.Fatalf("mib upcoming notification should use binary KiB: %+v", spy.sent)
	}
	t.Setenv(sizeunit.EnvVar, "mb")
	if err := EvaluateAndNotify(svc, cfg, now.Add(50*time.Hour), spy); err != nil {
		t.Fatal(err)
	}
	if len(spy.sent) != 3 || !strings.Contains(spy.sent[2].Body, "2.0 KB") {
		t.Fatalf("OBIT_SIZE_UNIT=mb override failed: %+v", spy.sent)
	}
}
