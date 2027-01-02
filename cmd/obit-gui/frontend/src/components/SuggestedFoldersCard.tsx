import { FolderKanban, MessageCircle, MessageSquare, Send, ShieldCheck, Sparkles, Video } from "lucide-react";
import { useState } from "react";
import { errorText, listSuggestedFolders, useApi } from "../api";
import { bytes, lifespanText } from "../format";
import { useLoad, useRefresh } from "../hooks";
import { t } from "../i18n";
import type { SuggestedFolder, WatchPolicy, WatchScanStatus } from "../types";
import { Button, useToast } from "../ui";
import "./SuggestedFoldersCard.css";

function normDir(p?: string) {
  return (p ?? "").trim().replace(/[\\/]+$/, "").replace(/\\/g, "/").toLowerCase();
}

export function isPathInsideDir(childPath?: string, parentPath?: string): boolean {
  const nc = normDir(childPath);
  const np = normDir(parentPath);
  return Boolean(nc && np && nc.startsWith(`${np}/`));
}

export function isPolicyCoveringPath(policies: WatchPolicy[], target: string): boolean {
  const nt = normDir(target);
  if (!nt) return false;
  return policies.some((p) => {
    if (normDir(p.path) === nt || isPathInsideDir(target, p.path)) return true;
    return Boolean(p.aliases?.some((a) => normDir(a) === nt || isPathInsideDir(target, a)));
  });
}

export function suggestedAge(folder: SuggestedFolder): string {
  if (folder.recommendedAge === "modified" || folder.recommendedAge === "first-seen") {
    return folder.recommendedAge;
  }
  return folder.appKey === "wechat" || folder.appKey === "wecom" ? "modified" : "first-seen";
}

export function suggestedSafeNote(folder: SuggestedFolder): string {
  return folder.appKey === "wechat" || folder.appKey === "wecom" ? t("suggest.safeNoteWeChat") : t("suggest.safeNote");
}

export function suggestedAppTitle(appKey: string): string {
  switch (appKey) {
    case "wechat":
      return t("suggest.app.wechat");
    case "wecom":
      return t("suggest.app.wecom");
    case "qq":
      return t("suggest.app.qq");
    case "captures":
      return t("suggest.app.captures");
    case "telegram":
      return t("suggest.app.telegram");
    case "feishu":
      return t("suggest.app.feishu");
    default:
      return t("suggest.app.default");
  }
}

function appIcon(appKey: string) {
  switch (appKey) {
    case "wechat":
    case "wecom":
      return MessageCircle;
    case "qq":
      return MessageSquare;
    case "captures":
      return Video;
    case "telegram":
    case "feishu":
      return Send;
    default:
      return FolderKanban;
  }
}

export default function SuggestedFoldersCard({
  policies,
  onScanStarted,
}: {
  policies: WatchPolicy[];
  onScanStarted?: (scan?: WatchScanStatus) => void;
}) {
  const api = useApi();
  const { version, bump } = useRefresh();
  const toast = useToast();
  const [busyPath, setBusyPath] = useState<string | null>(null);
  const { data: folders } = useLoad(() => listSuggestedFolders(api), [api, version]);

  const unwatched = (folders ?? []).filter((f) => !f.alreadyWatched && !isPolicyCoveringPath(policies, f.path));
  if (unwatched.length === 0) return null;

  async function enableSuggested(folder: SuggestedFolder) {
    if (busyPath) return;
    const days = folder.recommendedDays > 0 ? folder.recommendedDays : 30;
    const lifespan = `${days}d`;
    const age = suggestedAge(folder);
    const title = suggestedAppTitle(folder.appKey);
    const spanText = lifespanText(lifespan);
    setBusyPath(folder.path);
    try {
      const fn = api.SetWatchApproved ?? api.SetWatch;
      const reply = await fn.call(api, folder.path, lifespan, age);
      onScanStarted?.(reply.scan);
      if (reply.policy?.id) {
        bump();
      }
      if (reply.error) {
        toast(reply.error, "error");
        return;
      }
      if (reply.unchanged) {
        toast(t("set.watchAlreadyActive"));
        return;
      }
      toast(folder.appKey === "wechat" ? t("suggest.enabledToastWeChat", title, spanText) : t("suggest.enabledToast", title, spanText));
    } catch (error) {
      toast(errorText(error), "error");
    } finally {
      setBusyPath(null);
    }
  }

  return (
    <section className="sf-section" aria-label={t("suggest.title")}>
      <div className="sf-head">
        <span className="sf-title">
          <Sparkles aria-hidden />
          {t("suggest.title")}
        </span>
        <span className="tag">{unwatched.length}</span>
      </div>
      <p className="hint sf-deck">{t("suggest.deck")}</p>
      <div className="sf-grid">
        {unwatched.map((folder) => {
          const Icon = appIcon(folder.appKey);
          const title = suggestedAppTitle(folder.appKey);
          const days = folder.recommendedDays > 0 ? folder.recommendedDays : 30;
          const spanText = lifespanText(`${days}d`);
          const statsText = folder.fileCount > 0 ? t("suggest.stats", folder.fileCount, bytes(folder.totalBytes)) : t("suggest.statsEmpty");
          const isBusy = busyPath === folder.path;
          const enableText = folder.appKey === "wechat" ? t("suggest.enableWeChat", spanText) : t("suggest.enable", spanText);
          return (
            <div key={folder.id} className="sf-card">
              <div className="sf-card-head">
                <span className="sf-card-icon"><Icon aria-hidden /></span>
                <div className="sf-card-title">
                  <b>{title}</b>
                  <span className="tag">{statsText}</span>
                </div>
              </div>
              <div className="sf-card-body">
                <span className="sf-card-path" title={folder.path}>{folder.path}</span>
                <span className="sf-card-safe">
                  <ShieldCheck aria-hidden />
                  {suggestedSafeNote(folder)}
                </span>
              </div>
              <div className="sf-card-foot">
                <Button kind="primary" disabled={busyPath !== null} onClick={() => enableSuggested(folder)}>
                  {isBusy ? t("suggest.enabling") : enableText}
                </Button>
              </div>
            </div>
          );
        })}
      </div>
    </section>
  );
}
