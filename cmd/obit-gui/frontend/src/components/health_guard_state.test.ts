import assert from "node:assert/strict";
import { test } from "node:test";
import { en } from "../i18n/en.ts";
import { ja } from "../i18n/ja.ts";
import { zh } from "../i18n/zh-CN.ts";
import { zhTW } from "../i18n/zh-TW.ts";
import type { HealthIssue, HealthSummary } from "../types.ts";
import {
  applyNavigationToDialogFlags,
  beginHealthFetch,
  beginHealthRepair,
  finishHealthFetch,
  finishHealthRepairError,
  finishHealthRepairResult,
  initialHealthGuardState,
  listAutoRepairableIssues,
  openHealthModalExclusive,
  openRadarModalExclusive,
  resolveAllModalVisibility,
  selectBannerQuickAction,
  selectPrimaryHealthIssue,
  shouldShowHealthBanner,
  type AppDialogFlags,
} from "./health_guard_state.ts";

function makeSummary(issues: HealthIssue[]): HealthSummary {
  return {
    healthy: issues.length === 0,
    daemonRunning: !issues.some((i) => i.id === "daemon_stopped"),
    autostartEnabled: !issues.some((i) => i.id === "autostart_disabled"),
    traySupported: true,
    trayRunning: !issues.some((i) => i.id === "daemon_stopped" || i.id === "tray_stopped"),
    vaultPath: "C:\\Users\\me\\AppData\\Local\\obituary\\graveyard",
    issues,
    checkedAt: "2026-12-06T10:00:00Z",
  };
}

test("banner stays hidden when healthy or unloaded, and prioritizes issues cleanly", () => {
  assert.equal(shouldShowHealthBanner(null), false);
  assert.equal(shouldShowHealthBanner(makeSummary([])), false);

  const multi = makeSummary([
    { id: "autostart_disabled", severity: "warning", actionId: "autostart_disabled", canAutoRepair: true },
    { id: "missing_watch_dirs", severity: "warning", actionId: "missing_watch_dirs", canAutoRepair: true, paths: ["E:\\gone"] },
    { id: "daemon_stopped", severity: "error", actionId: "daemon_stopped", canAutoRepair: true },
  ]);
  assert.equal(shouldShowHealthBanner(multi), true);
  assert.equal(selectPrimaryHealthIssue(multi)?.id, "daemon_stopped");
  assert.equal(listAutoRepairableIssues(multi).length, 3);
  assert.deepEqual(selectBannerQuickAction(multi, true), { kind: "repair", actionId: "repair_all" });

  // Single auto-repairable issue uses direct actionId.
  const single = makeSummary([
    { id: "tray_stopped", severity: "warning", actionId: "tray_stopped", canAutoRepair: true },
  ]);
  assert.deepEqual(selectBannerQuickAction(single, true), { kind: "repair", actionId: "tray_stopped" });

  // Guidance-only vault warnings route to Space Radar for disk/quota, or Open Folder for readonly.
  const lowSpace = makeSummary([
    { id: "vault_warning", severity: "warning", actionId: "open_vault_dir", canAutoRepair: false, reasonCode: "low_disk_space", freeBytes: 512 * 1024 * 1024 },
  ]);
  assert.deepEqual(selectBannerQuickAction(lowSpace, true), { kind: "open_radar" });
  assert.deepEqual(selectBannerQuickAction(lowSpace, false), { kind: "repair", actionId: "open_vault_dir" });

  const readonlyVault = makeSummary([
    { id: "vault_warning", severity: "error", actionId: "open_vault_dir", canAutoRepair: false, reasonCode: "readonly" },
  ]);
  assert.deepEqual(selectBannerQuickAction(readonlyVault, true), { kind: "repair", actionId: "open_vault_dir" });

  // Ephemeral DMG / translocation warning outranks non-auto autostart warning and offers no broken auto-repair.
  const bundleLoc = makeSummary([
    { id: "autostart_disabled", severity: "warning", actionId: "autostart_disabled", canAutoRepair: false, reasonCode: "login_item_disabled" },
    { id: "app_bundle_location", severity: "warning", canAutoRepair: false, reasonCode: "readonly_volume", path: "/Volumes/FileTomb/FileTomb.app" },
  ]);
  assert.equal(selectPrimaryHealthIssue(bundleLoc)?.id, "app_bundle_location");
  assert.deepEqual(selectBannerQuickAction(bundleLoc, true), { kind: "none" });
});

test("repair state machine discards stale fetches and never fakes success on failure", () => {
  const broken = makeSummary([
    { id: "daemon_stopped", severity: "error", actionId: "daemon_stopped", canAutoRepair: true },
  ]);
  const healthy = makeSummary([]);

  let st = initialHealthGuardState();
  const fetch1 = beginHealthFetch(st);
  st = finishHealthFetch(fetch1.state, fetch1.seq, broken);
  assert.equal(shouldShowHealthBanner(st.summary), true);

  // Start a background fetch, then immediately trigger repair -> stale fetch seq is invalidated.
  const staleFetch = beginHealthFetch(st);
  st = beginHealthRepair(staleFetch.state, "daemon_stopped");
  assert.equal(st.busyAction, "daemon_stopped");

  // Repair fails -> error surfaced, banner stays visible, summary not cleared.
  st = finishHealthRepairError(st, "service failed to start");
  assert.equal(st.busyAction, null);
  assert.equal(st.lastError, "service failed to start");
  assert.equal(shouldShowHealthBanner(st.summary), true);

  // Stale fetch arriving late must be ignored.
  const afterStale = finishHealthFetch(st, staleFetch.seq, healthy);
  assert.equal(shouldShowHealthBanner(afterStale.summary), true);

  // Partial / unverified repair result keeps error visible.
  st = beginHealthRepair(st, "daemon_stopped");
  st = finishHealthRepairResult(
    st,
    { actionId: "daemon_stopped", repaired: false, changed: false, error: "still stopped", health: broken },
    "fallback",
  );
  assert.equal(st.lastError, "still stopped");
  assert.equal(shouldShowHealthBanner(st.summary), true);

  // Verified successful repair clears error and hides banner.
  st = beginHealthRepair(st, "daemon_stopped");
  st = finishHealthRepairResult(
    st,
    { actionId: "daemon_stopped", repaired: true, changed: true, health: healthy },
    "fallback",
  );
  assert.equal(st.busyAction, null);
  assert.equal(st.lastError, null);
  assert.equal(shouldShowHealthBanner(st.summary), false);
});

test("R1 P1-2: synchronous seq allocation survives React 19 deferred setState updaters and concurrent repair races", () => {
  const broken = makeSummary([
    { id: "daemon_stopped", severity: "error", actionId: "daemon_stopped", canAutoRepair: true },
  ]);
  const healthy = makeSummary([]);

  // Simulate React 19 queued updaters: API resolves before React flushes the
  // initial beginHealthFetch updater, so both updaters flush back-to-back.
  let seqRef = 0;
  const queued: Array<(prev: ReturnType<typeof initialHealthGuardState>) => ReturnType<typeof initialHealthGuardState>> = [];
  const fastSeq = ++seqRef;
  queued.push((prev) => beginHealthFetch(prev, fastSeq).state);
  // Fast IPC resolves immediately while seqRef === fastSeq.
  if (fastSeq === seqRef) {
    queued.push((prev) => finishHealthFetch(prev, fastSeq, broken));
  }
  let st = queued.reduce((acc, fn) => fn(acc), initialHealthGuardState());
  assert.equal(st.checking, false);
  assert.equal(st.fetchSeq, fastSeq);
  assert.equal(shouldShowHealthBanner(st.summary), true);

  // Concurrent race: a slower fetch starts (seq 2), then repair starts (seq 3)
  // before React flushes seq 2's updaters; late seq 2 result must be ignored.
  const slowSeq = ++seqRef;
  const repairSeq = ++seqRef;
  const raceQueue: Array<(prev: ReturnType<typeof initialHealthGuardState>) => ReturnType<typeof initialHealthGuardState>> = [
    (prev) => beginHealthFetch(prev, slowSeq).state,
    (prev) => beginHealthRepair(prev, "daemon_stopped", repairSeq),
    // Even if a stale finishHealthFetch(slowSeq) were queued, fetchSeq is repairSeq.
    (prev) => finishHealthFetch(prev, slowSeq, healthy),
  ];
  st = raceQueue.reduce((acc, fn) => fn(acc), st);
  assert.equal(st.fetchSeq, repairSeq);
  assert.equal(st.busyAction, "daemon_stopped");
  assert.equal(shouldShowHealthBanner(st.summary), true);
  assert.equal(en["health.modal.issueCount"](1), "1 issue needs attention");
  assert.equal(en["health.modal.issueCount"](2), "2 issues need attention");
});

test("strict single role=dialog mutual exclusion across onboarding, radar, and health modals", () => {
  for (const onboardingWanted of [false, true]) {
    for (const radarOpen of [false, true]) {
      for (const healthOpen of [false, true]) {
        const vis = resolveAllModalVisibility(onboardingWanted, radarOpen, healthOpen);
        const activeCount = Number(vis.showOnboarding) + Number(vis.showRadar) + Number(vis.showHealth);
        assert.ok(
          activeCount <= 1,
          `multiple dialogs mounted for (${onboardingWanted}, ${radarOpen}, ${healthOpen}): ${JSON.stringify(vis)}`,
        );
      }
    }
  }

  // Opening health modal suppresses onboarding and closes radar.
  let flags: AppDialogFlags = { page: "upcoming", radarOpen: true, healthOpen: false };
  flags = openHealthModalExclusive(flags);
  assert.deepEqual(flags, { page: "upcoming", radarOpen: false, healthOpen: true });
  assert.deepEqual(resolveAllModalVisibility(true, flags.radarOpen, flags.healthOpen), {
    showOnboarding: false,
    showRadar: false,
    showHealth: true,
  });

  // Clicking "Open Space Radar" from HealthGuardModal switches cleanly to radar only.
  flags = openRadarModalExclusive(flags);
  assert.deepEqual(flags, { page: "upcoming", radarOpen: true, healthOpen: false });
  assert.deepEqual(resolveAllModalVisibility(true, flags.radarOpen, flags.healthOpen), {
    showOnboarding: false,
    showRadar: true,
    showHealth: false,
  });

  // Explicit tab navigation closes both radar and health modals.
  const nav = ["upcoming", "graveyard", "decisions", "settings", "logs"];
  assert.deepEqual(
    applyNavigationToDialogFlags({ page: "upcoming", radarOpen: false, healthOpen: true }, "settings", nav, true),
    { page: "settings", radarOpen: false, healthOpen: false },
  );
  assert.deepEqual(
    applyNavigationToDialogFlags({ page: "upcoming", radarOpen: false, healthOpen: true }, "radar", nav, true),
    { page: "upcoming", radarOpen: true, healthOpen: false },
  );
});

test("zh-TW health.* strings have zero Simplified Chinese chars and all 4 locales have zero emojis", () => {
  const simplifiedChars = /[读扫盘暂压图选净设项将还过触优显体动类仅闭试实检护变复绝临进给药统总个无为与这该请开启关报备认确历记录处删键档旧应飞顺储并脑断连账损权释]/;
  const emojiRe = /\p{Extended_Pictographic}/u;

  for (const [locale, table] of [["zh-CN", zh], ["en", en], ["zh-TW", zhTW], ["ja", ja]] as const) {
    for (const [key, val] of Object.entries(table)) {
      if (!key.startsWith("health.")) continue;
      const sample = typeof val === "function"
        ? (val as (...args: unknown[]) => string)(3, "12 MB")
        : String(val);
      assert.equal(emojiRe.test(sample), false, `${locale} ${key} contains emoji: ${sample}`);
      if (locale === "zh-TW") {
        assert.equal(
          simplifiedChars.test(sample),
          false,
          `zh-TW ${key} contains Simplified Chinese character: ${sample}`,
        );
      }
    }
  }
});
