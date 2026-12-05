import { ChevronDown, ChevronRight, Filter, Shield, X } from "lucide-react";
import { useState } from "react";
import { t } from "../i18n";
import type { WatchFilters, WatchPolicy } from "../types";
import { Button } from "../ui";
import "./WatchFilterEditor.css";

const MIB = 1024 * 1024;

export const DOC_PRESET_EXTS = [".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".md", ".txt"] as const;
export const INSTALLER_PRESET_EXTS = [".exe", ".msi", ".dmg", ".pkg", ".deb", ".zip", ".rar", ".7z", ".tar", ".gz"] as const;
export const LARGE_FILE_PRESET_BYTES = 500 * MIB;

export interface WatchFilterDraft {
  ignoreExts: string[];
  onlyExts: string[];
  minSizeMb: string;
  maxSizeMb: string;
}

export function policyToFilterDraft(p: WatchPolicy): WatchFilterDraft {
  return {
    ignoreExts: [...(p.ignoreExts ?? [])],
    onlyExts: [...(p.onlyExts ?? [])],
    minSizeMb: p.minSizeBytes && p.minSizeBytes > 0 ? String(Math.round((p.minSizeBytes / MIB) * 100) / 100) : "",
    maxSizeMb: p.maxSizeBytes && p.maxSizeBytes > 0 ? String(Math.round((p.maxSizeBytes / MIB) * 100) / 100) : "",
  };
}

export function policyToFilters(p: WatchPolicy): WatchFilters {
  return {
    ignoreExts: [...(p.ignoreExts ?? [])].sort(),
    onlyExts: [...(p.onlyExts ?? [])].sort(),
    minSizeBytes: p.minSizeBytes ?? 0,
    maxSizeBytes: p.maxSizeBytes ?? 0,
  };
}

export function hasAnyWatchFilter(p: WatchPolicy): boolean {
  return Boolean(
    (p.ignoreExts && p.ignoreExts.length > 0) ||
    (p.onlyExts && p.onlyExts.length > 0) ||
    (p.minSizeBytes && p.minSizeBytes > 0) ||
    (p.maxSizeBytes && p.maxSizeBytes > 0),
  );
}

export function normalizeExtInput(raw: string): string | null {
  let s = raw.trim().toLowerCase();
  if (!s) return null;
  if (!s.startsWith(".")) s = `.${s}`;
  const body = s.slice(1);
  if (!body || s.length > 64) return null;
  if (body.startsWith(".") || body.endsWith(".") || body.includes("..")) return null;
  if (/[\s/\\*?:<>|"',;[\]\u0000-\u001f]/.test(body)) return null;
  return s;
}

export function draftToWatchFilters(d: WatchFilterDraft): { filters?: WatchFilters; error?: string } {
  const minRaw = d.minSizeMb.trim();
  const maxRaw = d.maxSizeMb.trim();
  const minNum = minRaw ? Number(minRaw) : 0;
  const maxNum = maxRaw ? Number(maxRaw) : 0;
  if (!Number.isFinite(minNum) || minNum < 0 || !Number.isFinite(maxNum) || maxNum < 0) {
    return { error: t("filter.invalidSizeRange") };
  }
  const minSizeBytes = Math.round(minNum * MIB);
  const maxSizeBytes = Math.round(maxNum * MIB);
  if (minSizeBytes > 0 && maxSizeBytes > 0 && minSizeBytes > maxSizeBytes) {
    return { error: t("filter.invalidSizeRange") };
  }
  return {
    filters: {
      ignoreExts: [...new Set(d.ignoreExts)].sort(),
      onlyExts: [...new Set(d.onlyExts)].sort(),
      minSizeBytes,
      maxSizeBytes,
    },
  };
}

export function watchFiltersEqual(a: WatchFilters, b: WatchFilters): boolean {
  const eq = (x?: string[], y?: string[]) => {
    const sx = [...(x ?? [])].sort();
    const sy = [...(y ?? [])].sort();
    return sx.length === sy.length && sx.every((v, i) => v === sy[i]);
  };
  return (
    eq(a.ignoreExts, b.ignoreExts) &&
    eq(a.onlyExts, b.onlyExts) &&
    (a.minSizeBytes ?? 0) === (b.minSizeBytes ?? 0) &&
    (a.maxSizeBytes ?? 0) === (b.maxSizeBytes ?? 0)
  );
}

// Mirrors ledger.WatchFiltersTighterOrEqual: returns true when next expands
// cleanup scope relative to old and therefore warrants explicit confirmation.
export function isWatchFilterWidening(old: WatchFilters, next: WatchFilters): boolean {
  const oldIgnore = old.ignoreExts ?? [];
  const nextIgnore = next.ignoreExts ?? [];
  if (oldIgnore.some((ext) => !nextIgnore.includes(ext))) return true;

  const oldOnly = old.onlyExts ?? [];
  const nextOnly = next.onlyExts ?? [];
  if (oldOnly.length > 0) {
    if (nextOnly.length === 0) return true;
    if (nextOnly.some((ext) => !oldOnly.includes(ext))) return true;
  }

  const oldMin = old.minSizeBytes ?? 0;
  const nextMin = next.minSizeBytes ?? 0;
  if (nextMin < oldMin) return true;

  const oldMax = old.maxSizeBytes ?? 0;
  const nextMax = next.maxSizeBytes ?? 0;
  if (oldMax > 0 && (nextMax === 0 || nextMax > oldMax)) return true;

  return false;
}

function formatFilterMb(bytes: number): string {
  if (bytes >= 1024 * MIB) {
    const gb = Math.round((bytes / (1024 * MIB)) * 10) / 10;
    return `${gb} GB`;
  }
  if (bytes >= MIB) {
    const mb = Math.round((bytes / MIB) * 10) / 10;
    return `${mb} MB`;
  }
  const kb = Math.max(1, Math.round(bytes / 1024));
  return `${kb} KB`;
}

export function WatchFilterBadges({ p }: { p: WatchPolicy }) {
  const ignore = p.ignoreExts ?? [];
  const only = p.onlyExts ?? [];
  const minB = p.minSizeBytes ?? 0;
  const maxB = p.maxSizeBytes ?? 0;
  if (!ignore.length && !only.length && minB <= 0 && maxB <= 0) return null;

  const isDocsPreset = DOC_PRESET_EXTS.every((ext) => ignore.includes(ext));
  const isInstallersPreset =
    only.length === INSTALLER_PRESET_EXTS.length &&
    INSTALLER_PRESET_EXTS.every((ext) => only.includes(ext));

  return (
    <>
      {ignore.length > 0 ? (
        <span className="tag ok" title={ignore.join(", ")}>
          <Shield style={{ width: 11, height: 11, marginRight: 3 }} aria-hidden />
          {isDocsPreset ? t("filter.badgeIgnoreDocs", ignore.length) : t("filter.badgeIgnore", ignore.length)}
        </span>
      ) : null}
      {only.length > 0 ? (
        <span className="tag" title={only.join(", ")}>
          <Filter style={{ width: 11, height: 11, marginRight: 3 }} aria-hidden />
          {isInstallersPreset ? t("filter.badgeOnlyInstallers") : t("filter.badgeOnly", only.length)}
        </span>
      ) : null}
      {maxB > 0 ? (
        <span className="tag ok">{t("filter.badgeMaxSize", formatFilterMb(maxB))}</span>
      ) : null}
      {minB > 0 ? (
        <span className="tag">{t("filter.badgeMinSize", formatFilterMb(minB))}</span>
      ) : null}
    </>
  );
}

export default function WatchFilterEditor({
  draft,
  onChange,
  defaultOpen,
}: {
  draft: WatchFilterDraft;
  onChange: (next: WatchFilterDraft) => void;
  defaultOpen: boolean;
}) {
  const [open, setOpen] = useState(defaultOpen);
  const [ignoreInput, setIgnoreInput] = useState("");
  const [onlyInput, setOnlyInput] = useState("");
  const [inputError, setInputError] = useState("");

  const hasDocsPreset = DOC_PRESET_EXTS.every((ext) => draft.ignoreExts.includes(ext));
  const hasInstallersPreset = INSTALLER_PRESET_EXTS.every((ext) => draft.onlyExts.includes(ext));
  const hasSkipLargePreset = draft.maxSizeMb.trim() === "500";
  const hasAny =
    draft.ignoreExts.length > 0 ||
    draft.onlyExts.length > 0 ||
    Boolean(draft.minSizeMb.trim()) ||
    Boolean(draft.maxSizeMb.trim());

  const sizeError = draftToWatchFilters(draft).error ?? "";

  function togglePresetExts(key: "ignoreExts" | "onlyExts", exts: readonly string[], active: boolean) {
    setInputError("");
    if (active) {
      onChange({ ...draft, [key]: draft[key].filter((e) => !exts.includes(e)) });
      return;
    }
    onChange({ ...draft, [key]: [...new Set([...draft[key], ...exts])].sort() });
  }

  function addExts(key: "ignoreExts" | "onlyExts", raw: string, clear: () => void) {
    const tokens = raw.split(/[\s,]+/).filter(Boolean);
    if (!tokens.length) return;
    const added: string[] = [];
    for (const token of tokens) {
      const norm = normalizeExtInput(token);
      if (!norm) {
        setInputError(t("filter.invalidExt", token));
        return;
      }
      added.push(norm);
    }
    setInputError("");
    onChange({ ...draft, [key]: [...new Set([...draft[key], ...added])].sort() });
    clear();
  }

  function removeExt(key: "ignoreExts" | "onlyExts", ext: string) {
    onChange({ ...draft, [key]: draft[key].filter((e) => e !== ext) });
  }

  return (
    <div className="wf-wrap">
      <button
        type="button"
        className="wf-toggle"
        aria-expanded={open}
        onClick={() => setOpen((v) => !v)}
      >
        {open ? <ChevronDown aria-hidden /> : <ChevronRight aria-hidden />}
        <span>{t("filter.toggleTitle")}</span>
      </button>

      {open ? (
        <div className="wf-body">
          <div className="wf-row">
            <span className="wf-label">{t("filter.presetsLabel")}</span>
            <div className="wf-presets">
              <button
                type="button"
                className="fp-chip"
                aria-pressed={hasDocsPreset}
                onClick={() => togglePresetExts("ignoreExts", DOC_PRESET_EXTS, hasDocsPreset)}
              >
                {t("filter.presetDocs")}
              </button>
              <button
                type="button"
                className="fp-chip"
                aria-pressed={hasInstallersPreset}
                onClick={() => togglePresetExts("onlyExts", INSTALLER_PRESET_EXTS, hasInstallersPreset)}
              >
                {t("filter.presetInstallers")}
              </button>
              <button
                type="button"
                className="fp-chip"
                aria-pressed={hasSkipLargePreset}
                onClick={() => onChange({ ...draft, maxSizeMb: hasSkipLargePreset ? "" : "500" })}
              >
                {t("filter.presetSkipLarge")}
              </button>
            </div>
          </div>

          <div className="wf-row">
            <span className="wf-label">{t("filter.ignoreLabel")}</span>
            {draft.ignoreExts.length > 0 ? (
              <div className="wf-tags">
                {draft.ignoreExts.map((ext) => (
                  <span key={ext} className="wf-ext-tag protect">
                    {ext}
                    <button
                      type="button"
                      className="wf-ext-remove"
                      aria-label={ext}
                      onClick={() => removeExt("ignoreExts", ext)}
                    >
                      <X aria-hidden />
                    </button>
                  </span>
                ))}
              </div>
            ) : null}
            <div className="wf-input-row">
              <input
                className="input"
                type="text"
                placeholder={t("filter.ignorePlaceholder")}
                aria-label={t("filter.ignoreLabel")}
                value={ignoreInput}
                onChange={(e) => setIgnoreInput(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    addExts("ignoreExts", ignoreInput, () => setIgnoreInput(""));
                  }
                }}
              />
              <Button kind="ghost" onClick={() => addExts("ignoreExts", ignoreInput, () => setIgnoreInput(""))}>
                {t("filter.addExt")}
              </Button>
            </div>
          </div>

          <div className="wf-row">
            <span className="wf-label">{t("filter.onlyLabel")}</span>
            {draft.onlyExts.length > 0 ? (
              <div className="wf-tags">
                {draft.onlyExts.map((ext) => (
                  <span key={ext} className="wf-ext-tag">
                    {ext}
                    <button
                      type="button"
                      className="wf-ext-remove"
                      aria-label={ext}
                      onClick={() => removeExt("onlyExts", ext)}
                    >
                      <X aria-hidden />
                    </button>
                  </span>
                ))}
              </div>
            ) : null}
            <div className="wf-input-row">
              <input
                className="input"
                type="text"
                placeholder={t("filter.onlyPlaceholder")}
                aria-label={t("filter.onlyLabel")}
                value={onlyInput}
                onChange={(e) => setOnlyInput(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    addExts("onlyExts", onlyInput, () => setOnlyInput(""));
                  }
                }}
              />
              <Button kind="ghost" onClick={() => addExts("onlyExts", onlyInput, () => setOnlyInput(""))}>
                {t("filter.addExt")}
              </Button>
            </div>
          </div>

          <div className="wf-row">
            <span className="wf-label">{t("filter.sizeLabel")}</span>
            <div className="wf-size-row">
              <label className="wf-size-field">
                <span>{t("filter.minSize")}</span>
                <input
                  className="input"
                  type="number"
                  min={0}
                  step="any"
                  placeholder="0"
                  value={draft.minSizeMb}
                  onChange={(e) => onChange({ ...draft, minSizeMb: e.target.value })}
                />
              </label>
              <label className="wf-size-field">
                <span>{t("filter.maxSize")}</span>
                <input
                  className="input"
                  type="number"
                  min={0}
                  step="any"
                  placeholder="500"
                  value={draft.maxSizeMb}
                  onChange={(e) => onChange({ ...draft, maxSizeMb: e.target.value })}
                />
              </label>
            </div>
          </div>

          {inputError || sizeError ? <p className="wf-err">{inputError || sizeError}</p> : null}

          <div className="wf-foot">
            <span className="hint">{t("filter.ignoreWinsHint")}</span>
            {hasAny ? (
              <Button
                kind="ghost"
                onClick={() => {
                  setInputError("");
                  onChange({ ignoreExts: [], onlyExts: [], minSizeMb: "", maxSizeMb: "" });
                }}
              >
                {t("filter.clearAll")}
              </Button>
            ) : null}
          </div>
        </div>
      ) : null}
    </div>
  );
}
