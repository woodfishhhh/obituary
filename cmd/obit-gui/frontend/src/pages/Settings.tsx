import { AppWindow, Archive, CalendarClock, ClipboardList, ExternalLink, FolderInput, FolderOpen, HardDrive, Inbox, LayoutGrid, ListChecks, Monitor, MousePointerClick, PanelBottom, PauseCircle, Plus, Power, RefreshCw, Sparkles, Trash2 } from "lucide-react";
import { Fragment, useEffect, useState, type ReactNode } from "react";
import { errorText, useApi } from "../api";
import { bytes, lifespanText, when } from "../format";
import { useLoad, useRefresh } from "../hooks";
import { askDecisions, setAskDecisions } from "../prefs";
import { t, useLangChoice } from "../i18n";
import type { Lifetime, Plan, PlanReceipt, ProposalMode, Settings as SettingsData, WatchPolicy } from "../types";
import { Button, GraveQuotaBar, Head, Outcome, Seg, Skeleton, useConfirm, useToast, type OutcomeNote } from "../ui";
import About from "./About";
import Appearance from "./Appearance";
import NotificationSettingsSection from "../components/NotificationSettingsSection";
import { modes } from "./Decisions";

const watchActive = (p: WatchPolicy) => p.consent === undefined || (p.consent === "approved" && (p.approvedRev ?? 0) === (p.rev ?? 0));
const ages = (): [string, string][] => [["first-seen", t("set.age.firstSeen")], ["modified", t("set.age.modified")]];
const actions = ["settings", "graveyardMaxSize", "contextMenu", "autostart", "pause", "language", "sessionSummary", "sessionCleanup", "proposalMode", "updateCheck", "trayIcon", "taskbar", "startMenu", "desktopShortcut"] as const;
const actionText = (action: string) => ((actions as readonly string[]).includes(action) ? t(`set.action.${action as (typeof actions)[number]}`) : action);

export default function Settings() {
  const api = useApi();
  const { version, bump } = useRefresh();
  const confirm = useConfirm();
  const toast = useToast();
  const { data } = useLoad(() => Promise.all([api.Settings(), api.Watches()]), [api, version]);
  const [days, setDays] = useState<string | null>(null);
  const [note, setNote] = useState<OutcomeNote | null>(null);
  const [ask, setAsk] = useState(askDecisions);
  const langChoice = useLangChoice();
  const { data: release } = useLoad(() => (api.Update ? api.Update() : Promise.resolve(null)), [api]);
  if (!data) return <><Head title={t("page.settings")} /><div className="card"><Skeleton /></div></>;
  const [s, watches] = data;
  const policies = watches.policies ?? [];

  // Only changes with consequences ask first: new Explorer menu entries and
  // the graveyard mode. The rest apply at once and say what changed.
  async function apply(plan: Plan, title: string, opts: { after?: () => Promise<void>; ask?: boolean; body?: ReactNode } = {}) {
    const { after, ask = false, body } = opts;
    if (!plan.changes.length) { toast(t("set.already")); return; }
    const ok = !ask || await confirm({
      title,
      body: body ?? <><p>{actionText(plan.action)}</p><div className="diff">{plan.changes.map((c, i) => <Fragment key={i}><span className="diff-target">{c.target}</span><span>{c.before ? <s>{c.before}</s> : t("set.none")} → <b>{c.after || t("set.deleted")}</b></span></Fragment>)}</div></>,
      ok: t("set.apply"),
    });
    if (!ok) return;
    let receipt: PlanReceipt;
    try {
      receipt = await api.ApplyPlan(plan.id);
    } catch (error) {
      setNote({ title: t("set.notDone", title), text: errorText(error) });
      toast(t("set.notDoneToast", errorText(error)), "error");
      bump();
      return;
    }
    setDays(null);
    bump();
    await after?.();
    // changed only means at least one step landed; remaining or an error
    // means it stopped part way.
    const left = receipt.remaining ?? [];
    if (left.length || receipt.error) {
      setNote({ title: t("set.partial", title), text: t("set.partialText", receipt.applied?.length ?? 0, left.length, receipt.error ?? ""), items: left.map((k) => [plan.changes.find((c) => c.key === k)?.target ?? k, ""]) });
      toast(t("set.partial", title), "error");
      return;
    }
    setNote(null);
    toast(ask ? t("set.applied") : title);
  }

  // A newer release moves this card to the top, where the banner points.
  const about = <About apply={(plan, title) => apply(plan, title)} switchFor={(on, label, onToggle) => <Switch on={on} label={label} onToggle={onToggle} />} />;

  return (
    <>
      <Head title={t("page.settings")} />
      <Life lifetime={s.lifetime} days={s.retentionDays} />
      {release?.newer ? about : null}
      <div className="section-title">{t("set.general")}</div>
      {note ? <Outcome note={note} onClose={() => setNote(null)} /> : null}
      <div className="card">
        <Setting icon={Archive} label={t("set.mode")} desc={s.mode === "recycle" ? t("set.modeRecycle") : t("set.modeGraveyard")}>
          <select className="select" value={s.mode} aria-label={t("set.mode")} onChange={async (e) => { const recycle = e.target.value === "recycle"; await apply(await api.PlanSettings(e.target.value, s.retentionDays), recycle ? t("set.toRecycle") : t("set.toGraveyard"), { ask: true, body: <p>{recycle ? t("set.toRecycleBody") : t("set.toGraveyardBody", s.retentionDays)}</p> }); }}>
            <option value="graveyard">{t("set.graveyardOption")}</option>
            {s.capabilities?.recycle !== false && <option value="recycle">{t("set.recycle")}</option>}
          </select>
        </Setting>
        <Setting icon={CalendarClock} label={t("set.retention")} desc={t("set.retentionDesc")}>
          <span className="toolbar" style={{ margin: 0 }}>
            <input className="input" type="number" min={1} max={365} style={{ width: 72 }} aria-label={t("set.retentionDays")} value={days ?? String(s.retentionDays)} onChange={(e) => setDays(e.target.value)} />
            <span className="hint">{t("set.daysUnit")}</span>
            {days !== null && days !== String(s.retentionDays) ? <Button kind="primary" onClick={async () => apply(await api.PlanSettings(s.mode, Number(days)), t("set.retentionDone", Number(days)))}>{t("set.save")}</Button> : null}
          </span>
        </Setting>
        {s.proposalMode !== undefined && api.PlanProposalMode ? (
          <Setting icon={Inbox} label={t("dec.mode")} desc={t(`dec.modeDesc.${(modes as string[]).includes(s.proposalMode) ? (s.proposalMode as ProposalMode) : "off"}`)}>
            <select className="select" value={s.proposalMode} aria-label={t("dec.mode")} onChange={async (e) => {
              const next = e.target.value as ProposalMode;
              await apply(await api.PlanProposalMode!(next), t("dec.modeDone", t(`dec.mode.${next}`)), { ask: next === "auto", body: <p>{t("dec.askAutoBody")}</p> });
            }}>
              {modes.map((m) => <option key={m} value={m}>{t(`dec.mode.${m}`)}</option>)}
            </select>
          </Setting>
        ) : null}
        <Setting icon={PauseCircle} label={t("set.auto")} desc={s.paused ? t("set.autoPaused") : t("set.autoOn")}>
          <Switch on={!s.paused} label={t("set.auto")} onToggle={async () => apply(await api.PlanPause(!s.paused), s.paused ? t("set.resumed") : t("set.paused"))} />
        </Setting>
        <Setting icon={Power} label={t("set.autostart")} desc={t("set.autostartDesc")}>
          <Switch on={s.autostart} label={t("set.autostart")} onToggle={async () => apply(await api.PlanAutostart(!s.autostart), s.autostart ? t("set.autostartOff") : t("set.autostartOn"))} />
        </Setting>
        {s.sessionSummary !== undefined && api.PlanSessionSummary ? (
          <Setting icon={ClipboardList} label={t("set.summary")} desc={t("set.summaryDesc")}>
            <Switch on={s.sessionSummary} label={t("set.summary")} onToggle={async () => apply(await api.PlanSessionSummary!(!s.sessionSummary), s.sessionSummary ? t("set.summaryOff") : t("set.summaryOn"))} />
          </Setting>
        ) : null}
        {s.sessionCleanup !== undefined && api.PlanSessionCleanup ? (
          <Setting icon={Sparkles} label={t("set.cleanup")} desc={t("set.cleanupDesc")}>
            <Switch on={s.sessionCleanup} label={t("set.cleanup")} onToggle={async () => apply(await api.PlanSessionCleanup!(!s.sessionCleanup), s.sessionCleanup ? t("set.cleanupOff") : t("set.cleanupOn"))} />
          </Setting>
        ) : null}
        <Setting icon={ListChecks} label={t("set.askDecisions")} desc={ask ? t("set.askDecisionsOn") : t("set.askDecisionsOff")}>
          <Switch on={ask} label={t("set.askDecisions")} onToggle={() => { setAskDecisions(!ask); setAsk(!ask); toast(!ask ? t("set.askDecisionsOnDone") : t("set.askDecisionsOffDone")); }} />
        </Setting>
      </div>

      {api.PlanGraveyardMaxSize ? <GraveyardQuotaCard s={s} /> : null}
      <NotificationSettingsSection notifications={s.notifications} onSaved={bump} />

      {(!s.capabilities || Object.values(s.capabilities).some(Boolean)) && <><div className="section-title">{t("set.entry")}</div>
      <div className="card">
        {s.capabilities?.trayVisibility !== false && s.trayIcon !== undefined && api.PlanTrayIcon ? (
          <Setting icon={PanelBottom} label={t("set.tray")} desc={t("set.trayDesc")}>
            <Switch on={s.trayIcon} label={t("set.tray")} onToggle={async () => apply(await api.PlanTrayIcon!(!s.trayIcon), s.trayIcon ? t("set.trayOff") : t("set.trayOn"))} />
          </Setting>
        ) : null}
        {s.capabilities?.taskbar !== false && s.taskbar !== undefined && api.PlanTaskbar ? (
          <Setting icon={AppWindow} label={t("set.taskbar")} desc={t("set.taskbarDesc")}>
            <Switch on={s.taskbar} label={t("set.taskbar")} onToggle={async () => apply(await api.PlanTaskbar!(!s.taskbar), s.taskbar ? t("set.taskbarOff") : t("set.taskbarOn"))} />
          </Setting>
        ) : null}
        {s.capabilities?.startMenu !== false && s.startMenu !== undefined && api.PlanStartMenu ? (
          <Setting icon={LayoutGrid} label={t("set.startMenu")} desc={t("set.startMenuDesc")}>
            <Switch on={s.startMenu} label={t("set.startMenu")} onToggle={async () => apply(await api.PlanStartMenu!(!s.startMenu), s.startMenu ? t("set.startMenuOff") : t("set.startMenuOn"))} />
          </Setting>
        ) : null}
        {s.capabilities?.desktopShortcut !== false && s.desktopShortcut !== undefined && api.PlanDesktopShortcut ? (
          <Setting icon={Monitor} label={t("set.desktop")} desc={t("set.desktopDesc")}>
            <Switch on={s.desktopShortcut} label={t("set.desktop")} onToggle={async () => apply(await api.PlanDesktopShortcut!(!s.desktopShortcut), s.desktopShortcut ? t("set.desktopOff") : t("set.desktopOn"))} />
          </Setting>
        ) : null}
        {s.capabilities?.contextMenu !== false ? (
          <ContextMenuSetting
            s={s}
            onToggle={async () => {
              try {
                await apply(await api.PlanContextMenu(!s.contextMenuInstalled), s.contextMenuInstalled ? t("set.menuOff") : t("set.menuOn"), { ask: true });
              } catch (error) {
                toast(errorText(error), "error");
              }
            }}
            onUpgradeOrRefresh={async (isLegacy) => {
              try {
                const plan = await api.PlanContextMenu(true);
                if (plan.changes.length) {
                  await apply(plan, isLegacy ? t("set.menuUpgraded") : t("set.menuRefreshed"), { ask: true });
                  return;
                }
                bump();
                const fresh = await api.Settings();
                if (fresh.isWindows11 && !fresh.developerMode && fresh.contextMenuMode === "classic") {
                  toast(t("set.menuStillDevOff"));
                } else {
                  toast(t("set.already"));
                }
              } catch (error) {
                toast(errorText(error), "error");
              }
            }}
            onOpenDevSettings={api.OpenDeveloperSettings ? async () => {
              try {
                await api.OpenDeveloperSettings!();
              } catch (error) {
                toast(errorText(error), "error");
              }
            } : undefined}
          />
        ) : null}
      </div></>}

      <div className="section-title">{t("set.watches")}</div>
      <p className="hint section-deck">{t("set.watchesDeck")}</p>
      <div className="card list">
        {policies.length === 0 ? <div className="row watch-none"><FolderInput aria-hidden /><span className="hint">{t("set.noWatchesText")}</span></div> : policies.map((p) => (
          <div key={p.id} className="row cols-policy">
            <span className="name-sub" title={p.path}>{p.path}</span>
            <span className="tag">{lifespanText(p.lifespan)}</span>
            <span className={`tag ${watchActive(p) ? "ok" : "warn"}`}>{watchActive(p) ? t("set.watchOn") : t("set.watchPending")}</span>
            <span className="hint">{ages().find(([v]) => v === p.age)?.[1] ?? p.age}</span>
            <span className="when">{when(p.createdAt)}</span>
            <Button kind="ghost" icon={Trash2} aria-label={t("set.removeWatch")} onClick={async () => {
              if (!await confirm({ title: t("set.askRemoveWatch"), body: <><p>{t("set.removeWatchBody")}</p><ul><li>{p.path}</li></ul></>, ok: t("set.remove"), danger: true })) return;
              await api.RemoveWatch(p.path);
              bump();
            }} />
          </div>
        ))}
      </div>
      <AddWatch downloads={s.downloads} />

      <Appearance />
      {s.language !== undefined && api.PlanLanguage ? (
        <div className="lang-row">
          <span className="lang-label">{t("lang.title")}</span>
          <Seg<string> label={t("lang.title")} value={s.language} onChange={async (v) => {
            // Same flow as the switches: preview, confirm, apply. Then the
            // window takes the language the backend now resolves to.
            try {
              const plan = await api.PlanLanguage!(v);
              await apply(plan, t("lang.changed"), { after: async () => langChoice?.adopt((await api.Settings()).effectiveLanguage) });
            } catch (error) {
              toast(errorText(error), "error");
            }
          }} options={[["auto", t("lang.system")], ["zh-CN", t("lang.zh")], ["en", t("lang.en")]]} />
          {s.language === "auto" && s.effectiveLanguage ? <span className="hint">{t("lang.systemIs", s.effectiveLanguage === "en" ? t("lang.en") : t("lang.zh"))}</span> : null}
        </div>
      ) : null}
      {release?.newer ? null : <><div className="section-title">{t("upd.title")}</div>{about}</>}
      <p className="hint config-path">{t("set.deck", s.configPath)}</p>
    </>
  );
}

function Setting({ icon: Icon, label, desc, children }: { icon: typeof Archive; label: string; desc: ReactNode; children: ReactNode }) {
  return (
    <div className="setting">
      <span className="setting-icon"><Icon aria-hidden /></span>
      <span className="setting-label">{label}</span>
      <div className="setting-desc">{desc}</div>
      {children}
    </div>
  );
}

function ContextMenuSetting({ s, onToggle, onUpgradeOrRefresh, onOpenDevSettings }: {
  s: SettingsData;
  onToggle: () => Promise<void>;
  onUpgradeOrRefresh: (isLegacy: boolean) => Promise<void>;
  onOpenDevSettings?: () => Promise<void>;
}) {
  const isWin11Top = s.contextMenuInstalled && s.contextMenuMode === "win11_top_level" && s.contextMenuCurrent && !s.legacyMenuDetected;
  const isWin11ClassicFallback = s.contextMenuInstalled && s.isWindows11 && s.contextMenuMode === "classic" && !s.legacyMenuDetected && (s.contextMenuFallbackReason === "developer_mode_off" || !s.developerMode);
  const isWin11MissingDll = s.contextMenuInstalled && s.isWindows11 && s.contextMenuFallbackReason === "missing_dll" && !s.legacyMenuDetected;
  const isWin11ReadyToUpgrade = s.contextMenuInstalled && s.isWindows11 && s.contextMenuMode === "classic" && !s.legacyMenuDetected && Boolean(s.developerMode) && Boolean(s.shellExtPresent);

  let badge: { text: string; tone: "" | "ok" | "warn" } | null = null;
  let text = t("set.menuDesc");
  if (s.legacyMenuDetected) {
    badge = { text: t("set.menuBadgeLegacy"), tone: "warn" };
    text = t("set.menuLegacyDetected");
  } else if (isWin11Top) {
    badge = { text: t("set.menuBadgeWin11"), tone: "ok" };
    text = t("set.menuWin11Active");
  } else if (isWin11MissingDll) {
    badge = { text: t("set.menuBadgeClassic"), tone: "warn" };
    text = t("set.menuWin11MissingDll");
  } else if (isWin11ClassicFallback) {
    badge = { text: t("set.menuBadgeClassic"), tone: "" };
    text = t("set.menuWin11ClassicFallback");
  } else if (isWin11ReadyToUpgrade) {
    badge = { text: t("set.menuBadgeClassic"), tone: "" };
    text = t("set.menuWin11ReadyToUpgrade");
  } else if (s.contextMenuInstalled && !s.contextMenuCurrent) {
    if (s.contextMenuMode === "win11_top_level") {
      badge = { text: t("set.menuBadgeWin11"), tone: "warn" };
    }
    text = s.contextMenuDetail || t("set.menuStale");
  }

  const showDevButton = Boolean(onOpenDevSettings && s.isWindows11 && !s.developerMode && (isWin11ClassicFallback || s.legacyMenuDetected));
  const showRefreshButton = Boolean(isWin11ClassicFallback || isWin11ReadyToUpgrade || isWin11MissingDll || (s.contextMenuInstalled && !s.contextMenuCurrent && !s.legacyMenuDetected));
  const showUpgradeButton = Boolean(s.legacyMenuDetected);

  return (
    <Setting
      icon={MousePointerClick}
      label={t("set.menu")}
      desc={
        <div className="menu-status">
          <div className="menu-status-line">
            {badge ? <span className={`tag${badge.tone ? ` ${badge.tone}` : ""}`}>{badge.text}</span> : null}
            <span>{text}</span>
          </div>
          {showUpgradeButton || showDevButton || showRefreshButton ? (
            <div className="setting-actions">
              {showUpgradeButton ? <Button kind="primary" icon={RefreshCw} onClick={() => onUpgradeOrRefresh(true)}>{t("set.menuUpgrade")}</Button> : null}
              {showDevButton ? <Button icon={ExternalLink} onClick={onOpenDevSettings}>{t("set.menuOpenDevSettings")}</Button> : null}
              {showRefreshButton ? <Button kind="ghost" icon={RefreshCw} onClick={() => onUpgradeOrRefresh(false)}>{t("set.menuRefresh")}</Button> : null}
            </div>
          ) : null}
        </div>
      }
    >
      <Switch on={s.contextMenuInstalled} label={t("set.menu")} onToggle={onToggle} />
    </Setting>
  );
}

function Switch({ on, label, onToggle }: { on: boolean; label: string; onToggle: () => void }) {
  return <button type="button" role="switch" className="switch" aria-checked={on} aria-label={label} onClick={onToggle} />;
}

const quotaPresets: [string, string, "MB" | "GB", string][] = [
  ["1GB", "1", "GB", "1 GB"],
  ["5GB", "5", "GB", "5 GB"],
  ["10GB", "10", "GB", "10 GB"],
  ["20GB", "20", "GB", "20 GB"],
];

function splitQuotaLimit(maxBytes: number): { amount: string; unit: "MB" | "GB" } {
  if (!maxBytes || maxBytes <= 0) return { amount: "5", unit: "GB" };
  const GiB = 1024 ** 3;
  const MiB = 1024 ** 2;
  if (maxBytes >= GiB && maxBytes % GiB === 0) return { amount: String(maxBytes / GiB), unit: "GB" };
  if (maxBytes >= MiB) return { amount: String(Number((maxBytes / MiB).toFixed(2))), unit: "MB" };
  return { amount: String(Number((maxBytes / MiB).toFixed(3))), unit: "MB" };
}

function GraveyardQuotaCard({ s }: { s: SettingsData }) {
  const api = useApi();
  const { bump } = useRefresh();
  const confirm = useConfirm();
  const toast = useToast();
  const currentMax = s.graveyardMaxBytes ?? 0;
  const saved = splitQuotaLimit(currentMax);
  const [enabled, setEnabled] = useState(currentMax > 0);
  const [amount, setAmount] = useState(saved.amount);
  const [unit, setUnit] = useState<"MB" | "GB">(saved.unit);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    const next = splitQuotaLimit(currentMax);
    setEnabled(currentMax > 0);
    setAmount(next.amount);
    setUnit(next.unit);
  }, [currentMax, s.graveyardMaxSize]);

  const parsed = Number(amount.trim());
  const valid = Number.isFinite(parsed) && parsed > 0;
  const candidate = valid ? `${parsed}${unit}` : "";
  const candidateBytes = valid ? Math.round(parsed * (unit === "GB" ? 1024 ** 3 : 1024 ** 2)) : 0;
  const dirty = enabled && (currentMax <= 0 || candidateBytes !== currentMax);

  async function toggleEnabled() {
    if (enabled) {
      if (currentMax <= 0) {
        setEnabled(false);
        return;
      }
      setBusy(true);
      try {
        const plan = await api.PlanGraveyardMaxSize!("");
        const receipt = await api.ApplyPlan(plan.id);
        if (receipt.error) {
          toast(t("quota.savedError", t("quota.unlimited"), receipt.error), "error");
        } else {
          toast(t("quota.savedUnlimited"));
        }
      } catch (error) {
        toast(errorText(error), "error");
      } finally {
        bump();
        setBusy(false);
      }
      return;
    }
    setEnabled(true);
  }

  async function saveLimit() {
    if (!valid || !candidate) {
      toast(t("quota.invalid"), "error");
      return;
    }
    setBusy(true);
    try {
      const plan = await api.PlanGraveyardMaxSize!(candidate);
      if (!plan.changes.length) {
        toast(t("set.already"));
        return;
      }
      const preview = plan.quotaPreview ?? (api.PreviewGraveyardQuotaEviction ? await api.PreviewGraveyardQuotaEviction(candidate) : null);
      if (preview && preview.maxBytes > 0 && preview.beforeBytes > preview.maxBytes) {
        const failed = preview.failedCount ?? 0;
        const ok = await confirm({
          title: t("quota.lowerTitle"),
          body: (
            <>
              <p>
                {preview.purgedCount > 0
                  ? t("quota.lowerBody", bytes(preview.beforeBytes), bytes(preview.maxBytes), preview.purgedCount, bytes(preview.freedBytes), bytes(preview.afterBytes))
                  : t("quota.lowerBlockedBody", bytes(preview.beforeBytes), bytes(preview.maxBytes), failed)}
              </p>
              {preview.purgedCount > 0 && failed > 0 ? <p>{t("quota.evictFailed", failed)}</p> : null}
              {preview.items?.length ? (
                <ul>{preview.items.map((item) => <li key={item.id}>{item.path} ({bytes(item.size)})</li>)}</ul>
              ) : null}
            </>
          ),
          ok: t("quota.lowerOk"),
          danger: true,
        });
        if (!ok) return;
      }
      const receipt = await api.ApplyPlan(plan.id);
      const ev = receipt.quotaEviction;
      const failed = ev?.failedCount ?? 0;
      if (receipt.error) {
        if (ev && ev.purgedCount > 0) {
          toast(t("quota.savedEvictedError", bytes(ev.maxBytes), ev.purgedCount, bytes(ev.freedBytes), receipt.error), "error");
        } else {
          toast(t("quota.savedError", `${parsed} ${unit}`, receipt.error), "error");
        }
      } else if (ev && ev.purgedCount > 0 && failed > 0) {
        toast(t("quota.savedEvictedPartial", bytes(ev.maxBytes), ev.purgedCount, bytes(ev.freedBytes), bytes(ev.afterBytes), failed), "error");
      } else if (ev && ev.purgedCount > 0) {
        toast(t("quota.savedEvicted", bytes(ev.maxBytes), ev.purgedCount, bytes(ev.freedBytes), bytes(ev.afterBytes)));
      } else if (failed > 0) {
        toast(t("quota.savedBlocked", `${parsed} ${unit}`, failed), "error");
      } else {
        toast(t("quota.saved", `${parsed} ${unit}`));
      }
    } catch (error) {
      toast(errorText(error), "error");
    } finally {
      bump();
      setBusy(false);
    }
  }

  return (
    <>
      <div className="section-title">{t("quota.title")}</div>
      <section className="card quota-card" aria-label={t("quota.title")}>
        <div className="quota-head">
          <span className="setting-icon"><HardDrive aria-hidden /></span>
          <div className="quota-head-info">
            <div className="quota-head-title">
              <span>{t("quota.title")}</span>
              <span className={`tag${currentMax > 0 ? " ok" : ""}`}>{currentMax > 0 ? bytes(currentMax) : t("quota.unlimited")}</span>
            </div>
            <div className="quota-usage-row">
              <span>{t("quota.usage", bytes(s.graveBytes ?? 0), s.graveCount ?? 0)}</span>
            </div>
            {currentMax > 0 ? <GraveQuotaBar used={s.graveBytes ?? 0} max={currentMax} /> : null}
          </div>
          <Switch on={enabled} label={t("quota.limitToggle")} onToggle={toggleEnabled} />
        </div>
        {enabled ? (
          <div className="quota-controls">
            <div className="quota-presets" role="group" aria-label={t("quota.presets")}>
              <span className="hint">{t("quota.presets")}</span>
              {quotaPresets.map(([key, n, u, label]) => (
                <button key={key} type="button" className="quota-preset" aria-pressed={amount === n && unit === u}
                  onClick={() => { setAmount(n); setUnit(u); }}>
                  {label}
                </button>
              ))}
            </div>
            <div className="quota-custom">
              <span className="hint">{t("quota.custom")}</span>
              <input className="input" type="number" min={1} step="any" style={{ width: 96 }} aria-label={t("quota.custom")} value={amount} onChange={(e) => setAmount(e.target.value)} />
              <select className="select" aria-label={t("set.unitLabel")} value={unit} onChange={(e) => setUnit(e.target.value as "MB" | "GB")}>
                <option value="MB">MB</option>
                <option value="GB">GB</option>
              </select>
              <Button kind="primary" disabled={busy || !valid || !dirty} onClick={saveLimit}>{t("quota.save")}</Button>
            </div>
            <p className="quota-note">{t("quota.planAHint")}</p>
          </div>
        ) : (
          <p className="quota-note">{t("quota.desc")}</p>
        )}
      </section>
    </>
  );
}

// A folder, a number and a unit: no paths or "2w" to type unless wanted.
function AddWatch({ downloads }: { downloads?: string }) {
  const api = useApi();
  const { bump } = useRefresh();
  const toast = useToast();
  const [path, setPath] = useState("");
  const [count, setCount] = useState("2");
  const [unit, setUnit] = useState<"h" | "d" | "w">("w");
  const [age, setAge] = useState("first-seen");
  const n = Math.max(1, Math.floor(Number(count) || 0));
  const lifespan = `${n}${unit}`;
  async function pick() {
    try {
      const chosen = await api.PickFolder!();
      if (chosen) setPath(chosen);
    } catch (error) {
      toast(errorText(error), "error");
    }
  }
  return (
    <div className="card watch-add">
      <div className="toolbar" style={{ margin: 0 }}>
        <input className="input grow" placeholder={t("set.watchPath")} aria-label={t("set.watchPathLabel")} value={path} onChange={(e) => setPath(e.target.value)} />
        {api.PickFolder ? <Button icon={FolderOpen} onClick={pick}>{t("set.pickFolder")}</Button> : null}
        {downloads ? <Button kind="ghost" onClick={() => setPath(downloads)}>{t("set.useDownloads")}</Button> : null}
      </div>
      <div className="toolbar watch-rule">
        <span>{t("set.watchEach")}</span>
        <input className="input" type="number" min={1} max={999} style={{ width: 64 }} aria-label={t("col.lifespan")} value={count} onChange={(e) => setCount(e.target.value)} />
        <select className="select" aria-label={t("set.unitLabel")} value={unit} onChange={(e) => setUnit(e.target.value as "h" | "d" | "w")}>
          <option value="h">{t("unit.hour", n)}</option>
          <option value="d">{t("unit.day", n)}</option>
          <option value="w">{t("unit.week", n)}</option>
        </select>
        <span>{t("set.watchAfter")}</span>
        <select className="select" aria-label={t("set.ageLabel")} value={age} onChange={(e) => setAge(e.target.value)}>
          {ages().map(([v, label]) => <option key={v} value={v}>{label}</option>)}
        </select>
        <span className="grow" />
        <Button kind="primary" icon={Plus} onClick={async () => {
          if (!path.trim()) { toast(t("set.needPath"), "error"); return; }
          const reply = await api.SetWatch(path.trim(), lifespan, age);
          if (reply.error) { toast(reply.error, "error"); return; }
          toast(t("set.watchAdded"));
          setPath("");
          bump();
        }}>{t("set.addWatch")}</Button>
      </div>
      <p className="hint watch-preview">{path.trim() ? t("set.watchPreview", path.trim(), lifespanText(lifespan), age === "modified") : t("set.watchHint")}</p>
    </div>
  );
}

// What FileTomb has cleared so far, and the three steps every item goes
// through, so the words on the other pages mean something.
function Life({ lifetime, days }: { lifetime?: Lifetime; days: number }) {
  const steps: [string, string][] = [[t("life.step1"), t("life.step1Text")], [t("life.step2"), t("life.step2Text")], [t("life.step3"), t("life.step3Text", days)]];
  return (
    <section className="card life" aria-label={t("life.cleared")}>
      {lifetime ? (
        <div className="life-head">
          <span className="life-label">{t("life.cleared")}</span>
          <b className="life-num">{bytes(lifetime.buriedBytes)}</b>
          <span className="hint life-text">{lifetime.buried ? t("life.text", lifetime.buried, bytes(lifetime.purgedBytes), lifetime.resurrected) : t("life.none")}</span>
        </div>
      ) : null}
      <ol className="life-steps">
        {steps.map(([name, text], i) => <li key={name}><b><span className="life-step-n">{i + 1}</span>{name}</b><span>{text}</span></li>)}
      </ol>
    </section>
  );
}
