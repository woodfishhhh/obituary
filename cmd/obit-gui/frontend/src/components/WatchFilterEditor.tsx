import { ChevronDown, ChevronRight, Filter, FolderLock, FolderOpen, Shield, X } from "lucide-react";
import { useState } from "react";
import { t } from "../i18n";
import type { WatchPolicy } from "../types";
import {
  addIgnoreDirPattern,
  commitPendingExts,
  commitPendingIgnoreDirs,
  DOC_PRESET_EXTS,
  draftToWatchFilters,
  INSTALLER_PRESET_EXTS,
  isWeChatMonthlyPath,
  MIB,
  type WatchFilterDraft,
} from "../watch_filter";
import { Button } from "../ui";
import "./WatchFilterEditor.css";

export {
  addIgnoreDirPattern,
  DOC_PRESET_EXTS,
  draftToWatchFilters,
  emptyWatchFilterDraft,
  hasAnyWatchFilter,
  INSTALLER_PRESET_EXTS,
  isWatchFilterWidening,
  LARGE_FILE_PRESET_BYTES,
  normalizeExtInput,
  normalizeIgnoreDirInput,
  policyToFilterDraft,
  policyToFilters,
  watchFiltersEqual,
  type WatchFilterDraft,
} from "../watch_filter";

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
  const ignoreDirs = p.ignoreDirs ?? [];
  const ignore = p.ignoreExts ?? [];
  const only = p.onlyExts ?? [];
  const minB = p.minSizeBytes ?? 0;
  const maxB = p.maxSizeBytes ?? 0;
  if (!ignoreDirs.length && !ignore.length && !only.length && minB <= 0 && maxB <= 0) return null;

  const isDocsPreset = DOC_PRESET_EXTS.every((ext) => ignore.includes(ext));
  const isInstallersPreset =
    only.length === INSTALLER_PRESET_EXTS.length &&
    INSTALLER_PRESET_EXTS.every((ext) => only.includes(ext));

  return (
    <>
      {ignoreDirs.length > 0 ? (
        <span className="tag ok" title={ignoreDirs.join(", ")}>
          <FolderLock style={{ width: 11, height: 11, marginRight: 3 }} aria-hidden />
          {t("filter.badgeIgnoreDirs", ignoreDirs.length)}
        </span>
      ) : null}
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
  policyPath,
  onPickIgnoreDir,
}: {
  draft: WatchFilterDraft;
  onChange: (next: WatchFilterDraft) => void;
  defaultOpen: boolean;
  policyPath?: string;
  onPickIgnoreDir?: () => Promise<{ pattern?: string; error?: string } | null>;
}) {
  const [open, setOpen] = useState(defaultOpen);
  const [inputError, setInputError] = useState("");
  const [pickingDir, setPickingDir] = useState(false);

  const hasDocsPreset = DOC_PRESET_EXTS.every((ext) => draft.ignoreExts.includes(ext));
  const hasInstallersPreset = INSTALLER_PRESET_EXTS.every((ext) => draft.onlyExts.includes(ext));
  const hasSkipLargePreset = draft.maxSizeMb.trim() === "500";
  const hasAny =
    draft.ignoreDirs.length > 0 ||
    draft.ignoreExts.length > 0 ||
    draft.onlyExts.length > 0 ||
    Boolean(draft.minSizeMb.trim()) ||
    Boolean(draft.maxSizeMb.trim()) ||
    Boolean(draft.ignoreDirInput.trim()) ||
    Boolean(draft.ignoreInput.trim()) ||
    Boolean(draft.onlyInput.trim());

  const parsed = draftToWatchFilters({ ...draft, ignoreDirInput: "", ignoreInput: "", onlyInput: "" });
  const sizeError = parsed.invalidSizeRange ? t("filter.invalidSizeRange") : "";
  const hasOnlyOrSize =
    draft.onlyExts.length > 0 ||
    Boolean(draft.onlyInput.trim()) ||
    (parsed.filters?.minSizeBytes ?? 0) > 0 ||
    (parsed.filters?.maxSizeBytes ?? 0) > 0;
  const hasIgnore = draft.ignoreExts.length > 0 || Boolean(draft.ignoreInput.trim());
  const hasIgnoreDirs = draft.ignoreDirs.length > 0 || Boolean(draft.ignoreDirInput.trim());
  const isWeChat = isWeChatMonthlyPath(policyPath);

  function togglePresetExts(key: "ignoreExts" | "onlyExts", exts: readonly string[], active: boolean) {
    setInputError("");
    if (active) {
      onChange({ ...draft, [key]: draft[key].filter((e) => !exts.includes(e)) });
      return;
    }
    onChange({ ...draft, [key]: [...new Set([...draft[key], ...exts])].sort() });
  }

  function commitDirField() {
    const res = commitPendingIgnoreDirs(draft);
    if (res.invalidToken) {
      setInputError(t("filter.invalidDir", res.invalidToken));
      return;
    }
    setInputError("");
    if (res.draft !== draft) onChange(res.draft);
  }

  async function pickIgnoreDir() {
    if (!onPickIgnoreDir || pickingDir) return;
    setInputError("");
    setPickingDir(true);
    try {
      const res = await onPickIgnoreDir();
      if (!res) return;
      if (res.error) {
        setInputError(res.error);
        return;
      }
      if (res.pattern) {
        onChange(addIgnoreDirPattern(draft, res.pattern));
      }
    } finally {
      setPickingDir(false);
    }
  }

  function commitField(field: "ignore" | "only") {
    const res = commitPendingExts(draft, field);
    if (res.invalidToken) {
      setInputError(t("filter.invalidExt", res.invalidToken));
      return;
    }
    setInputError("");
    if (res.draft !== draft) onChange(res.draft);
  }

  function removeDir(dir: string) {
    onChange({ ...draft, ignoreDirs: draft.ignoreDirs.filter((d) => d !== dir) });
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
                onClick={() => onChange({ ...draft, maxSizeMb: hasSkipLargePreset ? "" : "500", maxSizeDirty: true })}
              >
                {t("filter.presetSkipLarge")}
              </button>
            </div>
          </div>

          <div className="wf-row">
            <span className="wf-label">{t("filter.ignoreDirsLabel")}</span>
            {draft.ignoreDirs.length > 0 ? (
              <div className="wf-tags">
                {draft.ignoreDirs.map((dir) => (
                  <span key={dir} className="wf-ext-tag protect">
                    <FolderLock style={{ width: 11, height: 11 }} aria-hidden />
                    {dir}
                    <button
                      type="button"
                      className="wf-ext-remove"
                      aria-label={dir}
                      onClick={() => removeDir(dir)}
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
                placeholder={t("filter.ignoreDirsPlaceholder")}
                aria-label={t("filter.ignoreDirsLabel")}
                value={draft.ignoreDirInput}
                onChange={(e) => { setInputError(""); onChange({ ...draft, ignoreDirInput: e.target.value }); }}
                onBlur={commitDirField}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    commitDirField();
                  }
                }}
              />
              <Button kind="ghost" onClick={commitDirField}>
                {t("filter.addExt")}
              </Button>
              {onPickIgnoreDir ? (
                <Button kind="ghost" icon={FolderOpen} disabled={pickingDir} onClick={pickIgnoreDir}>
                  {t("filter.pickIgnoreDir")}
                </Button>
              ) : null}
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
                value={draft.ignoreInput}
                onChange={(e) => { setInputError(""); onChange({ ...draft, ignoreInput: e.target.value }); }}
                onBlur={() => commitField("ignore")}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    commitField("ignore");
                  }
                }}
              />
              <Button kind="ghost" onClick={() => commitField("ignore")}>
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
                value={draft.onlyInput}
                onChange={(e) => { setInputError(""); onChange({ ...draft, onlyInput: e.target.value }); }}
                onBlur={() => commitField("only")}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    commitField("only");
                  }
                }}
              />
              <Button kind="ghost" onClick={() => commitField("only")}>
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
                  onChange={(e) => onChange({ ...draft, minSizeMb: e.target.value, minSizeDirty: true })}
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
                  onChange={(e) => onChange({ ...draft, maxSizeMb: e.target.value, maxSizeDirty: true })}
                />
              </label>
            </div>
          </div>

          {hasIgnoreDirs || hasOnlyOrSize || hasIgnore ? (
            <div className="wf-notes">
              {hasIgnoreDirs ? <p className="wf-note">{t("filter.ignoreDirsHint")}</p> : null}
              {hasOnlyOrSize ? (
                <p className={`wf-note${isWeChat ? " warn" : ""}`}>
                  {isWeChat ? t("filter.dirSkipWeChatHint") : t("filter.dirSkipHint")}
                </p>
              ) : null}
              {hasIgnore ? <p className="wf-note">{t("filter.ignoreTopLevelHint")}</p> : null}
            </div>
          ) : null}

          {inputError || sizeError ? <p className="wf-err">{inputError || sizeError}</p> : null}

          <div className="wf-foot">
            <span className="hint">{t("filter.ignoreWinsHint")}</span>
            {hasAny ? (
              <Button
                kind="ghost"
                onClick={() => {
                  setInputError("");
                  onChange({
                    ...draft,
                    ignoreDirs: [],
                    ignoreExts: [],
                    onlyExts: [],
                    minSizeMb: "",
                    maxSizeMb: "",
                    minSizeDirty: true,
                    maxSizeDirty: true,
                    ignoreDirInput: "",
                    ignoreInput: "",
                    onlyInput: "",
                  });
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
