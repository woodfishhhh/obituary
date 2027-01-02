import * as Dialog from "@radix-ui/react-dialog";
import {
  AppWindow,
  FolderOpen,
  FolderX,
  HardDrive,
  Loader2,
  Power,
  Radar,
  RefreshCw,
  ShieldAlert,
  ShieldCheck,
  Wrench,
  X,
} from "lucide-react";
import { errorText, useApi } from "../api";
import { bytes } from "../format";
import { t } from "../i18n";
import type { HealthIssue } from "../types";
import { Button, useFrame, useToast } from "../ui";
import { useHealthGuard } from "./HealthGuardContext";
import { listAutoRepairableIssues, sortHealthIssues } from "./health_guard_state";

function issueIcon(id: string) {
  switch (id) {
    case "daemon_stopped":
      return ShieldAlert;
    case "app_bundle_location":
      return HardDrive;
    case "autostart_disabled":
      return Power;
    case "tray_stopped":
      return AppWindow;
    case "missing_watch_dirs":
      return FolderX;
    case "vault_warning":
      return HardDrive;
    default:
      return ShieldAlert;
  }
}

function issueTitle(issue: HealthIssue): string {
  switch (issue.id) {
    case "daemon_stopped":
      return issue.reasonCode === "login_item_disabled"
        ? t("health.issue.daemon.loginItemTitle")
        : t("health.issue.daemon.title");
    case "app_bundle_location":
      return t("health.issue.bundle.title");
    case "autostart_disabled":
      return issue.reasonCode === "login_item_disabled"
        ? t("health.issue.autostart.loginItemTitle")
        : t("health.issue.autostart.title");
    case "tray_stopped":
      return t("health.issue.tray.title");
    case "missing_watch_dirs":
      return t("health.issue.watch.title");
    case "vault_warning":
      switch (issue.reasonCode) {
        case "readonly":
          return t("health.issue.vault.readonlyTitle");
        case "quota_tight":
          return t("health.issue.vault.quotaTitle");
        case "low_disk_space":
          return t("health.issue.vault.lowSpaceTitle");
        default:
          return t("health.issue.vault.storeTitle");
      }
    default:
      return t("health.modal.title");
  }
}

function issueDesc(issue: HealthIssue): string {
  switch (issue.id) {
    case "daemon_stopped":
      return issue.reasonCode === "login_item_disabled"
        ? t("health.issue.daemon.loginItemDesc")
        : t("health.issue.daemon.desc");
    case "app_bundle_location":
      return issue.reasonCode === "translocation"
        ? t("health.issue.bundle.translocationDesc")
        : t("health.issue.bundle.desc");
    case "autostart_disabled":
      if (issue.reasonCode === "login_item_disabled") {
        return t("health.issue.autostart.loginItemDesc");
      }
      return issue.canAutoRepair ? t("health.issue.autostart.desc") : t("health.issue.autostart.manualDesc");
    case "tray_stopped":
      return t("health.issue.tray.desc");
    case "missing_watch_dirs":
      return t("health.issue.watch.desc", issue.missingWatches?.length ?? issue.paths?.length ?? 1);
    case "vault_warning":
      switch (issue.reasonCode) {
        case "readonly":
          return t("health.issue.vault.readonlyDesc");
        case "quota_tight":
          return t("health.issue.vault.quotaDesc", bytes(issue.usedBytes ?? 0), bytes(issue.limitBytes ?? 0));
        case "low_disk_space":
          return t("health.issue.vault.lowSpaceDesc", bytes(issue.freeBytes ?? 0));
        default:
          return t("health.issue.vault.storeDesc");
      }
    default:
      return "";
  }
}

function issueRepairLabel(issue: HealthIssue): string {
  switch (issue.id) {
    case "daemon_stopped":
      return t("health.issue.daemon.btn");
    case "autostart_disabled":
      return t("health.issue.autostart.btn");
    case "tray_stopped":
      return t("health.issue.tray.btn");
    case "missing_watch_dirs":
      return t("health.issue.watch.btnAll");
    default:
      return t("health.btn.fixNow");
  }
}

export default function HealthGuardModal({
  open,
  onOpenChange,
  onOpenRadar,
}: {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onOpenRadar?: () => void;
}) {
  const api = useApi();
  const toast = useToast();
  const frame = useFrame();
  const { state, recheck, repair } = useHealthGuard();

  if (!open) return null;

  const summary = state.summary;
  const issues = summary ? sortHealthIssues(summary.issues) : [];
  const autoIssues = listAutoRepairableIssues(summary);
  const isBusy = state.busyAction !== null;

  return (
    <Dialog.Root open={open} onOpenChange={(next) => { if (!isBusy) onOpenChange(next); }}>
      <Dialog.Portal container={frame ?? undefined}>
        <Dialog.Overlay className="overlay" />
        <Dialog.Content className="dialog health-dialog" aria-describedby="health-modal-sub">
          <div className="health-head">
            <div className="health-title-wrap">
              <div className="health-title-row">
                <span className="health-title-icon" aria-hidden>
                  <ShieldAlert size={15} />
                </span>
                <Dialog.Title asChild>
                  <h3>{t("health.modal.title")}</h3>
                </Dialog.Title>
              </div>
              <Dialog.Description id="health-modal-sub" className="health-sub">
                {t("health.modal.sub")}
              </Dialog.Description>
            </div>
            <div className="health-head-actions">
              <Button
                kind="ghost"
                icon={RefreshCw}
                disabled={isBusy || state.checking}
                onClick={() => void recheck()}
              >
                {t("health.btn.recheck")}
              </Button>
              <Dialog.Close asChild>
                <Button kind="ghost" icon={X} aria-label={t("close")} disabled={isBusy} />
              </Dialog.Close>
            </div>
          </div>

          {issues.length > 0 ? (
            <div className="health-bar">
              <span className="health-bar-summary">{t("health.modal.issueCount", issues.length)}</span>
              {autoIssues.length > 1 ? (
                <Button
                  kind="primary"
                  icon={state.busyAction === "repair_all" ? undefined : Wrench}
                  disabled={isBusy}
                  onClick={() => void repair("repair_all")}
                >
                  {state.busyAction === "repair_all" ? <Loader2 size={14} className="health-spin" aria-hidden /> : null}
                  <span>{state.busyAction === "repair_all" ? t("health.btn.fixing") : t("health.btn.fixAll")}</span>
                </Button>
              ) : null}
            </div>
          ) : null}

          <div className="health-body">
            {state.lastError ? (
              <div className="health-alert" role="alert">
                {t("health.banner.failedPrefix", state.lastError)}
              </div>
            ) : null}

            {issues.length === 0 ? (
              <div className="health-ok">
                <span className="health-ok-icon" aria-hidden>
                  <ShieldCheck size={24} />
                </span>
                <b>{t("health.modal.healthyTitle")}</b>
                <p>{t("health.modal.healthyDesc")}</p>
              </div>
            ) : (
              issues.map((issue) => {
                const Icon = issueIcon(issue.id);
                const actionId = issue.actionId;
                const actionBusy = Boolean(actionId && state.busyAction === actionId);
                return (
                  <section
                    key={issue.id}
                    className="health-card"
                    data-severity={issue.severity === "error" ? "error" : "warning"}
                  >
                    <div className="health-card-head">
                      <div className="health-card-title">
                        <Icon size={16} aria-hidden />
                        <span>{issueTitle(issue)}</span>
                      </div>
                      <span className={`tag ${issue.severity === "error" ? "danger" : "warn"}`}>
                        {issue.severity === "error" ? t("health.severity.error") : t("health.severity.warning")}
                      </span>
                    </div>
                    <p className="health-card-desc">{issueDesc(issue)}</p>

                    {issue.id === "missing_watch_dirs" && issue.missingWatches && issue.missingWatches.length > 0 ? (
                      <>
                        <ul className="health-watch-list">
                          {issue.missingWatches.map((w) => {
                            const itemAction = `missing_watch_dirs:${w.id}`;
                            const itemBusy = state.busyAction === itemAction;
                            return (
                              <li key={w.id} className="health-watch-row">
                                <div className="health-watch-meta">
                                  <span className="health-watch-path" title={w.path}>{w.path}</span>
                                  {w.reason ? (
                                    <span className="health-watch-reason" title={w.reason}>{w.reason}</span>
                                  ) : null}
                                </div>
                                <Button
                                  kind="ghost"
                                  disabled={isBusy}
                                  onClick={() => void repair(itemAction)}
                                >
                                  {itemBusy ? <Loader2 size={13} className="health-spin" aria-hidden /> : null}
                                  <span>{itemBusy ? t("health.btn.fixing") : t("health.issue.watch.btnOne")}</span>
                                </Button>
                              </li>
                            );
                          })}
                        </ul>
                        <p className="health-card-note">{t("health.issue.watch.safeNote")}</p>
                      </>
                    ) : null}

                    {(issue.id === "vault_warning" || issue.id === "app_bundle_location") && issue.path ? (
                      <p className="health-card-detail">{issue.path}</p>
                    ) : null}

                    {issue.detail && issue.id !== "missing_watch_dirs" ? (
                      <p className="health-card-detail">{issue.detail}</p>
                    ) : null}

                    <div className="health-card-actions">
                      {issue.id === "vault_warning" ? (
                        <>
                          <Button
                            kind="ghost"
                            icon={FolderOpen}
                            disabled={isBusy}
                            onClick={() => void repair("open_vault_dir")}
                          >
                            {t("health.btn.openVault")}
                          </Button>
                          {onOpenRadar ? (
                            <Button
                              kind="primary"
                              icon={Radar}
                              disabled={isBusy}
                              onClick={() => onOpenRadar()}
                            >
                              {t("health.btn.openRadar")}
                            </Button>
                          ) : null}
                        </>
                      ) : (
                        <>
                          {issue.canAutoRepair && actionId ? (
                            <Button
                              kind="primary"
                              icon={actionBusy ? undefined : Wrench}
                              disabled={isBusy}
                              onClick={() => void repair(actionId)}
                            >
                              {actionBusy ? <Loader2 size={14} className="health-spin" aria-hidden /> : null}
                              <span>{actionBusy ? t("health.btn.fixing") : issueRepairLabel(issue)}</span>
                            </Button>
                          ) : null}
                          {issue.reasonCode === "login_item_disabled" && api.OpenPrivacySettings ? (
                            <Button
                              kind="ghost"
                              disabled={isBusy}
                              onClick={() => {
                                void api.OpenPrivacySettings!("login_items").catch((err) => {
                                  toast(errorText(err), "error");
                                });
                              }}
                            >
                              {t("health.btn.openLoginItems")}
                            </Button>
                          ) : null}
                        </>
                      )}
                    </div>
                  </section>
                );
              })
            )}
          </div>

          <div className="health-foot">
            <span className="health-safety">
              <ShieldCheck size={14} aria-hidden />
              <span>{t("health.modal.safetyNote")}</span>
            </span>
            <Dialog.Close asChild>
              <Button disabled={isBusy}>{t("close")}</Button>
            </Dialog.Close>
          </div>
        </Dialog.Content>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
