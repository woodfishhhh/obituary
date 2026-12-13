import { Camera, Check, Download, FolderInput, FolderOpen, Loader2, Monitor, Pencil, Plus, ShieldCheck, Trash2, X } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { errorText, useApi } from "../api";
import { lifespanText, when } from "../format";
import { useRefresh } from "../hooks";
import { t } from "../i18n";
import type { Settings as SettingsData, WatchPolicy, WatchScanStatus } from "../types";
import { Button, useConfirm, useNavigate, useToast } from "../ui";
import {
  classifyWatchSaveToast,
  DEFAULT_RECURSIVE_MAX_DEPTH,
  DEFAULT_RECURSIVE_MAX_ITEMS,
  effectiveCleanEmptyDirs,
  effectiveMaxDepth,
  effectiveMaxItems,
  effectiveWatchScope,
  HARD_RECURSIVE_MAX_DEPTH,
  HARD_RECURSIVE_MAX_ITEMS,
  isWatchScopeWidening,
  needsWatchReapplyConfirm,
  parseWatchScopeInputs,
  watchScopeEqual,
  WATCH_SCOPE_RECURSIVE,
  WATCH_SCOPE_TOP_LEVEL,
} from "../watch_filter";
import WatchFilterEditor, {
  draftToWatchFilters,
  emptyWatchFilterDraft,
  hasAnyWatchFilter,
  isWatchFilterWidening,
  policyToFilterDraft,
  policyToFilters,
  WatchFilterBadges,
  watchFiltersEqual,
  type WatchFilterDraft,
} from "./WatchFilterEditor";
import "./FolderPolicySection.css";
import SuggestedFoldersCard from "./SuggestedFoldersCard";

const watchActive = (p: WatchPolicy) => p.consent === undefined || (p.consent === "approved" && (p.approvedRev ?? 0) === (p.rev ?? 0));
const ages = (): [string, string][] => [["first-seen", t("set.age.firstSeen")], ["modified", t("set.age.modified")]];
const EMPTY_SCANS: WatchScanStatus[] = [];

function normPath(p?: string) {
  return (p ?? "").trim().replace(/[\\/]+$/, "").toLowerCase();
}

function sameDir(a?: string, b?: string) {
  const na = normPath(a);
  const nb = normPath(b);
  return Boolean(na && nb && na === nb);
}

function matchesPolicyDir(p: WatchPolicy, target?: string) {
  if (!target) return false;
  if (sameDir(p.path, target)) return true;
  return Boolean(p.aliases?.some((alias) => sameDir(alias, target)));
}

function parseLifespan(raw: string): { count: string; unit: "h" | "d" | "w" } {
  const m = /^\s*(\d+)\s*([hdw])\s*$/i.exec(raw);
  if (m) {
    const unit = m[2].toLowerCase() as "h" | "d" | "w";
    return { count: m[1], unit };
  }
  return { count: "14", unit: "d" };
}

interface PresetDef {
  key: "downloads" | "desktop" | "screenshots";
  icon: typeof Download;
  title: string;
  desc: string;
  path?: string;
  defaultLifespan: string;
}

export default function FolderPolicySection({ s, policies, scans = EMPTY_SCANS }: { s: SettingsData; policies: WatchPolicy[]; scans?: WatchScanStatus[] }) {
  const api = useApi();
  const { bump } = useRefresh();
  const confirm = useConfirm();
  const navigate = useNavigate();
  const toast = useToast();

  const [busyKey, setBusyKey] = useState<string | null>(null);
  const [editingId, setEditingId] = useState<number | null>(null);
  const [editCount, setEditCount] = useState("14");
  const [editUnit, setEditUnit] = useState<"h" | "d" | "w">("d");
  const [editAge, setEditAge] = useState("first-seen");
  const [editFilters, setEditFilters] = useState<WatchFilterDraft>(emptyWatchFilterDraft);
  const [editScope, setEditScope] = useState(WATCH_SCOPE_TOP_LEVEL);
  const [editCleanEmpty, setEditCleanEmpty] = useState(false);
  const [editMaxDepth, setEditMaxDepth] = useState(String(DEFAULT_RECURSIVE_MAX_DEPTH));
  const [editMaxItems, setEditMaxItems] = useState(String(DEFAULT_RECURSIVE_MAX_ITEMS));
  const [applyExisting, setApplyExisting] = useState(false);
  const [savingId, setSavingId] = useState<number | null>(null);
  const [liveScans, setLiveScans] = useState<WatchScanStatus[]>(scans);

  useEffect(() => {
    setLiveScans(scans);
  }, [scans]);

  const hasScanning = liveScans.some((sc) => sc.state === "scanning");
  useEffect(() => {
    if (!hasScanning) return;
    let active = true;
    let inFlight = false;
    const poll = async () => {
      if (!active || inFlight) return;
      inFlight = true;
      try {
        const res = await api.Watches();
        if (!active) return;
        const next = res.scans ?? EMPTY_SCANS;
        setLiveScans(next);
        if (!next.some((sc) => sc.state === "scanning")) {
          bump();
        }
      } catch {
        // Ignore transient poll errors; next tick or user refresh recovers.
      } finally {
        inFlight = false;
      }
    };
    const timer = setInterval(() => { void poll(); }, 350);
    return () => {
      active = false;
      clearInterval(timer);
    };
  }, [api, bump, hasScanning]);

  function trackScan(scan?: WatchScanStatus) {
    if (!scan) return;
    setLiveScans((prev) => [...prev.filter((x) => x.policyId !== scan.policyId), scan]);
  }

  const presets: PresetDef[] = [
    {
      key: "downloads",
      icon: Download,
      title: t("set.preset.downloads"),
      desc: t("set.preset.downloadsDesc"),
      path: s.downloads,
      defaultLifespan: "30d",
    },
    {
      key: "desktop",
      icon: Monitor,
      title: t("set.preset.desktop"),
      desc: t("set.preset.desktopDesc"),
      path: s.desktop,
      defaultLifespan: "14d",
    },
    {
      key: "screenshots",
      icon: Camera,
      title: t("set.preset.screenshots"),
      desc: t("set.preset.screenshotsDesc"),
      path: s.screenshots,
      defaultLifespan: "30d",
    },
  ];

  function beginEdit(p: WatchPolicy) {
    const parsed = parseLifespan(p.lifespan);
    setEditingId(p.id);
    setEditCount(parsed.count);
    setEditUnit(parsed.unit);
    setEditAge(p.age === "modified" ? "modified" : "first-seen");
    setEditFilters(policyToFilterDraft(p));
    setEditScope(effectiveWatchScope(p));
    setEditCleanEmpty(effectiveCleanEmptyDirs(p));
    setEditMaxDepth(String(effectiveMaxDepth(p) || DEFAULT_RECURSIVE_MAX_DEPTH));
    setEditMaxItems(String(effectiveMaxItems(p) || DEFAULT_RECURSIVE_MAX_ITEMS));
    setApplyExisting(false);
  }

  async function enablePreset(preset: PresetDef) {
    if (!preset.path || busyKey) return;
    setBusyKey(preset.key);
    try {
      const fn = api.SetWatchApproved ?? api.SetWatch;
      const reply = await fn.call(api, preset.path, preset.defaultLifespan, "first-seen");
      if (reply.error) {
        toast(reply.error, "error");
        return;
      }
      trackScan(reply.scan);
      toast(reply.unchanged ? t("set.watchAlreadyActive") : t("set.preset.enabledToast", preset.title, lifespanText(preset.defaultLifespan)));
      bump();
    } catch (error) {
      toast(errorText(error), "error");
    } finally {
      setBusyKey(null);
    }
  }

  async function confirmReapplyIfNeeded(p: WatchPolicy, lifespan: string, age: string): Promise<"proceed" | "confirmed" | "cancel"> {
    if (!api.PreviewWatchReapply) return "proceed";
    const preview = await api.PreviewWatchReapply(p.id, lifespan, age);
    if (preview.error) {
      toast(preview.error, "error");
      return "cancel";
    }
    if (!needsWatchReapplyConfirm(preview)) return "proceed";
    const ok = await confirm({
      title: t("set.watchReapplyConfirmTitle"),
      body: (
        <>
          <p>{t("set.watchReapplyConfirmSummary", preview.affectedCount, preview.shortenedCount, preview.immediateCount)}</p>
          <p>{t("set.watchReapplyConfirmGuardrails")}</p>
          {preview.skippedCustomCount > 0 ? <p className="hint">{t("set.watchReapplyConfirmSkippedCustom", preview.skippedCustomCount)}</p> : null}
          {preview.skippedErrorCount > 0 ? <p className="hint">{t("set.watchReapplyConfirmSkippedError", preview.skippedErrorCount)}</p> : null}
        </>
      ),
      ok: t("set.watchReapplyConfirmOk"),
    });
    return ok ? "confirmed" : "cancel";
  }

  function showWatchSavedToast(timingChanged: boolean, wantReapply: boolean, lifespan: string, recalculatedCount = 0, skippedCustomCount = 0) {
    const span = lifespanText(lifespan);
    switch (classifyWatchSaveToast(timingChanged, wantReapply, recalculatedCount, skippedCustomCount)) {
      case "filters":
        toast(t("filter.savedToast"));
        return;
      case "newOnly":
        toast(t("set.watchUpdatedNewOnly", span));
        return;
      case "reapplied":
        toast(t("set.watchUpdatedReapplied", span, recalculatedCount));
        return;
      case "reappliedCustom":
        toast(t("set.watchUpdatedReappliedCustom", span, recalculatedCount, skippedCustomCount));
        return;
      case "reappliedNone":
        toast(t("set.watchUpdatedReappliedNone", span, skippedCustomCount));
    }
  }

  async function saveEdit(p: WatchPolicy) {
    const n = Math.max(1, Math.floor(Number(editCount) || 0));
    const lifespan = `${n}${editUnit}`;
    const parsed = draftToWatchFilters(editFilters);
    if (parsed.invalidDir) {
      toast(t("filter.invalidDir", parsed.invalidDir), "error");
      return;
    }
    if (parsed.invalidExt) {
      toast(t("filter.invalidExt", parsed.invalidExt), "error");
      return;
    }
    if (parsed.invalidSizeRange || !parsed.filters) {
      toast(t("filter.invalidSizeRange"), "error");
      return;
    }
    const nextScope = parseWatchScopeInputs(editScope, editMaxDepth, editMaxItems, editCleanEmpty);
    if (nextScope.errorKey) {
      toast(t(`set.${nextScope.errorKey}`), "error");
      return;
    }
    const oldFilters = policyToFilters(p);
    const nextFilters = parsed.filters;
    const filtersChanged = !watchFiltersEqual(oldFilters, nextFilters);
    const timingChanged = p.lifespan !== lifespan || p.age !== editAge;
    const scopeChanged = !watchScopeEqual(p, nextScope);
    const scopeWidening = scopeChanged && isWatchScopeWidening(p, nextScope);
    const active = watchActive(p);
    const widening = filtersChanged && isWatchFilterWidening(oldFilters, nextFilters);
    let widenConfirmed = false;
    if ((widening || scopeWidening) && active) {
      const ok = await confirm({
        title: t(scopeWidening ? "set.watchRecursiveChangeTitle" : "filter.widenTitle"),
        body: <p>{t(scopeWidening ? "set.watchRecursiveChangeBody" : "filter.widenBody")}</p>,
        ok: t(scopeWidening ? "set.watchRecursiveChangeConfirm" : "filter.widenConfirm"),
      });
      if (!ok) return;
      widenConfirmed = true;
    }
    const settingsChanged = timingChanged || filtersChanged || scopeChanged;
    const wantReapply = timingChanged && applyExisting && active;
    let reapplyConfirmed = false;
    if (wantReapply) {
      try {
        const decision = await confirmReapplyIfNeeded(p, lifespan, editAge);
        if (decision === "cancel") return;
        reapplyConfirmed = decision === "confirmed";
      } catch (error) {
        toast(errorText(error), "error");
        return;
      }
    }
    setSavingId(p.id);
    let committedStep = false;
    let latestScan: WatchScanStatus | undefined;
    let recalculatedCount = 0;
    let skippedCustomCount = 0;
    try {
      if (scopeChanged && !api.UpdateWatchWithOptions) {
        toast(t("set.watchRecursiveUnsupported"), "error");
        return;
      }
      if (api.UpdateWatchWithOptions) {
        const reply = await api.UpdateWatchWithOptions(p.id, {
          lifespan,
          age: editAge,
          filters: filtersChanged ? nextFilters : undefined,
          scope: scopeChanged ? nextScope.scope : undefined,
          cleanEmptyDirs: scopeChanged ? nextScope.cleanEmptyDirs : undefined,
          maxDepth: scopeChanged ? nextScope.maxDepth : undefined,
          maxItems: scopeChanged ? nextScope.maxItems : undefined,
          confirmed: widenConfirmed,
          applyToExisting: wantReapply,
          reapplyConfirmed,
        });
        if (reply.error) {
          toast(reply.error, "error");
          return;
        }
        latestScan = reply.scan;
        recalculatedCount = reply.recalculatedCount ?? 0;
        skippedCustomCount = reply.skippedCustomCount ?? 0;
      } else if (settingsChanged && filtersChanged && api.UpdateWatchWithFilters) {
        const reply = await api.UpdateWatchWithFilters(p.id, lifespan, editAge, nextFilters, widenConfirmed);
        if (reply.error) {
          toast(reply.error, "error");
          return;
        }
        latestScan = reply.scan;
      } else if (filtersChanged && !widening && api.UpdateWatchFilters) {
        const fReply = await api.UpdateWatchFilters(p.id, nextFilters, widenConfirmed);
        if (fReply.error) {
          toast(fReply.error, "error");
          return;
        }
        latestScan = fReply.scan;
        committedStep = true;
        if (timingChanged) {
          const reply = api.UpdateWatch
            ? await api.UpdateWatch(p.id, lifespan, editAge)
            : await api.SetWatch(p.path, lifespan, editAge);
          if (reply.error) {
            toast(reply.error, "error");
            bump();
            return;
          }
          latestScan = reply.scan ?? latestScan;
        }
      } else {
        if (timingChanged || !settingsChanged) {
          const reply = api.UpdateWatch
            ? await api.UpdateWatch(p.id, lifespan, editAge)
            : await api.SetWatch(p.path, lifespan, editAge);
          if (reply.error) {
            toast(reply.error, "error");
            return;
          }
          latestScan = reply.scan;
          committedStep = true;
        }
        if (filtersChanged && api.UpdateWatchFilters) {
          const fReply = await api.UpdateWatchFilters(p.id, nextFilters, widenConfirmed);
          if (fReply.error) {
            toast(fReply.error, "error");
            if (committedStep) bump();
            return;
          }
          latestScan = fReply.scan ?? latestScan;
        }
      }
      trackScan(latestScan);
      showWatchSavedToast(timingChanged, wantReapply, lifespan, recalculatedCount, skippedCustomCount);
      setApplyExisting(false);
      setEditingId(null);
      bump();
    } catch (error) {
      if (committedStep) bump();
      toast(errorText(error), "error");
    } finally {
      setSavingId(null);
    }
  }

  return (
    <>
      <div className="section-title">{t("set.watches")}</div>
      <p className="hint section-deck">{t("set.watchesDeck")}</p>

      <div className="fp-presets-label">{t("set.preset.title")}</div>
      <div className="fp-presets">
        {presets.map((preset) => {
          const Icon = preset.icon;
          const existing = preset.path ? policies.find((p) => matchesPolicyDir(p, preset.path)) : undefined;
          const active = existing ? watchActive(existing) : false;
          const missing = !preset.path;
          return (
            <div key={preset.key} className={`fp-preset${existing ? " active" : ""}${missing ? " missing" : ""}`}>
              <div className="fp-preset-head">
                <span className="fp-preset-icon"><Icon aria-hidden /></span>
                <div className="fp-preset-title">
                  <b>{preset.title}</b>
                  {existing ? (
                    active ? (
                      <span className="tag ok">{t("set.preset.enabled", lifespanText(existing.lifespan))}</span>
                    ) : (
                      <button
                        type="button"
                        className="tag warn tag-action"
                        title={t("set.watchPendingGo")}
                        onClick={() => navigate?.("decisions")}
                      >
                        {t("set.preset.pending", lifespanText(existing.lifespan))}
                      </button>
                    )
                  ) : missing ? (
                    <span className="tag">{t("set.preset.missing")}</span>
                  ) : null}
                </div>
              </div>
              <div>
                <p className="fp-preset-desc">{preset.desc}</p>
                {preset.path ? <span className="fp-preset-path" title={preset.path}>{preset.path}</span> : null}
              </div>
              <div className="fp-preset-foot">
                {existing ? (
                  <Button kind="ghost" icon={Pencil} onClick={() => beginEdit(existing)}>{t("set.watchEdit")}</Button>
                ) : (
                  <Button
                    kind="primary"
                    disabled={missing || busyKey !== null}
                    onClick={() => enablePreset(preset)}
                  >
                    {t("set.preset.enable", lifespanText(preset.defaultLifespan))}
                  </Button>
                )}
              </div>
            </div>
          );
        })}
      </div>

      <div className="card list">
        {policies.length === 0 ? (
          <div className="row watch-none"><FolderInput aria-hidden /><span className="hint">{t("set.noWatchesText")}</span></div>
        ) : policies.map((p) => {
          const isEditing = editingId === p.id;
          const isDesktop = matchesPolicyDir(p, s.desktop);
          const editN = Math.max(1, Math.floor(Number(editCount) || 0));
          const scan = liveScans.find((sc) => sc.policyId === p.id && (p.rev === undefined || sc.rev === p.rev));
          const isScanning = watchActive(p) && scan?.state === "scanning";
          const scanWarnings = watchActive(p) && scan?.state === "degraded" ? (scan.warningCount ?? 0) : 0;
          const scanText = (scan?.total ?? 0) > 0
            ? t("set.watchScanningProgress", scan?.scanned ?? 0, scan?.total ?? 0)
            : t("set.watchScanning");
          return (
            <div key={p.id} className="fp-policy-item">
              <div className="fp-policy-row">
                <div className="fp-policy-path">
                  <span className="name-sub" title={p.path}>{p.path}</span>
                  {isDesktop ? (
                    <span className="tag ok"><ShieldCheck style={{ width: 12, height: 12, marginRight: 3 }} aria-hidden />{t("set.watchDesktopNote")}</span>
                  ) : null}
                  {scanWarnings > 0 ? (
                    <span className="tag warn" title={scan?.sampleError}>{t("set.watchScanWarnings", scanWarnings)}</span>
                  ) : null}
                  {effectiveWatchScope(p) === WATCH_SCOPE_RECURSIVE ? (
                    <span className="tag" title={t("set.watchRecursiveBadgeHint")}>
                      {t("set.watchRecursiveBadge", effectiveMaxDepth(p), effectiveMaxItems(p))}
                    </span>
                  ) : null}
                  {effectiveCleanEmptyDirs(p) ? (
                    <span className="tag">{t("set.watchCleanEmptyBadge")}</span>
                  ) : null}
                  {watchActive(p) && scan?.state === "degraded" && scan.truncated && (scan.cap ?? 0) > 0 ? (
                    <span className="tag warn" title={t("set.watchScanCapHint")}>
                      {t("set.watchScanCap", scan.trackedCount ?? 0, scan.cap!)}
                    </span>
                  ) : null}
                  {watchActive(p) && scan?.state === "degraded" && (scan.depthTruncatedCount ?? 0) > 0 ? (
                    <span className="tag warn" title={t("set.watchScanDepthHint", effectiveMaxDepth(p), scan.depthTruncatedCount!)}>
                      {t("set.watchScanDepth", scan.depthTruncatedCount!)}
                    </span>
                  ) : null}
                  <WatchFilterBadges p={p} />
                </div>
                <span className="tag">{lifespanText(p.lifespan)}</span>
                {isScanning ? (
                  <span className="tag fp-scanning" role="status">
                    <Loader2 className="fp-spin" aria-hidden />
                    {scanText}
                  </span>
                ) : watchActive(p) ? (
                  <span className="tag ok">{t("set.watchOn")}</span>
                ) : (
                  <button
                    type="button"
                    className="tag warn tag-action"
                    title={t("set.watchPendingGo")}
                    onClick={() => navigate?.("decisions")}
                  >
                    {t("set.watchPending")}
                  </button>
                )}
                <span className="hint">{ages().find(([v]) => v === p.age)?.[1] ?? p.age}</span>
                <span className="when">{when(p.createdAt)}</span>
                <span className="fp-policy-acts">
                  <Button
                    kind="ghost"
                    icon={Pencil}
                    aria-label={t("set.watchEdit")}
                    onClick={() => (isEditing ? setEditingId(null) : beginEdit(p))}
                  />
                  <Button
                    kind="ghost"
                    icon={Trash2}
                    aria-label={t("set.removeWatch")}
                    onClick={async () => {
                      if (!await confirm({ title: t("set.askRemoveWatch"), body: <><p>{t("set.removeWatchBody")}</p><ul><li>{p.path}</li></ul></>, ok: t("set.remove"), danger: true })) return;
                      await api.RemoveWatch(p.path);
                      if (isEditing) setEditingId(null);
                      bump();
                    }}
                  />
                </span>
              </div>
              {isEditing ? (
                <div className="fp-edit-panel">
                  <div className="fp-quick-chips" role="group" aria-label={t("col.lifespan")}>
                    {(["7", "14", "30"] as const).map((d) => (
                      <button
                        key={d}
                        type="button"
                        className="fp-chip"
                        aria-pressed={editUnit === "d" && editCount === d}
                        onClick={() => { setEditCount(d); setEditUnit("d"); }}
                      >
                        {lifespanText(`${d}d`)}
                      </button>
                    ))}
                  </div>
                  <input
                    className="input"
                    type="number"
                    min={1}
                    max={999}
                    style={{ width: 64 }}
                    aria-label={t("col.lifespan")}
                    value={editCount}
                    onChange={(e) => setEditCount(e.target.value)}
                  />
                  <select
                    className="select"
                    aria-label={t("set.unitLabel")}
                    value={editUnit}
                    onChange={(e) => setEditUnit(e.target.value as "h" | "d" | "w")}
                  >
                    <option value="h">{t("unit.hour", editN)}</option>
                    <option value="d">{t("unit.day", editN)}</option>
                    <option value="w">{t("unit.week", editN)}</option>
                  </select>
                  <select
                    className="select"
                    aria-label={t("set.ageLabel")}
                    value={editAge}
                    onChange={(e) => setEditAge(e.target.value)}
                  >
                    {ages().map(([v, label]) => <option key={v} value={v}>{label}</option>)}
                  </select>
                  <select
                    className="select"
                    aria-label={t("set.watchScopeLabel")}
                    value={editScope}
                    disabled={savingId === p.id}
                    onChange={(e) => setEditScope(e.target.value)}
                  >
                    <option value={WATCH_SCOPE_TOP_LEVEL}>{t("set.watchScopeTopLevel")}</option>
                    <option value={WATCH_SCOPE_RECURSIVE}>{t("set.watchScopeRecursive")}</option>
                  </select>
                  {editScope === WATCH_SCOPE_RECURSIVE ? (
                    <>
                      <label className="fp-scope-field">
                        <span>{t("set.watchMaxDepth")}</span>
                        <input className="input" type="number" min={1} max={HARD_RECURSIVE_MAX_DEPTH} style={{ width: 64 }}
                          aria-label={t("set.watchMaxDepth")} disabled={savingId === p.id} value={editMaxDepth}
                          onChange={(e) => setEditMaxDepth(e.target.value)} />
                      </label>
                      <label className="fp-scope-field">
                        <span>{t("set.watchMaxItems")}</span>
                        <input className="input" type="number" min={1} max={HARD_RECURSIVE_MAX_ITEMS} style={{ width: 72 }}
                          aria-label={t("set.watchMaxItems")} disabled={savingId === p.id} value={editMaxItems}
                          onChange={(e) => setEditMaxItems(e.target.value)} />
                      </label>
                      <label className="fp-scope-field">
                        <input type="checkbox" checked={editCleanEmpty} disabled={savingId === p.id}
                          onChange={(e) => setEditCleanEmpty(e.target.checked)} />
                        <span>{t("set.watchCleanEmptyCheck")}</span>
                      </label>
                      <p className="hint fp-scope-hint">{t("set.watchRecursiveHint", HARD_RECURSIVE_MAX_DEPTH, DEFAULT_RECURSIVE_MAX_ITEMS, HARD_RECURSIVE_MAX_ITEMS)}</p>
                      {editCleanEmpty ? (
                        <p className="hint fp-scope-hint">
                          {editFilters.onlyExts.length > 0 || editFilters.minSizeMb.trim() !== "" || editFilters.maxSizeMb.trim() !== ""
                            ? t("set.watchCleanEmptyFilterWarn")
                            : t("set.watchCleanEmptyHint")}
                        </p>
                      ) : null}
                    </>
                  ) : null}
                  <span className="grow" />
                  <Button kind="ghost" icon={X} disabled={savingId === p.id} onClick={() => { setApplyExisting(false); setEditingId(null); }}>
                    {t("set.watchCancelEdit")}
                  </Button>
                  <Button kind="primary" icon={Check} disabled={savingId === p.id} onClick={() => saveEdit(p)}>
                    {t("set.save")}
                  </Button>
                  {editAge === "first-seen" ? <p className="hint fp-age-hint">{t("set.age.firstSeenHint")}</p> : null}
                  {(p.lifespan !== `${editN}${editUnit}` || p.age !== editAge) && watchActive(p) ? (
                    <div className="fp-reapply-box">
                      <label className="fp-reapply-check">
                        <input
                          type="checkbox"
                          checked={applyExisting}
                          disabled={savingId === p.id}
                          onChange={(e) => setApplyExisting(e.target.checked)}
                        />
                        <span>{t("set.watchReapplyCheck")}</span>
                      </label>
                      <p className="hint fp-reapply-hint">
                        {applyExisting ? t("set.watchReapplyActiveHint") : t("set.watchReapplyHint")}
                      </p>
                    </div>
                  ) : null}
                  {api.UpdateWatchFilters ? (
                    <WatchFilterEditor
                      draft={editFilters}
                      onChange={setEditFilters}
                      defaultOpen={hasAnyWatchFilter(p)}
                      policyPath={p.path}
                      onPickIgnoreDir={api.PickWatchIgnoreDir || (api.PickFolder && api.ResolveWatchIgnoreDir) ? async () => {
                        try {
                          if (api.PickWatchIgnoreDir) {
                            return await api.PickWatchIgnoreDir(p.id);
                          }
                          const picked = await api.PickFolder!();
                          if (!picked) return null;
                          return await api.ResolveWatchIgnoreDir!(p.id, picked);
                        } catch (error) {
                          return { error: errorText(error) };
                        }
                      } : undefined}
                    />
                  ) : null}
                </div>
              ) : null}
            </div>
          );
        })}
      </div>

      <AddWatchForm downloads={s.downloads} desktop={s.desktop} screenshots={s.screenshots} recursiveSupported={Boolean(api.UpdateWatchWithOptions && api.SetWatchWithOptions)} onScanStarted={trackScan} />
      <SuggestedFoldersCard policies={policies} onScanStarted={trackScan} />
    </>
  );
}

function AddWatchForm({
  downloads,
  desktop,
  screenshots,
  recursiveSupported,
  onScanStarted,
}: {
  downloads?: string;
  desktop?: string;
  screenshots?: string;
  recursiveSupported: boolean;
  onScanStarted?: (scan?: WatchScanStatus) => void;
}) {
  const api = useApi();
  const { bump } = useRefresh();
  const toast = useToast();
  const confirm = useConfirm();
  const [path, setPath] = useState("");
  const [count, setCount] = useState("2");
  const [unit, setUnit] = useState<"h" | "d" | "w">("w");
  const [age, setAge] = useState("first-seen");
  const [scope, setScope] = useState(WATCH_SCOPE_TOP_LEVEL);
  const [cleanEmptyDirs, setCleanEmptyDirs] = useState(false);
  const [maxDepth, setMaxDepth] = useState(String(DEFAULT_RECURSIVE_MAX_DEPTH));
  const [maxItems, setMaxItems] = useState(String(DEFAULT_RECURSIVE_MAX_ITEMS));
  const [picking, setPicking] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const pickingRef = useRef(false);
  const submittingRef = useRef(false);
  const n = Math.max(1, Math.floor(Number(count) || 0));
  const lifespan = `${n}${unit}`;

  async function pick() {
    if (pickingRef.current || submittingRef.current) return;
    pickingRef.current = true;
    setPicking(true);
    try {
      const chosen = await api.PickFolder!();
      if (chosen) setPath(chosen);
    } catch (error) {
      toast(errorText(error), "error");
    } finally {
      pickingRef.current = false;
      setPicking(false);
    }
  }

  async function submit() {
    if (submittingRef.current) return;
    const trimmed = path.trim();
    if (!trimmed) {
      toast(t("set.needPath"), "error");
      return;
    }
    const scopeInputs = parseWatchScopeInputs(scope, maxDepth, maxItems, cleanEmptyDirs);
    if (scopeInputs.errorKey) {
      toast(t(`set.${scopeInputs.errorKey}`), "error");
      return;
    }
    submittingRef.current = true;
    setSubmitting(true);
    try {
      let reply;
      if (scope === WATCH_SCOPE_RECURSIVE) {
        const confirmed = await confirm({
          title: t("set.watchRecursiveAddTitle"),
          body: <p>{t("set.watchRecursiveAddBody", scopeInputs.maxDepth ?? DEFAULT_RECURSIVE_MAX_DEPTH, scopeInputs.maxItems ?? DEFAULT_RECURSIVE_MAX_ITEMS, DEFAULT_RECURSIVE_MAX_ITEMS, HARD_RECURSIVE_MAX_ITEMS)}</p>,
          ok: t("set.watchRecursiveChangeConfirm"),
        });
        if (!confirmed) return;
        if (!api.SetWatchWithOptions) {
          toast(t("set.watchRecursiveUnsupported"), "error");
          return;
        }
        reply = await api.SetWatchWithOptions({
          path: trimmed,
          lifespan,
          age,
          scope: WATCH_SCOPE_RECURSIVE,
          cleanEmptyDirs: scopeInputs.cleanEmptyDirs,
          maxDepth: scopeInputs.maxDepth,
          maxItems: scopeInputs.maxItems,
          approved: age === "first-seen",
        });
      } else {
        const fn = age === "first-seen" && api.SetWatchApproved ? api.SetWatchApproved : api.SetWatch;
        reply = await fn.call(api, trimmed, lifespan, age);
      }
      if (reply.error) {
        toast(reply.error, "error");
        return;
      }
      onScanStarted?.(reply.scan);
      if (reply.unchanged) {
        toast(t("set.watchAlreadyActive"));
      } else if (reply.policy?.consent === "approved") {
        toast(reply.scan?.state === "scanning" ? t("set.watchAddedScanning") : t("set.watchAddedActive"));
      } else {
        toast(t("set.watchAdded"));
      }
      setPath("");
      setScope(WATCH_SCOPE_TOP_LEVEL);
      setCleanEmptyDirs(false);
      bump();
    } catch (error) {
      toast(errorText(error), "error");
    } finally {
      submittingRef.current = false;
      setSubmitting(false);
    }
  }

  return (
    <div className="card watch-add">
      <div className="toolbar" style={{ margin: 0 }}>
        <input className="input grow" placeholder={t("set.watchPath")} aria-label={t("set.watchPathLabel")} disabled={submitting} value={path} onChange={(e) => setPath(e.target.value)} />
        {api.PickFolder ? <Button icon={FolderOpen} disabled={picking || submitting} onClick={pick}>{t("set.pickFolder")}</Button> : null}
        {downloads ? <Button kind="ghost" disabled={submitting} onClick={() => setPath(downloads)}>{t("set.useDownloads")}</Button> : null}
        {desktop ? <Button kind="ghost" disabled={submitting} onClick={() => setPath(desktop)}>{t("set.preset.desktop")}</Button> : null}
        {screenshots ? <Button kind="ghost" disabled={submitting} onClick={() => setPath(screenshots)}>{t("set.preset.screenshots")}</Button> : null}
      </div>
      <div className="toolbar watch-rule">
        <span>{t("set.watchEach")}</span>
        <input className="input" type="number" min={1} max={999} style={{ width: 64 }} aria-label={t("col.lifespan")} disabled={submitting} value={count} onChange={(e) => setCount(e.target.value)} />
        <select className="select" aria-label={t("set.unitLabel")} disabled={submitting} value={unit} onChange={(e) => setUnit(e.target.value as "h" | "d" | "w")}>
          <option value="h">{t("unit.hour", n)}</option>
          <option value="d">{t("unit.day", n)}</option>
          <option value="w">{t("unit.week", n)}</option>
        </select>
        <span>{t("set.watchAfter")}</span>
        <select className="select" aria-label={t("set.ageLabel")} disabled={submitting} value={age} onChange={(e) => setAge(e.target.value)}>
          {ages().map(([v, label]) => <option key={v} value={v}>{label}</option>)}
        </select>
        <select className="select" aria-label={t("set.watchScopeLabel")} disabled={submitting} value={scope} onChange={(e) => setScope(e.target.value)}>
          <option value={WATCH_SCOPE_TOP_LEVEL}>{t("set.watchScopeTopLevel")}</option>
          <option value={WATCH_SCOPE_RECURSIVE} disabled={!recursiveSupported}>{t("set.watchScopeRecursive")}</option>
        </select>
        {scope === WATCH_SCOPE_RECURSIVE ? (
          <>
            <label className="fp-scope-field">
              <span>{t("set.watchMaxDepth")}</span>
              <input className="input" type="number" min={1} max={HARD_RECURSIVE_MAX_DEPTH} style={{ width: 64 }} aria-label={t("set.watchMaxDepth")} disabled={submitting} value={maxDepth} onChange={(e) => setMaxDepth(e.target.value)} />
            </label>
            <label className="fp-scope-field">
              <span>{t("set.watchMaxItems")}</span>
              <input className="input" type="number" min={1} max={HARD_RECURSIVE_MAX_ITEMS} style={{ width: 72 }} aria-label={t("set.watchMaxItems")} disabled={submitting} value={maxItems} onChange={(e) => setMaxItems(e.target.value)} />
            </label>
            <label className="fp-scope-field">
              <input type="checkbox" checked={cleanEmptyDirs} disabled={submitting} onChange={(e) => setCleanEmptyDirs(e.target.checked)} />
              <span>{t("set.watchCleanEmptyCheck")}</span>
            </label>
          </>
        ) : null}
        <span className="grow" />
        <Button kind="primary" icon={submitting ? Loader2 : Plus} disabled={submitting} onClick={submit}>
          {submitting ? t("set.addingWatch") : t("set.addWatch")}
        </Button>
      </div>
      {age === "first-seen" ? <p className="hint watch-age-hint">{t("set.age.firstSeenHint")}</p> : null}
      {scope === WATCH_SCOPE_RECURSIVE ? <p className="hint watch-age-hint">{t("set.watchRecursiveHint", HARD_RECURSIVE_MAX_DEPTH, DEFAULT_RECURSIVE_MAX_ITEMS, HARD_RECURSIVE_MAX_ITEMS)}</p> : null}
      {scope === WATCH_SCOPE_RECURSIVE && cleanEmptyDirs ? <p className="hint watch-age-hint">{t("set.watchCleanEmptyHint")}</p> : null}
      <p className="hint watch-preview">{path.trim() ? t("set.watchPreview", path.trim(), lifespanText(lifespan), age === "modified") : t("set.watchHint")}</p>
    </div>
  );
}
