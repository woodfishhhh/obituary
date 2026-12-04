// Shared by the variants that bring their own pages: the data hooks with the
// confirmed actions, selection, time wording and the logo's four-point star.
// Each variant draws these however it likes; the behaviour stays identical.
import { useCallback, useMemo, useState, type ReactNode } from "react";
import { errorText, useApi } from "../api";
import { bytes, extendedTo, splitPath, when } from "../format";
import { useLoad, useRefresh } from "../hooks";
import { t } from "../i18n";
import type { Burial, BuryReply, Item, WatchPolicy } from "../types";
import { useBatch, useConfirm, useResurrectReport, useToast } from "../ui";
import { countRenamedResurrections, resolveEffectiveBuryMode, selectedGraveTotals, summarizeBuryReply, type EffectiveBuryMode } from "./calendar/selection";

// ── Time ────────────────────────────────────────────────────────────────

export const HOUR = 3600e3;
export const DAY = 86400e3;
const pad = (n: number) => String(n).padStart(2, "0");

// The leading unit of a span, for setting the number large and the unit small.
export function parts(ms: number): { n: string; unit: string } {
  const abs = Math.abs(ms);
  const n = abs < HOUR ? Math.max(1, Math.round(abs / 60e3)) : abs < DAY ? Math.round(abs / HOUR) : Math.round(abs / DAY);
  const unit = abs < HOUR ? t("unit.minute", n) : abs < DAY ? t("unit.hour", n) : t("unit.day", n);
  return { n: String(n), unit };
}
export const span = (ms: number) => { const p = parts(ms); return t("span", p.n, p.unit); };

export const md = (iso: string) => { const d = new Date(iso); return t("date.md", d.getMonth() + 1, d.getDate()); };
export const hm = (iso: string) => { const d = new Date(iso); return `${pad(d.getHours())}:${pad(d.getMinutes())}`; };
export const weekday = (d: Date) => t("date.weekday", d.getDay());

// Fraction of a life still left, 1 at the start and 0 at the end.
export function remaining(start: string, end: string) {
  const from = +new Date(start);
  const to = +new Date(end);
  const ms = to - Date.now();
  return { ms, left: Math.min(1, Math.max(0, ms / Math.max(1, to - from))) };
}

export const nameOf = (path: string) => splitPath(path).name;
export const folderOf = (path: string) => splitPath(path).folder;

const spanKeys = ["2h", "1d", "3d", "1w", "4w"] as const;
// [lifespan, label] pairs, labelled in the current language.
export const extendSpans = (): [string, string][] => spanKeys.map((k) => [k, t(`span.${k}`)]);
export const spanLabel = (v: string) => (spanKeys as readonly string[]).includes(v) ? t(`span.${v as (typeof spanKeys)[number]}`) : v;
const sources = ["cli", "rule", "mktemp", "proposal", "watch"] as const;
export const sourceLabel = (source?: string) => (sources as readonly string[]).includes(source ?? "cli") ? t(`source.${(source ?? "cli") as (typeof sources)[number]}`) : source!;

// ── Selection ───────────────────────────────────────────────────────────

export function useSelection(ids: number[]) {
  const [picked, setPicked] = useState<Set<number>>(new Set());
  // Only ids still on screen count; a refresh drops the rest silently.
  const chosen = useMemo(() => ids.filter((id) => picked.has(id)), [ids, picked]);
  const chosenSet = useMemo(() => new Set(chosen), [chosen]);
  const has = useCallback((id: number) => picked.has(id), [picked]);
  const toggle = useCallback((id: number) => setPicked((s) => { const n = new Set(s); if (n.has(id)) n.delete(id); else n.add(id); return n; }), []);
  const set = useCallback((next: number[]) => setPicked(new Set(next)), []);
  const update = useCallback((fn: (current: ReadonlySet<number>) => Set<number>) => setPicked((s) => fn(s)), []);
  const clear = useCallback(() => setPicked(new Set()), []);
  const all = ids.length > 0 && chosen.length === ids.length;
  return { chosen, chosenSet, has, toggle, set, update, clear, all, toggleAll: () => setPicked(all ? new Set() : new Set(ids)) };
}

const list = (paths: string[]) => <ul>{paths.map((p) => <li key={p}>{p}</li>)}</ul>;

// Each item with its current and new expiry, so nobody has to add dates up.
export const extendList = (items: Item[], lifespan: string) => (
  <ul>{items.map((it) => { const to = extendedTo(it.expiresAt, lifespan); return <li key={it.id}>{it.path}{to ? <b className="moves">{when(it.expiresAt)} → {when(to)}</b> : null}</li>; })}</ul>
);

// Each burial with its current and postponed cremation date.
export const extendGraveList = (graves: Burial[], lifespan: string) => (
  <ul>{graves.map((g) => { const to = extendedTo(g.purgeAt, lifespan); return <li key={g.id}>{g.path}{to ? <b className="moves">{when(g.purgeAt)} → {when(to)}</b> : null}</li>; })}</ul>
);

// ── Graves ──────────────────────────────────────────────────────────────

export function useGraves(filter: string) {
  const api = useApi();
  const { version, bump } = useRefresh();
  const confirm = useConfirm();
  const report = useBatch();
  const resurrected = useResurrectReport();
  const q = useLoad(() => api.Graveyard({ filter, limit: 200, after: "" }), [api, filter, version]);
  const rows = q.data?.rows ?? [];
  const graves = useMemo(() => rows.filter((r) => r.status === "buried" && r.burial).map((r) => r.burial!), [rows]);
  const pending = rows.filter((r) => r.status !== "buried");
  const sel = useSelection(useMemo(() => graves.map((g) => g.id), [graves]));
  const totalBytes = graves.reduce((n, g) => n + g.size, 0);
  const graveBytes = q.data?.graveBytes ?? totalBytes;
  const graveMaxBytes = q.data?.graveMaxBytes ?? 0;

  async function run(method: "Resurrect" | "Purge", ids: number[], before?: () => Promise<void>, opts?: { showTotalSize?: boolean }) {
    if (!ids.length) return false;
    const purging = method === "Purge";
    const picked = graves.filter((g) => ids.includes(g.id));
    const paths = picked.map((g) => g.path);
    const totals = selectedGraveTotals(graves, ids);
    const purgeDesc = opts?.showTotalSize
      ? (totals.allContainers
        ? t("ask.purgeDangerContainers", totals.count)
        : totals.containerCount > 0
          ? t("ask.purgeDangerMixed", totals.count - totals.containerCount, bytes(totals.totalBytes), totals.containerCount)
          : t("ask.purgeDangerBody", totals.count, bytes(totals.totalBytes)))
      : t("ask.purgeBody");
    const ok = await confirm({
      title: purging ? (opts?.showTotalSize ? t("ask.purgeDanger", ids.length) : t("ask.purge", ids.length)) : t("ask.resurrect", ids.length),
      body: <><p className={purging && opts?.showTotalSize ? "cal-danger-copy" : undefined}>{purging ? purgeDesc : t("ask.resurrectBody")}</p>{list(paths)}</>,
      ok: purging ? (opts?.showTotalSize ? t("purgeNow") : t("purge")) : t("resurrect"),
      danger: purging,
    });
    if (!ok) return false;
    const reply = await api[method](ids.map((id) => `#${id}`));
    await before?.();
    if (purging) report(reply, opts?.showTotalSize ? t("purgeNow") : t("purge"));
    else resurrected(reply);
    sel.clear();
    bump();
    return true;
  }

  async function extend(lifespan: string, ids: number[] = sel.chosen, label = spanLabel(lifespan)) {
    if (!ids.length || !api.ExtendGraves) return false;
    const picked = graves.filter((g) => ids.includes(g.id));
    const ok = await confirm({
      title: t("ask.extendGraves", ids.length, label),
      body: <><p>{t("ask.extendGravesBody")}</p>{extendGraveList(picked, lifespan)}</>,
      ok: t("extend"),
    });
    if (!ok) return false;
    report(await api.ExtendGraves(ids.map((id) => `#${id}`), lifespan), t("extend"));
    sel.clear();
    bump();
    return true;
  }

  return {
    ...q, rows, graves, pending, sel, bytes: totalBytes, graveBytes, graveMaxBytes,
    canExtend: !!api.ExtendGraves,
    resurrect: (ids: number[] = sel.chosen, before?: () => Promise<void>) => run("Resurrect", ids, before),
    purge: (ids: number[] = sel.chosen, before?: () => Promise<void>, opts?: { showTotalSize?: boolean }) => run("Purge", ids, before, opts),
    extend,
  };
}

// ── Tracked items ───────────────────────────────────────────────────────

export function useItems(range: "" | "24h" | "7d" = "") {
  const api = useApi();
  const { version, bump } = useRefresh();
  const confirm = useConfirm();
  const report = useBatch();
  const resurrected = useResurrectReport();
  const toast = useToast();
  const q = useLoad(() => api.Upcoming(range), [api, range, version]);
  const items = useMemo(() => q.data?.items ?? [], [q.data]);
  const sel = useSelection(useMemo(() => items.map((it) => it.id), [items]));

  async function extend(lifespan: string, ids: number[] = sel.chosen, label = spanLabel(lifespan), body?: ReactNode) {
    if (!ids.length) return false;
    const ok = await confirm({
      title: t("ask.extend", ids.length, label),
      body: <>{body ?? <p>{t("ask.extendBody")}</p>}{extendList(items.filter((it) => ids.includes(it.id)), lifespan)}</>,
      ok: t("extend"),
    });
    if (!ok) return false;
    report(await api.Extend(ids.map((id) => `#${id}`), lifespan), t("extend"));
    sel.clear();
    bump();
    return true;
  }

  async function cancel(ids: number[] = sel.chosen) {
    if (!ids.length) return false;
    const paths = items.filter((it) => ids.includes(it.id)).map((it) => it.path);
    const ok = await confirm({
      title: t("ask.cancel", ids.length),
      body: <><p>{t("ask.cancelBody")}</p>{list(paths)}</>,
      ok: t("stopTracking"),
      danger: true,
    });
    if (!ok) return false;
    report(await api.Cancel(ids.map((id) => `#${id}`)), t("stopTracking"));
    sel.clear();
    bump();
    return true;
  }

  async function bury(ids: number[] = sel.chosen, opts?: { askConfirm?: boolean; mode?: EffectiveBuryMode; undoDurationMs?: number }) {
    if (!ids.length || !api.Bury) return false;
    const picked = items.filter((it) => ids.includes(it.id));
    const effectiveMode = resolveEffectiveBuryMode(opts?.mode, q.data?.mode);
    const plainCount = picked.filter((it) => !it.isDir && !it.kind).length;
    if (effectiveMode === "unknown" && plainCount > 0) return false;
    const recycleCount = effectiveMode === "recycle" ? plainCount : 0;
    const graveCount = picked.length - recycleCount;
    if (opts?.askConfirm || recycleCount > 0) {
      const paths = picked.map((it) => it.path);
      const title = recycleCount > 0
        ? (graveCount > 0 ? t("ask.buryNowMixed", ids.length) : t("ask.buryNowRecycle", ids.length))
        : t("ask.buryNow", ids.length);
      const bodyText = recycleCount > 0
        ? (graveCount > 0 ? t("ask.buryNowMixedBody", recycleCount, graveCount) : t("ask.buryNowRecycleBody"))
        : t("ask.buryNowBody");
      const ok = await confirm({
        title,
        body: <><p>{bodyText}</p>{list(paths)}</>,
        ok: t("buryNow"),
      });
      if (!ok) return false;
    }
    const originalPaths = new Map(picked.map((it) => [it.id, it.path]));
    let reply: BuryReply;
    try {
      reply = await api.Bury(ids.map((id) => `#${id}`));
    } catch (err) {
      toast(errorText(err), "error");
      return false;
    }
    const { buriedIds, recycledCount, warningCount, failedCount, hasWarnings, hasErrors } = summarizeBuryReply(reply);
    sel.clear();
    bump();
    if (buriedIds.length > 0) {
      const undo = async () => {
        try {
          const undoReply = await api.Resurrect(buriedIds.map((id) => `#${id}`));
          const undoResults = undoReply.results ?? [];
          const undoFailed = undoResults.filter((r) => r.error);
          if (undoReply.error || undoFailed.length) {
            report(undoReply, t("undo"));
          } else if (undoResults.length === 1) {
            resurrected(undoReply);
          } else {
            const renamed = countRenamedResurrections(undoResults, originalPaths);
            toast(t("cal.undoneBury", undoResults.length, renamed));
          }
          bump();
        } catch (err) {
          toast(errorText(err), "error");
        }
      };
      let text: string;
      if (recycledCount > 0) {
        if (failedCount > 0) {
          const base = t("cal.buriedAndRecycledPartial", buriedIds.length, recycledCount, failedCount);
          text = hasWarnings ? t("cal.withWarning", base, t("cal.cleanupWarning", warningCount)) : base;
        } else if (hasWarnings) {
          text = t("cal.buriedAndRecycledWarning", buriedIds.length, recycledCount, warningCount);
        } else {
          text = t("cal.buriedAndRecycledToast", buriedIds.length, recycledCount);
        }
      } else if (failedCount > 0) {
        const base = t("cal.buriedPartial", buriedIds.length, failedCount);
        text = hasWarnings ? t("cal.withWarning", base, t("cal.cleanupWarning", warningCount)) : base;
      } else if (hasWarnings) {
        text = t("cal.buriedWarning", buriedIds.length, warningCount);
      } else {
        text = t("cal.buriedToast", buriedIds.length);
      }
      toast(text, hasErrors ? "error" : "", { label: t("undo"), run: undo, durationMs: opts?.undoDurationMs ?? 5000, dismissOnRun: true });
    } else if (recycledCount > 0) {
      let text: string;
      if (failedCount > 0) {
        const base = t("cal.recycledPartial", recycledCount, failedCount);
        text = hasWarnings ? t("cal.withWarning", base, t("cal.cleanupWarning", warningCount)) : base;
      } else if (hasWarnings) {
        text = t("cal.recycledWarning", recycledCount, warningCount);
      } else {
        text = t("cal.recycledToast", recycledCount);
      }
      toast(text, hasErrors ? "error" : "");
    } else {
      report(reply, t("buryNow"));
    }
    return true;
  }

  return { ...q, items, mode: q.data?.mode, sel, canBury: !!api.Bury, extend, cancel, bury };
}

export type { Burial, Item };

// ── Marks ───────────────────────────────────────────────────────────────

// The logo's four-point star: taller than wide, concave sides.
export const STAR = "M12 0.5C12.7 7.8 14.2 10.6 20 12C14.2 13.4 12.7 16.2 12 23.5C11.3 16.2 9.8 13.4 4 12C9.8 10.6 11.3 7.8 12 0.5Z";
export function Star({ size = 16, className }: { size?: number; className?: string }) {
  return <svg className={className} width={size} height={size} viewBox="0 0 24 24" aria-hidden><path d={STAR} fill="currentColor" /></svg>;
}

// Reduced motion skips the pauses that only exist to let an animation play.
export const calm = () => typeof window !== "undefined" && window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
export const pause = (ms: number) => new Promise<void>((r) => setTimeout(() => r(undefined), calm() ? 0 : ms));

// ── Upcoming search & source filter ────────────────────────────────────

export interface SourceOption {
  value: string;
  label: string;
  title?: string;
}

const normPath = (p: string) => p.replace(/[\\/]+$/, "").toLowerCase();

export function buildUpcomingSourceOptions(items: Item[], policies: WatchPolicy[]): SourceOption[] {
  const opts: SourceOption[] = [
    { value: "all", label: t("up.sourceAll") },
    { value: "manual", label: t("up.sourceManual") },
  ];
  const hasAuto = items.some((it) => it.source === "rule" || it.source === "proposal" || it.source === "mktemp");
  if (hasAuto) opts.push({ value: "auto", label: t("up.sourceAuto") });

  const seenWatch = new Set<string>();
  for (const p of policies) {
    const key = `watch:${p.id}`;
    seenWatch.add(key);
    opts.push({ value: key, label: t("up.sourceWatchPrefix", nameOf(p.path) || p.path), title: p.path });
  }
  for (const it of items) {
    if (it.source !== "watch") continue;
    if (it.watchId && seenWatch.has(`watch:${it.watchId}`)) continue;
    const folder = it.project || folderOf(it.path);
    const key = it.watchId ? `watch:${it.watchId}` : `watch-dir:${normPath(folder)}`;
    if (seenWatch.has(key)) continue;
    seenWatch.add(key);
    opts.push({ value: key, label: t("up.sourceWatchPrefix", nameOf(folder) || folder || t("source.watch")), title: folder });
  }
  return opts;
}

export function filterUpcomingItems(items: Item[], query: string, source: string, policies: WatchPolicy[]): Item[] {
  const q = query.trim().toLowerCase();
  const policyById = new Map(policies.map((p) => [p.id, normPath(p.path)]));
  return items.filter((it) => {
    if (q) {
      const hay = `${it.path}\n${it.note ?? ""}`.toLowerCase();
      if (!hay.includes(q)) return false;
    }
    if (!source || source === "all") return true;
    if (source === "manual") return !it.source || it.source === "cli";
    if (source === "auto") return it.source === "rule" || it.source === "proposal" || it.source === "mktemp";
    if (source.startsWith("watch:")) {
      const id = Number(source.slice(6));
      if (it.watchId === id) return true;
      const watchDir = policyById.get(id);
      if (watchDir && it.source === "watch") {
        const itemDir = normPath(it.project || folderOf(it.path));
        return itemDir === watchDir || itemDir.startsWith(`${watchDir}\\`) || itemDir.startsWith(`${watchDir}/`);
      }
      return false;
    }
    if (source.startsWith("watch-dir:")) {
      const dir = source.slice(10);
      return it.source === "watch" && normPath(it.project || folderOf(it.path)) === dir;
    }
    return true;
  });
}

export function useUpcomingFilters(items: Item[]) {
  const api = useApi();
  const { version } = useRefresh();
  const [query, setQuery] = useState("");
  const [source, setSource] = useState("all");
  const w = useLoad(() => api.Watches().catch(() => ({ policies: [] as WatchPolicy[] })), [api, version]);
  const policies = useMemo(() => w.data?.policies ?? [], [w.data]);
  const options = useMemo(() => buildUpcomingSourceOptions(items, policies), [items, policies]);
  const effectiveSource = options.some((o) => o.value === source) ? source : "all";
  const filtered = useMemo(() => filterUpcomingItems(items, query, effectiveSource, policies), [items, query, effectiveSource, policies]);
  const hasActiveFilters = query.trim().length > 0 || effectiveSource !== "all";
  const clearFilters = useCallback(() => { setQuery(""); setSource("all"); }, []);
  return { query, setQuery, source: effectiveSource, setSource, options, filtered, hasActiveFilters, clearFilters };
}

// ── Graveyard sort & recent 24h view ───────────────────────────────────

export type GraveSort = "purge" | "recent";

export const isRecentBurial = (buriedAt: string, now = Date.now()) => {
  const elapsed = now - +new Date(buriedAt);
  return elapsed >= -60e3 && elapsed <= DAY;
};

export function sortGraves(graves: Burial[], sort: GraveSort): Burial[] {
  return [...graves].sort((a, b) => {
    if (sort === "recent") {
      const diff = +new Date(b.buriedAt) - +new Date(a.buriedAt);
      return diff !== 0 ? diff : b.id - a.id;
    }
    const diff = +new Date(a.purgeAt) - +new Date(b.purgeAt);
    return diff !== 0 ? diff : a.id - b.id;
  });
}

export const countRecentGraves = (graves: Burial[], now = Date.now()) =>
  graves.reduce((n, b) => n + (isRecentBurial(b.buriedAt, now) ? 1 : 0), 0);
