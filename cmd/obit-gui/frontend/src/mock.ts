// An in-memory stand-in for the Go backend, used by `pnpm dev` and the
// playground. Actions change its state, so a preview behaves like the app.
import type { Api, AutoHandled, Burial, Candidate, Item, MonthlyReview, MonthlyReviewState, Plan, PlanReceipt, Proposal, ProposalMode, ProposalResult, QuotaEviction, RuleFile, Settings, SpaceRadarCategory, SpaceRadarCategorySummary, SpaceRadarItem, SuggestedFolder, UpdateInfo, WatchCreateRequest, WatchPolicy } from "./types";
import { DEFAULT_RECURSIVE_MAX_ITEMS, effectiveWatchScope, HARD_RECURSIVE_MAX_DEPTH, HARD_RECURSIVE_MAX_ITEMS, isWatchScopeWidening } from "./watch_filter.ts";

export type Scenario = "normal" | "busy" | "empty" | "recursive";

const hour = 3600e3;
const at = (hours: number) => new Date(Date.now() + hours * hour).toISOString();
const DL = "C:\\Users\\me\\Downloads";
const SHOP = "D:\\work\\shop";

// A proposal as the mock keeps it: `fail` makes named candidates fail on
// approval (a partial approval), `drift` is a candidate an agent adds just
// before the first decision (so the fingerprint the user saw is stale).
type MockProposal = Omit<Proposal, "fingerprint"> & { fail?: Record<string, string>; drift?: Candidate };

// Same forms as core.ParseDuration: 30m, 2h, 3d, 1w, 1d12h.
const unitHours: Record<string, number> = { s: 1 / 3600, m: 1 / 60, h: 1, d: 24, w: 168 };
const hoursOf = (lifespan: string) => [...lifespan.toLowerCase().matchAll(/(\d+)([smhdw])/g)].reduce((n, [, count, u]) => n + Number(count) * unitHours[u], 0);

function fingerprint(p: MockProposal) {
  let h = 5381;
  for (const ch of `${p.id}|${p.candidates.map((c) => `${c.path}@${c.lifespan}`).join("|")}`) h = ((h * 33) ^ ch.charCodeAt(0)) >>> 0;
  return h.toString(16).padStart(8, "0");
}
const view = ({ fail: _fail, drift: _drift, ...p }: MockProposal): Proposal => ({ ...p, fingerprint: fingerprint(p) });

function seed(scenario: Scenario) {
  if (scenario === "empty") return { burials: [] as Burial[], items: [] as Item[], proposals: [] as MockProposal[], rules: [] as RuleFile[], receipts: [] as Receipt[] };
  if (scenario === "recursive") {
    const items: Item[] = Array.from({ length: 1000 }, (_, i) => ({
      id: 5000 + i,
      path: `${DL}\\archive\\${String(1 + (i % 8)).padStart(2, "0")}\\project-${String(i % 8).padStart(2, "0")}\\file-${String(i).padStart(4, "0")}.bin`,
      isDir: false,
      createdAt: at(-200 - i % 100),
      expiresAt: at(24 + (i % 9) * 24 + i * 0.01),
      source: "watch",
      watchId: 4,
      project: DL,
    }));
    return { burials: [] as Burial[], items, proposals: [] as MockProposal[], rules: [] as RuleFile[], receipts: [] as Receipt[] };
  }
  const burials: Burial[] = [
    { id: 12, path: `${DL}\\setup-node-22.11.0-x64.msi`, isDir: false, size: 31457280, buriedAt: at(-30), purgeAt: at(138) },
    { id: 11, path: `${SHOP}\\.venv`, isDir: true, size: 412090368, buriedAt: at(-96), purgeAt: at(72), note: "agent 会话留下的虚拟环境" },
    { id: 9, path: `${SHOP}\\debug-2026-11-08.log`, isDir: false, size: 1843200, buriedAt: at(-150), purgeAt: at(18) },
    { id: 8, path: `${DL}\\IMG_20261102_0931.HEIC`, isDir: false, size: 3355443, buriedAt: at(-60), purgeAt: at(108) },
    { id: 7, path: "docker:shop-api-dev (5e1b07c9d2aa)", isDir: false, kind: "container", size: 0, buriedAt: at(-20), purgeAt: at(148) },
  ];
  const items: Item[] = [
    { id: 21, path: `${SHOP}\\screenshot-checkout.png`, isDir: false, createdAt: at(-23), expiresAt: at(0.4), source: "rule" },
    { id: 22, path: `${SHOP}\\notes-draft.md`, isDir: false, createdAt: at(-4), expiresAt: at(20), source: "cli", note: "周五前整理进文档" },
    { id: 23, path: `${DL}\\report-q3.csv`, isDir: false, createdAt: at(-200), expiresAt: at(136), source: "watch", watchId: 3, project: DL },
    { id: 24, path: `${SHOP}\\coverage`, isDir: true, createdAt: at(-2), expiresAt: at(70), source: "rule", note: "rule coverage" },
    { id: 25, path: `${DL}\\obs-recording-1102.mkv`, isDir: false, createdAt: at(-10), expiresAt: at(3), source: "watch", watchId: 3, project: DL },
    { id: 30, path: `${SHOP}\\old-build-cache`, isDir: true, createdAt: at(-60), expiresAt: at(-26), source: "cli", lastError: "the process cannot access the file because it is being used by another process", nextAttempt: "9999-01-01T00:00:00Z" },
    { id: 26, path: "docker:shop-db-test (3f9c2a1b7e04)", isDir: false, kind: "container", createdAt: at(-20), expiresAt: at(12), source: "cli" },
    { id: 27, path: `${SHOP}\\dist`, isDir: true, createdAt: at(-30), expiresAt: at(42), source: "proposal", note: "auto-approved #29 (regenerable)" },
    { id: 28, path: `${SHOP}\\scratch-repro.py`, isDir: false, createdAt: at(-1), expiresAt: at(47), source: "rule", note: "rule *.py (.obitrules:3)" },
    { id: 29, path: "docker:shop-redis-1 (a81d93c0f2b6)", isDir: false, kind: "container", createdAt: at(-0.5), expiresAt: at(71.5), source: "proposal", note: "auto-approved #30 (container)" },
  ];
  // Registrations made without asking (tiered mode), shown under "Handled automatically".
  const receipts: Receipt[] = [
    { id: 28, class: "created", at: at(-1) },
    { id: 29, class: "container", at: at(-0.5) },
    { id: 27, class: "regenerable", at: at(-30) },
  ];
  if (scenario === "busy") {
    for (let i = 0; i < 26; i++) {
      items.push({ id: 100 + i, path: `${SHOP}\\tmp\\render-${String(i).padStart(3, "0")}.png`, isDir: false, createdAt: at(-5), expiresAt: at(1 + i * 6), source: "rule" });
      burials.push({ id: 200 + i, path: `${SHOP}\\.cache\\chunk-${i}.bin`, isDir: false, size: 1048576 * (i + 1), buriedAt: at(-i * 5), purgeAt: at(168 - i * 5) });
    }
  }
  const proposals: MockProposal[] = [
    { id: 31, kind: "leftovers", project: SHOP, createdAt: at(-1), candidates: [
      { path: `${SHOP}\\tmp\\fixtures.json`, lifespan: "3d", rule: "会话里新建、没被 Git 跟踪", size: 20480 },
      { path: `${SHOP}\\coverage-old`, lifespan: "1w", rule: "*/coverage", size: 5242880 },
    ], fail: { [`${SHOP}\\coverage-old`]: "目录里有被 Git 跟踪的文件，没有登记" } },
    { id: 33, kind: "large", project: SHOP, createdAt: at(-0.3), candidates: [
      { path: `${SHOP}\\data\\dump-2026-11.sql`, lifespan: "1w", rule: "大于 1 GB", size: 1288490188 },
    ], drift: { path: `${SHOP}\\data\\dump-2026-11-b.sql`, lifespan: "1w", rule: "大于 1 GB", size: 1395864371 } },
    { id: 32, kind: "watch-policy", project: DL, createdAt: at(-3), candidates: [
      { path: DL, lifespan: "2w", rule: "文件夹策略：放进来的东西两周后进墓地", size: 0 },
    ] },
  ];
  const rules: RuleFile[] = [
    { path: `${SHOP}\\.obitrules`, status: "untrusted", sha256: "9f2c4e1a7b3d5f60a1c2d3e4", content: "# 构建产物一周后清理\ndist/ 1w\n*.log 3d\ncoverage/ 1w\n" },
  ];
  return { burials, items, proposals, rules, receipts };
}

type Receipt = { id: number; class: AutoHandled["class"]; at: string };

export function createMockApi(scenario?: Scenario): Api {
  const queryScenario = typeof location === "undefined" ? undefined : new URLSearchParams(location.search).get("scenario") ?? undefined;
  const selected = scenario ?? (queryScenario === "recursive" || queryScenario === "busy" || queryScenario === "empty" ? queryScenario : "normal");
  const s = seed(selected);
  const quotaDemo = typeof location !== "undefined" && new URLSearchParams(location.search).get("quotaDemo") === "1";
  const rulesDemo = typeof location !== "undefined" ? new URLSearchParams(location.search).get("rulesDemo") ?? "" : "";
  const burialDemo = typeof location !== "undefined" && new URLSearchParams(location.search).get("burialDemo") === "1";
  const largeDemo = typeof location !== "undefined" && new URLSearchParams(location.search).get("largeDemo") === "1";
  const MiB = 1024 ** 2;
  const GiB = 1024 ** 3;
  const parseQuota = (raw: string): { norm: string; bytes: number } => {
    const trimmed = raw.trim();
    if (!trimmed || trimmed === "0" || trimmed.toLowerCase() === "unlimited") return { norm: "", bytes: 0 };
    const m = /^(\d+(?:\.\d+)?)\s*(b|kb|kib|k|mb|mib|m|gb|gib|g)?$/i.exec(trimmed);
    if (!m) throw new Error(`invalid size ${raw}`);
    const n = Number(m[1]);
    if (!Number.isFinite(n) || n <= 0) throw new Error(`size must be positive: ${raw}`);
    const u = (m[2] ?? "b").toLowerCase();
    const mult = u.startsWith("g") ? GiB : u.startsWith("m") ? MiB : u.startsWith("k") ? 1024 : 1;
    const unit = u.startsWith("g") ? "GB" : u.startsWith("m") ? "MB" : u.startsWith("k") ? "KB" : "";
    return { norm: `${n}${unit}`, bytes: Math.round(n * mult) };
  };
  if (quotaDemo) {
    s.proposals.unshift({
      id: 40,
      kind: "graveyard-quota",
      project: SHOP,
      createdAt: at(-0.2),
      candidates: [{ path: `${SHOP}\\models\\training-weights-fp16.bin`, lifespan: "quota", rule: "单件体积 850.0 MB 超出墓地容量上限 500.0 MB，未移入墓地；请选择永久删除、延长、不再跟踪，或调高墓地容量上限", size: 850 * MiB }],
      quotaReview: { itemBytes: 850 * MiB, maxBytes: 500 * MiB, reason: "bury", isDir: false },
    });
  }
  if (rulesDemo === "missing") {
    s.proposals.length = 0;
    s.receipts.length = 0;
    s.items.forEach((it) => { it.lastError = undefined; it.nextAttempt = undefined; });
    s.rules.splice(0, s.rules.length,
      { path: "C:\\Users\\me\\workspaces\\obituary\\lookdown\\.obitrules", status: "missing-trusted", content: "" },
      { path: "C:\\Users\\me\\workspaces\\theme\\tellin\\.obitrules", status: "missing-trusted", content: "" },
      { path: `${SHOP}\\.obitrules`, status: "untrusted", sha256: "9f2c4e1a7b3d5f60a1c2d3e4", content: "# 构建产物一周后清理\ndist/ 1w\n*.log 3d\n" },
      { path: `${SHOP}\\broken\\.obitrules`, status: "untrusted", sha256: "3a9b7c1d2e4f5a6b7c8d9e0f", content: "[broken 2h\n", parseError: ".obitrules:1: pattern: invalid glob" },
    );
  }
  if (burialDemo) {
    s.proposals.unshift(
      {
        id: 12443,
        kind: "watch-burial",
        project: "",
        createdAt: at(-18),
        candidates: [{ path: `${DL}\\old-exports`, lifespan: "expired", rule: "已到期，批准后下葬；4 个文件；饶过或复活过的对象：无", size: 12_582_912 }],
      },
      {
        id: 12444,
        kind: "watch-burial",
        project: "",
        createdAt: at(-12),
        candidates: [{ path: `${DL}\\archive-bundle`, lifespan: "expired", rule: "已到期，批准后下葬；18 个文件；饶过或复活过的对象：无", size: 67_108_864 }],
      },
    );
  }
  if (largeDemo) {
    for (let i = 0; i < 260; i++) {
      s.burials.push({ id: 2000 + i, path: `${DL}\\archive\\batch-${String(i).padStart(3, "0")}.zip`, isDir: false, size: 1024 ** 2 * (i + 1), buriedAt: at(-500 + i), purgeAt: at(100 + i) });
    }
    for (let i = 0; i < 60; i++) {
      s.items.push({ id: 3000 + i, path: `${DL}\\expired-${String(i).padStart(3, "0")}`, isDir: true, createdAt: at(-1000), expiresAt: at(i % 12), source: "watch", watchId: 3, project: DL });
    }
    s.proposals.unshift({
      id: 12445, kind: "watch-burial", watchId: 3, project: "", createdAt: at(-1),
      watchBurial: {
        policyPath: DL, files: 1500, ignoredExtFiles: 12,
        entries: Array.from({ length: 15 }, (_, i) => ({ itemId: 4000 + i, itemRev: 1, path: `${DL}\\expired-group\\folder-${i}`, isDir: true, files: 100, size: 4 * MiB, kept: i === 0 ? ["notes.md"] : [] })),
      },
      candidates: Array.from({ length: 15 }, (_, i) => ({ path: `${DL}\\expired-group\\folder-${i}`, lifespan: "expired", size: 4 * MiB })),
    });
  }
  const diskBurials = () => s.burials.filter((b) => !b.kind);
  const diskBytes = () => diskBurials().reduce((n, b) => n + b.size, 0);
  const previewEviction = (maxBytes: number): QuotaEviction => {
    const beforeBytes = diskBytes();
    if (maxBytes <= 0 || beforeBytes <= maxBytes) return { maxBytes, beforeBytes, afterBytes: beforeBytes, freedBytes: 0, purgedCount: 0, items: [] };
    const ordered = [...diskBurials()].sort((a, b) => +new Date(a.buriedAt) - +new Date(b.buriedAt) || a.id - b.id);
    let rem = beforeBytes;
    const items: QuotaEviction["items"] = [];
    for (const b of ordered) {
      if (rem <= maxBytes) break;
      rem -= b.size;
      items.push({ id: b.id, path: b.path, size: b.size, buriedAt: b.buriedAt });
    }
    return { maxBytes, beforeBytes, afterBytes: Math.max(0, rem), freedBytes: beforeBytes - Math.max(0, rem), purgedCount: items.length, items };
  };
  // "auto" resolves the way the backend does from the Windows display
  // language; the browser's language stands in for it here.
  const windowsLanguage = () => {
    const raw = (typeof navigator === "undefined" ? "" : navigator.language ?? "").toLowerCase();
    if (raw.startsWith("zh-tw") || raw.startsWith("zh-hk") || raw.startsWith("zh-mo") || raw.startsWith("zh-hant")) return "zh-TW";
    if (raw.startsWith("zh")) return "zh-CN";
    if (raw.startsWith("ja")) return "ja";
    return "en";
  };
  const menuVariant = typeof location === "undefined" ? "" : new URLSearchParams(location.search).get("menu") ?? "";
  const settings: Settings = { capabilities: { contextMenu: true, taskbar: true, startMenu: true, desktopShortcut: true }, mode: "graveyard", retentionDays: 7, graveyardMaxSize: quotaDemo ? "500MB" : "", graveyardMaxBytes: quotaDemo ? 500 * MiB : 0, configPath: "C:\\Users\\me\\AppData\\Roaming\\obituary\\config.toml", contextMenuInstalled: true, contextMenuCurrent: menuVariant !== "legacy", contextMenuDetail: "", contextMenuMode: menuVariant === "classic-dev-off" || menuVariant === "legacy" ? "classic" : "win11_top_level", contextMenuFallbackReason: menuVariant === "classic-dev-off" ? "developer_mode_off" : "", isWindows11: true, developerMode: menuVariant !== "classic-dev-off", shellExtPresent: true, legacyMenuDetected: menuVariant === "legacy", autostart: true, paused: false, language: "auto", effectiveLanguage: windowsLanguage(), sizeUnit: "mb", effectiveSizeUnit: "mb", sessionSummary: false, sessionCleanup: true, downloads: DL, desktop: DL.replace("Downloads", "Desktop"), screenshots: DL.replace("Downloads", "Pictures\\Screenshots"), trayIcon: true, taskbar: true, startMenu: true, desktopShortcut: true,
    lifetime: selected === "empty" ? { buried: 0, buriedBytes: 0, purgedBytes: 0, resurrected: 0 } : { buried: 216, buriedBytes: 1_395_864_371, purgedBytes: 29_884_416, resurrected: 2 },
    notifications: { enabled: true, upcomingDigest: true, attentionAlerts: true, spaceMilestones: true, spaceMilestoneMb: 500 } };
  const watches: WatchPolicy[] = selected === "empty" ? [] : [{ id: 3, path: DL, lifespan: "2w", age: "first-seen", createdAt: at(-500), consent: "approved", rev: 1, approvedRev: 1 }];
  if (selected === "recursive") watches.splice(0, watches.length, { id: 4, path: `${DL}\\archive`, lifespan: "30d", age: "first-seen", createdAt: at(-500), consent: "approved", rev: 1, approvedRev: 1, scope: "recursive", maxDepth: 8, maxItems: 500 });
  const plans = new Map<string, () => PlanReceipt>();
  // The playground can show each kind of update card: ?update=manual (a hand-unpacked
  // copy that can update itself), ?update=blocked (one that cannot) or the Scoop default.
  const variant = typeof location === "undefined" ? "" : new URLSearchParams(location.search).get("update") ?? "";
  const update: UpdateInfo = selected === "empty"
    ? { current: "1.0.0", newer: false, enabled: true, channel: "scoop", checkedAt: at(-3), latest: "1.0.0", url: "https://github.com/woodfishhhh/obituary/releases/tag/v1.0.0" }
    : { current: "1.0.0", latest: "1.0.1", newer: true, name: "1.0.1", published: at(-20), checkedAt: at(-2), enabled: true, channel: "scoop", command: "scoop update obituary", canApply: true,
        url: "https://github.com/woodfishhhh/obituary/releases/tag/v1.0.1",
        notes: ["## 修复", "", "- 托盘菜单在高 DPI 屏幕上不再模糊", "- 文件夹策略遇到只读文件时会跳过并记日志，不再整轮停下", "", "## 改进", "", "- 墓地页搜索支持按扩展名过滤", "", "---", "", "## Fixes", "", "- The tray menu is no longer blurry on high-DPI screens", "- A folder policy skips read-only files and logs them instead of stopping the whole round", "", "## Improvements", "", "- Searching the graveyard can filter by extension"].join("\n") };
  if (variant === "manual") Object.assign(update, { channel: "other", command: undefined });
  if (variant === "blocked") Object.assign(update, { channel: "other", command: undefined, canApply: false, applyBlocked: "files", applyDetail: "obitd.exe, obit-gui.exe" });
  let applyStartedAt = 0;
  let proposalMode: ProposalMode = "off";
  // Receipts follow their items, as core.State.AutoHandled does.
  const handled = (): AutoHandled[] => s.receipts.flatMap((r) => {
    const item = s.items.find((it) => it.id === r.id);
    return item ? [{ item, class: r.class, at: r.at }] : [];
  });
  // The first context-menu change stops part way, as a locked key would.
  let menuStalls = selected !== "empty";
  let nextItem = 900;
  let planSeq = 0;
  const idOf = (ref: string) => Number(ref.replace("#", ""));
  const wait = <T,>(v: T) => new Promise<T>((r) => setTimeout(() => r(v), 120));
  const createScopeValidation = (scope: unknown, maxDepth: unknown, maxItems: unknown): string | null => {
    const kind = effectiveWatchScope({ scope: typeof scope === "string" ? scope : undefined });
    if (kind !== "recursive") {
      if ((typeof maxDepth === "number" && maxDepth !== 0) || (typeof maxItems === "number" && maxItems !== 0)) return "top-level scope requires maxDepth and maxItems to be zero";
      return null;
    }
    for (const [name, value, hardMax] of [["maxDepth", maxDepth, HARD_RECURSIVE_MAX_DEPTH], ["maxItems", maxItems, HARD_RECURSIVE_MAX_ITEMS]] as const) {
      if (typeof value !== "number" || !Number.isInteger(value) || value < 1 || value > hardMax) return `${name} must be an integer between 1 and ${hardMax}`;
    }
    return null;
  };
  const plan = (action: string, changes: Plan["changes"], apply: () => void | PlanReceipt): Promise<Plan> => {
    const id = `p${++planSeq}`;
    plans.set(id, () => apply() ?? { action, changed: true, applied: null, remaining: null });
    return wait({ id, action, changes });
  };

  // Approve or reject one proposal the way core does: a stale fingerprint is
  // refused; an approval reports every candidate, failures included.
  function decide(ref: string, seen: string | undefined, approve: boolean): ProposalResult {
    const i = s.proposals.findIndex((p) => p.id === idOf(ref));
    if (i < 0) return { ref, error: "没有这个提议" };
    const p = s.proposals[i];
    if (p.drift) { p.candidates.push(p.drift); p.drift = undefined; }
    if (seen !== fingerprint(p)) return { ref, error: "提议已变化，请重新查看", errorCode: "proposal_changed" };
    s.proposals.splice(i, 1);
    if (!approve) return { ref, proposal: view(p) };
    if (p.kind === "watch-burial") {
      const nowIso = new Date().toISOString();
      const results = p.candidates.map((c) => {
        s.burials.unshift({
          id: ++nextItem,
          path: c.path,
          isDir: true,
          size: c.size,
          buriedAt: nowIso,
          purgeAt: new Date(Date.now() + settings.retentionDays * 24 * hour).toISOString(),
        });
        return { ref: c.path, action: "buried" };
      });
      return { ref, proposal: view(p), results };
    }
    const results = p.candidates.map((c) => {
      const error = p.fail?.[c.path];
      if (!error && p.kind !== "watch-policy") {
        s.items.push({ id: ++nextItem, path: c.path, isDir: !/\.\w+$/.test(c.path), createdAt: new Date().toISOString(), expiresAt: at(hoursOf(c.lifespan)), source: "proposal" });
      }
      return error ? { ref: c.path, error } : { ref: c.path, action: "registered" };
    });
    return { ref, proposal: view(p), results };
  }

  let monthlyReminderEnabled = true;
  let monthlyDismissedMonth = "";
  const nowDate = new Date();
  const curMonthDate = new Date(nowDate.getFullYear(), nowDate.getMonth(), 1);
  const prevMonthDate = new Date(nowDate.getFullYear(), nowDate.getMonth() - 1, 1);
  const fmtMonth = (d: Date) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}`;
  const buildMockMonthly = (year: number, month: number): MonthlyReview => {
    const key = `${year}-${String(month).padStart(2, "0")}`;
    const prevKey = fmtMonth(new Date(year, month - 2, 1));
    const nextDate = new Date(year, month, 1);
    const nextKey = nextDate <= curMonthDate ? fmtMonth(nextDate) : "";
    const curKey = fmtMonth(curMonthDate);
    const lastKey = fmtMonth(prevMonthDate);
    const availableMonths = [curKey, lastKey];
    if (selected === "empty" || (key !== lastKey && key !== curKey)) {
      return {
        year, month, monthKey: key, isEmpty: true,
        trackedCount: 0, buriedCount: 0, purgedCount: 0, sparedCount: 0, resurrectedCount: 0, extendedCount: 0,
        freedBytes: 0, recoverableBytes: 0, lifetimeFreedBytes: settings.lifetime?.purgedBytes ?? 0,
        categories: [], availableMonths, prevMonthKey: prevKey, nextMonthKey: nextKey,
      };
    }
    const isPrev = key === lastKey;
    return {
      year, month, monthKey: key, isEmpty: false,
      trackedCount: isPrev ? 42 : 16,
      buriedCount: isPrev ? 28 : 9,
      purgedCount: isPrev ? 19 : 5,
      sparedCount: isPrev ? 4 : 2,
      resurrectedCount: isPrev ? 2 : 1,
      extendedCount: isPrev ? 6 : 3,
      freedBytes: isPrev ? 1_932_735_283 : 482_344_960,
      recoverableBytes: isPrev ? 448_741_376 : diskBytes(),
      lifetimeFreedBytes: settings.lifetime?.purgedBytes ?? 0,
      categories: isPrev
        ? [
            { key: "downloads", count: 24, percent: 51 },
            { key: "screenshots", count: 11, percent: 23 },
            { key: "temp", count: 7, percent: 15 },
            { key: "desktop", count: 5, percent: 11 },
          ]
        : [
            { key: "downloads", count: 9, percent: 56 },
            { key: "temp", count: 4, percent: 25 },
            { key: "desktop", count: 3, percent: 19 },
          ],
      availableMonths, prevMonthKey: prevKey, nextMonthKey: nextKey,
    };
  };
  const wrapMockMonthly = (review: MonthlyReview): MonthlyReviewState => {
    const prev = buildMockMonthly(prevMonthDate.getFullYear(), prevMonthDate.getMonth() + 1);
    const bannerMonthKey = prev.isEmpty ? "" : prev.monthKey;
    const shouldShowBanner = !prev.isEmpty && monthlyReminderEnabled && monthlyDismissedMonth !== prev.monthKey;
    return { review, reminderEnabled: monthlyReminderEnabled, dismissedMonth: monthlyDismissedMonth, bannerMonthKey, shouldShowBanner };
  };

  return {
    Summary: () => wait({
      trackedCount: s.items.length, graveCount: s.burials.length, graveBytes: s.burials.reduce((n, b) => n + b.size, 0),
      graveMaxBytes: settings.graveyardMaxBytes ?? 0,
      quotaPendingCount: s.proposals.filter((p) => p.kind === "graveyard-quota").length,
      pendingGraveCount: 0, decisionCount: s.proposals.length + s.rules.filter((r) => r.status !== "trusted" && r.status !== "env-override").length + s.items.filter((x) => x.nextAttempt?.startsWith("9999")).length, paused: settings.paused,
      autoMode: proposalMode, mode: settings.mode,
    }),
    Graveyard: ({ filter, limit = 200, after, sort = "recent" }) => {
      const rows = s.burials.filter((b) => !filter || b.path.toLowerCase().includes(filter.toLowerCase()))
        .sort((a, b) => sort === "purge"
          ? +new Date(a.purgeAt) - +new Date(b.purgeAt) || a.id - b.id
          : +new Date(b.buriedAt) - +new Date(a.buriedAt) || b.id - a.id)
        .map((b) => ({ id: b.id, status: "buried", burial: b }));
      const start = after ? rows.findIndex((r) => `${r.burial?.buriedAt}|${r.id}` === after) : -1;
      const from = after ? (start < 0 ? rows.length : start + 1) : 0;
      const page = rows.slice(from, from + limit);
      const last = page.at(-1)?.burial;
      return wait({ rows: page, total: rows.length, pendingCount: 0, graveBytes: diskBytes(), graveMaxBytes: settings.graveyardMaxBytes ?? 0, hasMore: from + page.length < rows.length, nextAfter: from + page.length < rows.length && last ? `${last.buriedAt}|${last.id}` : "", restored: [] });
    },
    Resurrect: (refs) => {
      const results = refs.map((ref) => {
        const i = s.burials.findIndex((b) => b.id === idOf(ref));
        if (i < 0) return { ref, error: "not found" };
        const [b] = s.burials.splice(i, 1);
        return { ref, action: "resurrected", path: b.path };
      });
      return wait({ results });
    },
    Purge: (refs) => {
      const results = refs.map((ref) => {
        const i = s.burials.findIndex((b) => b.id === idOf(ref));
        if (i < 0) return { ref, error: "not found" };
        s.burials.splice(i, 1);
        return { ref, action: "purged" };
      });
      return wait({ results });
    },
    ExtendGraves: (refs, lifespan) => {
      const add = hoursOf(lifespan) || 24;
      const results = refs.map((ref) => {
        const b = s.burials.find((x) => x.id === idOf(ref));
        if (!b) return { ref, error: "not found" };
        b.purgeAt = new Date(Math.max(+new Date(b.purgeAt), Date.now()) + add * hour).toISOString();
        return { ref, action: "extended", burial: { ...b }, path: b.path };
      });
      return wait({ results });
    },
    Upcoming: (within) => {
      const limit = within === "24h" ? 24 * hour : within === "7d" ? 168 * hour : Infinity;
      return wait({ items: s.items.filter((it) => +new Date(it.expiresAt) - Date.now() < limit).sort((a, b) => +new Date(a.expiresAt) - +new Date(b.expiresAt)), mode: settings.mode });
    },
    Add: (paths, lifespan, note) => {
      const addHours = hoursOf(lifespan) || 24;
      const results = paths.map((p) => {
        if (/\\Windows\\|\/System\/|\.git($|[\\/])/i.test(p)) {
          return { ref: p, protected: true, reason: "protected system or repository path", error: `refusing ${p}: protected path` };
        }
        const item: Item = {
          id: ++nextItem,
          path: p,
          isDir: !/\.\w+$/.test(p),
          createdAt: new Date().toISOString(),
          expiresAt: at(addHours),
          source: "cli",
          note: note || undefined,
        };
        s.items.push(item);
        return { ref: p, action: "added", item };
      });
      const addedCount = results.filter((r) => !r.error).length;
      const protectedCount = results.filter((r) => r.protected).length;
      const failedCount = results.filter((r) => r.error && !r.protected).length;
      return wait({ results, addedCount, protectedCount, failedCount });
    },
    BuryPaths: (paths, note) => {
      const buriedIds: number[] = [];
      let buriedCount = 0;
      let protectedCount = 0;
      const results = paths.map((p) => {
        if (/\\Windows\\|\/System\/|\.git($|[\\/])/i.test(p)) {
          protectedCount++;
          return { ref: p, action: "refused", error: `refusing ${p}: protected path` };
        }
        const nowIso = new Date().toISOString();
        const burial: Burial = {
          id: ++nextItem,
          path: p,
          isDir: !/\.\w+$/.test(p),
          size: 4_194_304,
          buriedAt: nowIso,
          purgeAt: new Date(Date.now() + settings.retentionDays * 24 * hour).toISOString(),
          note: note || undefined,
        };
        s.burials.unshift(burial);
        buriedIds.push(burial.id);
        buriedCount++;
        return { ref: p, action: "buried", burial: { ...burial }, path: p };
      });
      return wait({ results, buriedIds, buriedCount, recycledCount: 0, protectedCount, failedCount: 0 });
    },
    SpaceStats: () => wait({
      purgedBytes: settings.lifetime?.purgedBytes ?? 0,
      graveBytes: diskBytes(),
      graveCount: diskBurials().length,
      buried: settings.lifetime?.buried ?? 0,
      buriedBytes: settings.lifetime?.buriedBytes ?? 0,
      resurrected: settings.lifetime?.resurrected ?? 0,
    }),
    Extend: (refs, lifespan) => {
      const add = hoursOf(lifespan) || 24;
      const results = refs.map((ref) => {
        const it = s.items.find((x) => x.id === idOf(ref));
        if (it) it.expiresAt = new Date(Math.max(+new Date(it.expiresAt), Date.now()) + add * hour).toISOString();
        return { ref, action: "extended" };
      });
      return wait({ results });
    },
    Bury: (refs) => {
      const buriedIds: number[] = [];
      const results = refs.map((ref) => {
        const i = s.items.findIndex((x) => x.id === idOf(ref));
        if (i < 0) return { ref, error: "not tracked" };
        const [it] = s.items.splice(i, 1);
        if (settings.mode === "recycle" && !it.isDir && !it.kind) {
          return { ref, action: "recycled", path: it.path };
        }
        const nowIso = new Date().toISOString();
        const burial: Burial = {
          id: it.id,
          path: it.path,
          isDir: it.isDir,
          kind: it.kind,
          container: it.container,
          size: it.kind === "container" ? 0 : it.isDir ? 18_874_368 : 2_621_440,
          buriedAt: nowIso,
          purgeAt: new Date(Date.now() + settings.retentionDays * 24 * hour).toISOString(),
          note: it.note,
        };
        s.burials.unshift(burial);
        buriedIds.push(burial.id);
        return { ref, action: "buried", burial: { ...burial }, path: burial.path };
      });
      return wait({ results, buriedIds });
    },
    Retry: (refs) => {
      refs.forEach((ref) => { const it = s.items.find((x) => x.id === idOf(ref)); if (it) { it.lastError = undefined; it.nextAttempt = undefined; } });
      return wait({ results: refs.map((ref) => ({ ref, action: "retry-requested" })) });
    },
    Cancel: (refs) => {
      refs.forEach((ref) => {
        const id = idOf(ref);
        const i = s.items.findIndex((x) => x.id === id);
        if (i >= 0) s.items.splice(i, 1);
        for (let j = s.proposals.length - 1; j >= 0; j--) {
          const p = s.proposals[j];
          if (p.kind !== "watch-burial" || !p.watchBurial?.entries?.length) continue;
          const entry = p.watchBurial.entries.find((e) => e.itemId === id);
          if (!entry) continue;
          p.watchBurial.entries = p.watchBurial.entries.filter((e) => e.itemId !== id);
          p.candidates = p.candidates.filter((c) => c.path !== entry.path);
          p.watchBurial.files = p.watchBurial.entries.reduce((sum, e) => sum + e.files, 0);
          if (p.candidates.length === 0) s.proposals.splice(j, 1);
        }
      });
      return wait({ results: refs.map((ref) => ({ ref, action: "canceled" })) });
    },
    Proposals: () => wait({ proposals: s.proposals.map(view), handled: handled(), mode: proposalMode, graveMaxBytes: settings.graveyardMaxBytes ?? 0, retentionDays: settings.retentionDays }),
    PlanProposalMode: (mode) => plan("proposalMode", mode === proposalMode ? [] : [{ target: "[proposals] mode", before: proposalMode, after: mode }], () => { proposalMode = mode; }),
    Approve: (refs, fingerprints) => wait({ results: refs.map((ref, i) => decide(ref, fingerprints[i], true)) }),
    ApproveAllProposals: (refs, fingerprints) => {
      const results: ProposalResult[] = [];
      const failures: { ref: string; error: string; errorCode?: string }[] = [];
      let approvedCount = 0;
      let buriedCount = 0;
      let failedCount = 0;
      refs.forEach((ref, i) => {
        const current = s.proposals.find((p) => p.id === idOf(ref));
        if (current?.kind === "graveyard-quota") {
          const error = "oversized graveyard quota decisions must be handled individually";
          results.push({ ref, proposal: view(current), error });
          failures.push({ ref, error });
          failedCount++;
          return;
        }
        const res = decide(ref, fingerprints[i], true);
        results.push(res);
        const failedRows = (res.results ?? []).filter((r) => r.error);
        if (res.error) {
          failedCount++;
          failures.push({ ref, error: res.error, errorCode: res.errorCode });
        } else if (failedRows.length > 0 || (res.remaining?.length ?? 0) > 0) {
          failedCount++;
          failures.push({ ref, error: failedRows.map((r) => `${r.ref}: ${r.error}`).join("; ") });
        } else {
          approvedCount++;
          if (res.proposal?.kind === "watch-burial") buriedCount++;
        }
      });
      return wait({ results, approvedCount, buriedCount, failedCount, failures });
    },
    Reject: (refs, fingerprints) => wait({ results: refs.map((ref, i) => decide(ref, fingerprints[i], false)) }),
    PurgeQuotaProposal: (ref, seen) => {
      const i = s.proposals.findIndex((p) => p.id === idOf(ref));
      if (i < 0) return wait({ results: [{ ref, error: "没有这个提议" }] });
      const p = s.proposals[i];
      if (seen !== fingerprint(p)) return wait({ results: [{ ref, error: "提议已变化，请重新查看", errorCode: "proposal_changed" }], errorCode: "proposal_changed" });
      s.proposals.splice(i, 1);
      return wait({ results: [{ ref, proposal: view(p), results: [{ ref: p.candidates[0]?.path ?? ref, action: "purged" }] }] });
    },
    ExtendQuotaProposal: (ref, seen, lifespan) => {
      const i = s.proposals.findIndex((p) => p.id === idOf(ref));
      if (i < 0) return wait({ results: [{ ref, error: "没有这个提议" }] });
      const p = s.proposals[i];
      if (seen !== fingerprint(p)) return wait({ results: [{ ref, error: "提议已变化，请重新查看", errorCode: "proposal_changed" }], errorCode: "proposal_changed" });
      s.proposals.splice(i, 1);
      const path = p.candidates[0]?.path ?? ref;
      s.items.push({ id: ++nextItem, path, isDir: !!p.quotaReview?.isDir, createdAt: new Date().toISOString(), expiresAt: at(hoursOf(lifespan) || 24), source: "cli" });
      return wait({ results: [{ ref, proposal: view(p), results: [{ ref: path, action: "added" }] }] });
    },
    Rules: () => wait({ rules: s.rules.map((r) => ({ ...r })) }),
    Trust: (path) => { const r = s.rules.find((x) => x.path === path)!; r.status = "trusted"; return wait({ ...r }); },
    Untrust: (path) => {
      const i = s.rules.findIndex((x) => x.path === path);
      if (i < 0) return wait({ action: "untrust", path, changed: false });
      if (s.rules[i].status === "missing-trusted") {
        s.rules.splice(i, 1);
      } else {
        s.rules[i].status = "untrusted";
      }
      return wait({ action: "untrust", path, changed: true });
    },
    Watches: () => wait({
      policies: watches.map((p) => ({ ...p })),
      scans: selected === "recursive" ? [{
        policyId: 4,
        rev: 1,
        state: "degraded",
        trackedCount: 500,
        cap: 500,
        truncated: true,
        depthTruncatedCount: 3,
      }] : undefined,
    }),
    SuggestedFolders: () => {
      if (selected === "empty") return wait({ folders: [] });
      const docs = DL.replace("Downloads", "Documents");
      const videos = DL.replace("Downloads", "Videos");
      const sample: Omit<SuggestedFolder, "alreadyWatched">[] = [
        { id: "wechat-file", appKey: "wechat", path: `${docs}\\WeChat Files\\wxid_demo\\FileStorage\\File`, recommendedDays: 30, recommendedAge: "modified", fileCount: 18, totalBytes: 64 * MiB },
        { id: "qq-filerecv", appKey: "qq", path: `${docs}\\Tencent Files\\123456\\FileRecv`, recommendedDays: 30, recommendedAge: "first-seen", fileCount: 9, totalBytes: 28 * MiB },
        { id: "captures", appKey: "captures", path: `${videos}\\Captures`, recommendedDays: 30, recommendedAge: "first-seen", fileCount: 4, totalBytes: 142 * MiB },
        { id: "telegram", appKey: "telegram", path: `${DL}\\Telegram Desktop`, recommendedDays: 30, recommendedAge: "first-seen", fileCount: 6, totalBytes: 18 * MiB },
      ];
      const norm = (p: string) => p.trim().replace(/[\\/]+$/, "").replace(/\\/g, "/").toLowerCase();
      const hasAncestorWatch = (p: string) => {
        const np = norm(p);
        return watches.some((w) => {
          const nw = norm(w.path);
          return Boolean(nw && np.startsWith(`${nw}/`));
        });
      };
      const folders: SuggestedFolder[] = sample
        .filter((f) => !hasAncestorWatch(f.path))
        .map((f) => ({
          ...f,
          alreadyWatched: watches.some((w) => norm(w.path) === norm(f.path)),
        }));
      return wait({ folders });
    },
    SetWatch: (path, lifespan, age) => {
      // Like the backend: one policy per folder; a change needs approval again.
      const old = watches.find((w) => w.path.toLowerCase() === path.toLowerCase());
      const policy = { id: old?.id ?? watches.length + 10, path, lifespan, age, createdAt: old?.createdAt ?? new Date().toISOString(), consent: "pending", rev: (old?.rev ?? 0) + 1, approvedRev: old?.approvedRev };
      if (old) Object.assign(old, policy); else watches.push(policy);
      return wait({ policy });
    },
    SetWatchApproved: (path, lifespan, age) => {
      const old = watches.find((w) => w.path.toLowerCase() === path.toLowerCase());
      const rev = (old?.rev ?? 0) + 1;
      const policy = { id: old?.id ?? watches.length + 10, path, lifespan, age: age || "first-seen", createdAt: old?.createdAt ?? new Date().toISOString(), consent: "approved", rev, approvedRev: rev };
      if (old) Object.assign(old, policy); else watches.push(policy);
      return wait({ policy });
    },
    SetWatchWithOptions: (req: WatchCreateRequest) => {
      const scopeError = createScopeValidation(req.scope, req.maxDepth, req.maxItems);
      if (scopeError) return wait({ policy: { id: 0, path: req.path, lifespan: req.lifespan, age: req.age, createdAt: new Date().toISOString() }, error: scopeError });
      const path = req.path.trim();
      if (!path) return wait({ policy: { id: 0, path, lifespan: req.lifespan, age: req.age, createdAt: new Date().toISOString() }, error: "folder path is required" });
      const old = watches.find((w) => w.path.toLowerCase() === path.toLowerCase());
      const rev = (old?.rev ?? 0) + 1;
      const approved = Boolean(req.approved);
      const policy: WatchPolicy = { id: old?.id ?? watches.length + 10, path, lifespan: req.lifespan, age: req.age || "first-seen", createdAt: old?.createdAt ?? new Date().toISOString(), consent: approved ? "approved" : "pending", rev, approvedRev: approved ? rev : 0, scope: req.scope, cleanEmptyDirs: req.scope === "recursive" ? Boolean(req.cleanEmptyDirs) : false, maxDepth: req.maxDepth, maxItems: req.maxItems, ignoreDirs: req.filters?.ignoreDirs, ignoreExts: req.filters?.ignoreExts, onlyExts: req.filters?.onlyExts, minSizeBytes: req.filters?.minSizeBytes, maxSizeBytes: req.filters?.maxSizeBytes };
      if (old) Object.assign(old, policy); else watches.push(policy);
      return wait({ policy });
    },
    UpdateWatch: (id, lifespan, age) => {
      const old = watches.find((w) => w.id === id);
      if (!old) return wait({ policy: { id, path: "", lifespan, age, createdAt: new Date().toISOString() }, error: `no folder policy #${id}` });
      const rev = (old.rev ?? 0) + 1;
      const approved = old.consent === "approved" && (old.approvedRev ?? 0) === (old.rev ?? 0);
      Object.assign(old, { lifespan, age: age || old.age, rev, approvedRev: approved ? rev : 0 });
      return wait({ policy: { ...old } });
    },
    UpdateWatchFilters: (id, filters, confirmed) => {
      const old = watches.find((w) => w.id === id);
      if (!old) return wait({ policy: { id, path: "", lifespan: "14d", age: "first-seen", createdAt: new Date().toISOString() }, error: `no folder policy #${id}` });
      const minSizeBytes = filters.minSizeBytes ?? 0;
      const maxSizeBytes = filters.maxSizeBytes ?? 0;
      if (minSizeBytes < 0 || maxSizeBytes < 0 || (minSizeBytes > 0 && maxSizeBytes > 0 && minSizeBytes > maxSizeBytes)) {
        return wait({ policy: { ...old }, error: "min size must not exceed max size" });
      }
      const norm = (list?: string[]) => [...new Set((list ?? []).map((x) => (x.trim().startsWith(".") ? x.trim().toLowerCase() : `.${x.trim().toLowerCase()}`)).filter((x) => x.length > 1))].sort();
      const ignoreDirs = [...new Set((filters.ignoreDirs ?? []).map((x) => x.trim().replace(/\\/g, "/").replace(/\/+$/, "")).filter(Boolean))].sort();
      const ignoreExts = norm(filters.ignoreExts);
      const onlyExts = norm(filters.onlyExts);
      const rev = (old.rev ?? 0) + 1;
      const approved = old.consent === "approved" && (old.approvedRev ?? 0) === (old.rev ?? 0);
      Object.assign(old, {
        ignoreDirs: ignoreDirs.length ? ignoreDirs : undefined,
        ignoreExts: ignoreExts.length ? ignoreExts : undefined,
        onlyExts: onlyExts.length ? onlyExts : undefined,
        minSizeBytes: minSizeBytes || undefined,
        maxSizeBytes: maxSizeBytes || undefined,
        rev,
        consent: approved && confirmed ? "approved" : approved ? "approved" : "pending",
        approvedRev: approved ? rev : 0,
      });
      return wait({ policy: { ...old } });
    },
    UpdateWatchWithFilters: (id, lifespan, age, filters, confirmed) => {
      const old = watches.find((w) => w.id === id);
      if (!old) return wait({ policy: { id, path: "", lifespan, age, createdAt: new Date().toISOString() }, error: `no folder policy #${id}` });
      const minSizeBytes = filters.minSizeBytes ?? 0;
      const maxSizeBytes = filters.maxSizeBytes ?? 0;
      if (minSizeBytes < 0 || maxSizeBytes < 0 || (minSizeBytes > 0 && maxSizeBytes > 0 && minSizeBytes > maxSizeBytes)) {
        return wait({ policy: { ...old }, error: "min size must not exceed max size" });
      }
      const norm = (list?: string[]) => [...new Set((list ?? []).map((x) => (x.trim().startsWith(".") ? x.trim().toLowerCase() : `.${x.trim().toLowerCase()}`)).filter((x) => x.length > 1))].sort();
      const ignoreDirs = [...new Set((filters.ignoreDirs ?? []).map((x) => x.trim().replace(/\\/g, "/").replace(/\/+$/, "")).filter(Boolean))].sort();
      const ignoreExts = norm(filters.ignoreExts);
      const onlyExts = norm(filters.onlyExts);
      const rev = (old.rev ?? 0) + 1;
      const approved = old.consent === "approved" && (old.approvedRev ?? 0) === (old.rev ?? 0);
      Object.assign(old, {
        lifespan,
        age: age || old.age,
        ignoreDirs: ignoreDirs.length ? ignoreDirs : undefined,
        ignoreExts: ignoreExts.length ? ignoreExts : undefined,
        onlyExts: onlyExts.length ? onlyExts : undefined,
        minSizeBytes: minSizeBytes || undefined,
        maxSizeBytes: maxSizeBytes || undefined,
        rev,
        consent: approved && confirmed ? "approved" : approved ? "approved" : "pending",
        approvedRev: approved ? rev : 0,
      });
      return wait({ policy: { ...old } });
    },
    PreviewWatchReapply: (id) => {
      const old = watches.find((w) => w.id === id);
      if (!old) return wait({ affectedCount: 0, shortenedCount: 0, immediateCount: 0, skippedCustomCount: 0, skippedErrorCount: 0, error: `no folder policy #${id}` });
      return wait({ affectedCount: 0, shortenedCount: 0, immediateCount: 0, skippedCustomCount: 0, skippedErrorCount: 0 });
    },
    UpdateWatchWithOptions: (id, req) => {
      const old = watches.find((w) => w.id === id);
      if (!old) return wait({ policy: { id, path: "", lifespan: req.lifespan, age: req.age, createdAt: new Date().toISOString() }, error: `no folder policy #${id}` });
      const scopeError = createScopeValidation(req.scope, req.maxDepth, req.maxItems);
      if (scopeError) return wait({ policy: { ...old }, error: scopeError });
      const nextScope = { scope: req.scope ?? old.scope, cleanEmptyDirs: req.cleanEmptyDirs ?? old.cleanEmptyDirs, maxDepth: req.maxDepth ?? old.maxDepth, maxItems: req.maxItems ?? old.maxItems };
      const scopeChanged = effectiveWatchScope(old) !== effectiveWatchScope(nextScope) || Boolean(old.cleanEmptyDirs) !== Boolean(nextScope.cleanEmptyDirs) || (req.scope !== undefined && old.maxDepth !== req.maxDepth) || (req.scope !== undefined && old.maxItems !== req.maxItems);
      const approved = old.consent === "approved" && (old.approvedRev ?? 0) === (old.rev ?? 0);
      const widening = scopeChanged && isWatchScopeWidening(old, nextScope);
      if (scopeChanged && widening && approved && !req.confirmed) return wait({ policy: { ...old }, error: "recursive scope changes require explicit confirmation" });
      const filters = req.filters;
      if (filters) {
        const minSizeBytes = filters.minSizeBytes ?? 0;
        const maxSizeBytes = filters.maxSizeBytes ?? 0;
        if (minSizeBytes < 0 || maxSizeBytes < 0 || (minSizeBytes > 0 && maxSizeBytes > 0 && minSizeBytes > maxSizeBytes)) {
          return wait({ policy: { ...old }, error: "min size must not exceed max size" });
        }
        const norm = (list?: string[]) => [...new Set((list ?? []).map((x) => (x.trim().startsWith(".") ? x.trim().toLowerCase() : `.${x.trim().toLowerCase()}`)).filter((x) => x.length > 1))].sort();
        const ignoreDirs = [...new Set((filters.ignoreDirs ?? []).map((x) => x.trim().replace(/\\/g, "/").replace(/\/+$/, "")).filter(Boolean))].sort();
        const ignoreExts = norm(filters.ignoreExts);
        const onlyExts = norm(filters.onlyExts);
        Object.assign(old, {
          ignoreDirs: ignoreDirs.length ? ignoreDirs : undefined,
          ignoreExts: ignoreExts.length ? ignoreExts : undefined,
          onlyExts: onlyExts.length ? onlyExts : undefined,
          minSizeBytes: minSizeBytes || undefined,
          maxSizeBytes: maxSizeBytes || undefined,
        });
      }
      const rev = (old.rev ?? 0) + 1;
      Object.assign(old, {
        lifespan: req.lifespan,
        age: req.age || old.age,
        ...(scopeChanged ? { scope: effectiveWatchScope(nextScope), cleanEmptyDirs: effectiveWatchScope(nextScope) === "recursive" ? Boolean(nextScope.cleanEmptyDirs) : false, maxDepth: effectiveWatchScope(nextScope) === "recursive" ? req.maxDepth ?? old.maxDepth : 0, maxItems: effectiveWatchScope(nextScope) === "recursive" ? req.maxItems ?? old.maxItems : 0 } : {}),
        rev,
        consent: approved ? "approved" : "pending",
        approvedRev: approved ? rev : 0,
      });
      const scan = old.scope === "recursive" ? { policyId: old.id, rev, state: "degraded", trackedCount: Math.min(old.maxItems ?? DEFAULT_RECURSIVE_MAX_ITEMS, DEFAULT_RECURSIVE_MAX_ITEMS), cap: old.maxItems ?? DEFAULT_RECURSIVE_MAX_ITEMS, truncated: true, depthTruncatedCount: 3 } : undefined;
      return wait({ policy: { ...old }, scan, recalculatedCount: 0, skippedCustomCount: 0 });
    },
    ResolveWatchIgnoreDir: (id, pickedPath) => {
      const old = watches.find((w) => w.id === id);
      if (!old) return wait({ error: `no folder policy #${id}` });
      const root = old.path.replace(/\\/g, "/").replace(/\/+$/, "");
      const target = pickedPath.replace(/\\/g, "/").replace(/\/+$/, "");
      if (target.toLowerCase() === root.toLowerCase()) return wait({ error: "cannot protect the watched folder itself" });
      if (!target.toLowerCase().startsWith(`${root.toLowerCase()}/`)) return wait({ error: "folder must be inside the watched folder" });
      const rel = target.slice(root.length + 1);
      return wait({ pattern: rel.includes("/") ? rel : `/${rel}` });
    },
    PickWatchIgnoreDir: (id) => {
      const old = watches.find((w) => w.id === id);
      if (!old) return wait({ error: `no folder policy #${id}` });
      return wait({ pattern: "sdk/deps" });
    },
    PickFolder: () => wait(DL.replace("Downloads", "Videos\\Captures")),
    PickFiles: () => wait([`${DL}\\demo-installer.exe`, `${DL}\\scratch-screenshot.png`]),
    ResetOnboarding: () => wait(undefined),
    ShowInFolder: () => wait(undefined),
    RemoveWatch: (path) => { const i = watches.findIndex((w) => w.path === path); if (i >= 0) watches.splice(i, 1); return wait({ action: "removed", changed: i >= 0 }); },
    Settings: () => wait({ ...settings, graveCount: diskBurials().length, graveBytes: diskBytes(), proposalMode }),
    PlanSettings: (mode, days) => plan("settings", [
      ...(mode !== settings.mode ? [{ target: "[graveyard] mode", before: settings.mode, after: mode }] : []),
      ...(days !== settings.retentionDays ? [{ target: "[graveyard] retention_days", before: String(settings.retentionDays), after: String(days) }] : []),
    ], () => { settings.mode = mode; settings.retentionDays = days; }),
    PreviewGraveyardQuotaEviction: (maxSize) => {
      const { bytes: maxBytes } = parseQuota(maxSize);
      return wait(previewEviction(maxBytes));
    },
    PlanGraveyardMaxSize: (maxSize) => {
      const { norm, bytes: maxBytes } = parseQuota(maxSize);
      const changes = norm === (settings.graveyardMaxSize ?? "") ? [] : [{ target: "[graveyard] max_size", before: settings.graveyardMaxSize ?? "", after: norm }];
      return plan("graveyardMaxSize", changes, () => {
        settings.graveyardMaxSize = norm;
        settings.graveyardMaxBytes = maxBytes;
        const ev = previewEviction(maxBytes);
        if (ev.items?.length) {
          const drop = new Set(ev.items.map((x) => x.id));
          for (let i = s.burials.length - 1; i >= 0; i--) {
            if (drop.has(s.burials[i].id)) s.burials.splice(i, 1);
          }
          return { action: "graveyardMaxSize", changed: true, applied: [], remaining: [], quotaEviction: ev };
        }
        return { action: "graveyardMaxSize", changed: changes.length > 0, applied: [], remaining: [] };
      });
    },
    PlanContextMenu: (on) => {
      const entries: [string, string, string][] = [
        ["*\\shell\\FileTomb.Mark", "文件的右键菜单", "放进文件墓碑"],
        ["*\\shell\\FileTomb.Resurrect", "文件的右键菜单", "复活最近下葬的"],
        ["Directory\\shell\\FileTomb.Mark", "文件夹的右键菜单", "放进文件墓碑"],
        ["Directory\\Background\\shell\\FileTomb.Policy", "文件夹空白处的右键菜单", "设置文件夹策略"],
        ["FileTomb.ContextMenu", "「放进文件墓碑」的子菜单", "1 天、7 天、30 天"],
      ];
      const keys = entries.map(([key]) => key);
      const changes = on === settings.contextMenuInstalled && settings.contextMenuCurrent ? [] : entries.map(([key, target, label]) => ({ key, target, before: on ? "" : label, after: on ? label : "" }));
      return plan("contextMenu", changes, () => {
        if (menuStalls) {
          menuStalls = false;
          settings.contextMenuCurrent = false;
          settings.contextMenuDetail = "上次只改了一部分，再切换一次就能补齐";
          return { action: "contextMenu", changed: true, applied: keys.slice(0, 2), remaining: keys.slice(2), error: `拒绝访问：${keys[2]} 正被另一个程序占用` };
        }
        settings.contextMenuInstalled = on;
        settings.contextMenuCurrent = true;
        settings.contextMenuDetail = "";
        settings.legacyMenuDetected = false;
        settings.contextMenuMode = !on ? "none" : settings.isWindows11 && settings.developerMode && settings.shellExtPresent ? "win11_top_level" : "classic";
        settings.contextMenuFallbackReason = !on || settings.contextMenuMode === "win11_top_level" ? "" : "developer_mode_off";
        return { action: "contextMenu", changed: true, applied: keys, remaining: [] };
      });
    },
    OpenDeveloperSettings: () => wait(undefined),
    PlanAutostart: (on) => plan("autostart", on === settings.autostart ? [] : [{ target: "HKCU\\…\\Run\\Obituary", before: on ? "" : "obitd.exe -tray", after: on ? "obitd.exe -tray" : "" }], () => { settings.autostart = on; }),
    PlanLanguage: (language) => {
      const next = language === "zh-CN" || language === "zh-TW" || language === "ja" || language === "en" ? language : "auto";
      const effective = next === "auto" ? windowsLanguage() : next;
      const menuName = (l: string) => (l === "zh-CN" || l === "zh-TW" ? "文件墓碑" : "FileTomb");
      return plan("language", next === settings.language ? [] : [
        { target: "[ui] language", before: settings.language ?? "auto", after: next },
        ...(settings.contextMenuInstalled && effective !== settings.effectiveLanguage
          ? [{ target: "HKCU\\Software\\Classes\\*\\shell\\FileTomb (MUIVerb)", before: menuName(settings.effectiveLanguage ?? "zh-CN"), after: menuName(effective) }]
          : []),
      ], () => { settings.language = next; settings.effectiveLanguage = effective; });
    },
    PlanSizeUnit: (raw) => {
      const next = raw.trim().toLowerCase() === "mib" || raw.trim().toLowerCase() === "binary" ? "mib" : "mb";
      return plan("sizeUnit", next === (settings.sizeUnit ?? "mb") ? [] : [
        { target: "[ui] size_unit", before: settings.sizeUnit ?? "mb", after: next },
      ], () => { settings.sizeUnit = next; settings.effectiveSizeUnit = next; });
    },
    PlanSessionCleanup: (on) => plan("sessionCleanup", on === settings.sessionCleanup ? [] : [{ target: "[hooks] session_cleanup", before: String(settings.sessionCleanup), after: String(on) }], () => { settings.sessionCleanup = on; }),
    PlanSessionSummary: (on) => plan("sessionSummary", on === settings.sessionSummary ? [] : [{ target: "[hooks] session_summary", before: String(settings.sessionSummary), after: String(on) }], () => { settings.sessionSummary = on; }),
    Update: () => wait({ ...update }),
    CheckUpdate: () => new Promise((r) => setTimeout(() => { update.checkedAt = new Date().toISOString(); r({ ...update }); }, 900)),
    ApplyUpdate: () => new Promise((r) => setTimeout(() => { applyStartedAt = Date.now(); r({ targetVersion: update.latest ?? "", logPath: "C:\\Users\\me\\AppData\\Local\\obituary\\update-1.log" }); }, 600)),
    UpdateProgress: () => {
      const elapsed = Date.now() - applyStartedAt;
      return wait(elapsed < 800 ? { phase: "starting" }
        : elapsed < 3800 ? { phase: "downloading", done: Math.min(30e6, (elapsed - 800) * 10_000), total: 30e6 }
        : elapsed < 4500 ? { phase: "verifying" } : { phase: "ready" });
    },
    PlanUpdateCheck: (on) => plan("updateCheck", on === update.enabled ? [] : [{ target: "[update] check", before: String(update.enabled), after: String(on) }], () => { update.enabled = on; }),
    PlanTrayIcon: (on) => plan("trayIcon", on === settings.trayIcon ? [] : [{ target: "[ui] tray", before: String(settings.trayIcon), after: String(on) }], () => { settings.trayIcon = on; }),
    PlanTaskbar: (on) => plan("taskbar", on === settings.taskbar ? [] : [{ target: "[ui] taskbar", before: String(settings.taskbar), after: String(on) }], () => { settings.taskbar = on; }),
    PlanStartMenu: (on) => plan("startMenu", on === settings.startMenu ? [] : [{ target: "开始菜单：文件墓碑 FileTomb", before: on ? "" : "文件墓碑 FileTomb.lnk", after: on ? "文件墓碑 FileTomb.lnk" : "" }], () => { settings.startMenu = on; }),
    PlanDesktopShortcut: (on) => plan("desktopShortcut", on === settings.desktopShortcut ? [] : [{ target: "桌面：文件墓碑 FileTomb", before: on ? "" : "文件墓碑 FileTomb.lnk", after: on ? "文件墓碑 FileTomb.lnk" : "" }], () => { settings.desktopShortcut = on; }),
    PlanPause: (paused) => plan("pause", paused === settings.paused ? [] : [{ target: "paused", before: String(settings.paused), after: String(paused) }], () => { settings.paused = paused; }),
    ApplyPlan: (id) => {
      const apply = plans.get(id);
      plans.delete(id);
      if (!apply) return Promise.reject(new Error("plan is no longer current; preview again"));
      return wait(apply());
    },
    Logs: ({ level, text }) => {
      const entry = (hours: number, level: string, action: string, id: number, path: string, detail = "") => {
        const time = at(hours);
        return { time, level, action, id, path, detail, text: JSON.stringify({ time, action, id, path, ...(detail ? { detail } : {}) }) };
      };
      const all = [
        entry(-2, "info", "buried", 12, "C:\\Users\\me\\Downloads\\setup-node-22.11.0-x64.msi"),
        entry(-1.6, "info", "extended", 22, "D:\\work\\shop\\debug-2026-11-08.log", "expires 2026-11-12T09:00:00+08:00"),
        entry(-1.2, "warn", "skipped", 19, "D:\\work\\shop\\.venv", "a newer lifespan superseded this claim"),
        entry(-0.7, "info", "resurrected", 7, "D:\\work\\shop\\schema.sql"),
        entry(-0.2, "error", "retry", 20, "C:\\Users\\me\\Downloads\\IMG_20261102_0931.HEIC", "could not verify the Recycle Bin move"),
      ];
      const rank: Record<string, number> = { debug: 0, info: 1, warn: 2, error: 3 };
      const lines = all.filter((l) => (!level || rank[l.level] >= rank[level]) && (!text || l.text.includes(text)));
      return wait({ lines, truncated: false, scannedLines: all.length });
    },
    RecoveryDiagnostics: () => wait({ graves: [], explorerConflicts: [] }),
    ForcePurgeInternalHardlink: (id) => wait({ results: [{ ref: `#${id}`, action: "purged" }] }),
    ResurrectStuckBurial: (id) => wait({ results: [{ ref: `#${id}`, action: "resurrected" }] }),
    DismissMissingGrave: (target) => wait({ results: [{ ref: target, action: "lost" }] }),
    DismissExplorerConflict: (dir) => wait({ directory: dir, cancelledIds: [], cancelledPaths: [], removedTarget: true }),
    HealthSummary: () => wait({
      healthy: true,
      daemonRunning: true,
      autostartEnabled: settings.autostart,
      traySupported: true,
      trayRunning: true,
      vaultPath: "C:\\Users\\me\\AppData\\Local\\obituary\\graveyard",
      issues: [],
      checkedAt: new Date().toISOString(),
    }),
    RepairHealthAction: (actionId) => wait({
      actionId,
      repaired: true,
      changed: false,
      health: {
        healthy: true,
        daemonRunning: true,
        autostartEnabled: settings.autostart,
        traySupported: true,
        trayRunning: true,
        vaultPath: "C:\\Users\\me\\AppData\\Local\\obituary\\graveyard",
        issues: [],
        checkedAt: new Date().toISOString(),
      },
    }),
    InitialPage: () => wait(""),
    UpdateNotifications: (next) => { settings.notifications = { ...next }; return wait({ ...next }); },
    ScanSpaceRadar: ({ includeTemp }) => {
      const base: SpaceRadarItem[] = selected === "empty" ? [] : [
        { path: `${DL}\\OBS-Studio-30.2.3-Windows-Installer.exe`, name: "OBS-Studio-30.2.3-Windows-Installer.exe", category: "installers", size: 138 * MiB, modTime: at(-24 * 19), ageDays: 19, isDir: false, source: "downloads" },
        { path: `${DL}\\raw-footage-backup-2026-10.zip`, name: "raw-footage-backup-2026-10.zip", category: "archives", size: 642 * MiB, modTime: at(-24 * 2), ageDays: 2, isDir: false, source: "downloads", reason: "extracted_archive" },
        { path: `${DL}\\demo-capture-4k.mkv`, name: "demo-capture-4k.mkv", category: "large", size: Math.round(1.35 * GiB), modTime: at(-24 * 22), ageDays: 22, isDir: false, source: "downloads" },
        { path: "C:\\Users\\me\\Documents\\WeChat Files\\demo\\FileStorage\\File\\2026-10\\product-demo.mp4", name: "product-demo.mp4", category: "app", size: 286 * MiB, modTime: at(-24 * 38), ageDays: 38, isDir: false, source: "app:wechat", appKey: "wechat" },
        { path: "C:\\Users\\me\\Pictures\\Screenshots\\Screenshot 2026-10-12 191022.png", name: "Screenshot 2026-10-12 191022.png", category: "screenshots", size: 4.8 * MiB, modTime: at(-24 * 46), ageDays: 46, isDir: false, source: "screenshots" },
      ];
      if (includeTemp && selected !== "empty") {
        base.push(
          { path: "C:\\Users\\me\\AppData\\Local\\Temp\\7zS8912.tmp", name: "7zS8912.tmp", category: "temp", size: 216 * MiB, modTime: at(-24 * 14), ageDays: 14, isDir: true, source: "temp" },
          { path: "C:\\Users\\me\\AppData\\Local\\Temp\\installer-unpack-old.tmp", name: "installer-unpack-old.tmp", category: "temp", size: 42 * MiB, modTime: at(-24 * 11), ageDays: 11, isDir: false, source: "temp" },
        );
      }
      const tracked = new Set(s.items.map((it) => it.path.toLowerCase()));
      const buried = new Set(s.burials.map((b) => b.path.toLowerCase()));
      const items = base
        .filter((it) => !tracked.has(it.path.toLowerCase()) && !buried.has(it.path.toLowerCase()))
        .sort((a, b) => b.size - a.size);
      const categories: Record<SpaceRadarCategory, SpaceRadarCategorySummary> = {
        installers: { count: 0, bytes: 0 },
        archives: { count: 0, bytes: 0 },
        large: { count: 0, bytes: 0 },
        screenshots: { count: 0, bytes: 0 },
        app: { count: 0, bytes: 0 },
        temp: { count: 0, bytes: 0 },
      };
      let totalBytes = 0;
      for (const it of items) {
        totalBytes += it.size;
        categories[it.category].count += 1;
        categories[it.category].bytes += it.size;
      }
      return wait({
        items,
        totalBytes,
        totalCount: items.length,
        scannedEntries: includeTemp ? 412 : 168,
        durationMs: includeTemp ? 38 : 19,
        truncated: false,
        includeTemp,
        categories,
        scannedRoots: includeTemp ? [DL, "C:\\Users\\me\\Desktop", "C:\\Users\\me\\Pictures\\Screenshots", "C:\\Users\\me\\AppData\\Local\\Temp"] : [DL, "C:\\Users\\me\\Desktop", "C:\\Users\\me\\Pictures\\Screenshots"],
      });
    },
    MonthlyReview: (year, month) => wait(wrapMockMonthly(buildMockMonthly(year, month))),
    LatestMonthlyReview: () => {
      const prev = buildMockMonthly(prevMonthDate.getFullYear(), prevMonthDate.getMonth() + 1);
      const rev = prev.isEmpty ? buildMockMonthly(curMonthDate.getFullYear(), curMonthDate.getMonth() + 1) : prev;
      return wait(wrapMockMonthly(rev));
    },
    DismissMonthlyBanner: (monthKey) => {
      monthlyDismissedMonth = monthKey || fmtMonth(prevMonthDate);
      const prev = buildMockMonthly(prevMonthDate.getFullYear(), prevMonthDate.getMonth() + 1);
      const rev = prev.isEmpty ? buildMockMonthly(curMonthDate.getFullYear(), curMonthDate.getMonth() + 1) : prev;
      return wait(wrapMockMonthly(rev));
    },
    SetMonthlyReminderEnabled: (enabled) => {
      monthlyReminderEnabled = enabled;
      const prev = buildMockMonthly(prevMonthDate.getFullYear(), prevMonthDate.getMonth() + 1);
      const rev = prev.isEmpty ? buildMockMonthly(curMonthDate.getFullYear(), curMonthDate.getMonth() + 1) : prev;
      return wait(wrapMockMonthly(rev));
    },
  };
}
