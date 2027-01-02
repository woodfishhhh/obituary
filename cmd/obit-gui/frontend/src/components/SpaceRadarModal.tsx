import * as Dialog from "@radix-ui/react-dialog";
import {
  Archive,
  Clock,
  ExternalLink,
  File,
  Folder,
  FolderOpen,
  Info,
  Loader2,
  Radar,
  RefreshCw,
  ShieldCheck,
  Sparkles,
  TriangleAlert,
  X,
} from "lucide-react";
import { useCallback, useEffect, useId, useMemo, useRef, useState } from "react";
import { errorText, useApi } from "../api";
import { bytes, splitPath } from "../format";
import { useRefresh } from "../hooks";
import { t, usePlatform } from "../i18n";
import type { SpaceRadarItem } from "../types";
import { Button, Empty, useBatch, useFrame, useResurrectReport, useToast } from "../ui";
import { countRenamedResurrections } from "../variants/calendar/selection";
import {
  beginRadarScan,
  canSubmitRadarAction,
  classifyRadarBuryToast,
  closeRadarModal,
  dispatchRadarBury,
  dispatchRadarLifespan,
  finishRadarScanError,
  finishRadarScanSuccess,
  initialRadarState,
  openRadarModal,
  pruneProcessedRadarItems,
  resolveRadarDeleteMode,
  selectRadarCategory,
  selectedVisibleItems,
  setRadarIncludeTemp,
  toggleAllVisibleRadarItems,
  toggleRadarItem,
  visibleRadarItems,
  type FilterCategory,
  type SpaceRadarState,
} from "./space_radar_state";
import "./SpaceRadarModal.css";

const CATEGORIES: FilterCategory[] = ["all", "app", "installers", "archives", "large", "screenshots", "temp"];

function categoryLabel(cat: FilterCategory): string {
  switch (cat) {
    case "app":
      return t("radar.cat.app");
    case "installers":
      return t("radar.cat.installers");
    case "archives":
      return t("radar.cat.archives");
    case "large":
      return t("radar.cat.large");
    case "screenshots":
      return t("radar.cat.screenshots");
    case "temp":
      return t("radar.cat.temp");
    default:
      return t("radar.cat.all");
  }
}

function appSourceLabel(appKey?: string): string | null {
  switch (appKey) {
    case "wechat":
      return t("radar.source.wechat");
    case "wecom":
      return t("radar.source.wecom");
    case "qq":
      return t("radar.source.qq");
    case "captures":
      return t("radar.source.captures");
    case "telegram":
      return t("radar.source.telegram");
    case "feishu":
      return t("radar.source.feishu");
    case "app":
      return t("radar.source.app");
    default:
      return null;
  }
}

export default function SpaceRadarModal({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const api = useApi();
  const platform = usePlatform();
  const isMac = platform === "darwin";
  const frame = useFrame();
  const toast = useToast();
  const reportBatch = useBatch();
  const resurrected = useResurrectReport();
  const { bump } = useRefresh();

  const [state, setState] = useState<SpaceRadarState>(initialRadarState);
  const seqRef = useRef(0);
  const openRef = useRef(false);
  const contentRef = useRef<HTMLDivElement>(null);
  const tempHintId = useId();

  const runScan = useCallback(async (withTemp: boolean) => {
    if (!api.ScanSpaceRadar) return;
    const seq = ++seqRef.current;
    setState((prev) => beginRadarScan(prev, seq).state);
    try {
      const next = await api.ScanSpaceRadar({ includeTemp: withTemp });
      if (seq !== seqRef.current || !openRef.current) return;
      setState((prev) => finishRadarScanSuccess(prev, seq, next));
    } catch (err) {
      if (seq !== seqRef.current || !openRef.current) return;
      const msg = errorText(err) || t("radar.scanError");
      setState((prev) => finishRadarScanError(prev, seq, msg));
    }
  }, [api]);

  const loadDeleteMode = useCallback(async (seq: number) => {
    try {
      const summary = await api.Summary();
      if (seq !== seqRef.current || !openRef.current) return;
      if (summary?.mode) {
        setState((prev) => ({ ...prev, deleteMode: resolveRadarDeleteMode(summary.mode) }));
        return;
      }
      const settings = await api.Settings();
      if (seq !== seqRef.current || !openRef.current) return;
      setState((prev) => ({ ...prev, deleteMode: resolveRadarDeleteMode(undefined, settings?.mode) }));
    } catch {
      // Keep default graveyard mode when summary/settings cannot be read.
    }
  }, [api]);

  useEffect(() => {
    const wasOpen = openRef.current;
    openRef.current = open;
    if (open && !wasOpen) {
      setState((prev) => openRadarModal(prev));
      void runScan(false);
      void loadDeleteMode(seqRef.current);
      return;
    }
    if (!open && wasOpen) {
      seqRef.current += 1;
      setState((prev) => closeRadarModal(prev));
    }
  }, [open, runScan, loadDeleteMode]);

  const { report, category, includeTemp, scanning, scanError, selected, busyAction, deleteMode } = state;
  const items = report?.items ?? [];
  const deniedRoots = report?.permissionDeniedRoots ?? [];
  const canOpenPrivacy = isMac && Boolean(api.OpenPrivacySettings);

  async function handleOpenPrivacy() {
    if (!api.OpenPrivacySettings) return;
    const target = deniedRoots.some((p) => p.includes("/Library/Containers/"))
      ? "Privacy_AllFiles"
      : "Privacy_FilesAndFolders";
    try {
      await api.OpenPrivacySettings(target);
    } catch (err) {
      toast(errorText(err), "error");
    }
  }
  const visibleItems = useMemo(() => visibleRadarItems(report, category), [report, category]);
  const selectedItems = useMemo(
    () => selectedVisibleItems(report, category, selected),
    [report, category, selected],
  );
  const selectedBytes = useMemo(
    () => selectedItems.reduce((sum, it) => sum + it.size, 0),
    [selectedItems],
  );
  const allVisibleSelected = visibleItems.length > 0 && visibleItems.every((it) => selected.has(it.path));
  const isRecycleMode = deleteMode === "recycle";
  const busy = scanning || busyAction !== null;
  const canAct = canSubmitRadarAction(state);

  function handleSelectCategory(nextCat: FilterCategory) {
    setState((prev) => selectRadarCategory(prev, nextCat));
  }

  function handleToggleTemp(nextIncludeTemp: boolean) {
    if (busy) return;
    setState((prev) => setRadarIncludeTemp(prev, nextIncludeTemp));
    void runScan(nextIncludeTemp);
  }

  function makeUndoAction(ids: number[], originalPaths: Map<number, string>) {
    return {
      label: t("undo"),
      durationMs: 6000,
      dismissOnRun: true,
      run: async () => {
        try {
          const undoReply = await api.Resurrect(ids.map((id) => `#${id}`));
          const undoResults = undoReply.results ?? [];
          const undoFailed = undoResults.filter((r) => r.error);
          if (undoReply.error || undoFailed.length) {
            reportBatch(undoReply, t("undo"));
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
      },
    };
  }

  async function handleSetLifespan() {
    if (!canAct || !api.Add) return;
    setState((prev) => ({ ...prev, busyAction: "expire" }));
    try {
      const reply = await dispatchRadarLifespan(state, api, t("radar.note"));
      if (!reply) return;
      bump();
      const donePaths = new Set<string>();
      for (const r of reply.results ?? []) {
        if (!r.error && !r.protected) donePaths.add(r.ref);
      }
      setState((prev) => pruneProcessedRadarItems(prev, donePaths));
      const skipped = reply.protectedCount + reply.failedCount;
      if (skipped === 0 && !reply.error) {
        toast(t("radar.addedToast", reply.addedCount));
      } else if (reply.addedCount > 0) {
        toast(t("radar.partialToast", reply.addedCount, skipped));
      } else {
        toast(reply.error || t("radar.partialToast", 0, skipped), "error");
      }
    } catch (err) {
      toast(errorText(err), "error");
    } finally {
      setState((prev) => ({ ...prev, busyAction: null }));
    }
  }

  async function handleBuryNow() {
    if (!canAct || !api.BuryPaths) return;
    setState((prev) => ({ ...prev, busyAction: "bury" }));
    try {
      const reply = await dispatchRadarBury(state, api, t("radar.note"));
      if (!reply) return;
      bump();
      const donePaths = new Set<string>();
      const originalPaths = new Map<number, string>();
      for (const r of reply.results ?? []) {
        if (r.action === "buried" || r.action === "recycled") {
          donePaths.add(r.ref);
        }
        if (r.burial?.id) {
          originalPaths.set(r.burial.id, r.burial.path || r.ref);
        }
      }
      setState((prev) => pruneProcessedRadarItems(prev, donePaths));
      const plan = classifyRadarBuryToast(reply);
      if (plan.kind === "graveyard") {
        const msg = plan.skipped > 0
          ? t("radar.partialToast", plan.buriedIds.length || reply.buriedCount, plan.skipped)
          : t("radar.buriedToast", plan.buriedIds.length || reply.buriedCount);
        toast(msg, "", plan.showUndo ? makeUndoAction(plan.buriedIds, originalPaths) : undefined);
      } else if (plan.kind === "recycle") {
        const msg = plan.skipped > 0
          ? t("radar.recycledPartialToast", plan.recycledCount, plan.skipped)
          : t("radar.recycledToast", plan.recycledCount);
        toast(msg);
      } else if (plan.kind === "mixed") {
        const buriedNum = plan.buriedIds.length || reply.buriedCount;
        const msg = plan.skipped > 0
          ? t("radar.buriedAndRecycledPartialToast", buriedNum, plan.recycledCount, plan.skipped)
          : t("radar.buriedAndRecycledToast", buriedNum, plan.recycledCount);
        toast(msg, "", plan.showUndo ? makeUndoAction(plan.buriedIds, originalPaths) : undefined);
      } else {
        toast(plan.error || t("radar.partialToast", 0, plan.skipped), "error");
      }
    } catch (err) {
      toast(errorText(err), "error");
    } finally {
      setState((prev) => ({ ...prev, busyAction: null }));
    }
  }

  function countFor(cat: FilterCategory): number {
    if (!report) return 0;
    if (cat === "all") return report.totalCount;
    return report.categories?.[cat]?.count ?? 0;
  }

  return (
    <Dialog.Root open={open} onOpenChange={(next) => { if (!busyAction) onOpenChange(next); }}>
      <Dialog.Portal container={frame ?? undefined}>
        <Dialog.Overlay className="overlay" />
        <Dialog.Content
          ref={contentRef}
          className="dialog radar-dialog"
          aria-modal="true"
          tabIndex={-1}
          onOpenAutoFocus={(e) => {
            e.preventDefault();
            contentRef.current?.focus();
          }}
        >
          <Dialog.Description className="radar-sr-only">
            {isRecycleMode ? t("radar.subtitleRecycle") : t("radar.subtitle")}
          </Dialog.Description>

          <div className="radar-head">
            <div className="radar-head-main">
              <div className="radar-title-row">
                <span className="radar-title-icon" aria-hidden><Radar size={15} /></span>
                <Dialog.Title asChild><h3>{t("radar.title")}</h3></Dialog.Title>
              </div>
              <div className="radar-head-stats">
                {!scanError && (scanning || report) ? (
                  <span
                    className={`radar-stat-pill${scanning ? " scanning" : report && report.totalCount === 0 ? " clean" : ""}`}
                    title={
                      scanning
                        ? t("radar.scanning")
                        : report && report.totalCount > 0
                          ? t("radar.summary", report.totalCount, bytes(report.totalBytes))
                          : t("radar.summaryClean")
                    }
                  >
                    {scanning
                      ? t("radar.scanningShort")
                      : report && report.totalCount > 0
                        ? t("radar.summaryCompact", report.totalCount, bytes(report.totalBytes))
                        : t("radar.summaryCleanShort")}
                  </span>
                ) : null}
                {report && !scanning && !scanError ? (
                  <span className="radar-meta" title={t("radar.meta", report.scannedEntries, report.durationMs)}>
                    {t("radar.metaCompact", report.scannedEntries, report.durationMs)}
                  </span>
                ) : null}
              </div>
            </div>
            <div className="radar-head-actions">
              <Button
                kind="ghost"
                icon={RefreshCw}
                disabled={busy}
                onClick={() => void runScan(includeTemp)}
                title={t("radar.rescan")}
                aria-label={t("radar.rescan")}
              />
              <Dialog.Close asChild>
                <Button
                  kind="ghost"
                  icon={X}
                  disabled={busyAction !== null}
                  aria-label={t("close")}
                  title={t("close")}
                />
              </Dialog.Close>
            </div>
          </div>

          <div className="radar-controls">
            <div className="radar-util-row">
              <label className="radar-temp-toggle" title={t("radar.includeTempHint")}>
                <input
                  type="checkbox"
                  checked={includeTemp}
                  disabled={busy}
                  aria-describedby={tempHintId}
                  onChange={(e) => handleToggleTemp(e.target.checked)}
                />
                <span className="radar-temp-label">{t("radar.includeTemp")}</span>
                <span className="radar-temp-info" aria-hidden>
                  <Info size={13} />
                </span>
                <span id={tempHintId} className="radar-sr-only">
                  {t("radar.includeTempHint")}
                </span>
              </label>

              {report?.truncated && !scanning ? (
                <span
                  className="radar-truncated-pill"
                  role="status"
                  title={t("radar.truncated", report.scannedEntries)}
                >
                  <Info size={12} aria-hidden />
                  <span>{t("radar.truncatedShort", report.scannedEntries)}</span>
                </span>
              ) : null}
            </div>

            <div className="radar-tabs" role="group" aria-label={t("radar.title")}>
              {CATEGORIES.map((cat) => (
                <button
                  key={cat}
                  type="button"
                  className="radar-tab"
                  aria-pressed={category === cat}
                  disabled={scanning}
                  onClick={() => handleSelectCategory(cat)}
                >
                  <span>{categoryLabel(cat)}</span>
                  <span className="radar-tab-count">{countFor(cat)}</span>
                </button>
              ))}
            </div>
          </div>

          {!scanning && !scanError && deniedRoots.length > 0 ? (
            <div className="radar-perm-banner" role="status">
              <TriangleAlert size={14} className="radar-perm-icon" aria-hidden />
              <span className="radar-perm-text">
                {t("radar.permDenied", deniedRoots.length, deniedRoots[0])}
              </span>
              {canOpenPrivacy ? (
                <button
                  type="button"
                  className="radar-perm-btn"
                  onClick={() => void handleOpenPrivacy()}
                >
                  <ExternalLink size={12} aria-hidden />
                  <span>{t("radar.openPrivacy")}</span>
                </button>
              ) : null}
            </div>
          ) : null}

          {!scanning && !scanError && visibleItems.length > 0 ? (
            <div className="radar-select-bar">
              <div className="radar-select-actions">
                <button
                  type="button"
                  className="radar-link-btn"
                  disabled={busyAction !== null}
                  onClick={() => setState((prev) => toggleAllVisibleRadarItems(prev))}
                >
                  {allVisibleSelected ? t("radar.clearVisible") : t("radar.selectVisible")}
                </button>
                {selectedItems.length > 0 ? (
                  <button
                    type="button"
                    className="radar-link-btn"
                    disabled={busyAction !== null}
                    onClick={() => setState((prev) => ({ ...prev, selected: new Set() }))}
                  >
                    {t("clearSelection")}
                  </button>
                ) : null}
              </div>
              <span className="radar-select-summary">
                {selectedItems.length > 0
                  ? t("radar.selectedSummary", selectedItems.length, bytes(selectedBytes))
                  : t("radar.countTotal", visibleItems.length)}
              </span>
            </div>
          ) : null}

          <div className="radar-body">
            {scanning ? (
              <div className="radar-loading" role="status" aria-live="polite">
                <Loader2 size={24} className="radar-spin" aria-hidden />
                <span>{t("radar.scanning")}</span>
              </div>
            ) : scanError ? (
              <Empty icon={TriangleAlert} title={t("radar.scanError")} text={scanError}>
                <Button kind="primary" icon={RefreshCw} onClick={() => void runScan(includeTemp)}>
                  {t("radar.rescan")}
                </Button>
              </Empty>
            ) : visibleItems.length === 0 ? (
              category === "temp" && !includeTemp ? (
                <Empty icon={Sparkles} title={t("radar.cat.temp")} text={t("radar.emptyTempHint")}>
                  <Button kind="primary" onClick={() => handleToggleTemp(true)}>
                    {t("radar.enableTempNow")}
                  </Button>
                </Empty>
              ) : (
                <Empty
                  icon={Sparkles}
                  title={items.length === 0 ? t("radar.emptyTitle") : t("radar.emptyCategory")}
                  text={items.length === 0 ? t("radar.emptySub") : undefined}
                />
              )
            ) : (
              <ul className="radar-list">
                {visibleItems.map((item) => (
                  <RadarRow
                    key={item.path}
                    item={item}
                    revealLabel={isMac ? t("showInFolderMac") : t("showInFolder")}
                    checked={selected.has(item.path)}
                    disabled={busyAction !== null}
                    onToggle={() => setState((prev) => toggleRadarItem(prev, item.path))}
                    onReveal={
                      api.ShowInFolder
                        ? () => api.ShowInFolder!(item.path).catch((err) => toast(errorText(err), "error"))
                        : undefined
                    }
                  />
                ))}
              </ul>
            )}
          </div>

          <div className="radar-foot">
            <span className="radar-safety">
              <ShieldCheck size={14} aria-hidden />
              <span>{isRecycleMode ? t("radar.safetyNoteRecycle") : t("radar.safetyNote")}</span>
            </span>
            <div className="radar-foot-actions">
              {api.Add ? (
                <Button
                  icon={Clock}
                  disabled={busy || Boolean(scanError) || selectedItems.length === 0}
                  onClick={() => void handleSetLifespan()}
                >
                  {busyAction === "expire" ? t("radar.working") : t("radar.actionExpire7d")}
                </Button>
              ) : null}
              {api.BuryPaths ? (
                <Button
                  kind="gold"
                  icon={Archive}
                  disabled={busy || Boolean(scanError) || selectedItems.length === 0}
                  onClick={() => void handleBuryNow()}
                >
                  {busyAction === "bury"
                    ? t("radar.working")
                    : isRecycleMode
                      ? t("radar.actionBuryRecycle")
                      : t("radar.actionBury")}
                </Button>
              ) : null}
            </div>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}

function RadarRow({
  item,
  revealLabel,
  checked,
  disabled,
  onToggle,
  onReveal,
}: {
  item: SpaceRadarItem;
  revealLabel: string;
  checked: boolean;
  disabled: boolean;
  onToggle: () => void;
  onReveal?: () => void;
}) {
  const { name, folder } = splitPath(item.path);
  const Icon = item.isDir ? Folder : File;
  const appLabel = appSourceLabel(item.appKey);
  const isExtracted = item.reason === "extracted_archive";
  return (
    <li className={`radar-row${checked ? " selected" : ""}`} onClick={onToggle}>
      <input
        type="checkbox"
        checked={checked}
        disabled={disabled}
        aria-label={t("select", name)}
        onChange={onToggle}
        onClick={(e) => e.stopPropagation()}
        onKeyDown={(e) => {
          if (e.key === "Enter" && !disabled) {
            e.preventDefault();
            onToggle();
          }
        }}
      />
      <span className="radar-row-icon"><Icon size={16} aria-hidden /></span>
      <div className="radar-row-main">
        <span className="radar-row-name" title={item.path}>{name}</span>
        <div className="radar-row-sub">
          {appLabel ? (
            <span className="radar-badge app">{appLabel}</span>
          ) : (
            <span className={`radar-badge${item.category === "temp" ? " temp" : ""}`}>
              {categoryLabel(item.category)}
            </span>
          )}
          {isExtracted ? (
            <span className="radar-badge extracted">{t("radar.reason.extracted")}</span>
          ) : null}
          {folder ? <span className="radar-row-dir" title={folder}>{folder}</span> : null}
        </div>
      </div>
      <div className="radar-row-metrics">
        <span className="radar-row-size">{bytes(item.size)}</span>
        <span className="radar-row-age">{t("radar.ageDays", item.ageDays)}</span>
      </div>
      {onReveal ? (
        <button
          type="button"
          className="radar-reveal-btn"
          title={revealLabel}
          aria-label={revealLabel}
          onClick={(e) => {
            e.stopPropagation();
            onReveal();
          }}
        >
          <FolderOpen size={14} aria-hidden />
        </button>
      ) : (
        <span />
      )}
    </li>
  );
}
