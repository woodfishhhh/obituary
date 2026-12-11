// Shared by the variants that bring their own pages: the data hooks with the
// confirmed actions, selection, time wording and the logo's four-point star.
// Each variant draws these however it likes; the behaviour stays identical.
import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { errorText, useApi } from "../api";
import { compareFiniteTimes, isRecentBurial, parseFiniteTime, pruneSelection, scopeTargetIds, sortGraves, type GraveSort } from "../daily_ux";
import { bytes, extendedTo, splitPath, when } from "../format";
import { useLoad, useRefresh } from "../hooks";
import { t } from "../i18n";
import type { Burial, BuryReply, GraveyardPage, GraveRow, Item, WatchPolicy } from "../types";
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
  // Drop hidden or removed IDs from state so clearing a filter never resurrects
  // stale selections and bulk actions can only touch currently visible items.
  useEffect(() => {
    setPicked((cur) => {
      if (cur.size === 0) return cur;
      const pruned = pruneSelection(cur, ids);
      return pruned.size === cur.size ? cur : pruned;
    });
  }, [ids]);
  const chosen = useMemo(() => ids.filter((id) => picked.has(id)), [ids, picked]);
  const chosenSet = useMemo(() => new Set(chosen), [chosen]);
  const has = useCallback((id: number) => chosenSet.has(id), [chosenSet]);
  const toggle = useCallback((id: number) => setPicked((s) => { const n = new Set(s); if (n.has(id)) n.delete(id); else n.add(id); return n; }), []);
  const set = useCallback((next: number[]) => setPicked(pruneSelection(new Set(next), ids)), [ids]);
  const update = useCallback((fn: (current: ReadonlySet<number>) => Set<number>) => setPicked((s) => pruneSelection(fn(pruneSelection(s, ids)), ids)), [ids]);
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

const rowKey = (r: GraveRow) => `${r.status}:${r.id}:${r.pending?.manifest ?? ""}`;

export function useGraves(filter: string, clientQuery = "", sort: GraveSort = "recent") {
  const api = useApi();
  const { version, bump } = useRefresh();
  const confirm = useConfirm();
  const report = useBatch();
  const resurrected = useResurrectReport();
  const [state, setState] = useState<{ data?: GraveyardPage; error?: string; loading: boolean; loadingMore: boolean }>({ loading: true, loadingMore: false });
  const reqIdRef = useRef(0);
  const loadingMoreRef = useRef(false);

  useEffect(() => {
    const reqId = ++reqIdRef.current;
    loadingMoreRef.current = false;
    setState((s) => ({ ...s, loading: true, loadingMore: false }));
    api.Graveyard({ filter, limit: 200, after: "", sort }).then(
      (data) => { if (reqId === reqIdRef.current) setState({ data, loading: false, loadingMore: false }); },
      (error) => { if (reqId === reqIdRef.current) setState({ error: errorText(error), loading: false, loadingMore: false }); },
    );
  }, [api, filter, sort, version]);

  const loadMore = useCallback(async () => {
    const page = state.data;
    if (!page?.hasMore || !page.nextAfter || loadingMoreRef.current) return;
    const reqId = ++reqIdRef.current;
    loadingMoreRef.current = true;
    setState((s) => ({ ...s, loadingMore: true }));
    try {
      const next = await api.Graveyard({ filter, limit: 200, after: page.nextAfter, sort });
      if (reqId !== reqIdRef.current) return;
      setState((s) => {
        const current = s.data;
        if (!current) return s;
        const seen = new Set(current.rows.map(rowKey));
        const rows = [...current.rows, ...next.rows.filter((r) => !seen.has(rowKey(r)))];
        return { data: { ...next, rows }, error: undefined, loading: false, loadingMore: false };
      });
    } catch (error) {
      if (reqId === reqIdRef.current) setState((s) => ({ ...s, error: errorText(error), loadingMore: false }));
    } finally {
      if (reqId === reqIdRef.current) loadingMoreRef.current = false;
    }
  }, [api, filter, sort, state.data]);

  const { data, error, loading, loadingMore } = state;
  const rows = data?.rows ?? [];
  const graves = useMemo(() => rows.filter((r) => r.status === "buried" && r.burial).map((r) => r.burial!), [rows]);
  const visibleGraves = useMemo(() => {
    const cq = clientQuery.trim().toLowerCase();
    return cq ? graves.filter((b) => b.path.toLowerCase().includes(cq)) : graves;
  }, [graves, clientQuery]);
  const visibleIds = useMemo(() => visibleGraves.map((g) => g.id), [visibleGraves]);
  const pending = rows.filter((r) => r.status !== "buried");
  const sel = useSelection(visibleIds);
  const totalBytes = graves.reduce((n, g) => n + g.size, 0);
  const graveBytes = data?.graveBytes ?? totalBytes;
  const graveMaxBytes = data?.graveMaxBytes ?? 0;

  async function run(method: "Resurrect" | "Purge", ids: number[], before?: () => Promise<void>, opts?: { showTotalSize?: boolean }) {
    const targetIds = scopeTargetIds(ids, visibleIds);
    if (!targetIds.length) return false;
    const purging = method === "Purge";
    const picked = visibleGraves.filter((g) => targetIds.includes(g.id));
    const paths = picked.map((g) => g.path);
    const totals = selectedGraveTotals(visibleGraves, targetIds);
    const purgeDesc = opts?.showTotalSize
      ? (totals.allContainers
        ? t("ask.purgeDangerContainers", totals.count)
        : totals.containerCount > 0
          ? t("ask.purgeDangerMixed", totals.count - totals.containerCount, bytes(totals.totalBytes), totals.containerCount)
          : t("ask.purgeDangerBody", totals.count, bytes(totals.totalBytes)))
      : t("ask.purgeBody");
    const ok = await confirm({
      title: purging ? (opts?.showTotalSize ? t("ask.purgeDanger", targetIds.length) : t("ask.purge", targetIds.length)) : t("ask.resurrect", targetIds.length),
      body: <><p className={purging && opts?.showTotalSize ? "cal-danger-copy" : undefined}>{purging ? purgeDesc : t("ask.resurrectBody")}</p>{list(paths)}</>,
      ok: purging ? (opts?.showTotalSize ? t("purgeNow") : t("purge")) : t("resurrect"),
      danger: purging,
    });
    if (!ok) return false;
    const reply = await api[method](targetIds.map((id) => `#${id}`));
    await before?.();
    if (purging) report(reply, opts?.showTotalSize ? t("purgeNow") : t("purge"));
    else resurrected(reply);
    sel.clear();
    bump();
    return true;
  }

  async function extend(lifespan: string, ids: number[] = sel.chosen, label = spanLabel(lifespan)) {
    const targetIds = scopeTargetIds(ids, visibleIds);
    if (!targetIds.length || !api.ExtendGraves) return false;
    const picked = visibleGraves.filter((g) => targetIds.includes(g.id));
    const ok = await confirm({
      title: t("ask.extendGraves", targetIds.length, label),
      body: <><p>{t("ask.extendGravesBody")}</p>{extendGraveList(picked, lifespan)}</>,
      ok: t("extend"),
    });
    if (!ok) return false;
    report(await api.ExtendGraves(targetIds.map((id) => `#${id}`), lifespan), t("extend"));
    sel.clear();
    bump();
    return true;
  }

  return {
    data, error, loading, rows, graves, visibleGraves, pending, sel, bytes: totalBytes,
    graveBytes, graveMaxBytes, total: data?.total ?? rows.length, hasMore: data?.hasMore ?? false,
    loadingMore, loadMore,
    canExtend: !!api.ExtendGraves,
    resurrect: (ids: number[] = sel.chosen, before?: () => Promise<void>) => run("Resurrect", ids, before),
    purge: (ids: number[] = sel.chosen, before?: () => Promise<void>, opts?: { showTotalSize?: boolean }) => run("Purge", ids, before, opts),
    extend,
  };
}

// ── Tracked items ───────────────────────────────────────────────────────

export function useItems(range: "" | "24h" | "7d" = "", externalQuery = "") {
  const api = useApi();
  const { version, bump } = useRefresh();
  const confirm = useConfirm();
  const report = useBatch();
  const resurrected = useResurrectReport();
  const toast = useToast();
  const q = useLoad(() => api.Upcoming(range), [api, range, version]);
  const items = useMemo(() => q.data?.items ?? [], [q.data]);
  const filters = useUpcomingFilters(items, externalQuery);
  const visibleItems = filters.filtered;
  const visibleIds = useMemo(() => visibleItems.map((it) => it.id), [visibleItems]);
  const sel = useSelection(visibleIds);

  async function extend(lifespan: string, ids: number[] = sel.chosen, label = spanLabel(lifespan), body?: ReactNode) {
    const targetIds = scopeTargetIds(ids, visibleIds);
    if (!targetIds.length) return false;
    const ok = await confirm({
      title: t("ask.extend", targetIds.length, label),
      body: <>{body ?? <p>{t("ask.extendBody")}</p>}{extendList(visibleItems.filter((it) => targetIds.includes(it.id)), lifespan)}</>,
      ok: t("extend"),
    });
    if (!ok) return false;
    report(await api.Extend(targetIds.map((id) => `#${id}`), lifespan), t("extend"));
    sel.clear();
    bump();
    return true;
  }

  async function cancel(ids: number[] = sel.chosen) {
    const targetIds = scopeTargetIds(ids, visibleIds);
    if (!targetIds.length) return false;
    const paths = visibleItems.filter((it) => targetIds.includes(it.id)).map((it) => it.path);
    const ok = await confirm({
      title: t("ask.cancel", targetIds.length),
      body: <><p>{t("ask.cancelBody")}</p>{list(paths)}</>,
      ok: t("stopTracking"),
      danger: true,
    });
    if (!ok) return false;
    report(await api.Cancel(targetIds.map((id) => `#${id}`)), t("stopTracking"));
    sel.clear();
    bump();
    return true;
  }

  async function bury(ids: number[] = sel.chosen, opts?: { askConfirm?: boolean; mode?: EffectiveBuryMode; undoDurationMs?: number }) {
    const targetIds = scopeTargetIds(ids, visibleIds);
    if (!targetIds.length || !api.Bury) return false;
    const picked = visibleItems.filter((it) => targetIds.includes(it.id));
    const effectiveMode = resolveEffectiveBuryMode(opts?.mode, q.data?.mode);
    const plainCount = picked.filter((it) => !it.isDir && !it.kind).length;
    if (effectiveMode === "unknown" && plainCount > 0) return false;
    const recycleCount = effectiveMode === "recycle" ? plainCount : 0;
    const graveCount = picked.length - recycleCount;
    if (opts?.askConfirm || recycleCount > 0) {
      const paths = picked.map((it) => it.path);
      const title = recycleCount > 0
        ? (graveCount > 0 ? t("ask.buryNowMixed", targetIds.length) : t("ask.buryNowRecycle", targetIds.length))
        : t("ask.buryNow", targetIds.length);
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
      reply = await api.Bury(targetIds.map((id) => `#${id}`));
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

  return { ...q, items, visibleItems, filters, mode: q.data?.mode, sel, canBury: !!api.Bury, extend, cancel, bury };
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

export function useUpcomingFilters(items: Item[], externalQuery = "") {
  const api = useApi();
  const { version } = useRefresh();
  const [query, setQuery] = useState("");
  const [source, setSource] = useState("all");
  const w = useLoad(() => api.Watches().catch(() => ({ policies: [] as WatchPolicy[] })), [api, version]);
  const policies = useMemo(() => w.data?.policies ?? [], [w.data]);
  const options = useMemo(() => buildUpcomingSourceOptions(items, policies), [items, policies]);
  const effectiveSource = options.some((o) => o.value === source) ? source : "all";
  const effectiveQuery = externalQuery || query;
  const filtered = useMemo(() => filterUpcomingItems(items, effectiveQuery, effectiveSource, policies), [items, effectiveQuery, effectiveSource, policies]);
  const hasActiveFilters = effectiveQuery.trim().length > 0 || effectiveSource !== "all";
  const clearFilters = useCallback(() => { setQuery(""); setSource("all"); }, []);
  return { policies, query, setQuery, source: effectiveSource, setSource, options, filtered, hasActiveFilters, clearFilters };
}

// ── Graveyard sort & recent 24h view ───────────────────────────────────

export { compareFiniteTimes, isRecentBurial, parseFiniteTime, sortGraves, type GraveSort };

export const countRecentGraves = (graves: Burial[], now = Date.now()) =>
  graves.reduce((n, b) => n + (isRecentBurial(b.buriedAt, now) ? 1 : 0), 0);
