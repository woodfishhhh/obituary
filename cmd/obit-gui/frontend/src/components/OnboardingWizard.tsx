import * as Dialog from "@radix-ui/react-dialog";
import { Check, ChevronDown, ExternalLink, FolderClock, FolderPlus, Monitor, MousePointerClick, Power, Radar, ShieldCheck } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { errorText, listSuggestedFolders, onboardingApi, useApi } from "../api";
import { bytes, lifespanText } from "../format";
import { normalizePlatform, t, usePlatform } from "../i18n";
import type { OnboardingState, Settings, SuggestedFolder } from "../types";
import { Button, useToast } from "../ui";
import { resolveModalVisibility } from "./space_radar_state";
import { suggestedAge, suggestedAppTitle, suggestedSafeNote, isPathInsideDir } from "./SuggestedFoldersCard";

export default function OnboardingWizard({
  container,
  suppressed = false,
  onDone,
  onOpenRadar,
  onOpenChange,
}: {
  container?: HTMLElement | null;
  suppressed?: boolean;
  onDone: () => void;
  onOpenRadar?: () => void;
  onOpenChange?: (open: boolean) => void;
}) {
  const api = useApi();
  const toast = useToast();
  const [state, setState] = useState<OnboardingState | null>(null);
  const [open, setOpen] = useState(false);
  const [autostart, setAutostart] = useState(true);
  const [enableContextMenu, setEnableContextMenu] = useState(true);
  const [watchDownloads, setWatchDownloads] = useState(true);
  const [watchDesktop, setWatchDesktop] = useState(false);
  const [win11TipOpen, setWin11TipOpen] = useState(false);
  const [suggested, setSuggested] = useState<SuggestedFolder[]>([]);
  const [selectedSuggested, setSelectedSuggested] = useState<string[]>([]);
  const [moreFoldersOpen, setMoreFoldersOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [menuBusy, setMenuBusy] = useState(false);

  const onb = useMemo(() => onboardingApi(), []);

  useEffect(() => {
    if (!onb) return;
    let live = true;
    onb.Status().then((st) => {
      if (!live || !st.shouldShow) return;
      setState(st);
      setAutostart(st.defaultAutostart);
      setEnableContextMenu((st.defaultContextMenu ?? st.contextMenuSupported) && st.contextMenuSupported);
      setWatchDownloads(st.defaultWatchDownloads && Boolean(st.downloadsPath));
      setWatchDesktop(Boolean(st.defaultWatchDesktop) && Boolean(st.desktopPath));
      setSelectedSuggested([]);
      setMoreFoldersOpen(false);
      setOpen(true);
    }, () => {});
    return () => { live = false; };
  }, [onb]);

  const { showOnboarding } = resolveModalVisibility(open && Boolean(state && onb), suppressed);

  useEffect(() => {
    if (!showOnboarding) return;
    let live = true;
    listSuggestedFolders(api).then((list) => {
      if (!live) return;
      setSuggested(list.filter((f) => !f.alreadyWatched));
    }, () => {});
    return () => { live = false; };
  }, [api, showOnboarding]);

  useEffect(() => {
    onOpenChange?.(showOnboarding);
    return () => {
      onOpenChange?.(false);
    };
  }, [showOnboarding, onOpenChange]);

  if (!showOnboarding || !state || !onb) return null;

  const hasDownloads = Boolean(state.downloadsPath);
  const hasDesktop = Boolean(state.desktopPath);
  const visibleSuggested = suggested.filter(
    (f) => !(hasDownloads && watchDownloads && state.downloadsPath && isPathInsideDir(f.path, state.downloadsPath)),
  );
  const menuReadyTop = state.contextMenuInstalled && state.contextMenuMode === "win11_top_level";
  const menuReadyAny = state.contextMenuInstalled;
  const needsWin11Dev = state.contextMenuSupported && state.isWindows11 && !state.developerMode && !menuReadyTop;

  async function handleStart(openRadarAfter = false) {
    if (!onb || !state || busy) return;
    setBusy(true);
    try {
      const res = await onb.Complete({
        enableAutostart: autostart,
        enableContextMenu: state.contextMenuSupported && enableContextMenu,
        watchDownloads: hasDownloads && watchDownloads,
        watchDesktop: hasDesktop && watchDesktop,
      });
      const extraWarnings: string[] = [...(res.warnings ?? [])];
      if (selectedSuggested.length > 0) {
        const fn = api.SetWatchApproved ?? api.SetWatch;
        for (const folder of visibleSuggested) {
          if (!selectedSuggested.includes(folder.path)) continue;
          const days = folder.recommendedDays > 0 ? folder.recommendedDays : 30;
          try {
            const reply = await fn.call(api, folder.path, `${days}d`, suggestedAge(folder));
            if (reply.error) extraWarnings.push(reply.error);
          } catch (err) {
            extraWarnings.push(errorText(err));
          }
        }
      }
      setOpen(false);
      onDone();
      if (extraWarnings.length > 0) {
        toast(t("onb.doneWarnToast", extraWarnings.join("; ")), "error");
      } else if ((res.downloadsWatchApplied && res.downloadsNeedsApprove) || (res.desktopWatchApplied && res.desktopNeedsApprove)) {
        toast(t("onb.doneApproveToast"));
      } else {
        toast(t("onb.doneToast"));
      }
      if (openRadarAfter) {
        onOpenRadar?.();
      }
    } catch (error) {
      toast(errorText(error), "error");
    } finally {
      setBusy(false);
    }
  }

  async function handleSkip() {
    if (!onb || busy) return;
    setBusy(true);
    try {
      await onb.Skip();
      setOpen(false);
      onDone();
    } catch (error) {
      toast(errorText(error), "error");
    } finally {
      setBusy(false);
    }
  }

  async function handleRefreshMenu() {
    if (menuBusy) return;
    setMenuBusy(true);
    try {
      const plan = await api.PlanContextMenu(true);
      if (plan.changes.length > 0) {
        const receipt = await api.ApplyPlan(plan.id);
        if (receipt.error) {
          toast(receipt.error, "error");
          return;
        }
      }
      toast(t("onb.menu.enabledToast"));
      if (onb) {
        const fresh = await onb.Status();
        if (fresh.shouldShow) {
          setState((prev) =>
            prev
              ? {
                  ...prev,
                  contextMenuSupported: fresh.contextMenuSupported,
                  contextMenuInstalled: fresh.contextMenuInstalled,
                  contextMenuMode: fresh.contextMenuMode,
                  isWindows11: fresh.isWindows11,
                  developerMode: fresh.developerMode,
                  shellExtPresent: fresh.shellExtPresent,
                }
              : fresh,
          );
        } else if (api.Settings) {
          const settings: Settings = await api.Settings();
          setState((prev) =>
            prev
              ? {
                  ...prev,
                  contextMenuSupported: settings.capabilities?.contextMenu ?? prev.contextMenuSupported,
                  contextMenuInstalled: settings.contextMenuInstalled,
                  contextMenuMode: settings.contextMenuMode ?? prev.contextMenuMode,
                  isWindows11: settings.isWindows11 ?? prev.isWindows11,
                  developerMode: settings.developerMode ?? prev.developerMode,
                  shellExtPresent: settings.shellExtPresent ?? prev.shellExtPresent,
                }
              : prev,
          );
        }
      }
    } catch (error) {
      toast(errorText(error), "error");
    } finally {
      setMenuBusy(false);
    }
  }

  async function handleOpenDev() {
    if (!api.OpenDeveloperSettings) return;
    try {
      await api.OpenDeveloperSettings();
    } catch (error) {
      toast(errorText(error), "error");
    }
  }

  const hostPlatform = usePlatform();
  const isMac = normalizePlatform(state.platform ?? hostPlatform) === "darwin";
  const menuOptionDesc = t("onb.menu.optionDesc");
  const menuDesc = isMac
    ? (menuReadyAny ? t("onb.menu.readyMac") : t("onb.menu.optionDescMac"))
    : menuReadyTop
      ? t("onb.menu.readyWin11")
      : state.isWindows11 && state.developerMode && state.shellExtPresent
        ? t("onb.menu.optionDescWin11")
        : state.isWindows11
          ? t("onb.menu.optionDescClassic")
          : "";

  return (
    <Dialog.Root open={open} onOpenChange={(next) => { if (!next) void handleSkip(); }}>
      <Dialog.Portal container={container ?? undefined}>
        <Dialog.Overlay className="overlay" />
        <Dialog.Content className="dialog onb-dialog" aria-describedby="onb-subtitle">
          <div className="onb-header">
            <span className="onb-badge">
              <ShieldCheck aria-hidden />
              {t("onb.badge")}
            </span>
            <Dialog.Title className="onb-title">{t("onb.title")}</Dialog.Title>
            <Dialog.Description id="onb-subtitle" className="onb-subtitle">{t("onb.subtitle")}</Dialog.Description>
          </div>

          <div className="onb-cards">
            {state.contextMenuSupported ? (
              <label className={`onb-option${enableContextMenu ? " on" : ""}`}>
                <input
                  type="checkbox"
                  checked={enableContextMenu}
                  disabled={busy}
                  onChange={(e) => setEnableContextMenu(e.target.checked)}
                />
                <span className="onb-option-icon"><MousePointerClick aria-hidden /></span>
                <span className="onb-option-body">
                  <span className="onb-option-head">
                    <b>{t("onb.menu.optionTitle")}</b>
                    {menuReadyAny ? <span className="tag ok onb-ready-tag"><Check aria-hidden />{t("onb.menu.ready")}</span> : null}
                  </span>
                  <span className="onb-option-desc">{menuOptionDesc}</span>
                  {menuDesc && menuDesc !== menuOptionDesc ? <span className="onb-safe">{menuDesc}</span> : null}
                </span>
              </label>
            ) : null}

            <label className={`onb-option${autostart ? " on" : ""}`}>
              <input
                type="checkbox"
                checked={autostart}
                disabled={busy}
                onChange={(e) => setAutostart(e.target.checked)}
              />
              <span className="onb-option-icon"><Power aria-hidden /></span>
              <span className="onb-option-body">
                <span className="onb-option-head">
                  <b>{t("onb.autostart.title")}</b>
                  {state.autostartEnabled ? <span className="tag ok">{t("onb.autostart.already")}</span> : null}
                </span>
                <span className="onb-option-desc">{t("onb.autostart.desc")}</span>
              </span>
            </label>

            <label className={`onb-option${hasDownloads && watchDownloads ? " on" : ""}${!hasDownloads ? " disabled" : ""}`}>
              <input
                type="checkbox"
                checked={hasDownloads && watchDownloads}
                disabled={busy || !hasDownloads}
                onChange={(e) => {
                  const on = e.target.checked;
                  setWatchDownloads(on);
                  if (on && state.downloadsPath) {
                    setSelectedSuggested((prev) => prev.filter((p) => !isPathInsideDir(p, state.downloadsPath)));
                  }
                }}
              />
              <span className="onb-option-icon"><FolderClock aria-hidden /></span>
              <span className="onb-option-body">
                <span className="onb-option-head">
                  <b>{t("onb.downloads.title")}</b>
                  {state.downloadsWatchExists ? <span className="tag ok">{t("onb.downloads.already")}</span> : null}
                </span>
                <span className="onb-option-desc">{t("onb.downloads.desc")}</span>
                {hasDownloads ? (
                  <>
                    <span className="onb-path" title={state.downloadsPath}>{state.downloadsPath}</span>
                    <span className="onb-safe">{t("onb.downloads.instantSafe")}</span>
                  </>
                ) : (
                  <span className="onb-safe">{t("onb.downloads.missing")}</span>
                )}
              </span>
            </label>

            <label className={`onb-option${hasDesktop && watchDesktop ? " on" : ""}${!hasDesktop ? " disabled" : ""}`}>
              <input
                type="checkbox"
                checked={hasDesktop && watchDesktop}
                disabled={busy || !hasDesktop}
                onChange={(e) => setWatchDesktop(e.target.checked)}
              />
              <span className="onb-option-icon"><Monitor aria-hidden /></span>
              <span className="onb-option-body">
                <span className="onb-option-head">
                  <b>{t("onb.desktop.title")}</b>
                  {state.desktopWatchExists ? <span className="tag ok">{t("onb.desktop.already")}</span> : null}
                </span>
                <span className="onb-option-desc">{t("onb.desktop.desc")}</span>
                {hasDesktop ? (
                  <>
                    <span className="onb-path" title={state.desktopPath}>{state.desktopPath}</span>
                    <span className="onb-safe">{isMac ? t("onb.desktop.safeMac") : t("onb.desktop.safe")}</span>
                  </>
                ) : (
                  <span className="onb-safe">{t("onb.desktop.missing")}</span>
                )}
              </span>
            </label>
          </div>

          {visibleSuggested.length > 0 ? (
            <div className={`onb-menu onb-more-wrap${moreFoldersOpen ? " open" : ""}`}>
              <button type="button" className="onb-menu-toggle" aria-expanded={moreFoldersOpen} onClick={() => setMoreFoldersOpen((v) => !v)}>
                <FolderPlus className="onb-menu-ico" aria-hidden />
                <span className="onb-menu-title">{t("suggest.moreTitle")}</span>
                <span className="tag">{visibleSuggested.length}</span>
                <ChevronDown className="onb-menu-chevron" aria-hidden />
              </button>
              {moreFoldersOpen ? (
                <div className="onb-more-list">
                  <span className="onb-safe">{t("suggest.moreHint", visibleSuggested.length)}</span>
                  {visibleSuggested.map((folder) => {
                    const checked = selectedSuggested.includes(folder.path);
                    const days = folder.recommendedDays > 0 ? folder.recommendedDays : 30;
                    const stats = folder.fileCount > 0 ? t("suggest.stats", folder.fileCount, bytes(folder.totalBytes)) : t("suggest.statsEmpty");
                    return (
                      <label key={folder.id} className={`onb-more-item${checked ? " on" : ""}`}>
                        <input
                          type="checkbox"
                          checked={checked}
                          disabled={busy}
                          onChange={(e) => {
                            const on = e.target.checked;
                            setSelectedSuggested((prev) => (on ? [...prev, folder.path] : prev.filter((p) => p !== folder.path)));
                          }}
                        />
                        <span className="onb-more-meta">
                          <span className="onb-more-head">
                            <b>{suggestedAppTitle(folder.appKey)}</b>
                            <span className="tag">{lifespanText(`${days}d`)}</span>
                            <span className="tag">{stats}</span>
                          </span>
                          <span className="onb-path" title={folder.path}>{folder.path}</span>
                          <span className="onb-safe">{suggestedSafeNote(folder)}</span>
                        </span>
                      </label>
                    );
                  })}
                </div>
              ) : null}
            </div>
          ) : null}

          {needsWin11Dev ? (
            <div className={`onb-menu${win11TipOpen ? " open" : ""}`}>
              <button type="button" className="onb-menu-toggle" aria-expanded={win11TipOpen} onClick={() => setWin11TipOpen((v) => !v)}>
                <MousePointerClick className="onb-menu-ico" aria-hidden />
                <span className="onb-menu-title">{t("onb.menu.upgradeTitle")}</span>
                <ChevronDown className="onb-menu-chevron" aria-hidden />
              </button>
              {win11TipOpen ? (
                <div className="onb-menu-body">
                  <p>{t("onb.menu.devHint")}</p>
                  <div className="onb-menu-actions">
                    {api.OpenDeveloperSettings ? (
                      <Button icon={ExternalLink} onClick={handleOpenDev}>{t("onb.menu.openDev")}</Button>
                    ) : null}
                    <Button kind="ghost" disabled={menuBusy} onClick={handleRefreshMenu}>
                      {menuBusy ? t("onb.menu.enabling") : t("set.menuRefresh")}
                    </Button>
                  </div>
                </div>
              ) : null}
            </div>
          ) : null}

          {onOpenRadar ? (
            <div className="onb-radar-card" role="region" aria-label={t("radar.onbTitle")}>
              <span className="onb-radar-ico"><Radar size={16} aria-hidden /></span>
              <div className="onb-radar-copy">
                <b>{t("radar.onbTitle")}</b>
                <span>{t("radar.onbDesc")}</span>
              </div>
              <button type="button" className="radar-quick-btn compact" disabled={busy} onClick={() => void handleStart(true)}>
                <Radar size={13} aria-hidden />
                <span>{t("radar.onbAction")}</span>
              </button>
            </div>
          ) : null}

          <div className="onb-footer">
            <Button kind="ghost" disabled={busy} onClick={handleSkip}>{t("onb.later")}</Button>
            <Button kind="primary" disabled={busy} onClick={() => void handleStart(false)}>
              {busy ? t("onb.starting") : t("onb.start")}
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
