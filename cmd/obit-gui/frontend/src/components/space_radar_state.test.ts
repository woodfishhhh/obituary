import assert from "node:assert/strict";
import { test } from "node:test";
import { zhTW } from "../i18n/zh-TW.ts";
import type { BuryPathsReply, SpaceRadarReport } from "../types.ts";
import {
  applyNavigationToUiState,
  beginRadarScan,
  canSubmitRadarAction,
  classifyRadarBuryToast,
  closeRadarModal,
  dispatchRadarBury,
  dispatchRadarLifespan,
  finishRadarScanError,
  finishRadarScanSuccess,
  getSubmittableRadarPaths,
  initialRadarState,
  openRadarModal,
  pruneProcessedRadarItems,
  resolveModalVisibility,
  resolveNavigationTarget,
  resolveRadarDeleteMode,
  selectRadarCategory,
  selectedVisibleItems,
  setRadarIncludeTemp,
  toggleRadarItem,
  visibleRadarItems,
} from "./space_radar_state.ts";

function sampleReport(includeTemp: boolean): SpaceRadarReport {
  const items: SpaceRadarReport["items"] = [
    {
      path: "C:\\Users\\me\\Downloads\\setup-old.exe",
      name: "setup-old.exe",
      category: "installers",
      size: 64 * 1024 * 1024,
      modTime: "2026-11-10T00:00:00Z",
      ageDays: 25,
      isDir: false,
      source: "downloads",
    },
  ];
  if (includeTemp) {
    items.push({
      path: "C:\\Users\\me\\AppData\\Local\\Temp\\stale-cache.tmp",
      name: "stale-cache.tmp",
      category: "temp",
      size: 16 * 1024 * 1024,
      modTime: "2026-11-15T00:00:00Z",
      ageDays: 20,
      isDir: false,
      source: "temp",
    });
  }
  return {
    items,
    totalBytes: items.reduce((n, it) => n + it.size, 0),
    totalCount: items.length,
    scannedEntries: 42,
    durationMs: 12,
    truncated: false,
    includeTemp,
    categories: {
      installers: { count: 1, bytes: 64 * 1024 * 1024 },
      archives: { count: 0, bytes: 0 },
      large: { count: 0, bytes: 0 },
      screenshots: { count: 0, bytes: 0 },
      app: { count: 0, bytes: 0 },
      temp: includeTemp ? { count: 1, bytes: 16 * 1024 * 1024 } : { count: 0, bytes: 0 },
    },
    scannedRoots: ["C:\\Users\\me\\Downloads"],
  };
}

test("P0-1: switching from temp selection to another or empty category clears hidden selection and blocks BuryPaths/Add", async () => {
  let st = openRadarModal(initialRadarState());
  st = setRadarIncludeTemp(st, true);
  const scan = beginRadarScan(st);
  st = finishRadarScanSuccess(scan.state, scan.seq, sampleReport(true));

  const tempPath = "C:\\Users\\me\\AppData\\Local\\Temp\\stale-cache.tmp";
  st = toggleRadarItem(st, tempPath);
  assert.equal(selectedVisibleItems(st.report, st.category, st.selected).length, 1);
  assert.equal(canSubmitRadarAction(st), true);

  let addCalls = 0;
  let buryCalls = 0;
  const mockApi = {
    Add: async () => {
      addCalls++;
      return { results: [], addedCount: 0, protectedCount: 0, failedCount: 0 };
    },
    BuryPaths: async () => {
      buryCalls++;
      return { results: [], buriedIds: [], buriedCount: 0, recycledCount: 0, protectedCount: 0, failedCount: 0 };
    },
  };

  // Switch to Installers: temp item is no longer visible.
  const onInstallers = selectRadarCategory(st, "installers");
  assert.equal(onInstallers.selected.size, 0);
  assert.equal(selectedVisibleItems(onInstallers.report, onInstallers.category, onInstallers.selected).length, 0);
  assert.equal(canSubmitRadarAction(onInstallers), false);
  assert.deepEqual(getSubmittableRadarPaths(onInstallers), []);
  assert.equal(await dispatchRadarLifespan(onInstallers, mockApi, "radar"), null);
  assert.equal(await dispatchRadarBury(onInstallers, mockApi, "radar"), null);

  // Switch to an empty category (Screenshots): still 0 selected and disabled.
  const onEmpty = selectRadarCategory(st, "screenshots");
  assert.equal(onEmpty.selected.size, 0);
  assert.equal(selectedVisibleItems(onEmpty.report, onEmpty.category, onEmpty.selected).length, 0);
  assert.equal(canSubmitRadarAction(onEmpty), false);
  assert.equal(await dispatchRadarLifespan(onEmpty, mockApi, "radar"), null);
  assert.equal(await dispatchRadarBury(onEmpty, mockApi, "radar"), null);

  assert.equal(addCalls, 0);
  assert.equal(buryCalls, 0);
});

test("P0-2: disabling includeTemp followed by ScanSpaceRadar error clears selection and stale report, blocking actions", async () => {
  let st = openRadarModal(initialRadarState());
  st = setRadarIncludeTemp(st, true);
  const scan1 = beginRadarScan(st);
  st = finishRadarScanSuccess(scan1.state, scan1.seq, sampleReport(true));

  const tempPath = "C:\\Users\\me\\AppData\\Local\\Temp\\stale-cache.tmp";
  st = toggleRadarItem(st, tempPath);
  assert.equal(canSubmitRadarAction(st), true);

  // User turns off includeTemp and rescan starts -> immediately clears selection.
  st = setRadarIncludeTemp(st, false);
  assert.equal(st.selected.size, 0);
  const scan2 = beginRadarScan(st);
  st = scan2.state;
  assert.equal(st.selected.size, 0);
  assert.equal(canSubmitRadarAction(st), false);

  // ScanSpaceRadar fails -> report is cleared, selected stays empty, actions disabled.
  st = finishRadarScanError(st, scan2.seq, "disk timeout");
  assert.equal(st.scanError, "disk timeout");
  assert.equal(st.report, null);
  assert.equal(st.selected.size, 0);
  assert.equal(canSubmitRadarAction(st), false);
  assert.deepEqual(getSubmittableRadarPaths(st), []);

  let buryCalls = 0;
  let addCalls = 0;
  const mockApi = {
    Add: async () => {
      addCalls++;
      return { results: [], addedCount: 0, protectedCount: 0, failedCount: 0 };
    },
    BuryPaths: async () => {
      buryCalls++;
      return { results: [], buriedIds: [], buriedCount: 0, recycledCount: 0, protectedCount: 0, failedCount: 0 };
    },
  };
  assert.equal(await dispatchRadarBury(st, mockApi, "radar"), null);
  assert.equal(await dispatchRadarLifespan(st, mockApi, "radar"), null);
  assert.equal(buryCalls, 0);
  assert.equal(addCalls, 0);
});

test("P1: delete mode detection and recycle / mixed / graveyard bury toast classification", () => {
  assert.equal(resolveRadarDeleteMode("recycle"), "recycle");
  assert.equal(resolveRadarDeleteMode(undefined, "recycle"), "recycle");
  assert.equal(resolveRadarDeleteMode("graveyard"), "graveyard");
  assert.equal(resolveRadarDeleteMode(undefined, undefined), "graveyard");

  // Pure graveyard: undo enabled for buriedIds.
  const pureGrave: BuryPathsReply = {
    results: [
      { ref: "C:\\a.exe", action: "buried", burial: { id: 101, path: "C:\\a.exe", isDir: false, size: 10, buriedAt: "", purgeAt: "" } },
    ],
    buriedIds: [101],
    buriedCount: 1,
    recycledCount: 0,
    protectedCount: 0,
    failedCount: 0,
  };
  const gravePlan = classifyRadarBuryToast(pureGrave);
  assert.equal(gravePlan.kind, "graveyard");
  assert.equal(gravePlan.showUndo, true);
  assert.deepEqual(gravePlan.buriedIds, [101]);

  // Pure Recycle Bin: no graveyard undo button, honest recycledCount.
  const pureRecycle: BuryPathsReply = {
    results: [
      { ref: "C:\\a.exe", action: "recycled" },
      { ref: "C:\\b.zip", action: "recycled" },
    ],
    buriedIds: [],
    buriedCount: 0,
    recycledCount: 2,
    protectedCount: 0,
    failedCount: 0,
  };
  const recyclePlan = classifyRadarBuryToast(pureRecycle);
  assert.equal(recyclePlan.kind, "recycle");
  assert.equal(recyclePlan.showUndo, false);
  assert.deepEqual(recyclePlan.buriedIds, []);
  assert.equal(recyclePlan.recycledCount, 2);

  // Mixed (folder buried + plain files recycled): undo targets ONLY buriedIds.
  const mixed: BuryPathsReply = {
    results: [
      { ref: "C:\\Temp\\old-dir", action: "buried", burial: { id: 205, path: "C:\\Temp\\old-dir", isDir: true, size: 4096, buriedAt: "", purgeAt: "" } },
      { ref: "C:\\Temp\\old-1.tmp", action: "recycled" },
      { ref: "C:\\Temp\\old-2.tmp", action: "recycled" },
    ],
    buriedIds: [205],
    buriedCount: 1,
    recycledCount: 2,
    protectedCount: 0,
    failedCount: 0,
  };
  const mixedPlan = classifyRadarBuryToast(mixed);
  assert.equal(mixedPlan.kind, "mixed");
  assert.equal(mixedPlan.showUndo, true);
  assert.deepEqual(mixedPlan.buriedIds, [205]);
  assert.equal(mixedPlan.recycledCount, 2);
});

test("P2-3a & P2-3b: enabling temp keeps Temp tab, and closing modal resets state and discards in-flight scan", () => {
  // P2-3a: user visits Temp tab while includeTemp=false, then enables temp scan.
  let st = openRadarModal(initialRadarState());
  const initialScan = beginRadarScan(st);
  st = finishRadarScanSuccess(initialScan.state, initialScan.seq, sampleReport(false));
  st = selectRadarCategory(st, "temp");
  assert.equal(st.category, "temp");
  assert.equal(visibleRadarItems(st.report, st.category).length, 0);

  st = setRadarIncludeTemp(st, true);
  assert.equal(st.category, "temp");
  const tempScan = beginRadarScan(st);
  st = finishRadarScanSuccess(tempScan.state, tempScan.seq, sampleReport(true));
  assert.equal(st.category, "temp");
  assert.equal(visibleRadarItems(st.report, st.category).length, 1);

  // P2-3b: start an in-flight scan, then close modal before it settles.
  const inflight = beginRadarScan(st);
  st = closeRadarModal(inflight.state);
  assert.equal(st.open, false);
  assert.equal(st.includeTemp, false);
  assert.equal(st.scanning, false);
  assert.equal(st.selected.size, 0);
  assert.equal(st.scanError, null);
  assert.equal(st.report, null);

  // Late success or error callbacks from the closed modal's scan are ignored.
  const afterLateOk = finishRadarScanSuccess(st, inflight.seq, sampleReport(true));
  assert.equal(afterLateOk.report, null);
  assert.equal(afterLateOk.open, false);
  const afterLateErr = finishRadarScanError(st, inflight.seq, "late failure");
  assert.equal(afterLateErr.scanError, null);
  assert.equal(afterLateErr.open, false);
});

test("v2.4: app category filtering, pruning, and radar navigation deep link", () => {
  const rep = sampleReport(false);
  const wechatPath = "C:\\Users\\me\\Documents\\WeChat Files\\demo\\FileStorage\\File\\2026-10\\clip.mp4";
  rep.items.push({
    path: wechatPath,
    name: "clip.mp4",
    category: "app",
    size: 20 * 1024 * 1024,
    modTime: "2026-10-10T00:00:00Z",
    ageDays: 45,
    isDir: false,
    source: "app:wechat",
    appKey: "wechat",
  });
  rep.totalCount = rep.items.length;
  rep.totalBytes += 20 * 1024 * 1024;
  rep.categories.app = { count: 1, bytes: 20 * 1024 * 1024 };

  let st = openRadarModal(initialRadarState());
  const scan = beginRadarScan(st);
  st = finishRadarScanSuccess(scan.state, scan.seq, rep);
  st = selectRadarCategory(st, "app");
  assert.equal(visibleRadarItems(st.report, st.category).length, 1);
  assert.equal(visibleRadarItems(st.report, st.category)[0].appKey, "wechat");

  st = toggleRadarItem(st, wechatPath);
  st = pruneProcessedRadarItems(st, new Set([wechatPath]));
  assert.equal(st.report?.categories.app.count, 0);
  assert.equal(st.report?.categories.app.bytes, 0);
  assert.equal(st.selected.size, 0);

  const classicNav = ["upcoming", "graveyard", "decisions", "settings", "logs"];
  assert.deepEqual(resolveNavigationTarget("radar", classicNav), { kind: "radar" });
  assert.deepEqual(resolveNavigationTarget(" RADAR ", classicNav), { kind: "radar" });
  assert.deepEqual(resolveNavigationTarget("decisions", classicNav), { kind: "page", page: "decisions" });
  assert.deepEqual(resolveNavigationTarget("upcoming", ["horizon", "decisions", "settings", "logs"]), { kind: "page", page: "horizon" });
  assert.deepEqual(resolveNavigationTarget("unknown", classicNav), { kind: "none" });
});

test("R1 P1-2: tab navigation closes open radar modal and onboarding/radar dialogs stay mutually exclusive", () => {
  const classicNav = ["upcoming", "graveyard", "decisions", "settings", "logs"];
  const horizonNav = ["horizon", "decisions", "settings", "logs"];

  // Opening via --page radar sets radarOpen=true when capability is present.
  let ui = applyNavigationToUiState({ page: null, radarOpen: false }, "radar", classicNav, true);
  assert.deepEqual(ui, { page: null, radarOpen: true });

  // Without ScanSpaceRadar capability, --page radar leaves modal closed.
  assert.deepEqual(
    applyNavigationToUiState({ page: "upcoming", radarOpen: false }, "radar", classicNav, false),
    { page: "upcoming", radarOpen: false },
  );

  // Explicit tray tab navigation while radar is open must close SpaceRadarModal.
  for (const target of ["decisions", "graveyard", "upcoming", "settings"]) {
    const next = applyNavigationToUiState({ page: "upcoming", radarOpen: true }, target, classicNav, true);
    assert.deepEqual(next, { page: target, radarOpen: false }, `navigating to ${target} must dismiss radar`);
  }
  assert.deepEqual(
    applyNavigationToUiState({ page: "decisions", radarOpen: true }, "graveyard", horizonNav, true),
    { page: "horizon", radarOpen: false },
  );

  // Unknown navigation payload preserves current state.
  ui = applyNavigationToUiState({ page: "upcoming", radarOpen: true }, "bogus", classicNav, true);
  assert.deepEqual(ui, { page: "upcoming", radarOpen: true });

  // Mutual exclusion: OnboardingWizard and SpaceRadarModal can never both be visible.
  assert.deepEqual(resolveModalVisibility(true, true), { showOnboarding: false, showRadar: true });
  assert.deepEqual(resolveModalVisibility(false, true), { showOnboarding: false, showRadar: true });
  // Once SpaceRadarModal closes, an incomplete OnboardingWizard resumes cleanly.
  assert.deepEqual(resolveModalVisibility(true, false), { showOnboarding: true, showRadar: false });
  assert.deepEqual(resolveModalVisibility(false, false), { showOnboarding: false, showRadar: false });
});

test("P1 i18n guard: zh-TW radar.* strings contain zero Simplified Chinese characters", () => {
  const simplifiedChars = /[读扫盘暂压图选净设项将还过触优显体动类仅闭试实检护变复绝临进给药统总个无为与这该请开启关报备认确历记录处删键档旧应飞顺储并]/;
  for (const [key, val] of Object.entries(zhTW)) {
    if (!key.startsWith("radar.")) continue;
    const sample = typeof val === "function"
      ? (val as (...args: unknown[]) => string)(3, "12 MB", 1)
      : String(val);
    assert.equal(
      simplifiedChars.test(sample),
      false,
      `zh-TW ${key} contains Simplified Chinese character: ${sample}`,
    );
  }
});
