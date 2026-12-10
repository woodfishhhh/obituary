// The paused, new-version and automatic-registration notices: small chips each shell puts in its own
// top bar (or sidebar), so they never cover the page. Placement B in
// docs/playground/notice-placement.html, chosen by the owner on 2026-11-14.
import { ArrowUpCircle, BarChart3, Inbox, PauseCircle, X } from "lucide-react";
import { lazy, Suspense, useCallback, useEffect, useRef, useState } from "react";
import { useApi } from "./api";
import "./components/MonthlyReviewModal.css";
import { useLoad } from "./hooks";
import { t } from "./i18n";
import { createRequestTracker, parseMonthKey } from "./monthly_review";
import { skippedUpdate, skipUpdate } from "./prefs";
import type { ShellProps } from "./shell";
import type { MonthlyReviewState } from "./types";
import { useToast } from "./ui";

const MonthlyReviewModal = lazy(() => import("./components/MonthlyReviewModal"));

export default function Notices({ page, setPage, summary: s, refresh }: Pick<ShellProps, "page" | "setPage" | "summary" | "refresh">) {
  return (
    <div className="notices">
      {s?.paused ? <PausedChip onResumed={refresh} /> : null}
      {s?.autoMode && (page === "upcoming" || page === "horizon") ? <AutoChip mode={s.autoMode} onView={() => setPage("settings", { tab: "advanced", section: "proposal-mode" })} /> : null}
      <MonthlyChip />
      {page !== "settings" ? <UpdateChip onView={() => setPage("settings", { tab: "about", section: "about" })} /> : null}
    </div>
  );
}

// Pure-local monthly review entry: deferred past first paint so cold start
// never contends with Summary/Upcoming. Shows at most one quiet inline chip
// per month when the previous completed month has activity and reminders are
// enabled, or a minimal icon button for on-demand inspection.
function MonthlyChip() {
  const api = useApi();
  const [state, setState] = useState<MonthlyReviewState | null>(null);
  const [open, setOpen] = useState(false);
  const reqTrackerRef = useRef(createRequestTracker());
  const dismissedKeysRef = useRef(new Set<string>());

  const applyLocalDismissal = useCallback((res: MonthlyReviewState): MonthlyReviewState => {
    if (res.bannerMonthKey && dismissedKeysRef.current.has(res.bannerMonthKey)) {
      return { ...res, shouldShowBanner: false, dismissedMonth: res.bannerMonthKey };
    }
    return res;
  }, []);

  useEffect(() => {
    if (!api.LatestMonthlyReview) return;
    let active = true;
    const tracker = reqTrackerRef.current;
    const seq = tracker.next();
    const timer = setTimeout(() => {
      api.LatestMonthlyReview?.().then((res) => {
        if (!active || !tracker.isCurrent(seq)) return;
        setState(applyLocalDismissal(res));
      }, () => {});
    }, 150);
    return () => {
      active = false;
      tracker.invalidate();
      clearTimeout(timer);
    };
  }, [api, applyLocalDismissal]);

  const handleStateChange = useCallback((next: MonthlyReviewState) => {
    reqTrackerRef.current.invalidate();
    setState(applyLocalDismissal(next));
  }, [applyLocalDismissal]);

  if (!api.LatestMonthlyReview) return null;

  const bannerKey = state?.bannerMonthKey ?? "";
  const bannerParsed = parseMonthKey(bannerKey);
  const showBanner = Boolean(state?.shouldShowBanner && bannerParsed);

  async function dismissBanner() {
    if (!bannerKey) return;
    // Immediately hide locally and invalidate any in-flight LatestMonthlyReview
    // so a stale response can never resurrect the dismissed chip.
    dismissedKeysRef.current.add(bannerKey);
    const seq = reqTrackerRef.current.next();
    setState((prev) => (prev ? { ...prev, shouldShowBanner: false, dismissedMonth: bannerKey } : prev));
    if (!api.DismissMonthlyBanner) return;
    try {
      const next = await api.DismissMonthlyBanner(bannerKey);
      if (reqTrackerRef.current.isCurrent(seq)) {
        setState(applyLocalDismissal(next));
      }
    } catch {
      // Already hidden locally.
    }
  }

  function openModal() {
    setOpen(true);
    if (showBanner && bannerKey) {
      void dismissBanner();
    }
  }

  return (
    <>
      {showBanner && bannerParsed ? (
        <span className="notice-chip monthly" role="status" title={t("monthly.bannerTitle", bannerKey)}>
          <BarChart3 className="notice-icon" aria-hidden />
          <button type="button" className="notice-act" onClick={openModal}>
            {t("monthly.bannerChip", bannerParsed.month)}
          </button>
          <button
            type="button"
            className="notice-x"
            aria-label={t("monthly.bannerDismiss")}
            title={t("monthly.bannerDismiss")}
            onClick={() => void dismissBanner()}
          >
            <X aria-hidden />
          </button>
        </span>
      ) : (
        <button
          type="button"
          className="notice-chip monthly-trigger"
          aria-label={t("monthly.openBtn")}
          title={t("monthly.openBtn")}
          onClick={openModal}
        >
          <BarChart3 className="notice-icon" aria-hidden />
          <span className="monthly-trigger-label">{t("monthly.openBtn")}</span>
        </button>
      )}
      {open ? (
        <Suspense fallback={null}>
          <MonthlyReviewModal
            open={open}
            onOpenChange={setOpen}
            initialState={state}
            onStateChange={handleStateChange}
          />
        </Suspense>
      ) : null}
    </>
  );
}

// A newer release, until the user opens Settings or skips that version. The
// tray item for it opens this window, so the window says it too.
function UpdateChip({ onView }: { onView: () => void }) {
  const api = useApi();
  const [skipped, setSkipped] = useState(skippedUpdate);
  const { data } = useLoad(() => (api.Update ? api.Update() : Promise.resolve(null)), [api]);
  if (!data?.newer || !data.latest || data.latest === skipped) return null;
  const latest = data.latest;
  return (
    <span className="notice-chip update" role="status" title={t("upd.banner", latest)}>
      <ArrowUpCircle className="notice-icon" aria-hidden />
      <span className="notice-text">{t("upd.chip", latest)}</span>
      <button type="button" className="notice-act" onClick={onView}>{t("upd.bannerView")}</button>
      <button type="button" className="notice-x" aria-label={t("upd.bannerSkip")} title={t("upd.bannerSkip")} onClick={() => { skipUpdate(latest); setSkipped(latest); }}><X aria-hidden /></button>
    </span>
  );
}

// The home page says whether anything goes in by itself, so a file that
// shows up there is never a surprise; Settings switches it.
function AutoChip({ mode, onView }: { mode: string; onView: () => void }) {
  const off = mode === "off";
  const title = off ? t("auto.off") : t("auto.on", t(`dec.mode.${mode as "tiered" | "auto" | "ask"}`));
  return (
    <button type="button" className={`notice-chip auto${off ? "" : " on"}`} title={title} aria-label={title} onClick={onView}>
      <Inbox className="notice-icon" aria-hidden />
      <span className="notice-text">{off ? t("auto.chipOff") : t("auto.chipOn")}</span>
    </button>
  );
}

// While clean-up is paused, every page says so: countdowns alone would
// suggest things are still being buried on time.
function PausedChip({ onResumed }: { onResumed: () => void }) {
  const api = useApi();
  const toast = useToast();
  async function resume() {
    try {
      const plan = await api.PlanPause(false);
      if (plan.changes.length) await api.ApplyPlan(plan.id);
      onResumed();
    } catch (error) {
      toast(String(error), "error");
    }
  }
  return (
    <span className="notice-chip paused" role="status" title={t("pause.banner")}>
      <PauseCircle className="notice-icon" aria-hidden />
      <span className="notice-text">{t("pause.chip")}</span>
      <button type="button" className="notice-act" onClick={resume}>{t("pause.resume")}</button>
    </span>
  );
}
