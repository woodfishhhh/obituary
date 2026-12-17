import * as Dialog from "@radix-ui/react-dialog";
import { Check, ChevronLeft, ChevronRight, Copy, Download, FileCode2, ShieldCheck, X } from "lucide-react";
import { useEffect, useMemo, useRef, useState } from "react";
import { errorText, useApi } from "../api";
import { sizeUnit, useSizeUnitChoice } from "../bytes";
import { lang, t } from "../i18n";
import {
  BLOB_REVOKE_DELAY_MS,
  buildMonthlyCardSvg,
  createRequestTracker,
  formatMonthlyShareText,
  mergeMonthlyPrefsState,
  monthlyFontStackFor,
  parseMonthKey,
  sanitizeMonthlyReview,
  type MonthlyCardLabels,
} from "../monthly_review";
import type { MonthlyCategoryKey, MonthlyReviewState } from "../types";
import { Button, Skeleton, useFrame, useToast } from "../ui";
import "./MonthlyReviewModal.css";

async function copyTextLocal(text: string): Promise<boolean> {
  if (typeof window !== "undefined" && window.runtime?.ClipboardSetText) {
    try {
      const ok = await window.runtime.ClipboardSetText(text);
      if (ok !== false) return true;
    } catch {
      // Fall back to navigator.clipboard below.
    }
  }
  if (typeof navigator !== "undefined" && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text);
      return true;
    } catch {
      // Fall back to textarea selection below.
    }
  }
  if (typeof document === "undefined") return false;
  const el = document.createElement("textarea");
  el.value = text;
  el.setAttribute("readonly", "");
  el.style.position = "fixed";
  el.style.opacity = "0";
  document.body.appendChild(el);
  el.select();
  let ok = false;
  try {
    ok = document.execCommand("copy");
  } catch {
    ok = false;
  }
  document.body.removeChild(el);
  return ok;
}

function triggerLocalDownload(url: string, filename: string, revoke: boolean) {
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  if (revoke) setTimeout(() => URL.revokeObjectURL(url), BLOB_REVOKE_DELAY_MS);
}

function downloadSvgLocal(svgMarkup: string, monthKey: string) {
  const blob = new Blob([svgMarkup], { type: "image/svg+xml;charset=utf-8" });
  triggerLocalDownload(URL.createObjectURL(blob), `filetomb-monthly-${monthKey}.svg`, true);
}

function buildLabels(year: number, month: number): MonthlyCardLabels {
  const language = lang();
  const monthLabel = t("monthly.monthLabel", year, month);
  return {
    brandTitle: language === "zh" || language === "zh-TW" ? "文件墓碑 FileTomb" : "FileTomb",
    monthLabel,
    headline: t("monthly.cardHeadline", monthLabel),
    tagline: t("monthly.cardTagline"),
    subtitle: t("monthly.subtitle"),
    freedLabel: t("monthly.freed"),
    recoverableLabel: t("monthly.recoverable"),
    trackedLabel: t("monthly.tracked"),
    buriedLabel: t("monthly.buried"),
    sparedLabel: t("monthly.spared"),
    categoriesTitle: t("monthly.categoriesTitle"),
    categoriesEmpty: t("monthly.categoriesEmpty"),
    emptyTitle: t("monthly.emptyTitle", monthLabel),
    emptyDesc: t("monthly.emptyDesc"),
    itemCount: (n: number) => t("monthly.itemCount", n),
    categoryLabel: (key: MonthlyCategoryKey) => t(`monthly.cat.${key}`),
    shareText: (ml, freed, tracked, spared) => t("monthly.shareText", ml, freed, tracked, spared),
    shareTextEmpty: (ml) => t("monthly.shareTextEmpty", ml),
    fontFamily: monthlyFontStackFor(language),
  };
}

export default function MonthlyReviewModal({
  open,
  onOpenChange,
  initialState,
  onStateChange,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  initialState?: MonthlyReviewState | null;
  onStateChange?: (next: MonthlyReviewState) => void;
}) {
  const api = useApi();
  const frame = useFrame();
  const toast = useToast();
  const [state, setState] = useState<MonthlyReviewState | null>(initialState ?? null);
  const [loading, setLoading] = useState(false);
  const [savingPref, setSavingPref] = useState(false);
  const [exporting, setExporting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [copied, setCopied] = useState(false);
  const [fallbackText, setFallbackText] = useState<string | null>(null);

  const reqTrackerRef = useRef(createRequestTracker());
  const openRef = useRef(open);
  openRef.current = open;
  const copyTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    return () => {
      reqTrackerRef.current.invalidate();
      if (copyTimerRef.current !== null) {
        clearTimeout(copyTimerRef.current);
        copyTimerRef.current = null;
      }
    };
  }, []);

  // Merge preference updates from parent without clobbering the user's selected month.
  useEffect(() => {
    if (!initialState) return;
    setState((prev) => (prev ? mergeMonthlyPrefsState(prev, initialState) : initialState));
  }, [initialState]);

  useEffect(() => {
    if (!open) {
      reqTrackerRef.current.invalidate();
      if (copyTimerRef.current !== null) {
        clearTimeout(copyTimerRef.current);
        copyTimerRef.current = null;
      }
      setLoading(false);
      setCopied(false);
      setFallbackText(null);
      setError(null);
      return;
    }
    if (!api.LatestMonthlyReview) return;
    const seq = reqTrackerRef.current.next();
    setLoading(true);
    setError(null);
    api.LatestMonthlyReview()
      .then((next) => {
        if (!openRef.current || !reqTrackerRef.current.isCurrent(seq)) return;
        setState(next);
        onStateChange?.(next);
      })
      .catch((err) => {
        if (openRef.current && reqTrackerRef.current.isCurrent(seq)) {
          setError(errorText(err));
        }
      })
      .finally(() => {
        if (openRef.current && reqTrackerRef.current.isCurrent(seq)) {
          setLoading(false);
        }
      });
  }, [open, api, onStateChange]);

  const displaySizeUnit = useSizeUnitChoice()?.unit ?? sizeUnit();
  const cleanReview = useMemo(() => (state ? sanitizeMonthlyReview(state.review) : null), [state]);
  const labels = useMemo(
    () => (cleanReview ? buildLabels(cleanReview.year, cleanReview.month) : null),
    [cleanReview],
  );
  const svgMarkup = useMemo(
    () => (cleanReview && labels ? buildMonthlyCardSvg(cleanReview, labels) : ""),
    [cleanReview, labels, displaySizeUnit],
  );
  const svgDataUri = useMemo(
    () => (svgMarkup ? `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svgMarkup)}` : ""),
    [svgMarkup],
  );
  const shareText = useMemo(
    () => (cleanReview && labels ? formatMonthlyShareText(cleanReview, labels) : ""),
    [cleanReview, labels, displaySizeUnit],
  );

  async function selectMonth(monthKey?: string) {
    if (!monthKey || !api.MonthlyReview) return;
    const parsed = parseMonthKey(monthKey);
    if (!parsed) return;
    const seq = reqTrackerRef.current.next();
    setLoading(true);
    setError(null);
    try {
      const next = await api.MonthlyReview(parsed.year, parsed.month);
      if (!openRef.current || !reqTrackerRef.current.isCurrent(seq)) return;
      setState(next);
      onStateChange?.(next);
    } catch (err) {
      if (openRef.current && reqTrackerRef.current.isCurrent(seq)) {
        setError(errorText(err));
      }
    } finally {
      if (openRef.current && reqTrackerRef.current.isCurrent(seq)) {
        setLoading(false);
      }
    }
  }

  async function toggleReminder() {
    if (!state || !api.SetMonthlyReminderEnabled || savingPref) return;
    setSavingPref(true);
    try {
      const next = await api.SetMonthlyReminderEnabled(!state.reminderEnabled);
      if (!openRef.current) return;
      // Preserve the month currently being inspected; only update preference fields.
      setState((prev) => mergeMonthlyPrefsState(prev, next));
      onStateChange?.(next);
      toast(next.reminderEnabled ? t("monthly.reminderEnabled") : t("monthly.reminderMuted"));
    } catch (err) {
      if (openRef.current) toast(errorText(err), "error");
    } finally {
      setSavingPref(false);
    }
  }

  async function handleCopyText() {
    if (!shareText) return;
    const ok = await copyTextLocal(shareText);
    if (!openRef.current) return;
    if (ok) {
      setCopied(true);
      setFallbackText(null);
      toast(t("monthly.copiedText"));
      if (copyTimerRef.current !== null) clearTimeout(copyTimerRef.current);
      copyTimerRef.current = setTimeout(() => {
        copyTimerRef.current = null;
        if (openRef.current) setCopied(false);
      }, 2000);
    } else {
      setFallbackText(shareText);
      toast(t("monthly.copyFallback"), "error");
    }
  }

  function handleSaveSvg() {
    if (exporting || !svgMarkup || !cleanReview) return;
    setExporting(true);
    try {
      downloadSvgLocal(svgMarkup, cleanReview.monthKey);
      toast(t("monthly.savedSvg"));
    } catch {
      toast(t("monthly.saveFailed"), "error");
    } finally {
      setExporting(false);
    }
  }

  async function handleSavePng() {
    if (exporting || !svgDataUri || !svgMarkup || !cleanReview) return;
    setExporting(true);
    try {
      const img = new Image();
      await new Promise<void>((resolve, reject) => {
        img.onload = () => resolve();
        img.onerror = () => reject(new Error("svg render failed"));
        img.src = svgDataUri;
      });
      const scale = 2;
      const canvas = document.createElement("canvas");
      canvas.width = 720 * scale;
      canvas.height = 456 * scale;
      const ctx = canvas.getContext("2d");
      if (!ctx) throw new Error("canvas unavailable");
      ctx.scale(scale, scale);
      ctx.drawImage(img, 0, 0, 720, 456);
      if (canvas.toBlob) {
        await new Promise<void>((resolve, reject) => {
          canvas.toBlob((blob) => {
            if (!blob) {
              reject(new Error("empty png blob"));
              return;
            }
            triggerLocalDownload(URL.createObjectURL(blob), `filetomb-monthly-${cleanReview.monthKey}.png`, true);
            resolve();
          }, "image/png");
        });
      } else {
        triggerLocalDownload(canvas.toDataURL("image/png"), `filetomb-monthly-${cleanReview.monthKey}.png`, false);
      }
      if (openRef.current) toast(t("monthly.savedPng"));
    } catch {
      // Gracefully fall back to pure-local SVG download when Canvas PNG export fails.
      try {
        downloadSvgLocal(svgMarkup, cleanReview.monthKey);
        if (openRef.current) toast(t("monthly.savedSvg"));
      } catch {
        if (openRef.current) toast(t("monthly.saveFailed"), "error");
      }
    } finally {
      setExporting(false);
    }
  }

  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      <Dialog.Portal container={frame ?? undefined}>
        <Dialog.Overlay className="overlay" />
        <Dialog.Content className="dialog monthly-dialog" aria-describedby={undefined}>
          <div className="monthly-head">
            <div className="monthly-title-wrap">
              <Dialog.Title asChild><h3>{t("monthly.title")}</h3></Dialog.Title>
              <span className="monthly-privacy">
                <ShieldCheck size={13} aria-hidden />
                {t("monthly.subtitle")}
              </span>
            </div>
            <Dialog.Close asChild>
              <Button kind="ghost" icon={X} aria-label={t("close")} title={t("close")} />
            </Dialog.Close>
          </div>

          {cleanReview && labels ? (
            <div className="monthly-nav">
              <button
                type="button"
                className="monthly-nav-btn"
                aria-label={t("monthly.prevMonth")}
                title={t("monthly.prevMonth")}
                disabled={!cleanReview.prevMonthKey}
                onClick={() => void selectMonth(cleanReview.prevMonthKey)}
              >
                <ChevronLeft size={16} aria-hidden />
              </button>
              <span className="monthly-nav-label">{labels.monthLabel}</span>
              <button
                type="button"
                className="monthly-nav-btn"
                aria-label={t("monthly.nextMonth")}
                title={t("monthly.nextMonth")}
                disabled={!cleanReview.nextMonthKey}
                onClick={() => void selectMonth(cleanReview.nextMonthKey)}
              >
                <ChevronRight size={16} aria-hidden />
              </button>
            </div>
          ) : null}

          {error ? <div className="notice error">{t("monthly.loadError", error)}</div> : null}

          {loading && !cleanReview ? (
            <Skeleton />
          ) : cleanReview && labels ? (
            <>
              {cleanReview.isEmpty ? (
                <div className="monthly-empty">
                  <strong>{labels.emptyTitle}</strong>
                  <p>{labels.emptyDesc}</p>
                </div>
              ) : null}

              <div className="monthly-card-frame">
                <img src={svgDataUri} alt={t("monthly.cardPreviewAlt", labels.monthLabel)} />
              </div>

              {cleanReview.freedBytesEstimated && cleanReview.freedBytes > 0 ? (
                <p className="monthly-note">{t("monthly.freedEstimated")}</p>
              ) : null}

              {state && api.SetMonthlyReminderEnabled ? (
                <div className="monthly-reminder-row">
                  <div className="monthly-reminder-copy">
                    <strong>{t("monthly.reminderLabel")}</strong>
                    <span>{t("monthly.reminderDesc")}</span>
                  </div>
                  <button
                    type="button"
                    role="switch"
                    className="switch"
                    aria-checked={state.reminderEnabled}
                    aria-label={t("monthly.reminderLabel")}
                    disabled={savingPref}
                    onClick={() => void toggleReminder()}
                  />
                </div>
              ) : null}

              {fallbackText ? (
                <div className="monthly-fallback">
                  <span className="hint">{t("monthly.copyFallback")}</span>
                  <textarea
                    className="input"
                    readOnly
                    rows={3}
                    value={fallbackText}
                    onFocus={(e) => e.currentTarget.select()}
                  />
                </div>
              ) : null}

              <div className="monthly-actions">
                <Button icon={copied ? Check : Copy} onClick={handleCopyText}>
                  {t("monthly.copyText")}
                </Button>
                <Button icon={FileCode2} disabled={exporting} onClick={handleSaveSvg}>
                  {t("monthly.saveSvg")}
                </Button>
                <Button kind="primary" icon={Download} disabled={exporting} onClick={() => void handleSavePng()}>
                  {t("monthly.savePng")}
                </Button>
              </div>
            </>
          ) : null}
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
