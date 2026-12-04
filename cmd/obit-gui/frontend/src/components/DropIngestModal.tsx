import * as Dialog from "@radix-ui/react-dialog";
import { Archive, File, FilePlus2, Folder, FolderPlus, ShieldAlert, Upload, X } from "lucide-react";
import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { errorText, useApi } from "../api";
import { splitPath } from "../format";
import { useRefresh } from "../hooks";
import { t } from "../i18n";
import type { AddItemResult, AddReply, BuryPathsReply } from "../types";
import { Button, useToast } from "../ui";

type Preset = "1d" | "7d" | "30d" | "custom" | "bury";

export interface IngestActions {
  canIngest: boolean;
  canPickFiles: boolean;
  canPickFolder: boolean;
  openPaths: (paths: string[]) => void;
  pickFiles: () => Promise<void>;
  pickFolder: () => Promise<void>;
}

const noop = async () => {};
const IngestContext = createContext<IngestActions>({
  canIngest: false,
  canPickFiles: false,
  canPickFolder: false,
  openPaths: () => {},
  pickFiles: noop,
  pickFolder: noop,
});

export const useIngest = () => useContext(IngestContext);

const ReopenOnboardingContext = createContext<(() => Promise<void>) | null>(null);
export const ReopenOnboardingProvider = ReopenOnboardingContext.Provider;
export const useReopenOnboarding = () => useContext(ReopenOnboardingContext);

interface OutcomeSummary {
  addedCount: number;
  protectedItems: { ref: string; reason: string }[];
  failedItems: { ref: string; error: string }[];
  error?: string;
}

function summarizeAddOutcome(reply: AddReply): OutcomeSummary {
  const protectedItems: { ref: string; reason: string }[] = [];
  const failedItems: { ref: string; error: string }[] = [];
  for (const r of reply.results ?? []) {
    if (r.protected) {
      protectedItems.push({ ref: r.ref, reason: r.reason || r.error || t("drop.protectedTag") });
    } else if (r.error) {
      failedItems.push({ ref: r.ref, error: r.error });
    }
  }
  return { addedCount: reply.addedCount, protectedItems, failedItems, error: reply.error };
}

function summarizeBuryOutcome(reply: BuryPathsReply): OutcomeSummary {
  const protectedItems: { ref: string; reason: string }[] = [];
  const failedItems: { ref: string; error: string }[] = [];
  for (const r of reply.results ?? []) {
    if (r.action === "refused") {
      protectedItems.push({ ref: r.ref, reason: r.error || t("drop.protectedTag") });
    } else if (r.error) {
      failedItems.push({ ref: r.ref, error: r.error });
    }
  }
  return {
    addedCount: reply.buriedCount + reply.recycledCount,
    protectedItems,
    failedItems,
    error: reply.error,
  };
}

function isFileDrag(e: DragEvent): boolean {
  const types = e.dataTransfer?.types;
  if (!types) return false;
  return Array.from(types).includes("Files");
}

function uniquePaths(paths: string[]): string[] {
  const seen = new Set<string>();
  const out: string[] = [];
  for (const raw of paths) {
    const p = raw.trim();
    if (!p) continue;
    const key = p.toLowerCase();
    if (seen.has(key)) continue;
    seen.add(key);
    out.push(p);
  }
  return out;
}

export function DropIngestProvider({ container, children }: { container: HTMLElement | null; children: ReactNode }) {
  const api = useApi();
  const { bump } = useRefresh();
  const toast = useToast();
  const [dragging, setDragging] = useState(false);
  const [paths, setPaths] = useState<string[]>([]);
  const [preset, setPreset] = useState<Preset>("7d");
  const [customDays, setCustomDays] = useState("14");
  const [note, setNote] = useState("");
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<OutcomeSummary | null>(null);
  const dragDepth = useRef(0);

  const openPaths = useCallback((incoming: string[]) => {
    const cleaned = uniquePaths(incoming);
    if (!cleaned.length) return;
    setPaths(cleaned);
    setPreset("7d");
    setCustomDays("14");
    setNote("");
    setOutcome(null);
  }, []);

  // Listen to native Wails file drops (real absolute paths on Windows/macOS/Linux).
  useEffect(() => {
    if (!api.Add || typeof window === "undefined") return;
    const rt = window.runtime;
    if (!rt?.OnFileDrop) return;
    rt.OnFileDrop((_x, _y, dropped) => {
      dragDepth.current = 0;
      setDragging(false);
      if (Array.isArray(dropped) && dropped.length > 0) {
        openPaths(dropped);
      }
    }, false);
    return () => {
      rt.OnFileDropOff?.();
    };
  }, [api.Add, openPaths]);

  // Show translucent squircle drop overlay while dragging external files over the window.
  useEffect(() => {
    if (!api.Add || !container) return;
    const onEnter = (e: DragEvent) => {
      if (!isFileDrag(e)) return;
      e.preventDefault();
      dragDepth.current += 1;
      setDragging(true);
    };
    const onOver = (e: DragEvent) => {
      if (!isFileDrag(e)) return;
      e.preventDefault();
      if (e.dataTransfer) e.dataTransfer.dropEffect = "copy";
      setDragging(true);
    };
    const onLeave = (e: DragEvent) => {
      if (!isFileDrag(e)) return;
      dragDepth.current = Math.max(0, dragDepth.current - 1);
      if (dragDepth.current === 0) setDragging(false);
    };
    const onDrop = (e: DragEvent) => {
      if (!isFileDrag(e)) return;
      e.preventDefault();
      dragDepth.current = 0;
      setDragging(false);
      // In browser dev preview (no Wails runtime), fall back to dropped file names for mock preview.
      if (!window.runtime?.OnFileDrop && e.dataTransfer?.files?.length) {
        const names = Array.from(e.dataTransfer.files).map((f) => f.name).filter(Boolean);
        if (names.length) openPaths(names);
      }
    };
    container.addEventListener("dragenter", onEnter);
    container.addEventListener("dragover", onOver);
    container.addEventListener("dragleave", onLeave);
    container.addEventListener("drop", onDrop);
    return () => {
      container.removeEventListener("dragenter", onEnter);
      container.removeEventListener("dragover", onOver);
      container.removeEventListener("dragleave", onLeave);
      container.removeEventListener("drop", onDrop);
    };
  }, [api.Add, container, openPaths]);

  const pickFiles = useCallback(async () => {
    if (!api.PickFiles) return;
    try {
      const picked = await api.PickFiles();
      if (picked?.length) openPaths(picked);
    } catch (error) {
      toast(errorText(error), "error");
    }
  }, [api, openPaths, toast]);

  const pickFolder = useCallback(async () => {
    if (!api.PickFolder) return;
    try {
      const folder = await api.PickFolder();
      if (folder) openPaths([folder]);
    } catch (error) {
      toast(errorText(error), "error");
    }
  }, [api, openPaths, toast]);

  const ctx = useMemo<IngestActions>(() => ({
    canIngest: !!api.Add,
    canPickFiles: !!api.Add && !!api.PickFiles,
    canPickFolder: !!api.Add && !!api.PickFolder,
    openPaths,
    pickFiles,
    pickFolder,
  }), [api.Add, api.PickFiles, api.PickFolder, openPaths, pickFiles, pickFolder]);

  const close = () => {
    if (busy) return;
    setPaths([]);
    setOutcome(null);
  };

  const parsedDays = Number(customDays.trim());
  const customValid = Number.isInteger(parsedDays) && parsedDays >= 1 && parsedDays <= 3650;
  const activeLifespan = preset === "custom" ? `${parsedDays}d` : preset;
  const activeLabel = preset === "1d"
    ? t("drop.preset1d")
    : preset === "7d"
      ? t("drop.preset7d")
      : preset === "30d"
        ? t("drop.preset30d")
        : customValid ? t("span.days", parsedDays) : t("drop.presetCustom");

  async function submit() {
    if (busy || !paths.length) return;
    if (preset === "custom" && !customValid) {
      toast(t("drop.invalidDays"), "error");
      return;
    }
    setBusy(true);
    try {
      if (preset === "bury" && api.BuryPaths) {
        const reply = await api.BuryPaths(paths, note.trim());
        bump();
        const summary = summarizeBuryOutcome(reply);
        const skipped = summary.protectedItems.length + summary.failedItems.length;
        if (skipped === 0 && !reply.error) {
          setPaths([]);
          if (reply.buriedIds?.length) {
            const ids = reply.buriedIds;
            toast(t("cal.buriedToast", ids.length), "", {
              label: t("undo"),
              durationMs: 6000,
              dismissOnRun: true,
              run: async () => {
                await api.Resurrect(ids.map((id) => `#${id}`));
                toast(t("cal.undoneBury", ids.length, 0));
                bump();
              },
            });
          } else if (reply.recycledCount > 0) {
            toast(t("cal.recycledToast", reply.recycledCount));
          }
          return;
        }
        setOutcome(summary);
        if (summary.addedCount > 0) toast(t("drop.addedPartialToast", summary.addedCount, skipped));
        return;
      }
      if (!api.Add) return;
      const reply = await api.Add(paths, activeLifespan, note.trim());
      bump();
      const summary = summarizeAddOutcome(reply);
      const skipped = summary.protectedItems.length + summary.failedItems.length;
      if (skipped === 0 && !reply.error) {
        setPaths([]);
        toast(t("drop.addedToast", summary.addedCount, activeLabel));
        return;
      }
      setOutcome(summary);
      if (summary.addedCount > 0) {
        toast(t("drop.addedPartialToast", summary.addedCount, skipped));
      }
    } catch (error) {
      toast(errorText(error), "error");
    } finally {
      setBusy(false);
    }
  }

  return (
    <IngestContext.Provider value={ctx}>
      {children}
      {dragging ? (
        <div className="drop-overlay" role="status" aria-live="polite">
          <div className="drop-zone">
            <span className="drop-zone-icon"><Upload size={28} aria-hidden /></span>
            <b>{t("drop.overlayTitle")}</b>
            <span>{t("drop.overlaySub")}</span>
          </div>
        </div>
      ) : null}
      <Dialog.Root open={paths.length > 0} onOpenChange={(o) => { if (!o) close(); }}>
        <Dialog.Portal container={container ?? undefined}>
          <Dialog.Overlay className="overlay" />
          <Dialog.Content className="dialog ingest-dialog" aria-describedby="ingest-sub">
            <div className="dialog-body">
              <div className="ingest-head">
                <Dialog.Title asChild><h3>{t("drop.title", paths.length)}</h3></Dialog.Title>
                <button type="button" className="ingest-close" aria-label={t("close")} onClick={close} disabled={busy}>
                  <X size={16} aria-hidden />
                </button>
              </div>
              <p id="ingest-sub">{t("drop.sub")}</p>

              {outcome ? (
                <IngestOutcome outcome={outcome} />
              ) : (
                <>
                  <ul className="ingest-paths">
                    {paths.slice(0, 6).map((p) => {
                      const { name, folder } = splitPath(p);
                      const looksDir = !/\.[a-z0-9]{1,8}$/i.test(name);
                      return (
                        <li key={p} title={p}>
                          <span className="ingest-path-ico">{looksDir ? <Folder size={14} aria-hidden /> : <File size={14} aria-hidden />}</span>
                          <span className="ingest-path-name">{name}</span>
                          {folder ? <span className="ingest-path-dir">{folder}</span> : null}
                        </li>
                      );
                    })}
                    {paths.length > 6 ? <li className="ingest-more">{t("drop.morePaths", paths.length - 6)}</li> : null}
                  </ul>

                  <div className="ingest-presets" role="group" aria-label={t("col.lifespan")}>
                    {(["1d", "7d", "30d", "custom"] as const).map((p) => (
                      <button
                        key={p}
                        type="button"
                        className="ingest-pill"
                        aria-pressed={preset === p}
                        disabled={busy}
                        onClick={() => setPreset(p)}
                      >
                        {p === "1d" ? t("drop.preset1d") : p === "7d" ? t("drop.preset7d") : p === "30d" ? t("drop.preset30d") : t("drop.presetCustom")}
                      </button>
                    ))}
                    {api.BuryPaths ? (
                      <button
                        type="button"
                        className="ingest-pill bury"
                        aria-pressed={preset === "bury"}
                        disabled={busy}
                        onClick={() => setPreset("bury")}
                      >
                        <Archive size={13} aria-hidden />
                        {t("drop.presetBury")}
                      </button>
                    ) : null}
                  </div>

                  {preset === "custom" ? (
                    <div className="ingest-custom">
                      <label htmlFor="ingest-custom-days" className="hint">{t("drop.customDays")}</label>
                      <input
                        id="ingest-custom-days"
                        className="input"
                        type="number"
                        min={1}
                        max={3650}
                        style={{ width: 92 }}
                        value={customDays}
                        disabled={busy}
                        onChange={(e) => setCustomDays(e.target.value)}
                      />
                      <span className="hint">{t("set.daysUnit")}</span>
                    </div>
                  ) : null}

                  {preset === "bury" ? <p className="ingest-bury-hint">{t("drop.buryHint")}</p> : null}

                  <div className="ingest-note">
                    <input
                      className="input"
                      type="text"
                      aria-label={t("drop.noteLabel")}
                      placeholder={t("drop.notePlaceholder")}
                      value={note}
                      disabled={busy}
                      onChange={(e) => setNote(e.target.value)}
                      onKeyDown={(e) => { if (e.key === "Enter") void submit(); }}
                    />
                  </div>
                </>
              )}
            </div>
            <div className="dialog-actions">
              {outcome ? (
                <Button kind="primary" onClick={close} autoFocus>{t("drop.done")}</Button>
              ) : (
                <>
                  <Button onClick={close} disabled={busy}>{t("cancel")}</Button>
                  <Button
                    kind={preset === "bury" ? "gold" : "primary"}
                    disabled={busy || (preset === "custom" && !customValid)}
                    onClick={() => void submit()}
                    autoFocus
                  >
                    {busy ? t("drop.submitting") : preset === "bury" ? t("drop.confirmBury") : t("drop.confirmAdd", activeLabel)}
                  </Button>
                </>
              )}
            </div>
          </Dialog.Content>
        </Dialog.Portal>
      </Dialog.Root>
    </IngestContext.Provider>
  );
}

function IngestOutcome({ outcome }: { outcome: OutcomeSummary }) {
  return (
    <div className="ingest-outcome">
      {outcome.protectedItems.length > 0 ? (
        <div className="ingest-outcome-block warn">
          <div className="ingest-outcome-title">
            <ShieldAlert size={15} aria-hidden />
            <b>{t("drop.protectedTitle", outcome.protectedItems.length)}</b>
          </div>
          <ul>
            {outcome.protectedItems.map((it) => (
              <li key={it.ref}>
                <span className="tag warn">{t("drop.protectedTag")}</span>
                <span className="ingest-outcome-ref">{it.ref}</span>
                <span className="ingest-outcome-reason">{it.reason}</span>
              </li>
            ))}
          </ul>
        </div>
      ) : null}
      {outcome.failedItems.length > 0 ? (
        <div className="ingest-outcome-block danger">
          <div className="ingest-outcome-title">
            <b>{t("drop.failedTitle", outcome.failedItems.length)}</b>
          </div>
          <ul>
            {outcome.failedItems.map((it) => (
              <li key={it.ref}>
                <span className="ingest-outcome-ref">{it.ref}</span>
                <span className="ingest-outcome-reason">{it.error}</span>
              </li>
            ))}
          </ul>
        </div>
      ) : null}
      {outcome.error ? <p className="ingest-outcome-err">{outcome.error}</p> : null}
    </div>
  );
}

export function EmptyIngestActions({ compact = false }: { compact?: boolean }) {
  const { canPickFiles, canPickFolder, canIngest, pickFiles, pickFolder } = useIngest();
  if (!canIngest) return null;
  return (
    <div className={`empty-ingest${compact ? " compact" : ""}`}>
      {canPickFiles || canPickFolder ? (
        <div className="empty-ingest-btns">
          {canPickFiles ? <Button kind="primary" icon={FilePlus2} onClick={() => void pickFiles()}>{t("drop.addFiles")}</Button> : null}
          {canPickFolder ? <Button icon={FolderPlus} onClick={() => void pickFolder()}>{t("drop.addFolder")}</Button> : null}
        </div>
      ) : null}
      <span className="empty-ingest-tip">{t("drop.dragTip")}</span>
    </div>
  );
}

export type { AddItemResult };
