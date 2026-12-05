import * as Dialog from "@radix-ui/react-dialog";
import {
  Archive,
  Clock,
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
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { errorText, useApi } from "../api";
import { bytes, splitPath } from "../format";
import { useRefresh } from "../hooks";
import { t } from "../i18n";
import type { SpaceRadarCategory, SpaceRadarItem, SpaceRadarReport } from "../types";
import { Button, Empty, useBatch, useFrame, useResurrectReport, useToast } from "../ui";
import { countRenamedResurrections } from "../variants/calendar/selection";
import "./SpaceRadarModal.css";

type FilterCategory = "all" | SpaceRadarCategory;

const CATEGORIES: FilterCategory[] = ["all", "installers", "archives", "large", "screenshots", "temp"];

function categoryLabel(cat: FilterCategory): string {
  switch (cat) {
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

export default function SpaceRadarModal({
  open,
  onOpenChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}) {
  const api = useApi();
  const frame = useFrame();
  const toast = useToast();
  const reportBatch = useBatch();
  const resurrected = useResurrectReport();
  const { bump } = useRefresh();

  const [includeTemp, setIncludeTemp] = useState(false);
  const [category, setCategory] = useState<FilterCategory>("all");
  const [report, setReport] = useState<SpaceRadarReport | null>(null);
  const [scanning, setScanning] = useState(false);
  const [scanError, setScanError] = useState<string | null>(null);
  const [selected, setSelected] = useState<Set<string>>(() => new Set());
  const [busyAction, setBusyAction] = useState<"expire" | "bury" | null>(null);
  const seqRef = useRef(0);

  const runScan = useCallback(async (withTemp: boolean) => {
    if (!api.ScanSpaceRadar) return;
    const seq = ++seqRef.current;
    setScanning(true);
    setScanError(null);
    try {
      const next = await api.ScanSpaceRadar({ includeTemp: withTemp });
      if (seq !== seqRef.current) return;
      setReport(next);
      setSelected(new Set());
    } catch (err) {
      if (seq !== seqRef.current) return;
      setScanError(errorText(err) || t("radar.scanError"));
    } finally {
      if (seq === seqRef.current) setScanning(false);
    }
  }, [api]);

  useEffect(() => {
    if (!open) return;
    setCategory("all");
    void runScan(includeTemp);
  }, [open, includeTemp, runScan]);

  const items = report?.items ?? [];
  const visibleItems = useMemo(
    () => (category === "all" ? items : items.filter((it) => it.category === category)),
    [items, category],
  );

  const selectedItems = useMemo(
    () => items.filter((it) => selected.has(it.path)),
    [items, selected],
  );
  const selectedBytes = useMemo(
    () => selectedItems.reduce((sum, it) => sum + it.size, 0),
    [selectedItems],
  );
  const allVisibleSelected = visibleItems.length > 0 && visibleItems.every((it) => selected.has(it.path));

  function toggleOne(path: string) {
    if (busyAction) return;
    setSelected((prev) => {
      const next = new Set(prev);
      if (next.has(path)) next.delete(path);
      else next.add(path);
      return next;
    });
  }

  function toggleVisible() {
    if (busyAction || !visibleItems.length) return;
    setSelected((prev) => {
      const next = new Set(prev);
      if (allVisibleSelected) {
        for (const it of visibleItems) next.delete(it.path);
      } else {
        for (const it of visibleItems) next.add(it.path);
      }
      return next;
    });
  }

  function pruneProcessed(donePaths: Set<string>) {
    if (!donePaths.size) return;
    setReport((prev) => {
      if (!prev) return prev;
      const remaining = prev.items.filter((it) => !donePaths.has(it.path));
      const categories: SpaceRadarReport["categories"] = {
        installers: { count: 0, bytes: 0 },
        archives: { count: 0, bytes: 0 },
        large: { count: 0, bytes: 0 },
        screenshots: { count: 0, bytes: 0 },
        temp: { count: 0, bytes: 0 },
      };
      let totalBytes = 0;
      for (const it of remaining) {
        totalBytes += it.size;
        categories[it.category].count += 1;
        categories[it.category].bytes += it.size;
      }
      return {
        ...prev,
        items: remaining,
        totalCount: remaining.length,
        totalBytes,
        categories,
      };
    });
    setSelected((prev) => {
      const next = new Set(prev);
      for (const p of donePaths) next.delete(p);
      return next;
    });
  }

  async function handleSetLifespan() {
    if (!api.Add || busyAction || !selectedItems.length) return;
    const paths = selectedItems.map((it) => it.path);
    setBusyAction("expire");
    try {
      const reply = await api.Add(paths, "7d", t("radar.note"));
      bump();
      const donePaths = new Set<string>();
      for (const r of reply.results ?? []) {
        if (!r.error && !r.protected) donePaths.add(r.ref);
      }
      pruneProcessed(donePaths);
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
      setBusyAction(null);
    }
  }

  async function handleBuryNow() {
    if (!api.BuryPaths || busyAction || !selectedItems.length) return;
    const paths = selectedItems.map((it) => it.path);
    setBusyAction("bury");
    try {
      const reply = await api.BuryPaths(paths, t("radar.note"));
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
      pruneProcessed(donePaths);
      const doneCount = reply.buriedCount + reply.recycledCount;
      const skipped = reply.protectedCount + reply.failedCount;
      if (skipped === 0 && !reply.error && reply.buriedIds?.length) {
        const ids = reply.buriedIds;
        toast(t("radar.buriedToast", ids.length), "", {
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
        });
      } else if (doneCount > 0 && skipped > 0) {
        toast(t("radar.partialToast", doneCount, skipped));
      } else if (doneCount > 0) {
        toast(t("radar.buriedToast", doneCount));
      } else {
        toast(reply.error || t("radar.partialToast", 0, skipped), "error");
      }
    } catch (err) {
      toast(errorText(err), "error");
    } finally {
      setBusyAction(null);
    }
  }

  function countFor(cat: FilterCategory): number {
    if (!report) return 0;
    if (cat === "all") return report.totalCount;
    return report.categories?.[cat]?.count ?? 0;
  }

  const busy = scanning || busyAction !== null;

  return (
    <Dialog.Root open={open} onOpenChange={(next) => { if (!busyAction) onOpenChange(next); }}>
      <Dialog.Portal container={frame ?? undefined}>
        <Dialog.Overlay className="overlay" />
        <Dialog.Content className="dialog radar-dialog" aria-describedby="radar-sub">
          <div className="radar-head">
            <div className="radar-title-wrap">
              <div className="radar-title-row">
                <span className="radar-title-icon"><Radar size={15} aria-hidden /></span>
                <Dialog.Title asChild><h3>{t("radar.title")}</h3></Dialog.Title>
              </div>
              <p id="radar-sub" className="radar-sub">{t("radar.subtitle")}</p>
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
                <Button kind="ghost" icon={X} disabled={busyAction !== null} aria-label={t("close")} title={t("close")} />
              </Dialog.Close>
            </div>
          </div>

          <div className="radar-controls">
            <div className="radar-summary-bar">
              <span className="radar-summary-main">
                {scanning
                  ? t("radar.scanning")
                  : report && report.totalCount > 0
                    ? t("radar.summary", report.totalCount, bytes(report.totalBytes))
                    : t("radar.summaryClean")}
              </span>
              {report && !scanning ? (
                <span className="radar-meta">{t("radar.meta", report.scannedEntries, report.durationMs)}</span>
              ) : null}
            </div>

            {report?.truncated && !scanning ? (
              <div className="radar-truncated" role="status">
                <Info size={14} aria-hidden />
                <span>{t("radar.truncated", report.scannedEntries)}</span>
              </div>
            ) : null}

            <label className="radar-temp-opt">
              <input
                type="checkbox"
                checked={includeTemp}
                disabled={busy}
                onChange={(e) => setIncludeTemp(e.target.checked)}
              />
              <span className="radar-temp-copy">
                <span className="radar-temp-title">{t("radar.includeTemp")}</span>
                <span className="radar-temp-hint">{t("radar.includeTempHint")}</span>
              </span>
            </label>

            <div className="radar-tabs" role="group" aria-label={t("radar.title")}>
              {CATEGORIES.map((cat) => (
                <button
                  key={cat}
                  type="button"
                  className="radar-tab"
                  aria-pressed={category === cat}
                  disabled={scanning}
                  onClick={() => setCategory(cat)}
                >
                  <span>{categoryLabel(cat)}</span>
                  <span className="radar-tab-count">{countFor(cat)}</span>
                </button>
              ))}
            </div>
          </div>

          {!scanning && !scanError && visibleItems.length > 0 ? (
            <div className="radar-select-bar">
              <div className="radar-select-actions">
                <button type="button" className="radar-link-btn" disabled={busyAction !== null} onClick={toggleVisible}>
                  {allVisibleSelected ? t("radar.clearVisible") : t("radar.selectVisible")}
                </button>
                {selectedItems.length > 0 ? (
                  <button
                    type="button"
                    className="radar-link-btn"
                    disabled={busyAction !== null}
                    onClick={() => setSelected(new Set())}
                  >
                    {t("clearSelection")}
                  </button>
                ) : null}
              </div>
              <span>
                {selectedItems.length > 0
                  ? t("radar.selectedSummary", selectedItems.length, bytes(selectedBytes))
                  : ""}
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
                  <Button kind="primary" onClick={() => setIncludeTemp(true)}>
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
                    checked={selected.has(item.path)}
                    disabled={busyAction !== null}
                    onToggle={() => toggleOne(item.path)}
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
              <span>{t("radar.safetyNote")}</span>
            </span>
            <div className="radar-foot-actions">
              {api.Add ? (
                <Button
                  icon={Clock}
                  disabled={busy || selectedItems.length === 0}
                  onClick={() => void handleSetLifespan()}
                >
                  {busyAction === "expire" ? t("radar.working") : t("radar.actionExpire7d")}
                </Button>
              ) : null}
              {api.BuryPaths ? (
                <Button
                  kind="gold"
                  icon={Archive}
                  disabled={busy || selectedItems.length === 0}
                  onClick={() => void handleBuryNow()}
                >
                  {busyAction === "bury" ? t("radar.working") : t("radar.actionBury")}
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
  checked,
  disabled,
  onToggle,
  onReveal,
}: {
  item: SpaceRadarItem;
  checked: boolean;
  disabled: boolean;
  onToggle: () => void;
  onReveal?: () => void;
}) {
  const { name, folder } = splitPath(item.path);
  const Icon = item.isDir ? Folder : File;
  return (
    <li className={`radar-row${checked ? " selected" : ""}`} onClick={onToggle}>
      <input
        type="checkbox"
        checked={checked}
        disabled={disabled}
        aria-label={t("select", name)}
        onChange={onToggle}
        onClick={(e) => e.stopPropagation()}
      />
      <span className="radar-row-icon"><Icon size={16} aria-hidden /></span>
      <div className="radar-row-main">
        <span className="radar-row-name" title={item.path}>{name}</span>
        <div className="radar-row-sub">
          <span className={`radar-badge${item.category === "temp" ? " temp" : ""}`}>
            {categoryLabel(item.category)}
          </span>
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
          title={t("showInFolder")}
          aria-label={t("showInFolder")}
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
