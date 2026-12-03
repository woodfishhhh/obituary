import * as Dialog from "@radix-ui/react-dialog";
import { Check, ChevronDown, ExternalLink, FolderClock, MousePointerClick, Power, ShieldCheck } from "lucide-react";
import { useEffect, useMemo, useState } from "react";
import { errorText, onboardingApi, useApi } from "../api";
import { t } from "../i18n";
import type { OnboardingState } from "../types";
import { Button, useToast } from "../ui";

export default function OnboardingWizard({ container, onDone }: { container?: HTMLElement | null; onDone: () => void }) {
  const api = useApi();
  const toast = useToast();
  const [state, setState] = useState<OnboardingState | null>(null);
  const [open, setOpen] = useState(false);
  const [autostart, setAutostart] = useState(true);
  const [watchDownloads, setWatchDownloads] = useState(true);
  const [menuOpen, setMenuOpen] = useState(false);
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
      setWatchDownloads(st.defaultWatchDownloads && Boolean(st.downloadsPath));
      setOpen(true);
    }, () => {});
    return () => { live = false; };
  }, [onb]);

  if (!open || !state || !onb) return null;

  const hasDownloads = Boolean(state.downloadsPath);
  const menuReadyTop = state.contextMenuInstalled && state.contextMenuMode === "win11_top_level";
  const menuReadyAny = state.contextMenuInstalled;
  const needsWin11Dev = state.isWindows11 && !state.developerMode && !menuReadyTop;

  async function handleStart() {
    if (!onb || busy) return;
    setBusy(true);
    try {
      const res = await onb.Complete({
        enableAutostart: autostart,
        watchDownloads: hasDownloads && watchDownloads,
      });
      setOpen(false);
      onDone();
      if (res.warnings && res.warnings.length > 0) {
        toast(t("onb.doneWarnToast", res.warnings.join("; ")), "error");
      } else if (res.downloadsWatchApplied && res.downloadsNeedsApprove) {
        toast(t("onb.doneApproveToast"));
      } else {
        toast(t("onb.doneToast"));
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

  async function handleEnableMenu() {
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
        setState(fresh);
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
                onChange={(e) => setWatchDownloads(e.target.checked)}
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
                    <span className="onb-safe">{t("onb.downloads.safe")}</span>
                  </>
                ) : (
                  <span className="onb-safe">{t("onb.downloads.missing")}</span>
                )}
              </span>
            </label>
          </div>

          {state.contextMenuSupported ? (
            <div className={`onb-menu${menuOpen ? " open" : ""}`}>
              <button type="button" className="onb-menu-toggle" aria-expanded={menuOpen} onClick={() => setMenuOpen((v) => !v)}>
                <MousePointerClick className="onb-menu-ico" aria-hidden />
                <span className="onb-menu-title">{t("onb.menu.title")}</span>
                {menuReadyAny ? (
                  <span className="tag ok onb-ready-tag"><Check aria-hidden />{t("onb.menu.ready")}</span>
                ) : null}
                <ChevronDown className="onb-menu-chevron" aria-hidden />
              </button>
              {menuOpen ? (
                <div className="onb-menu-body">
                  <p>
                    {menuReadyTop
                      ? t("onb.menu.readyWin11")
                      : menuReadyAny
                        ? t("onb.menu.readyClassic")
                        : needsWin11Dev
                          ? t("onb.menu.devHint")
                          : t("onb.menu.notInstalled")}
                  </p>
                  <div className="onb-menu-actions">
                    {needsWin11Dev && api.OpenDeveloperSettings ? (
                      <Button icon={ExternalLink} onClick={handleOpenDev}>{t("onb.menu.openDev")}</Button>
                    ) : null}
                    {!menuReadyTop ? (
                      <Button kind="ghost" disabled={menuBusy} onClick={handleEnableMenu}>
                        {menuBusy ? t("onb.menu.enabling") : t("onb.menu.enableNow")}
                      </Button>
                    ) : null}
                  </div>
                </div>
              ) : null}
            </div>
          ) : null}

          <div className="onb-footer">
            <Button kind="ghost" disabled={busy} onClick={handleSkip}>{t("onb.later")}</Button>
            <Button kind="primary" disabled={busy} onClick={handleStart}>
              {busy ? t("onb.starting") : t("onb.start")}
            </Button>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
