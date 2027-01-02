import { FolderOpen, Loader2, Radar, ShieldAlert, Wrench } from "lucide-react";
import { bytes } from "../format";
import { t } from "../i18n";
import type { HealthIssue } from "../types";
import { Button } from "../ui";
import { useHealthGuard } from "./HealthGuardContext";
import { useSpaceRadar } from "./SpaceRadarContext";
import {
  listAutoRepairableIssues,
  selectBannerQuickAction,
  selectPrimaryHealthIssue,
  shouldShowHealthBanner,
} from "./health_guard_state";

export function healthBannerHeadline(issue: HealthIssue): string {
  switch (issue.id) {
    case "daemon_stopped":
      return issue.reasonCode === "login_item_disabled"
        ? t("health.banner.loginItemDisabled")
        : t("health.banner.daemonStopped");
    case "app_bundle_location":
      return t("health.banner.appBundleLocation");
    case "autostart_disabled":
      return issue.reasonCode === "login_item_disabled"
        ? t("health.banner.loginItemDisabled")
        : t("health.banner.autostartDisabled");
    case "tray_stopped":
      return t("health.banner.trayStopped");
    case "missing_watch_dirs":
      return t("health.banner.missingWatchDirs", issue.missingWatches?.length ?? issue.paths?.length ?? 1);
    case "vault_warning":
      switch (issue.reasonCode) {
        case "readonly":
          return t("health.banner.vaultReadonly");
        case "quota_tight":
          return t("health.banner.vaultQuota", bytes(issue.usedBytes ?? 0), bytes(issue.limitBytes ?? 0));
        case "low_disk_space":
          return t("health.banner.vaultLowSpace", bytes(issue.freeBytes ?? 0));
        default:
          return t("health.banner.vaultStoreError");
      }
    default:
      return t("health.banner.generic");
  }
}

export default function HealthGuardBanner() {
  const { state, openDetails, repair } = useHealthGuard();
  const { canOpen: canOpenRadar, openRadar } = useSpaceRadar();

  if (!shouldShowHealthBanner(state.summary) || !state.summary) {
    return null;
  }

  const primary = selectPrimaryHealthIssue(state.summary);
  if (!primary) return null;

  const totalCount = state.summary.issues.length;
  const autoCount = listAutoRepairableIssues(state.summary).length;
  const quickAction = selectBannerQuickAction(state.summary, canOpenRadar);
  const isBusy = state.busyAction !== null;
  const isError = state.summary.issues.some((i) => i.severity === "error");

  function runQuickAction() {
    if (isBusy) return;
    if (quickAction.kind === "open_radar") {
      openRadar();
      return;
    }
    if (quickAction.kind === "repair") {
      void repair(quickAction.actionId);
    }
  }

  const quickLabel = quickAction.kind === "open_radar"
    ? t("health.btn.openRadar")
    : quickAction.kind === "repair" && quickAction.actionId === "open_vault_dir"
      ? t("health.btn.openVault")
      : autoCount > 1
        ? t("health.btn.fixAll")
        : t("health.btn.fixNow");

  const quickIcon = isBusy
    ? undefined
    : quickAction.kind === "open_radar"
      ? Radar
      : quickAction.kind === "repair" && quickAction.actionId === "open_vault_dir"
        ? FolderOpen
        : Wrench;

  return (
    <div
      className="health-banner"
      data-severity={isError ? "error" : "warning"}
      role="status"
      aria-live="polite"
    >
      <div className="health-banner-main">
        <span className="health-banner-icon" aria-hidden>
          <ShieldAlert size={15} />
        </span>
        <div className="health-banner-copy">
          <span className="health-banner-text">{healthBannerHeadline(primary)}</span>
          {totalCount > 1 ? (
            <span className="health-banner-count">{t("health.banner.moreCount", totalCount)}</span>
          ) : null}
          {state.lastError ? (
            <span className="health-banner-error" title={state.lastError}>
              {t("health.banner.failedPrefix", state.lastError)}
            </span>
          ) : null}
        </div>
      </div>
      <div className="health-banner-actions">
        {quickAction.kind !== "none" ? (
          <Button
            kind="primary"
            icon={quickIcon}
            disabled={isBusy}
            onClick={runQuickAction}
          >
            {isBusy ? <Loader2 size={14} className="health-spin" aria-hidden /> : null}
            <span>{isBusy ? t("health.btn.fixing") : quickLabel}</span>
          </Button>
        ) : null}
        <Button kind="ghost" disabled={isBusy} onClick={openDetails}>
          {t("health.btn.details")}
        </Button>
      </div>
    </div>
  );
}
