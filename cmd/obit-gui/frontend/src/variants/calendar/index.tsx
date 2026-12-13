// I 日历: a calendar of fates. Each column is a day; every file sits on the
// day something happens to it: tracked files on the day they are buried,
// graves on the day they are cremated. A band across the day heads runs
// cobalt to gold, time passing left to right. Click any non-empty day header
// to toggle selecting that entire day; drag a tracked file to a later day to
// extend it to that day.
import { Archive, CalendarDays, Check, EyeOff, FilePlus2, Flame, Minus, RefreshCw, Search, TimerReset, X } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState, type DragEvent, type KeyboardEvent as ReactKeyboardEvent, type PointerEvent as ReactPointerEvent, type ReactNode } from "react";
import ColorModeToggle from "../../components/ColorModeToggle";
import { EmptyIngestActions, useIngest } from "../../components/DropIngestModal";
import SpaceAchievementBar from "../../components/SpaceAchievementBar";
import { SpaceRadarQuickButton } from "../../components/SpaceRadarContext";
import { INTERNAL_CARD_DRAG_MIME } from "../../daily_ux";
import { bytes, graveSize, noteText } from "../../format";
import Decisions from "../../pages/Decisions";
import Logs from "../../pages/Logs";
import Settings from "../../pages/Settings";
import { t, useTrackingHint } from "../../i18n";
import Notices from "../../notices";
import { pageTitle, type ShellProps } from "../../shell";
import { GraveQuotaBar } from "../../ui";
import { countRecentGraves, DAY, extendSpans, folderOf, hm, isRecentBurial, md, nameOf, remaining, sortGraves, sourceLabel, span, Star, useGraves, useItems, weekday, type Burial, type GraveSort } from "../shared";
import { buildGridTemplate, clampColumnWidth, columnSlotKey, columnTemplate, loadColumnWidths, MAX_COLUMN, MIN_COLUMN, saveColumnWidths, splitDisplayName, type BoardView, type ColumnWidths } from "./columns";
import { bucketEntriesByDay, buildColumnLayout, COLUMN_INITIAL_VISIBLE, COLUMN_VISIBLE_STEP, POLICY_GROUP_INITIAL_VISIBLE, POLICY_GROUP_STEP, sliceVisible } from "./buckets";
import { columnSelectionState, evaluateBuryPolicy, resolveEffectiveBuryMode, toggleColumnSelection, UNDO_TOAST_MS } from "./selection";
import "./calendar.css";

const startOfDay = (t: number) => { const d = new Date(t); d.setHours(0, 0, 0, 0); return +d; };
const dayIndex = (iso: string) => Math.max(0, Math.round((startOfDay(+new Date(iso)) - startOfDay(Date.now())) / DAY));
const DAYS = 8;

export default function CalendarShell({ page, nav, setPage, summary: s, refresh }: ShellProps) {
  const today = new Date();
  return (
    <div className="cal">
      <header className="cal-top">
        <div className="cal-brand"><img src="icon.png" alt="" />{t("brand")}</div>
        <nav className="cal-tabs" aria-label={t("pagesLabel")}>
          {nav.map((id) => (
            <button key={id} type="button" aria-current={page === id ? "page" : undefined} onClick={() => setPage(id)}>
              {pageTitle(id)}{id === "decisions" && s?.decisionCount ? <span className="cal-count">{s.decisionCount}</span> : null}
            </button>
          ))}
        </nav>
        <span className="cal-grow" />
        <Notices page={page} setPage={setPage} summary={s} refresh={refresh} />
        <div className="cal-today"><CalendarDays size={15} aria-hidden /><span>{t("date.md", today.getMonth() + 1, today.getDate())}</span><span>{weekday(today)}</span></div>
        <div className="cal-tools">
          <ColorModeToggle />
          <button type="button" className="cal-icon" aria-label={t("refresh")} title={t("refresh")} onClick={refresh}><RefreshCw size={15} aria-hidden /></button>
        </div>
      </header>
      <main className="cal-main" key={page}>
        {page === "graveyard" ? <Graves /> : page === "upcoming" ? <Upcoming summaryMode={s?.mode} /> : (
          <div className="cal-shared">{page === "decisions" ? <Decisions /> : page === "settings" ? <Settings /> : <Logs />}</div>
        )}
      </main>
    </div>
  );
}

// ── The board ──────────────────────────────────────────────────────────

interface Entry { id: number; at: string; path: string; name: string; meta: string; soon: boolean; note?: string; watchId?: number; groupLabel?: string; recursive?: boolean }

interface ResizeSession {
  colIndex: number;
  slotKey: string;
  pointerId: number;
  startX: number;
  startWidth: number;
  startWidths: ColumnWidths;
  lockedBase: number;
  lastX: number;
  shift: boolean;
  moved: boolean;
}

function Board({ boardKey, entries, chosenSet, has, toggle, toggleColumn, onMove, empty, capsule }: {
  boardKey: BoardView;
  entries: Entry[];
  chosenSet: ReadonlySet<number>;
  has: (id: number) => boolean;
  toggle: (id: number) => void;
  toggleColumn: (colIds: number[]) => void;
  empty: ReactNode;
  capsule?: ReactNode;
  onMove?: (id: number, from: number, to: number) => void;
}) {
  const [over, setOver] = useState<number | null>(null);
  const [drag, setDrag] = useState<{ id: number; from: number } | null>(null);
  const [expandedGroups, setExpandedGroups] = useState<Record<string, number>>({});
  const [colVisibleLimit, setColVisibleLimit] = useState<Record<number, number>>({});
  const [widths, setWidths] = useState<ColumnWidths>(() => loadColumnWidths(boardKey));
  const [boardWidth, setBoardWidth] = useState(0);
  const [resizingCol, setResizingCol] = useState<number | null>(null);
  const colsRef = useRef<HTMLDivElement | null>(null);
  const colRefs = useRef<(HTMLElement | null)[]>([]);
  const sessionRef = useRef<ResizeSession | null>(null);
  const rafRef = useRef(0);
  const cleanupRef = useRef<(() => void) | null>(null);
  const { dayBuckets, layouts } = useMemo(() => {
    const dayBuckets = bucketEntriesByDay(entries, DAYS, dayIndex);
    return { dayBuckets, layouts: dayBuckets.map((bucket) => buildColumnLayout(bucket)) };
  }, [entries]);
  const later = dayBuckets[DAYS];
  const cols = DAYS + (later.length ? 1 : 0);
  const now = Date.now();

  const renderChip = (e: Entry, colIndex: number) => (
    <button key={e.id} type="button" className="cal-chip" data-on={has(e.id)} data-soon={e.soon} aria-pressed={has(e.id)}
      title={e.path}
      draggable={!!onMove} onClick={() => toggle(e.id)}
      onDragStart={(ev) => {
        ev.dataTransfer.effectAllowed = "move";
        ev.dataTransfer.setData("text/plain", String(e.id));
        ev.dataTransfer.setData(INTERNAL_CARD_DRAG_MIME, String(e.id));
        setDrag({ id: e.id, from: Math.min(DAYS - 1, dayIndex(e.at)) });
      }}
      onDragEnd={() => { setDrag(null); setOver(null); }}>
      <span className="cal-time">{colIndex === DAYS ? md(e.at) : e.soon ? t("cal.in", span(+new Date(e.at) - now)) : hm(e.at)}</span>
      <Name name={e.name} />
      <span className="cal-meta">{e.meta.split(/(?<=[，,] ?)/).map((part, n) => <span key={n}>{part}</span>)}</span>
      {e.note ? <span className="cal-note">{e.note}</span> : null}
    </button>
  );

  useEffect(() => {
    setWidths(loadColumnWidths(boardKey));
  }, [boardKey]);

  useEffect(() => {
    const el = colsRef.current;
    if (!el) return;
    const update = () => {
      if (!sessionRef.current) setBoardWidth(el.clientWidth);
    };
    update();
    if (typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(update);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  useEffect(() => () => {
    cleanupRef.current?.();
  }, []);

  const computeWidthsForDrag = useCallback((session: ResizeSession, clientX: number, shift: boolean): ColumnWidths => {
    const target = clampColumnWidth(session.startWidth + (clientX - session.startX));
    if (!shift) return { ...session.startWidths, [session.slotKey]: target };
    const next: ColumnWidths = { ...session.startWidths };
    for (let k = 0; k < cols; k++) {
      next[columnSlotKey(k, DAYS)] = target;
    }
    return next;
  }, [cols]);

  const startResize = (i: number, e: ReactPointerEvent<HTMLDivElement>) => {
    if (e.button !== 0 && e.pointerType === "mouse") return;
    const colEl = colRefs.current[i];
    const colsEl = colsRef.current;
    const handle = e.currentTarget;
    if (!colEl || !colsEl) return;
    e.preventDefault();
    e.stopPropagation();
    cleanupRef.current?.();
    try { handle.setPointerCapture(e.pointerId); } catch {}

    const lockedBase = Math.max(MIN_COLUMN, Math.floor(colsEl.clientWidth / cols));
    const session: ResizeSession = {
      colIndex: i,
      slotKey: columnSlotKey(i, DAYS),
      pointerId: e.pointerId,
      startX: e.clientX,
      startWidth: colEl.getBoundingClientRect().width,
      startWidths: widths,
      lockedBase,
      lastX: e.clientX,
      shift: e.shiftKey,
      moved: false,
    };
    sessionRef.current = session;
    setResizingCol(i);
    document.body.classList.add("cal-col-resizing");

    const teardown = () => {
      if (rafRef.current) {
        cancelAnimationFrame(rafRef.current);
        rafRef.current = 0;
      }
      window.removeEventListener("pointermove", onMovePointer);
      window.removeEventListener("pointerup", onEndPointer);
      window.removeEventListener("pointercancel", onCancelPointer);
      window.removeEventListener("keydown", onKey);
      window.removeEventListener("blur", onWindowBlur);
      handle.removeEventListener("lostpointercapture", onLostCapture);
      try {
        if (handle.hasPointerCapture?.(session.pointerId)) {
          handle.releasePointerCapture(session.pointerId);
        }
      } catch {}
      document.body.classList.remove("cal-col-resizing");
      sessionRef.current = null;
      cleanupRef.current = null;
      setResizingCol(null);
      setBoardWidth(colsEl.clientWidth);
    };

    const finishDrag = (s: ResizeSession, clientX: number, shift: boolean) => {
      const moved = s.moved || Math.abs(clientX - s.startX) >= 2;
      const finalWidths = moved ? computeWidthsForDrag(s, clientX, shift) : s.startWidths;
      teardown();
      if (moved) {
        setWidths(finalWidths);
        saveColumnWidths(boardKey, finalWidths);
      }
    };

    const cancelDrag = () => {
      const s = sessionRef.current;
      const restore = s ? s.startWidths : null;
      teardown();
      if (restore) setWidths(restore);
    };

    const onMovePointer = (ev: PointerEvent) => {
      const s = sessionRef.current;
      if (!s || ev.pointerId !== s.pointerId) return;
      if (ev.pointerType === "mouse" && ev.buttons === 0) {
        finishDrag(s, ev.clientX, ev.shiftKey);
        return;
      }
      s.lastX = ev.clientX;
      s.shift = ev.shiftKey;
      if (Math.abs(ev.clientX - s.startX) >= 2) s.moved = true;
      if (!s.moved || rafRef.current) return;
      rafRef.current = requestAnimationFrame(() => {
        rafRef.current = 0;
        const cur = sessionRef.current;
        if (!cur) return;
        setWidths(computeWidthsForDrag(cur, cur.lastX, cur.shift));
      });
    };

    const onEndPointer = (ev: PointerEvent) => {
      const s = sessionRef.current;
      if (!s || ev.pointerId !== s.pointerId) return;
      finishDrag(s, ev.clientX, ev.shiftKey);
    };

    const onCancelPointer = (ev: PointerEvent) => {
      const s = sessionRef.current;
      if (!s || ev.pointerId !== s.pointerId) return;
      cancelDrag();
    };

    const onLostCapture = (ev: PointerEvent) => {
      const s = sessionRef.current;
      if (!s || ev.pointerId !== s.pointerId) return;
      finishDrag(s, s.lastX, s.shift);
    };

    const onWindowBlur = () => {
      if (!sessionRef.current) return;
      cancelDrag();
    };

    const onKey = (ev: KeyboardEvent) => {
      if (ev.key === "Escape") {
        ev.preventDefault();
        cancelDrag();
      }
    };

    cleanupRef.current = teardown;
    window.addEventListener("pointermove", onMovePointer);
    window.addEventListener("pointerup", onEndPointer);
    window.addEventListener("pointercancel", onCancelPointer);
    window.addEventListener("keydown", onKey);
    window.addEventListener("blur", onWindowBlur);
    handle.addEventListener("lostpointercapture", onLostCapture);
  };

  const resetColumn = (i: number, resetAll = false) => {
    if (resetAll) {
      setWidths((cur) => {
        if (Object.keys(cur).length === 0) return cur;
        saveColumnWidths(boardKey, {});
        return {};
      });
      return;
    }
    const slotKey = columnSlotKey(i, DAYS);
    setWidths((cur) => {
      if (!(slotKey in cur)) return cur;
      const next = { ...cur };
      delete next[slotKey];
      saveColumnWidths(boardKey, next);
      return next;
    });
  };

  const onResizerKeyDown = (i: number, e: ReactKeyboardEvent<HTMLDivElement>) => {
    if (e.key === "Home" || e.key === "Backspace" || e.key === "Delete") {
      e.preventDefault();
      e.stopPropagation();
      resetColumn(i);
      return;
    }
    if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
    e.preventDefault();
    e.stopPropagation();
    const step = e.key === "ArrowRight" ? 16 : -16;
    const currentWidth = colRefs.current[i]?.getBoundingClientRect().width ?? MIN_COLUMN;
    const target = clampColumnWidth(currentWidth + step);
    const slotKey = columnSlotKey(i, DAYS);
    setWidths((cur) => {
      const next = { ...cur };
      if (e.shiftKey) {
        for (let k = 0; k < cols; k++) next[columnSlotKey(k, DAYS)] = target;
      } else {
        next[slotKey] = target;
      }
      saveColumnWidths(boardKey, next);
      return next;
    });
  };

  const activeBase = sessionRef.current ? sessionRef.current.lockedBase : Math.max(MIN_COLUMN, Math.floor(boardWidth / cols));
  const gridTemplateColumns = buildGridTemplate(cols, DAYS, widths, activeBase);

  const dropProps = (i: number) => (onMove && i < DAYS ? {
    onDragOver: (e: DragEvent) => { if (drag && i > drag.from) { e.preventDefault(); setOver(i); } },
    onDragLeave: () => setOver((o) => (o === i ? null : o)),
    onDrop: (e: DragEvent) => { e.preventDefault(); setOver(null); if (drag && i > drag.from) onMove(drag.id, drag.from, i); setDrag(null); },
  } : {});

  return (
    <div className="cal-board" data-selecting={chosenSet.size > 0} data-resizing={resizingCol !== null}>
      <div ref={colsRef} className="cal-cols" style={{ gridTemplateColumns }}>
        {Array.from({ length: cols }, (_, i) => {
          const date = new Date(startOfDay(now) + i * DAY);
          const isLater = i === DAYS;
          const layout = layouts[i];
          const colIds = layout.allIds;
          const { visible, hiddenCount } = sliceVisible(layout.ungrouped, colVisibleLimit[i] ?? COLUMN_INITIAL_VISIBLE);
          const colInfo = columnSelectionState(colIds, chosenSet);
          const isEmpty = colInfo.state === "empty";
          const weekend = !isLater && (date.getDay() === 0 || date.getDay() === 6);
          const dayLabel = isLater ? t("cal.later") : i === 0 ? t("cal.today") : i === 1 ? t("cal.tomorrow") : t("date.md", date.getMonth() + 1, date.getDate());
          const headAria = isEmpty
            ? t("cal.colEmpty", dayLabel)
            : colInfo.state === "all"
              ? t("cal.colDeselect", dayLabel, colInfo.total)
              : colInfo.state === "partial"
                ? t("cal.colPartial", dayLabel, colInfo.chosen, colInfo.total)
                : t("cal.colSelect", dayLabel, colInfo.total);
          const slotKey = columnSlotKey(i, DAYS);
          const colValueNow = widths[slotKey] ?? Math.max(MIN_COLUMN, Math.round((boardWidth || MIN_COLUMN * cols) / cols));
          return (
            <section key={i} ref={(el) => { colRefs.current[i] = el; }} className="cal-day" data-today={i === 0} data-weekend={weekend} data-over={over === i}
              data-target={drag !== null && i > drag.from && i < DAYS} style={{ "--i": i, "--n": cols } as React.CSSProperties} {...dropProps(i)}
              aria-label={isLater ? t("cal.later") : t("date.md", date.getMonth() + 1, date.getDate())}>
              <header className="cal-day-head-wrap">
                <button
                  type="button"
                  className="cal-day-head"
                  disabled={isEmpty}
                  data-sel={colInfo.state}
                  aria-pressed={colInfo.state === "all" ? true : colInfo.state === "partial" ? "mixed" : false}
                  aria-label={headAria}
                  title={isEmpty ? undefined : headAria}
                  onClick={() => toggleColumn(colIds)}
                >
                  <span className="cal-day-label">
                    {isLater ? <b className="later">{t("cal.later")}</b> : <b>{date.getDate()}</b>}
                    {isLater && colInfo.chosen > 0 ? null : (
                      <span>{isLater ? t("cal.count", later.length) : i === 0 ? t("cal.today") : i === 1 ? t("cal.tomorrow") : weekday(date)}</span>
                    )}
                  </span>
                  {!isEmpty ? (
                    <span className="cal-day-badge" aria-hidden>
                      {colInfo.state === "all" ? <Check size={11} strokeWidth={3} /> : colInfo.state === "partial" ? <Minus size={11} strokeWidth={3} /> : null}
                      {colInfo.chosen > 0 ? (
                        <em className="cal-day-badge-n">
                          {isLater && colInfo.state === "partial" ? `${colInfo.chosen}/${colInfo.total}` : colInfo.chosen}
                        </em>
                      ) : null}
                    </span>
                  ) : null}
                </button>
              </header>
              <div className="cal-day-body">
                {layout.groups.map((group) => {
                  const key = `${i}:${group.watchId}`;
                  const count = expandedGroups[key] ?? 0;
                  const groupVisible = sliceVisible(group.items, count || POLICY_GROUP_INITIAL_VISIBLE);
                  const info = columnSelectionState(group.ids, chosenSet);
                  return (
                    <div key={key} className="cal-group-card" data-recursive={group.recursive ? true : undefined} data-on={info.state === "all" ? true : info.state === "partial" ? "mixed" : false}>
                      <div className="cal-group-head">
                        <button type="button" className="cal-group-check" aria-pressed={info.state === "all" ? true : info.state === "partial" ? "mixed" : false}
                          aria-label={t("cal.groupSelect", group.label, group.items.length)} title={group.label}
                          onClick={() => toggleColumn(group.ids)}>
                          {info.state === "all" ? <Check size={11} strokeWidth={3} /> : info.state === "partial" ? <Minus size={11} strokeWidth={3} /> : null}
                        </button>
                        <span className="cal-group-title" title={group.label}>{group.label} · {t("cal.count", group.items.length)}</span>
                        {group.recursive ? <span className="cal-group-recursive" title={t("set.watchRecursiveBadgeHint")}>{t("set.watchRecursiveShort")}</span> : null}
                        <button type="button" className="cal-group-toggle" aria-expanded={count > 0}
                          onClick={() => setExpandedGroups((cur) => ({ ...cur, [key]: count > 0 ? 0 : POLICY_GROUP_INITIAL_VISIBLE }))}>
                          {count > 0 ? t("cal.collapse") : t("cal.expand")}
                        </button>
                      </div>
                      <span className="cal-group-due">{t("cal.groupEarliest", md(group.earliestAt), hm(group.earliestAt))}</span>
                      {count > 0 ? (
                        <>
                          <div className="cal-group-items">{groupVisible.visible.map((e) => renderChip(e, i))}</div>
                          {groupVisible.hiddenCount > 0 ? (
                            <button type="button" className="cal-show-more" onClick={() => setExpandedGroups((cur) => ({ ...cur, [key]: count + POLICY_GROUP_STEP }))}>
                              {t("cal.groupMore", groupVisible.hiddenCount)}
                            </button>
                          ) : null}
                        </>
                      ) : null}
                    </div>
                  );
                })}
                {visible.map((e) => renderChip(e, i))}
                {hiddenCount > 0 ? (
                  <button type="button" className="cal-show-more" onClick={() => setColVisibleLimit((cur) => ({ ...cur, [i]: (cur[i] ?? COLUMN_INITIAL_VISIBLE) + COLUMN_VISIBLE_STEP }))}>
                    {t("cal.columnMore", hiddenCount, COLUMN_VISIBLE_STEP)}
                  </button>
                ) : null}
                {over === i && drag ? <div className="cal-drop">{t("cal.dropTo", t("date.md", date.getMonth() + 1, date.getDate()))}</div> : null}
              </div>
              <div
                role="separator"
                tabIndex={0}
                className="cal-col-resizer"
                data-resizing={resizingCol === i}
                draggable={false}
                aria-orientation="vertical"
                aria-label={t("cal.resizeCol", dayLabel)}
                aria-valuemin={MIN_COLUMN}
                aria-valuemax={MAX_COLUMN}
                aria-valuenow={Math.round(colValueNow)}
                title={t("cal.resizeHint")}
                onPointerDown={(e) => startResize(i, e)}
                onMouseDown={(e) => e.stopPropagation()}
                onClick={(e) => e.stopPropagation()}
                onDragStart={(e) => e.preventDefault()}
                onDoubleClick={(e) => {
                  e.preventDefault();
                  e.stopPropagation();
                  resetColumn(i, e.shiftKey);
                }}
                onKeyDown={(e) => onResizerKeyDown(i, e)}
              />
            </section>
          );
        })}
      </div>
      {entries.length === 0 ? <div className="cal-empty">{empty}</div> : null}
      {capsule}
    </div>
  );
}

function CapsuleBar({ count, onClear, children }: { count: number; onClear: () => void; children: ReactNode }) {
  if (!count) return null;
  return (
    <div className="cal-capsule" role="region" aria-label={t("sel.label")}>
      <span className="cal-cap-count" aria-live="polite">{t("sel.count", count)}</span>
      <span className="cal-cap-sep" aria-hidden />
      {children}
      <span className="cal-cap-sep" aria-hidden />
      <button type="button" className="cal-cap-btn ghost" onClick={onClear}><X size={14} aria-hidden />{t("clear")}</button>
    </div>
  );
}

// Cut so the start and extension survive the ellipsis without starving the head span.
function Name({ name }: { name: string }) {
  const [head, tail] = splitDisplayName(name);
  return <span className="cal-name"><span>{head}</span><span>{tail}</span></span>;
}

function Head({ title, deck, extra, children }: { title: string; deck: ReactNode; extra?: ReactNode; children?: ReactNode }) {
  return (
    <div className="cal-head">
      <div className="cal-head-row">
        <div className="cal-head-text"><h1>{title}</h1><p>{deck}</p></div>
        <div className="cal-actions">{children}</div>
      </div>
      {extra}
    </div>
  );
}

const Loading = () => <div className="cal-board loading" aria-busy="true" aria-label={t("loading")}><div className="cal-cols" style={{ gridTemplateColumns: columnTemplate(DAYS) }}>{Array.from({ length: DAYS }, (_, i) => <section key={i} className="cal-day"><header className="cal-day-head-wrap"><div className="cal-day-head"><span className="cal-day-label"><b>&nbsp;</b><span>&nbsp;</span></span></div></header><div className="cal-day-body"><i /><i /></div></section>)}</div></div>;

// When it was buried, as people remember it: today, yesterday, or a date.
function buriedDay(iso: string) {
  const days = Math.round((startOfDay(Date.now()) - startOfDay(+new Date(iso))) / DAY);
  if (days <= 0) return t("cal.today");
  if (days === 1) return t("cal.yesterday");
  const d = new Date(iso);
  return t("cal.day", d.getMonth() + 1, d.getDate());
}

function RecentGraveBoard({ graves, chosenSet, has, toggle, empty, capsule, loadMore, hasMore, loadingMore, loaded, total }: {
  graves: Burial[];
  chosenSet: ReadonlySet<number>;
  has: (id: number) => boolean;
  toggle: (id: number) => void;
  empty: ReactNode;
  capsule?: ReactNode;
  loadMore: () => Promise<void>;
  hasMore: boolean;
  loadingMore: boolean;
  loaded: number;
  total: number;
}) {
  const ordered = useMemo(() => sortGraves(graves, "recent"), [graves]);
  const recent = ordered.filter((b) => isRecentBurial(b.buriedAt));
  const earlier = ordered.filter((b) => !isRecentBurial(b.buriedAt));

  const renderChip = (b: Burial, highlight: boolean) => {
    const { ms } = remaining(b.buriedAt, b.purgeAt);
    return (
      <button key={b.id} type="button" className="cal-chip cal-recent-chip" data-on={has(b.id)} data-soon={ms > 0 && ms < 6 * 3600e3} data-recent={highlight}
        aria-pressed={has(b.id)} title={b.path} onClick={() => toggle(b.id)}>
        <span className="cal-recent-top">
          <span className="cal-time">{buriedDay(b.buriedAt)} {hm(b.buriedAt)}</span>
          {highlight ? <span className="cal-recent-badge">{t("grave.recent24hBadge")}</span> : null}
        </span>
        <Name name={nameOf(b.path)} />
        <span className="cal-meta">
          <span>{b.isDir ? t("cal.folder") : ""}{graveSize(b)}</span>
          <span>{ms > 0 ? t("life.canResurrect", span(ms)) : t("life.awaitPurge")}</span>
        </span>
        {b.note ? <span className="cal-note">{noteText(b.note)}</span> : null}
      </button>
    );
  };

  return (
    <div className="cal-board cal-recent-board" data-selecting={chosenSet.size > 0}>
      {ordered.length === 0 ? (
        <div className="cal-empty">{empty}</div>
      ) : (
        <div className="cal-recent-scroll">
          {recent.length > 0 ? (
            <section className="cal-recent-group">
              <header className="cal-recent-head recent">
                <b>{t("grave.recent24h")}</b>
                <span>{t("cal.count", recent.length)}</span>
              </header>
              <div className="cal-recent-grid">{recent.map((b) => renderChip(b, true))}</div>
            </section>
          ) : null}
          {earlier.length > 0 ? (
            <section className="cal-recent-group">
              {recent.length > 0 ? (
                <header className="cal-recent-head">
                  <b>{t("grave.earlierGroup")}</b>
                  <span>{t("cal.count", earlier.length)}</span>
                </header>
              ) : null}
              <div className="cal-recent-grid">{earlier.map((b) => renderChip(b, false))}</div>
            </section>
          ) : null}
        </div>
      )}
      {hasMore ? (
        <div className="cal-load-more">
          <span>{t("grave.loadedCount", loaded, total)}</span>
          <button type="button" className="cal-show-more" disabled={loadingMore} onClick={() => void loadMore()}>{loadingMore ? t("grave.loadingMore") : t("grave.loadMore")}</button>
        </div>
      ) : null}
      {capsule}
    </div>
  );
}

// ── 墓地: the cremation calendar ──────────────────────────────────────

function Graves() {
  const [filter, setFilter] = useState("");
  const [sort, setSort] = useState<GraveSort>("purge");
  const [lifespan, setLifespan] = useState("1d");
  const g = useGraves(filter, "", sort);
  const recentCount = useMemo(() => countRecentGraves(g.graves), [g.graves]);
  const entries: Entry[] = g.graves.map((b) => {
    const { ms } = remaining(b.buriedAt, b.purgeAt);
    return { id: b.id, at: b.purgeAt, path: b.path, name: nameOf(b.path), meta: t("cal.graveMeta", buriedDay(b.buriedAt), `${b.isDir ? t("cal.folder") : ""}${graveSize(b)}`), soon: ms > 0 && ms < 6 * 3600e3, note: noteText(b.note) };
  });
  const k = g.sel.chosen.length;
  const toggleCol = (colIds: number[]) => g.sel.update((cur) => toggleColumnSelection(cur, colIds));

  const capsule = (
    <CapsuleBar count={k} onClear={g.sel.clear}>
      <button type="button" className="cal-cap-btn gold" onClick={() => g.resurrect()}><Star size={13} />{t("resurrect")}</button>
      {g.canExtend ? (
        <span className="cal-cap-group">
          <select className="cal-cap-select" aria-label={t("howLong")} value={lifespan} onChange={(e) => setLifespan(e.target.value)}>
            {extendSpans().map(([v, label]) => <option key={v} value={v}>{t("giveMore", label)}</option>)}
          </select>
          <button type="button" className="cal-cap-btn cobalt" onClick={() => g.extend(lifespan)}><TimerReset size={14} aria-hidden />{t("extend")}</button>
        </span>
      ) : null}
      <button type="button" className="cal-cap-btn danger" onClick={() => g.purge(g.sel.chosen, undefined, { showTotalSize: true })}><Flame size={14} aria-hidden />{t("purgeNow")}</button>
    </CapsuleBar>
  );

  const emptyNode = filter
    ? <><b>{t("grave.noMatch")}</b><span>{t("notInPath", filter)}</span></>
    : <><b>{t("cal.graveQuiet")}</b><span>{t("cal.graveQuietText")}</span><EmptyIngestActions compact /></>;

  return (
    <div className="cal-page">
      <Head
        title={t("head.graveyard")}
        deck={g.total
          ? (sort === "recent" ? t("grave.recentDeck", g.total, recentCount, bytes(g.graveBytes)) : t("cal.graveDeck", g.total, bytes(g.graveBytes)))
          : t("cal.graveDeckEmpty")}
        extra={
          <div className="cal-head-bars">
            <SpaceAchievementBar graveBytes={g.graveBytes} />
            <GraveQuotaBar used={g.graveBytes} max={g.graveMaxBytes} />
          </div>
        }
      >
        <div className="cal-sort" role="group" aria-label={t("grave.sortLabel")}>
          <button type="button" aria-pressed={sort === "purge"} onClick={() => setSort("purge")}>{t("grave.sortPurge")}</button>
          <button type="button" aria-pressed={sort === "recent"} onClick={() => setSort("recent")}>{t("grave.sortRecent")}</button>
        </div>
        <label className="cal-search"><Search size={14} aria-hidden /><input type="search" placeholder={t("filterByPath")} aria-label={t("filterByPath")} value={filter} onChange={(e) => setFilter(e.target.value)} /></label>
      </Head>
      {g.error ? <p className="cal-alert">{t("grave.readError", g.error)}</p> : null}
      {g.pending.length ? <p className="cal-alert">{t("grave.pending", g.pending.length)}</p> : null}
      {g.loading && !g.data ? <Loading /> : sort === "recent" ? (
        <RecentGraveBoard graves={g.graves} chosenSet={g.sel.chosenSet} has={g.sel.has} toggle={g.sel.toggle} capsule={capsule} empty={emptyNode}
          loadMore={g.loadMore} hasMore={g.hasMore} loadingMore={g.loadingMore} loaded={g.rows.length} total={g.total} />
      ) : (
        <Board boardKey="graveyard" entries={entries} chosenSet={g.sel.chosenSet} has={g.sel.has} toggle={g.sel.toggle} toggleColumn={toggleCol} capsule={<>{g.hasMore ? (
          <div className="cal-load-more">
            <span>{t("grave.loadedCount", g.rows.length, g.total)}</span>
            <button type="button" className="cal-show-more" disabled={g.loadingMore} onClick={() => void g.loadMore()}>{g.loadingMore ? t("grave.loadingMore") : t("grave.loadMore")}</button>
          </div>
        ) : null}{capsule}</>} empty={emptyNode} />
      )}
    </div>
  );
}

// ── 即将下葬: the burial calendar ─────────────────────────────────────

function Upcoming({ summaryMode }: { summaryMode?: string }) {
  const emptyHint = useTrackingHint("cal.upQuietText");
  const ingest = useIngest();
  const it = useItems("");
  const uf = it.filters;
  const [lifespan, setLifespan] = useState("1d");
  const now = Date.now();
  const shown = it.visibleItems;
  const watchNameById = useMemo(() => new Map(uf.policies.map((policy) => [policy.id, nameOf(policy.path)])), [uf.policies]);
  const recursiveWatchIds = useMemo(() => new Set(uf.policies.filter((p) => p.scope === "recursive").map((p) => p.id)), [uf.policies]);
  const entries: Entry[] = shown.map((x) => {
    const ms = +new Date(x.expiresAt) - now;
    return { id: x.id, at: x.expiresAt, path: x.path, name: nameOf(x.path), meta: ms <= 0 ? t("cal.expired") : t("cal.meta", sourceLabel(x.source), span(+new Date(x.expiresAt) - +new Date(x.createdAt))), soon: ms > 0 && ms < 3600e3, note: noteText(x.note), watchId: x.watchId, groupLabel: x.watchId != null ? watchNameById.get(x.watchId) ?? nameOf(folderOf(x.path)) : undefined, recursive: x.watchId != null && recursiveWatchIds.has(x.watchId) };
  });
  const k = it.sel.chosen.length;
  const n = it.items.length;
  const today = shown.filter((x) => dayIndex(x.expiresAt) === 0).length;
  const laterIds = shown.filter((x) => dayIndex(x.expiresAt) >= DAYS).map((x) => x.id);
  const toggleCol = (colIds: number[]) => it.sel.update((cur) => toggleColumnSelection(cur, colIds));
  const effectiveMode = resolveEffectiveBuryMode(it.mode, summaryMode);
  const buryPolicy = evaluateBuryPolicy(shown, it.sel.chosen, laterIds, effectiveMode);

  // Dropping on a later day extends by whole days, keeping the time of day.
  function move(id: number, from: number, to: number) {
    const days = to - from;
    const ids = it.sel.has(id) ? it.sel.chosen : [id];
    const one = shown.find((x) => x.id === id);
    const target = one ? new Date(Math.max(+new Date(one.expiresAt), Date.now()) + days * DAY) : null;
    it.extend(`${days}d`, ids, t("span.days", days), <p>{t("cal.moveBody", ids.length, days, target && ids.length === 1 ? `${md(target.toISOString())} ${hm(target.toISOString())}` : null)}</p>);
  }

  function burySelected() {
    if (buryPolicy.disabled) return;
    void it.bury(it.sel.chosen, { askConfirm: buryPolicy.askConfirm, mode: effectiveMode, undoDurationMs: UNDO_TOAST_MS });
  }

  const capsule = (
    <CapsuleBar count={k} onClear={it.sel.clear}>
      {it.canBury ? (
        <button type="button" className="cal-cap-btn bury" disabled={buryPolicy.disabled} onClick={burySelected}><Archive size={14} aria-hidden />{t("buryNow")}</button>
      ) : null}
      <span className="cal-cap-group">
        <select className="cal-cap-select" aria-label={t("howLong")} value={lifespan} onChange={(e) => setLifespan(e.target.value)}>
          {extendSpans().map(([v, label]) => <option key={v} value={v}>{t("giveMore", label)}</option>)}
        </select>
        <button type="button" className="cal-cap-btn cobalt" onClick={() => it.extend(lifespan)}><TimerReset size={14} aria-hidden />{t("extend")}</button>
      </span>
      <button type="button" className="cal-cap-btn" onClick={() => it.cancel()}><EyeOff size={14} aria-hidden />{t("stopTracking")}</button>
    </CapsuleBar>
  );

  return (
    <div className="cal-page">
      <Head title={t("head.upcoming")} deck={n ? t("cal.upDeck", shown.length, today) : t("cal.upDeckEmpty")}>
        <label className="cal-search">
          <Search size={14} aria-hidden />
          <input type="search" placeholder={t("up.searchPlaceholder")} aria-label={t("up.searchPlaceholder")} value={uf.query} onChange={(e) => uf.setQuery(e.target.value)} />
        </label>
        <select className="cal-filter-select" aria-label={t("up.filterSource")} value={uf.source} onChange={(e) => uf.setSource(e.target.value)}>
          {uf.options.map((o) => <option key={o.value} value={o.value} title={o.title}>{o.label}</option>)}
        </select>
        <SpaceRadarQuickButton compact />
        {ingest.canPickFiles ? (
          <button type="button" className="cal-add-btn" onClick={() => void ingest.pickFiles()}>
            <FilePlus2 size={14} aria-hidden />
            {t("drop.addFiles")}
          </button>
        ) : null}
      </Head>
      {it.error ? <p className="cal-alert">{t("up.readError", it.error)}</p> : null}
      {it.loading && !it.data ? <Loading /> : (
        <Board boardKey="upcoming" entries={entries} chosenSet={it.sel.chosenSet} has={it.sel.has} toggle={it.sel.toggle} toggleColumn={toggleCol} onMove={move} capsule={capsule}
          empty={uf.hasActiveFilters
            ? <><b>{t("up.noMatch")}</b><span>{t("up.noMatchText")}</span><button type="button" className="cal-cap-btn" onClick={uf.clearFilters}>{t("up.clearFilters")}</button></>
            : <><b>{t("cal.upQuiet")}</b><span>{emptyHint}</span><EmptyIngestActions compact /></>} />
      )}
    </div>
  );
}
