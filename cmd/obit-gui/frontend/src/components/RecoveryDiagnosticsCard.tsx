import { Flame, FolderLock, RefreshCw, RotateCcw, ShieldAlert, Trash2 } from "lucide-react";
import { useState } from "react";
import { errorText, useApi } from "../api";
import { bytes, splitPath } from "../format";
import { useLoad, useRefresh } from "../hooks";
import { lang, t, usePlatform } from "../i18n";
import type { ExplorerPermissionConflict, GraveDiagnostic, RecoveryDiagnostics } from "../types";
import { Button, NameCell, useConfirm, useToast } from "../ui";

interface Props {
  diagnostics?: RecoveryDiagnostics | null;
  scope?: "all" | "graves" | "explorer";
}

function graveTag(g: GraveDiagnostic): [string, string] {
  switch (g.kind) {
    case "internal_hardlink":
      return [t("rec.tag.internalHardlink"), "warn"];
    case "external_hardlink":
      return [t("rec.tag.externalHardlink"), "danger"];
    case "missing":
      return [t("rec.tag.missing"), "warn"];
    default:
      return [t("rec.tag.purgingStuck"), "warn"];
  }
}

function graveReason(g: GraveDiagnostic): string {
  if (g.kind === "internal_hardlink") {
    const files = g.hardlinkFiles || 1;
    if (g.peerPaths && g.peerPaths.length > 0) {
      const sep = lang() === "en" ? ", " : "、";
      const peers = g.peerPaths.map((p) => splitPath(p).name || p).join(sep);
      return t("rec.reason.internalPeers", peers, files);
    }
    return t("rec.reason.internalSelf", files);
  }
  if (g.kind === "external_hardlink") {
    const count = g.externalLinks || 1;
    const sample = g.externalSamples?.[0];
    return sample ? t("rec.reason.external", count, sample) : t("rec.reason.externalNoSample", count);
  }
  if (g.kind === "missing") {
    if (g.missingScope === "volume") {
      return t("rec.reason.missingVolume", g.volume || g.path, g.error ?? "");
    }
    return t("rec.reason.missingGrave", g.grave || g.path, g.error ?? "");
  }
  return t("rec.reason.generic", g.error ?? "");
}

export default function RecoveryDiagnosticsCard({ diagnostics: supplied, scope = "all" }: Props) {
  const api = useApi();
  const platform = usePlatform();
  const { version, bump } = useRefresh();
  const confirm = useConfirm();
  const toast = useToast();
  const [busyKey, setBusyKey] = useState<string | null>(null);

  const shouldLoad = supplied === undefined && !!api.RecoveryDiagnostics;
  const { data: loaded } = useLoad(
    () => (shouldLoad && api.RecoveryDiagnostics ? api.RecoveryDiagnostics() : Promise.resolve(null)),
    [api, shouldLoad, version],
  );
  const data = supplied !== undefined ? supplied : loaded;
  if (!data) return null;

  const graves = scope === "explorer" ? [] : (data.graves ?? []);
  const conflicts = scope === "graves" ? [] : (data.explorerConflicts ?? []);
  if (!graves.length && !conflicts.length) return null;

  async function forcePurge(g: GraveDiagnostic) {
    if (!api.ForcePurgeInternalHardlink) return;
    const ok = await confirm({
      title: t("rec.ask.forcePurge"),
      body: <p>{t("rec.ask.forcePurgeBody", g.path, bytes(g.size))}</p>,
      ok: t("rec.btn.forcePurge"),
      danger: true,
    });
    if (!ok) return;
    setBusyKey(`purge-${g.id}`);
    try {
      const reply = await api.ForcePurgeInternalHardlink(g.id);
      const failure = reply.error || reply.results.find((r) => r.error)?.error;
      if (failure) toast(failure, "error");
      else toast(t("rec.toast.purged", g.path));
    } catch (error) {
      toast(errorText(error), "error");
    } finally {
      setBusyKey(null);
      bump();
    }
  }

  async function resurrectStuck(g: GraveDiagnostic) {
    if (!api.ResurrectStuckBurial) return;
    const ok = await confirm({
      title: t("rec.ask.resurrect"),
      body: <p>{t("rec.ask.resurrectBody", g.path)}</p>,
      ok: t("rec.btn.resurrect"),
    });
    if (!ok) return;
    setBusyKey(`resurrect-${g.id}`);
    try {
      const reply = await api.ResurrectStuckBurial(g.id);
      const failure = reply.error || reply.results.find((r) => r.error)?.error;
      if (failure) toast(failure, "error");
      else toast(t("rec.toast.resurrected", reply.results[0]?.path || g.path));
    } catch (error) {
      toast(errorText(error), "error");
    } finally {
      setBusyKey(null);
      bump();
    }
  }

  async function dismissMissing(g: GraveDiagnostic) {
    if (!api.DismissMissingGrave) return;
    const target = g.id > 0 ? `#${g.id}` : (g.manifest || g.path);
    const label = g.volume && g.missingScope === "volume" ? g.volume : g.path;
    const key = `dismiss-${g.id}-${g.manifest ?? g.path}`;
    const ok = await confirm({
      title: t("rec.ask.dismissMissing"),
      body: <p>{t("rec.ask.dismissMissingBody", label)}</p>,
      ok: t("rec.btn.dismissMissing"),
      danger: true,
    });
    if (!ok) return;
    setBusyKey(key);
    try {
      const reply = await api.DismissMissingGrave(target);
      const failure = reply.error || reply.results.find((r) => r.error)?.error;
      if (failure) toast(failure, "error");
      else toast(t("rec.toast.dismissedMissing", label));
    } catch (error) {
      toast(errorText(error), "error");
    } finally {
      setBusyKey(null);
      bump();
    }
  }

  async function dismissExplorer(c: ExplorerPermissionConflict) {
    if (!api.DismissExplorerConflict) return;
    const isMac = platform === "darwin";
    const ok = await confirm({
      title: isMac ? t("rec.ask.dismissFinder") : t("rec.ask.dismissExplorer"),
      body: (
        <>
          <p>{isMac ? t("rec.ask.dismissFinderBody", c.directory, c.items.length) : t("rec.ask.dismissExplorerBody", c.directory, c.items.length)}</p>
          {c.items.length > 0 ? (
            <ul>{c.items.map((it) => <li key={it.id}>{it.path}</li>)}</ul>
          ) : null}
        </>
      ),
      ok: t("rec.btn.dismissExplorer"),
    });
    if (!ok) return;
    setBusyKey(`exp-${c.directory}`);
    try {
      await api.DismissExplorerConflict(c.directory);
      toast(t("rec.toast.dismissed", c.directory));
    } catch (error) {
      toast(errorText(error), "error");
    } finally {
      setBusyKey(null);
      bump();
    }
  }

  return (
    <>
      {graves.length > 0 ? (
        <section className="rec-section" aria-label={t("rec.gravesTitle")}>
          <div className="section-title rec-title">
            <ShieldAlert size={16} aria-hidden />
            <span>{t("rec.gravesTitle")}</span>
          </div>
          <p className="hint">{t("rec.gravesHint")}</p>
          <div className="card rec-card">
            {graves.map((g) => {
              const [tagLabel, tagTone] = graveTag(g);
              const dismissKey = `dismiss-${g.id}-${g.manifest ?? g.path}`;
              const busy = busyKey === `purge-${g.id}` || busyKey === `resurrect-${g.id}` || busyKey === dismissKey;
              const showPurge = !!(g.canForcePurge && api.ForcePurgeInternalHardlink);
              const showResurrect = !!(g.canResurrect && api.ResurrectStuckBurial);
              const showDismiss = !!(g.canDismissMissing && api.DismissMissingGrave);
              const hasAction = showPurge || showResurrect || showDismiss;
              return (
                <div key={`${g.id}-${g.manifest ?? g.path}`} className="rec-item">
                  <div className="rec-head">
                    <NameCell path={g.path} isDir={g.isDir} />
                    <div className="rec-meta">
                      {g.size > 0 ? <span className="num">{bytes(g.size)}</span> : null}
                      <span className={`tag ${tagTone}`}>{tagLabel}</span>
                    </div>
                  </div>
                  <p className="rec-reason">{graveReason(g)}</p>
                  <div className="rec-actions">
                    {showPurge ? (
                      <Button kind="danger" icon={Flame} disabled={busy} onClick={() => forcePurge(g)}>
                        {t("rec.btn.forcePurge")}
                      </Button>
                    ) : null}
                    {showResurrect ? (
                      <Button kind="gold" icon={RotateCcw} disabled={busy} onClick={() => resurrectStuck(g)}>
                        {t("rec.btn.resurrect")}
                      </Button>
                    ) : null}
                    {showDismiss ? (
                      <Button kind="danger" icon={Trash2} disabled={busy} onClick={() => dismissMissing(g)}>
                        {t("rec.btn.dismissMissing")}
                      </Button>
                    ) : null}
                    {!hasAction ? (
                      <>
                        <p className="hint rec-fallback">{t("rec.fallbackHint")}</p>
                        <Button icon={RefreshCw} disabled={busy} onClick={bump}>
                          {t("rec.btn.refresh")}
                        </Button>
                      </>
                    ) : null}
                  </div>
                </div>
              );
            })}
          </div>
        </section>
      ) : null}

      {conflicts.length > 0 ? (
        <section className="rec-section" aria-label={platform === "darwin" ? t("rec.finderTitle") : t("rec.explorerTitle")}>
          <div className="section-title rec-title">
            <FolderLock size={16} aria-hidden />
            <span>{platform === "darwin" ? t("rec.finderTitle") : t("rec.explorerTitle")}</span>
          </div>
          <p className="hint">{platform === "darwin" ? t("rec.finderHint") : t("rec.explorerHint")}</p>
          <div className="card rec-card">
            {conflicts.map((c) => {
              const busy = busyKey === `exp-${c.directory}`;
              const isMac = platform === "darwin";
              return (
                <div key={c.directory} className="rec-item">
                  <div className="rec-head">
                    <NameCell path={c.directory} isDir />
                    <div className="rec-meta">
                      <span className="tag warn">{t("rec.explorerTag")}</span>
                    </div>
                  </div>
                  <p className="rec-reason">
                    {c.hasOwnedLabel
                      ? (isMac ? t("rec.finderOwnedNote") : t("rec.explorerOwnedNote"))
                      : (isMac ? t("rec.finderReason", c.failureCount) : t("rec.explorerReason", c.failureCount))}
                  </p>
                  {c.items.length > 0 ? (
                    <div className="rec-files">
                      <div className="rec-files-label">{t("rec.explorerMovedFiles", c.items.length)}</div>
                      <ul>
                        {c.items.map((it) => (
                          <li key={it.id}>
                            <span className="rec-file-name">{it.name}</span>
                            {it.watchId || it.source === "watch" ? (
                              <span className="tag">{t("rec.explorerMovedTag")}</span>
                            ) : null}
                          </li>
                        ))}
                      </ul>
                    </div>
                  ) : null}
                  <div className="rec-actions">
                    {c.canDismiss && api.DismissExplorerConflict ? (
                      <Button kind="primary" disabled={busy} onClick={() => dismissExplorer(c)}>
                        {t("rec.btn.dismissExplorer")}
                      </Button>
                    ) : (
                      <>
                        <p className="hint rec-fallback">{c.hasOwnedLabel ? (isMac ? t("rec.finderFallbackOwned") : t("rec.explorerFallbackOwned")) : t("rec.fallbackHint")}</p>
                        <Button icon={RefreshCw} disabled={busy} onClick={bump}>
                          {t("rec.btn.refresh")}
                        </Button>
                      </>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        </section>
      ) : null}
    </>
  );
}
