import { AppWindow, Archive, CalendarClock, ClipboardList, Compass, FileCode2, FolderClock, HardDrive, Inbox, Info, Languages, LayoutGrid, ListChecks, Monitor, MousePointerClick, PanelBottom, PauseCircle, Power, RotateCcw, SlidersHorizontal, Sparkles, Terminal, type LucideIcon } from "lucide-react";
import { Fragment, useEffect, useMemo, useRef, useState, type KeyboardEvent, type ReactNode } from "react";
import { errorText, onboardingApi, useApi } from "../api";
import { parseSizeUnit, useSizeUnitChoice } from "../bytes";
import { useReopenOnboarding } from "../components/DropIngestModal";
import FolderPolicySection from "../components/FolderPolicySection";
import NotificationSettingsSection from "../components/NotificationSettingsSection";
import { useLoad, useRefresh } from "../hooks";
import { normalizePlatform, t, useLangChoice, type Platform } from "../i18n";
import { LangFlag } from "../i18n/flags";
import { askDecisions, setAskDecisions } from "../prefs";
import {
  nextSettingsTabOnKey,
  resolveActiveSettingsTab,
  resolveSettingsTabs,
  sectionDomId,
  type SettingsSectionId,
  type SettingsTabId,
} from "../settings_tabs";
import type { Plan, PlanReceipt, ProposalMode, WatchPolicy, WatchScanStatus } from "../types";
import { Button, Head, Outcome, Seg, Skeleton, useConfirm, useSettingsNav, useToast, type OutcomeNote } from "../ui";
import About from "./About";
import Appearance from "./Appearance";
import { modes } from "./Decisions";
import GraveyardQuotaCard from "./settings/GraveyardQuotaCard";
import { ContextMenuSetting, Life, Setting, Switch } from "./settings/SettingsControls";

const actions = ["settings", "graveyardMaxSize", "contextMenu", "autostart", "pause", "language", "sizeUnit", "sessionSummary", "sessionCleanup", "proposalMode", "updateCheck", "trayIcon", "taskbar", "startMenu", "desktopShortcut"] as const;
function actionText(action: string, platform: Platform) {
  if (action === "contextMenu") {
    if (platform === "darwin") return t("set.action.contextMenuMac");
    if (platform === "linux") return t("set.action.contextMenuLinux");
  }
  return (actions as readonly string[]).includes(action) ? t(`set.action.${action as (typeof actions)[number]}`) : action;
}
const EMPTY_POLICIES: WatchPolicy[] = [];
const EMPTY_SCANS: WatchScanStatus[] = [];

const TAB_ICONS: Record<SettingsTabId, LucideIcon> = {
  general: SlidersHorizontal,
  cleanup: FolderClock,
  integration: MousePointerClick,
  advanced: Terminal,
  about: Info,
};

function tabLabel(id: SettingsTabId): string {
  switch (id) {
    case "general": return t("set.tab.general");
    case "cleanup": return t("set.tab.cleanup");
    case "integration": return t("set.tab.integration");
    case "advanced": return t("set.tab.advanced");
    case "about": return t("set.tab.about");
  }
}

function withInspectWarn(desc: ReactNode, warn?: string): ReactNode {
  if (!warn) return desc;
  return (
    <div className="menu-status">
      <div>{desc}</div>
      <div className="setting-warn" role="status">
        <span className="tag warn">{t("set.inspectWarnBadge")}</span>
        <span>{t("set.inspectWarn", warn)}</span>
      </div>
    </div>
  );
}

export default function Settings() {
  const api = useApi();
  const { version, bump } = useRefresh();
  const confirm = useConfirm();
  const toast = useToast();
  const reopenOnboarding = useReopenOnboarding();
  const settingsNav = useSettingsNav();
  const hasOnboardingBridge = useMemo(() => Boolean(onboardingApi()), []);
  const { data, error, loading } = useLoad(() => Promise.all([api.Settings(), api.Watches()]), [api, version]);
  const [days, setDays] = useState<string | null>(null);
  const [note, setNote] = useState<OutcomeNote | null>(null);
  const [ask, setAsk] = useState(askDecisions);
  const [localTab, setLocalTab] = useState<SettingsTabId>("general");
  const [highlight, setHighlight] = useState<{ section: SettingsSectionId; seq: number } | null>(null);
  const highlighted = highlight?.section ?? null;
  const tabButtonRefs = useRef<Partial<Record<SettingsTabId, HTMLButtonElement | null>>>({});
  const langChoice = useLangChoice();
  const sizeUnitChoice = useSizeUnitChoice();
  const { data: release } = useLoad(() => (api.Update ? api.Update() : Promise.resolve(null)), [api]);

  const s = data?.[0];
  const watches = data?.[1];
  const platform = normalizePlatform(s?.capabilities?.platform ?? langChoice?.platform);
  const showContextMenu = Boolean(s && s.capabilities?.contextMenu !== false);
  const showTray = Boolean(s && s.capabilities?.trayVisibility !== false && s.trayIcon !== undefined && api.PlanTrayIcon);
  const showTaskbar = Boolean(s && s.capabilities?.taskbar !== false && s.taskbar !== undefined && api.PlanTaskbar);
  const showStartMenu = Boolean(s && s.capabilities?.startMenu !== false && s.startMenu !== undefined && api.PlanStartMenu);
  const showDesktop = Boolean(s && s.capabilities?.desktopShortcut !== false && s.desktopShortcut !== undefined && api.PlanDesktopShortcut);
  const showEntryShortcuts = showTray || showTaskbar || showStartMenu || showDesktop;
  const hasIntegration = showContextMenu || showEntryShortcuts;
  const hasAdvanced = Boolean(
    s && (
      (s.proposalMode !== undefined && api.PlanProposalMode) ||
      (s.sessionSummary !== undefined && api.PlanSessionSummary) ||
      (s.sessionCleanup !== undefined && api.PlanSessionCleanup)
    ),
  );

  const tabs = useMemo(
    () => resolveSettingsTabs({ hasIntegration, hasAdvanced }),
    [hasIntegration, hasAdvanced],
  );
  const rememberedTab = settingsNav?.tab ?? localTab;
  const requested = settingsNav?.request ?? null;
  const activeTab = resolveActiveSettingsTab(requested?.tab, rememberedTab, tabs);

  function selectTab(next: SettingsTabId, focus = false) {
    setHighlight(null);
    setLocalTab(next);
    settingsNav?.setTab(next);
    if (requested) settingsNav?.consumeRequest(requested.seq);
    if (focus) tabButtonRefs.current[next]?.focus();
  }

  // Consume cross-page deep-link navigation once the target panel is ready,
  // recording any target section in local state so scroll/clear runs in its
  // own decoupled effect without being cancelled by consumeRequest.
  useEffect(() => {
    if (!data || !requested) return;
    const resolved = resolveActiveSettingsTab(requested.tab, rememberedTab, tabs);
    setLocalTab(resolved);
    settingsNav?.setTab(resolved);
    settingsNav?.consumeRequest(requested.seq);
    if (requested.section && resolved === requested.tab) {
      setHighlight({ section: requested.section, seq: requested.seq });
    }
  }, [data, requested, rememberedTab, tabs, settingsNav]);

  useEffect(() => {
    if (!highlight) return;
    const { section, seq } = highlight;
    const frame = requestAnimationFrame(() => {
      const targetEl = document.getElementById(sectionDomId(section));
      targetEl?.scrollIntoView({ behavior: "smooth", block: "center" });
    });
    const timer = setTimeout(() => {
      setHighlight((cur) => (cur?.seq === seq ? null : cur));
    }, 1800);
    return () => {
      cancelAnimationFrame(frame);
      clearTimeout(timer);
    };
  }, [highlight]);

  if (loading && !data) {
    return (
      <div className="settings-shell">
        <Head title={t("page.settings")} />
        <div className="card"><Skeleton /></div>
      </div>
    );
  }

  if (!s || !watches) {
    return (
      <div className="settings-shell">
        <Head title={t("page.settings")} />
        <div className="notice error settings-error" role="alert">
          <span className="settings-error-text">{t("set.readError", error || t("dec.noReply"))}</span>
          <Button kind="primary" icon={RotateCcw} onClick={bump}>{t("up.retry")}</Button>
        </div>
      </div>
    );
  }

  const policies = watches.policies ?? EMPTY_POLICIES;
  const scans = watches.scans ?? EMPTY_SCANS;

  // Only changes with consequences ask first: new Explorer menu entries and
  // the graveyard mode. The rest apply at once and say what changed.
  async function apply(plan: Plan, title: string, opts: { after?: () => Promise<void>; ask?: boolean; body?: ReactNode } = {}) {
    const { after, ask = false, body } = opts;
    if (!plan.changes.length) { toast(t("set.already")); return; }
    const ok = !ask || await confirm({
      title,
      body: body ?? <><p>{actionText(plan.action, platform)}</p><div className="diff">{plan.changes.map((c, i) => <Fragment key={i}><span className="diff-target">{c.target}</span><span>{c.before ? <s>{c.before}</s> : t("set.none")} → <b>{c.after || t("set.deleted")}</b></span></Fragment>)}</div></>,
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

  async function runPlan(makePlan: () => Promise<Plan>, title: string, opts?: { after?: () => Promise<void>; ask?: boolean; body?: ReactNode }) {
    try {
      await apply(await makePlan(), title, opts);
    } catch (err) {
      toast(errorText(err), "error");
    }
  }

  function handleTabKeyDown(e: KeyboardEvent<HTMLButtonElement>) {
    const next = nextSettingsTabOnKey(e.key, activeTab, tabs);
    if (!next) return;
    e.preventDefault();
    selectTab(next, true);
  }

  const effectiveLangLabel = s.effectiveLanguage === "zh-CN"
    ? t("lang.zh")
    : s.effectiveLanguage === "zh-TW"
      ? t("lang.zhTW")
      : s.effectiveLanguage === "ja"
        ? t("lang.ja")
        : t("lang.en");

  const hasUpdateDot = Boolean(release?.newer);
  const hasIntegrationInspectError = Boolean(s.contextMenuError || s.startMenuError || s.desktopShortcutError);
  const hasIntegrationWarn = Boolean(s.legacyMenuDetected || hasIntegrationInspectError);
  const integrationWarnLabel = hasIntegrationInspectError && s.legacyMenuDetected
    ? `${t("set.inspectWarnBadge")} · ${t("set.menuBadgeLegacy")}`
    : hasIntegrationInspectError
      ? t("set.inspectWarnBadge")
      : t("set.menuBadgeLegacy");

  return (
    <div className="settings-shell">
      <Head title={t("page.settings")} />
      {error ? (
        <div className="notice error settings-error" role="alert">
          <span className="settings-error-text">{t("set.readError", error)}</span>
          <Button kind="ghost" icon={RotateCcw} onClick={bump}>{t("up.retry")}</Button>
        </div>
      ) : null}
      <div className="settings-tabs-bar" role="tablist" aria-label={t("set.tabsLabel")}>
        {tabs.map((id) => {
          const Icon = TAB_ICONS[id];
          const selected = activeTab === id;
          const showUpdateDot = id === "about" && hasUpdateDot;
          const showWarnDot = id === "integration" && hasIntegrationWarn;
          return (
            <button
              key={id}
              ref={(el) => { tabButtonRefs.current[id] = el; }}
              id={`settings-tab-${id}`}
              type="button"
              role="tab"
              className="settings-tab"
              aria-selected={selected}
              aria-controls={`settings-panel-${id}`}
              tabIndex={selected ? 0 : -1}
              onClick={() => selectTab(id)}
              onKeyDown={handleTabKeyDown}
            >
              <Icon size={15} aria-hidden />
              <span>{tabLabel(id)}</span>
              {showUpdateDot ? (
                <span className="settings-tab-dot" title={t("set.tab.aboutUpdateDot")} aria-label={t("set.tab.aboutUpdateDot")} />
              ) : null}
              {showWarnDot ? (
                <span className="settings-tab-dot warn" title={integrationWarnLabel} aria-label={integrationWarnLabel} />
              ) : null}
            </button>
          );
        })}
      </div>

      {note ? <Outcome note={note} onClose={() => setNote(null)} /> : null}

      <div
        id={`settings-panel-${activeTab}`}
        role="tabpanel"
        aria-labelledby={`settings-tab-${activeTab}`}
        className="settings-panel"
      >
        {activeTab === "general" ? (
          <>
            <div className="section-title">{t("set.section.basics")}</div>
            <div className="card">
              {s.language !== undefined && api.PlanLanguage ? (
                <div className="setting setting-lang">
                  <span className="setting-icon"><Languages aria-hidden /></span>
                  <div className="setting-lang-body">
                    <div className="setting-lang-head">
                      <span className="setting-label">{t("lang.title")}</span>
                      {s.language === "auto" && s.effectiveLanguage ? (
                        <span className="hint">{t("lang.systemIs", effectiveLangLabel)}</span>
                      ) : null}
                    </div>
                    <Seg<string> label={t("lang.title")} value={s.language} onChange={async (v) => {
                      // Same flow as the switches: preview, confirm, apply. Then the
                      // window takes the language the backend now resolves to.
                      try {
                        const plan = await api.PlanLanguage!(v);
                        await apply(plan, t("lang.changed"), { after: async () => langChoice?.adopt((await api.Settings()).effectiveLanguage) });
                      } catch (error) {
                        toast(errorText(error), "error");
                      }
                    }} options={[
                      ["auto", t("lang.system")],
                      ["zh-CN", <span className="lang-opt"><LangFlag flag="cn" /><span>{t("lang.zh")}</span></span>],
                      ["zh-TW", <span className="lang-opt"><LangFlag flag="cn" /><span>{t("lang.zhTW")}</span></span>],
                      ["ja", <span className="lang-opt"><LangFlag flag="jp" /><span>{t("lang.ja")}</span></span>],
                      ["en", <span className="lang-opt"><LangFlag flag="us" /><span>{t("lang.en")}</span></span>],
                    ]} />
                  </div>
                </div>
              ) : null}
              {s.sizeUnit !== undefined && api.PlanSizeUnit ? (
                <Setting icon={HardDrive} label={t("set.sizeUnit")} desc={t("set.sizeUnitDesc")}>
                  <Seg<string>
                    label={t("set.sizeUnit")}
                    value={parseSizeUnit(s.sizeUnit) ?? "mb"}
                    onChange={async (v) => {
                      try {
                        const plan = await api.PlanSizeUnit!(v);
                        await apply(plan, t("set.sizeUnitChanged"), {
                          after: async () => {
                            const next = await api.Settings();
                            sizeUnitChoice?.adopt(next.effectiveSizeUnit ?? next.sizeUnit ?? v);
                          },
                        });
                      } catch (error) {
                        toast(errorText(error), "error");
                      }
                    }}
                    options={[
                      ["mb", t("set.sizeUnitMb")],
                      ["mib", t("set.sizeUnitMib")],
                    ]}
                  />
                </Setting>
              ) : null}
              <Setting icon={Power} label={t("set.autostart")} desc={withInspectWarn(t("set.autostartDesc"), s.autostartError)}>
                <Switch on={s.autostart} label={t("set.autostart")} onToggle={() => void runPlan(() => api.PlanAutostart(!s.autostart), s.autostart ? t("set.autostartOff") : t("set.autostartOn"))} />
              </Setting>
              <Setting icon={ListChecks} label={t("set.askDecisions")} desc={ask ? t("set.askDecisionsOn") : t("set.askDecisionsOff")}>
                <Switch on={ask} label={t("set.askDecisions")} onToggle={() => { setAskDecisions(!ask); setAsk(!ask); toast(!ask ? t("set.askDecisionsOnDone") : t("set.askDecisionsOffDone")); }} />
              </Setting>
              {reopenOnboarding && api.ResetOnboarding && hasOnboardingBridge ? (
                <Setting icon={Compass} label={t("set.reopenOnboarding")} desc={t("set.reopenOnboardingDesc")}>
                  <Button onClick={async () => {
                    try {
                      await reopenOnboarding();
                      toast(t("set.reopenOnboardingToast"));
                    } catch (error) {
                      toast(errorText(error), "error");
                    }
                  }}>{t("set.reopenOnboardingBtn")}</Button>
                </Setting>
              ) : null}
            </div>

            <Appearance />
            <NotificationSettingsSection notifications={s.notifications} onSaved={bump} />
          </>
        ) : null}

        {activeTab === "cleanup" ? (
          <>
            <div className="section-title">{t("set.section.cleanup")}</div>
            <div className="card">
              <Setting icon={PauseCircle} label={t("set.auto")} desc={withInspectWarn(s.pausedError ? t("set.autoUnknown") : s.paused ? t("set.autoPaused") : t("set.autoOn"), s.pausedError)}>
                <Switch on={s.pausedError ? false : !s.paused} disabled={Boolean(s.pausedError)} label={t("set.auto")} onToggle={() => void runPlan(() => api.PlanPause(!s.paused), s.paused ? t("set.resumed") : t("set.paused"))} />
              </Setting>
              <Setting icon={Archive} label={t("set.mode")} desc={s.mode === "recycle" ? t("set.modeRecycle") : t("set.modeGraveyard")}>
                <select className="select" value={s.mode} aria-label={t("set.mode")} onChange={(e) => { const recycle = e.target.value === "recycle"; void runPlan(() => api.PlanSettings(e.target.value, s.retentionDays), recycle ? t("set.toRecycle") : t("set.toGraveyard"), { ask: true, body: <p>{recycle ? t("set.toRecycleBody") : t("set.toGraveyardBody", s.retentionDays)}</p> }); }}>
                  <option value="graveyard">{t("set.graveyardOption")}</option>
                  {s.capabilities?.recycle !== false && <option value="recycle">{t("set.recycle")}</option>}
                </select>
              </Setting>
              <Setting icon={CalendarClock} label={t("set.retention")} desc={t("set.retentionDesc")}>
                <span className="toolbar" style={{ margin: 0 }}>
                  <input className="input" type="number" min={1} max={365} style={{ width: 72 }} aria-label={t("set.retentionDays")} value={days ?? String(s.retentionDays)} onChange={(e) => setDays(e.target.value)} />
                  <span className="hint">{t("set.daysUnit")}</span>
                  {days !== null && days !== String(s.retentionDays) ? <Button kind="primary" onClick={() => void runPlan(() => api.PlanSettings(s.mode, Number(days)), t("set.retentionDone", Number(days)))}>{t("set.save")}</Button> : null}
                </span>
              </Setting>
            </div>

            {api.PlanGraveyardMaxSize ? <GraveyardQuotaCard s={s} highlighted={highlighted === "quota"} /> : null}
            <FolderPolicySection s={s} policies={policies} scans={scans} />
          </>
        ) : null}

        {activeTab === "integration" ? (
          <>
            {showContextMenu ? (
              <>
                <div className="section-title">
                  {platform === "darwin"
                    ? t("set.section.contextMenuMac")
                    : platform === "linux"
                      ? t("set.section.contextMenuLinux")
                      : t("set.section.contextMenu")}
                </div>
                <div className="card">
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
                </div>
              </>
            ) : null}
            {showEntryShortcuts ? (
              <>
                <div className="section-title">{t("set.entry")}</div>
                <div className="card">
                  {showTray ? (
                    <Setting icon={PanelBottom} label={t("set.tray")} desc={t("set.trayDesc")}>
                      <Switch on={s.trayIcon!} label={t("set.tray")} onToggle={() => void runPlan(() => api.PlanTrayIcon!(!s.trayIcon), s.trayIcon ? t("set.trayOff") : t("set.trayOn"))} />
                    </Setting>
                  ) : null}
                  {showTaskbar ? (
                    <Setting icon={AppWindow} label={t("set.taskbar")} desc={t("set.taskbarDesc")}>
                      <Switch on={s.taskbar!} label={t("set.taskbar")} onToggle={() => void runPlan(() => api.PlanTaskbar!(!s.taskbar), s.taskbar ? t("set.taskbarOff") : t("set.taskbarOn"))} />
                    </Setting>
                  ) : null}
                  {showStartMenu ? (
                    <Setting icon={LayoutGrid} label={t("set.startMenu")} desc={withInspectWarn(t("set.startMenuDesc"), s.startMenuError)}>
                      <Switch on={s.startMenu!} label={t("set.startMenu")} onToggle={() => void runPlan(() => api.PlanStartMenu!(!s.startMenu), s.startMenu ? t("set.startMenuOff") : t("set.startMenuOn"))} />
                    </Setting>
                  ) : null}
                  {showDesktop ? (
                    <Setting icon={Monitor} label={t("set.desktop")} desc={withInspectWarn(t("set.desktopDesc"), s.desktopShortcutError)}>
                      <Switch on={s.desktopShortcut!} label={t("set.desktop")} onToggle={() => void runPlan(() => api.PlanDesktopShortcut!(!s.desktopShortcut), s.desktopShortcut ? t("set.desktopOff") : t("set.desktopOn"))} />
                    </Setting>
                  ) : null}
                </div>
              </>
            ) : null}
          </>
        ) : null}

        {activeTab === "advanced" && hasAdvanced ? (
          <>
            <div className="section-title">{t("set.devAiTitle")}</div>
            <p className="hint section-deck">{t("set.devAiDesc")}</p>
            <div className="card">
              {s.proposalMode !== undefined && api.PlanProposalMode ? (
                <Setting
                  id="settings-section-proposal-mode"
                  className={highlighted === "proposal-mode" ? "settings-highlight" : ""}
                  icon={Inbox}
                  label={t("dec.mode")}
                  desc={t(`dec.modeDesc.${(modes as string[]).includes(s.proposalMode) ? (s.proposalMode as ProposalMode) : "off"}`)}
                >
                  <select className="select" value={s.proposalMode} aria-label={t("dec.mode")} onChange={(e) => {
                    const next = e.target.value as ProposalMode;
                    void runPlan(() => api.PlanProposalMode!(next), t("dec.modeDone", t(`dec.mode.${next}`)), { ask: next === "auto", body: <p>{t("dec.askAutoBody")}</p> });
                  }}>
                    {modes.map((m) => <option key={m} value={m}>{t(`dec.mode.${m}`)}</option>)}
                  </select>
                </Setting>
              ) : null}
              {s.sessionSummary !== undefined && api.PlanSessionSummary ? (
                <Setting icon={ClipboardList} label={t("set.summary")} desc={t("set.summaryDesc")}>
                  <Switch on={s.sessionSummary} label={t("set.summary")} onToggle={() => void runPlan(() => api.PlanSessionSummary!(!s.sessionSummary), s.sessionSummary ? t("set.summaryOff") : t("set.summaryOn"))} />
                </Setting>
              ) : null}
              {s.sessionCleanup !== undefined && api.PlanSessionCleanup ? (
                <Setting icon={Sparkles} label={t("set.cleanup")} desc={t("set.cleanupDesc")}>
                  <Switch on={s.sessionCleanup} label={t("set.cleanup")} onToggle={() => void runPlan(() => api.PlanSessionCleanup!(!s.sessionCleanup), s.sessionCleanup ? t("set.cleanupOff") : t("set.cleanupOn"))} />
                </Setting>
              ) : null}
            </div>
          </>
        ) : null}

        {activeTab === "about" ? (
          <>
            {api.Update ? (
              <>
                <div className="section-title">{t("upd.title")}</div>
                <div className={highlighted === "about" ? "settings-highlight-wrap" : undefined}>
                  <About apply={(plan, title) => apply(plan, title)} switchFor={(on, label, onToggle) => <Switch on={on} label={label} onToggle={onToggle} />} />
                </div>
              </>
            ) : null}

            <div className="section-title">{t("set.section.overview")}</div>
            <Life lifetime={s.lifetime} graveBytes={s.graveBytes ?? 0} days={s.retentionDays} />

            <div className="section-title">{t("set.section.config")}</div>
            <div className="card settings-config-card">
              <div className="setting setting-config">
                <span className="setting-icon"><FileCode2 aria-hidden /></span>
                <span className="setting-label">{t("set.configLabel")}</span>
                <code className="settings-config-path" title={s.configPath}>{s.configPath}</code>
              </div>
            </div>
          </>
        ) : null}
      </div>
    </div>
  );
}
