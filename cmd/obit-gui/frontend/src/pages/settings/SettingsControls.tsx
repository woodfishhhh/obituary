import { Archive, ExternalLink, MousePointerClick, RefreshCw } from "lucide-react";
import type { ReactNode } from "react";
import { bytes } from "../../format";
import { t } from "../../i18n";
import type { Lifetime, Settings as SettingsData } from "../../types";
import { Button } from "../../ui";

export function Setting({
  id,
  className = "",
  icon: Icon,
  label,
  desc,
  children,
}: {
  id?: string;
  className?: string;
  icon: typeof Archive;
  label: string;
  desc: ReactNode;
  children: ReactNode;
}) {
  return (
    <div id={id} className={`setting ${className}`.trim()}>
      <span className="setting-icon"><Icon aria-hidden /></span>
      <span className="setting-label">{label}</span>
      <div className="setting-desc">{desc}</div>
      {children}
    </div>
  );
}

export function Switch({ on, label, onToggle, disabled }: { on: boolean; label: string; onToggle: () => void; disabled?: boolean }) {
  return <button type="button" role="switch" className="switch" aria-checked={on} aria-label={label} disabled={disabled} onClick={onToggle} />;
}

export function ContextMenuSetting({ s, onToggle, onUpgradeOrRefresh, onOpenDevSettings }: {
  s: SettingsData;
  onToggle: () => Promise<void>;
  onUpgradeOrRefresh: (isLegacy: boolean) => Promise<void>;
  onOpenDevSettings?: () => Promise<void>;
}) {
  const isWin11Top = s.contextMenuInstalled && s.contextMenuMode === "win11_top_level" && s.contextMenuCurrent && !s.legacyMenuDetected;
  const isWin11ClassicFallback = s.contextMenuInstalled && s.isWindows11 && s.contextMenuMode === "classic" && !s.legacyMenuDetected && (s.contextMenuFallbackReason === "developer_mode_off" || !s.developerMode);
  const isWin11MissingDll = s.contextMenuInstalled && s.isWindows11 && s.contextMenuFallbackReason === "missing_dll" && !s.legacyMenuDetected;
  const isWin11ReadyToUpgrade = s.contextMenuInstalled && s.isWindows11 && s.contextMenuMode === "classic" && !s.legacyMenuDetected && Boolean(s.developerMode) && Boolean(s.shellExtPresent);

  const platform = s.capabilities?.platform;
  let badge: { text: string; tone: "" | "ok" | "warn" } | null = null;
  let text = platform === "darwin"
    ? t("set.menuDescMac")
    : platform === "linux"
      ? t("set.menuDescLinux")
      : t("set.menuDesc");
  if (s.contextMenuError) {
    badge = { text: t("set.inspectWarnBadge"), tone: "warn" };
    text = t("set.inspectWarn", s.contextMenuError);
  } else if (s.legacyMenuDetected) {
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

// What FileTomb has truly freed, what rests recoverably in the graveyard, and
// how many items were rescued — paired with the three lifecycle steps.
export function Life({ lifetime, graveBytes, days }: { lifetime?: Lifetime; graveBytes: number; days: number }) {
  const steps: [string, string][] = [[t("life.step1"), t("life.step1Text")], [t("life.step2"), t("life.step2Text")], [t("life.step3"), t("life.step3Text", days)]];
  return (
    <section className="card life" aria-label={t("space.label")}>
      {lifetime ? (
        <div className="life-metrics-wrap">
          <div className="life-metrics">
            <div className="life-metric primary">
              <span className="life-metric-label">{t("space.freed")}</span>
              <b className="life-num">{bytes(lifetime.purgedBytes)}</b>
            </div>
            <div className="life-metric">
              <span className="life-metric-label">{t("space.recoverable")}</span>
              <b className="life-sub-num">{bytes(graveBytes)}</b>
            </div>
            <div className="life-metric">
              <span className="life-metric-label">{t("space.rescued")}</span>
              <b className="life-sub-num">{t("space.rescuedCount", lifetime.resurrected)}</b>
            </div>
          </div>
          <span className="hint life-text">{lifetime.buried ? t("space.lifeSubtitle", lifetime.buried, bytes(lifetime.buriedBytes)) : t("life.none")}</span>
        </div>
      ) : null}
      <ol className="life-steps">
        {steps.map(([name, text], i) => <li key={name}><b><span className="life-step-n">{i + 1}</span>{name}</b><span>{text}</span></li>)}
      </ol>
    </section>
  );
}
