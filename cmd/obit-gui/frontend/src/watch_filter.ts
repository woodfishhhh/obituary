import type { WatchFilters, WatchPolicy, WatchReapplyPreviewReply } from "./types.ts";

export const MIB = 1024 * 1024;
export const MAX_SAFE_FILTER_BYTES = Number.MAX_SAFE_INTEGER;
export const MAX_SAFE_FILTER_MB = Math.floor(MAX_SAFE_FILTER_BYTES / MIB);

export const DOC_PRESET_EXTS = [".pdf", ".doc", ".docx", ".xls", ".xlsx", ".ppt", ".pptx", ".md", ".txt"] as const;
export const INSTALLER_PRESET_EXTS = [".exe", ".msi", ".dmg", ".pkg", ".deb", ".zip", ".rar", ".7z", ".tar", ".gz"] as const;
export const LARGE_FILE_PRESET_BYTES = 500 * MIB;

export const WATCH_SCOPE_TOP_LEVEL = "top-level";
export const WATCH_SCOPE_RECURSIVE = "recursive";
export const DEFAULT_RECURSIVE_MAX_DEPTH = 8;
export const HARD_RECURSIVE_MAX_DEPTH = 8;
export const DEFAULT_RECURSIVE_MAX_ITEMS = 500;
export const HARD_RECURSIVE_MAX_ITEMS = 1000;

const MAX_IGNORE_DIR_LEN = 512;

export interface WatchFilterDraft {
  ignoreDirs: string[];
  ignoreExts: string[];
  onlyExts: string[];
  minSizeMb: string;
  maxSizeMb: string;
  // Exact saved byte counts; preserved verbatim until the user edits that input.
  origMinSizeBytes: number;
  origMaxSizeBytes: number;
  minSizeDirty: boolean;
  maxSizeDirty: boolean;
  // Pending rule text not yet confirmed with Enter/blur.
  ignoreDirInput: string;
  ignoreInput: string;
  onlyInput: string;
}

export interface WatchFilterParseResult {
  filters?: WatchFilters;
  invalidDir?: string;
  invalidExt?: string;
  invalidSizeRange?: boolean;
}

export function emptyWatchFilterDraft(): WatchFilterDraft {
  return {
    ignoreDirs: [],
    ignoreExts: [],
    onlyExts: [],
    minSizeMb: "",
    maxSizeMb: "",
    origMinSizeBytes: 0,
    origMaxSizeBytes: 0,
    minSizeDirty: false,
    maxSizeDirty: false,
    ignoreDirInput: "",
    ignoreInput: "",
    onlyInput: "",
  };
}

// Formats a positive byte count as a non-zero MB string for numeric inputs so
// small CLI-configured thresholds (e.g. 1024 B) never display as "0".
export function formatBytesAsMbInput(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "";
  const mb = bytes / MIB;
  if (mb >= 0.01) {
    const fixed2 = Number(mb.toFixed(2));
    if (Math.round(fixed2 * MIB) === bytes) return String(fixed2);
  }
  const decimals = mb >= 1 ? 4 : mb >= 0.001 ? 6 : 8;
  const trimmed = mb.toFixed(decimals).replace(/\.?0+$/, "");
  if (trimmed === "" || trimmed === "0") {
    return mb.toFixed(10).replace(/\.?0+$/, "");
  }
  return trimmed;
}

export function policyToFilterDraft(p: WatchPolicy): WatchFilterDraft {
  const minBytes = p.minSizeBytes && p.minSizeBytes > 0 ? p.minSizeBytes : 0;
  const maxBytes = p.maxSizeBytes && p.maxSizeBytes > 0 ? p.maxSizeBytes : 0;
  return {
    ignoreDirs: [...(p.ignoreDirs ?? [])],
    ignoreExts: [...(p.ignoreExts ?? [])],
    onlyExts: [...(p.onlyExts ?? [])],
    minSizeMb: formatBytesAsMbInput(minBytes),
    maxSizeMb: formatBytesAsMbInput(maxBytes),
    origMinSizeBytes: minBytes,
    origMaxSizeBytes: maxBytes,
    minSizeDirty: false,
    maxSizeDirty: false,
    ignoreDirInput: "",
    ignoreInput: "",
    onlyInput: "",
  };
}

export function policyToFilters(p: WatchPolicy): WatchFilters {
  return {
    ignoreDirs: [...(p.ignoreDirs ?? [])].sort(),
    ignoreExts: [...(p.ignoreExts ?? [])].sort(),
    onlyExts: [...(p.onlyExts ?? [])].sort(),
    minSizeBytes: p.minSizeBytes ?? 0,
    maxSizeBytes: p.maxSizeBytes ?? 0,
  };
}

export function effectiveWatchScope(p: Pick<WatchPolicy, "scope">): "top-level" | "recursive" {
  return p.scope === WATCH_SCOPE_RECURSIVE ? WATCH_SCOPE_RECURSIVE : WATCH_SCOPE_TOP_LEVEL;
}

export function effectiveMaxDepth(p: Pick<WatchPolicy, "scope" | "maxDepth">): number {
  if (effectiveWatchScope(p) !== WATCH_SCOPE_RECURSIVE) return 0;
  if (!Number.isFinite(p.maxDepth) || (p.maxDepth ?? 0) <= 0) return DEFAULT_RECURSIVE_MAX_DEPTH;
  return Math.min(Math.trunc(p.maxDepth!), HARD_RECURSIVE_MAX_DEPTH);
}

export function effectiveMaxItems(p: Pick<WatchPolicy, "scope" | "maxItems">): number {
  if (effectiveWatchScope(p) !== WATCH_SCOPE_RECURSIVE) return 0;
  if (!Number.isFinite(p.maxItems) || (p.maxItems ?? 0) <= 0) return DEFAULT_RECURSIVE_MAX_ITEMS;
  return Math.min(Math.trunc(p.maxItems!), HARD_RECURSIVE_MAX_ITEMS);
}

export function effectiveCleanEmptyDirs(p: Pick<WatchPolicy, "scope" | "cleanEmptyDirs">): boolean {
  return effectiveWatchScope(p) === WATCH_SCOPE_RECURSIVE && Boolean(p.cleanEmptyDirs);
}

export function watchScopeEqual(
  a: Pick<WatchPolicy, "scope" | "cleanEmptyDirs" | "maxDepth" | "maxItems">,
  b: Pick<WatchPolicy, "scope" | "cleanEmptyDirs" | "maxDepth" | "maxItems">,
): boolean {
  return effectiveWatchScope(a) === effectiveWatchScope(b)
    && effectiveCleanEmptyDirs(a) === effectiveCleanEmptyDirs(b)
    && effectiveMaxDepth(a) === effectiveMaxDepth(b)
    && effectiveMaxItems(a) === effectiveMaxItems(b);
}

// Any scope transition, enabling empty-dir cleanup, and any larger recursive bound needs confirmation.
export function isWatchScopeWidening(
  oldScope: Pick<WatchPolicy, "scope" | "cleanEmptyDirs" | "maxDepth" | "maxItems">,
  nextScope: Pick<WatchPolicy, "scope" | "cleanEmptyDirs" | "maxDepth" | "maxItems">,
): boolean {
  const oldKind = effectiveWatchScope(oldScope);
  const nextKind = effectiveWatchScope(nextScope);
  if (oldKind !== nextKind) return true;
  return nextKind === WATCH_SCOPE_RECURSIVE
    && ((!effectiveCleanEmptyDirs(oldScope) && effectiveCleanEmptyDirs(nextScope))
      || effectiveMaxDepth(nextScope) > effectiveMaxDepth(oldScope)
      || effectiveMaxItems(nextScope) > effectiveMaxItems(oldScope));
}

function parseWatchScopeLimit(raw: string, hardMax: number): number | undefined {
  const trimmed = raw.trim();
  if (!trimmed) return undefined;
  if (!/^\d+$/.test(trimmed)) return NaN;
  const value = Number(trimmed);
  return Number.isSafeInteger(value) && value >= 1 && value <= hardMax ? value : NaN;
}

export function parseWatchScopeInputs(
  scope: string,
  maxDepthRaw: string,
  maxItemsRaw: string,
  cleanEmptyDirs = false,
): { scope?: "top-level" | "recursive"; cleanEmptyDirs?: boolean; maxDepth?: number; maxItems?: number; errorKey?: "invalidMaxDepth" | "invalidMaxItems" } {
  if (scope !== WATCH_SCOPE_RECURSIVE) return { scope: WATCH_SCOPE_TOP_LEVEL, cleanEmptyDirs: false, maxDepth: 0, maxItems: 0 };
  const depth = parseWatchScopeLimit(maxDepthRaw, HARD_RECURSIVE_MAX_DEPTH) ?? DEFAULT_RECURSIVE_MAX_DEPTH;
  if (Number.isNaN(depth)) return { errorKey: "invalidMaxDepth" };
  const items = parseWatchScopeLimit(maxItemsRaw, HARD_RECURSIVE_MAX_ITEMS);
  if (items === undefined) return { scope: WATCH_SCOPE_RECURSIVE, cleanEmptyDirs: Boolean(cleanEmptyDirs), maxDepth: depth, maxItems: DEFAULT_RECURSIVE_MAX_ITEMS };
  if (Number.isNaN(items)) return { errorKey: "invalidMaxItems" };
  return { scope: WATCH_SCOPE_RECURSIVE, cleanEmptyDirs: Boolean(cleanEmptyDirs), maxDepth: depth, maxItems: items };
}

export function hasAnyWatchFilter(p: WatchPolicy): boolean {
  return Boolean(
    (p.ignoreDirs && p.ignoreDirs.length > 0) ||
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

// Mirrors ledger.NormalizeWatchIgnoreDir for immediate client-side feedback.
// The Go backend remains the authoritative validator on save and folder pick.
export function normalizeIgnoreDirInput(raw: string): string | null {
  if (/[\u0000-\u001f\u007f:]/.test(raw)) return null;
  let s = raw.replace(/^ +| +$/g, "");
  if (!s || s.length > MAX_IGNORE_DIR_LEN) return null;
  if (s.startsWith("\\\\") || s.startsWith("//")) return null;
  s = s.replace(/\\/g, "/");
  if (s.startsWith("//")) return null;
  const leadingSlash = s.startsWith("/");
  s = s.replace(/\/+/g, "/");
  while (s.startsWith("./")) s = s.slice(2);
  s = s.replace(/\/+$/, "");
  if (!s) return null;
  if (leadingSlash) {
    const rest = s.replace(/^\/+/, "");
    if (!rest) return null;
    s = rest.includes("/") ? rest : `/${rest}`;
  }
  const body = s.startsWith("/") ? s.slice(1) : s;
  for (const seg of body.split("/")) {
    if (!seg || seg === "." || seg === "..") return null;
  }
  if (!hasBalancedCharClasses(body)) return null;
  return s;
}

function hasBalancedCharClasses(pattern: string): boolean {
  let i = 0;
  while (i < pattern.length) {
    if (pattern[i] !== "[") {
      i++;
      continue;
    }
    let j = i + 1;
    if (j < pattern.length && (pattern[j] === "!" || pattern[j] === "^")) j++;
    let first = true;
    let closed = false;
    while (j < pattern.length) {
      if (pattern[j] === "]" && !first) {
        closed = true;
        i = j + 1;
        break;
      }
      if (pattern[j] === "/") {
        return false;
      }
      first = false;
      j++;
    }
    if (!closed) return false;
  }
  return true;
}

// Commits any pending comma/newline-separated protected folder rules.
// Spaces inside folder names (e.g. "My SDK/deps") are preserved.
export function commitPendingIgnoreDirs(
  draft: WatchFilterDraft,
): { draft: WatchFilterDraft; invalidToken?: string } {
  const raw = draft.ignoreDirInput;
  const tokens = raw.split(/[,\n]+/).map((tok) => tok.trim()).filter(Boolean);
  if (!tokens.length) {
    return raw ? { draft: { ...draft, ignoreDirInput: "" } } : { draft };
  }
  const added: string[] = [];
  for (const token of tokens) {
    const norm = normalizeIgnoreDirInput(token);
    if (!norm) {
      return { draft, invalidToken: token };
    }
    added.push(norm);
  }
  return {
    draft: {
      ...draft,
      ignoreDirs: [...new Set([...draft.ignoreDirs, ...added])].sort(),
      ignoreDirInput: "",
    },
  };
}

export function addIgnoreDirPattern(draft: WatchFilterDraft, pattern: string): WatchFilterDraft {
  const norm = normalizeIgnoreDirInput(pattern);
  if (!norm) return draft;
  return {
    ...draft,
    ignoreDirs: [...new Set([...draft.ignoreDirs, norm])].sort(),
  };
}

// Commits any pending typed extensions for the given list, preserving user text
// and reporting the offending token when invalid.
export function commitPendingExts(
  draft: WatchFilterDraft,
  field: "ignore" | "only",
): { draft: WatchFilterDraft; invalidToken?: string } {
  const inputKey = field === "ignore" ? "ignoreInput" : "onlyInput";
  const listKey = field === "ignore" ? "ignoreExts" : "onlyExts";
  const raw = draft[inputKey];
  const tokens = raw.split(/[\s,]+/).filter(Boolean);
  if (!tokens.length) {
    return raw ? { draft: { ...draft, [inputKey]: "" } } : { draft };
  }
  const added: string[] = [];
  for (const token of tokens) {
    const norm = normalizeExtInput(token);
    if (!norm) {
      return { draft, invalidToken: token };
    }
    added.push(norm);
  }
  return {
    draft: {
      ...draft,
      [listKey]: [...new Set([...draft[listKey], ...added])].sort(),
      [inputKey]: "",
    },
  };
}

function parseMbField(raw: string, origBytes: number, dirty: boolean): { bytes?: number; invalid?: boolean } {
  if (!dirty) {
    if (!Number.isSafeInteger(origBytes) || origBytes < 0) return { invalid: true };
    return { bytes: origBytes };
  }
  const trimmed = raw.trim();
  if (!trimmed) return { bytes: 0 };
  const num = Number(trimmed);
  if (!Number.isFinite(num) || num < 0 || num > MAX_SAFE_FILTER_MB) {
    return { invalid: true };
  }
  if (num === 0) return { bytes: 0 };
  const bytes = Math.round(num * MIB);
  if (!Number.isSafeInteger(bytes) || bytes <= 0 || bytes > MAX_SAFE_FILTER_BYTES) {
    return { invalid: true };
  }
  return { bytes };
}

export function draftToWatchFilters(d: WatchFilterDraft): WatchFilterParseResult {
  const afterDirs = commitPendingIgnoreDirs(d);
  if (afterDirs.invalidToken) {
    return { invalidDir: afterDirs.invalidToken };
  }
  const afterIgnore = commitPendingExts(afterDirs.draft, "ignore");
  if (afterIgnore.invalidToken) {
    return { invalidExt: afterIgnore.invalidToken };
  }
  const afterOnly = commitPendingExts(afterIgnore.draft, "only");
  if (afterOnly.invalidToken) {
    return { invalidExt: afterOnly.invalidToken };
  }
  const merged = afterOnly.draft;
  const minParsed = parseMbField(merged.minSizeMb, merged.origMinSizeBytes, merged.minSizeDirty);
  const maxParsed = parseMbField(merged.maxSizeMb, merged.origMaxSizeBytes, merged.maxSizeDirty);
  if (minParsed.invalid || maxParsed.invalid || minParsed.bytes === undefined || maxParsed.bytes === undefined) {
    return { invalidSizeRange: true };
  }
  if (minParsed.bytes > 0 && maxParsed.bytes > 0 && minParsed.bytes > maxParsed.bytes) {
    return { invalidSizeRange: true };
  }
  return {
    filters: {
      ignoreDirs: [...new Set(merged.ignoreDirs)].sort(),
      ignoreExts: [...new Set(merged.ignoreExts)].sort(),
      onlyExts: [...new Set(merged.onlyExts)].sort(),
      minSizeBytes: minParsed.bytes,
      maxSizeBytes: maxParsed.bytes,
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
    eq(a.ignoreDirs, b.ignoreDirs) &&
    eq(a.ignoreExts, b.ignoreExts) &&
    eq(a.onlyExts, b.onlyExts) &&
    (a.minSizeBytes ?? 0) === (b.minSizeBytes ?? 0) &&
    (a.maxSizeBytes ?? 0) === (b.maxSizeBytes ?? 0)
  );
}

// Mirrors ledger.WatchFiltersTighterOrEqual: returns true when next expands
// cleanup scope relative to old and therefore warrants explicit confirmation.
export function isWatchFilterWidening(old: WatchFilters, next: WatchFilters): boolean {
  const oldDirs = old.ignoreDirs ?? [];
  const nextDirs = next.ignoreDirs ?? [];
  if (oldDirs.some((dir) => !nextDirs.includes(dir))) return true;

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

// Detects common WeChat / WeCom received-file directories whose top-level entries
// are YYYY-MM monthly subdirectories rather than individual files.
export function isWeChatMonthlyPath(path?: string): boolean {
  const norm = (path ?? "").trim().replace(/\\/g, "/").toLowerCase();
  if (!norm) return false;
  return (
    norm.includes("wechat files") ||
    norm.includes("xwechat_files") ||
    norm.includes("wxwork") ||
    norm.includes("/filestorage/file") ||
    norm.includes("/msgattach/") ||
    norm.includes("/msg/file")
  );
}

// Returns true when recalculating existing items would shorten deadlines or
// move items into the immediate due/approval queue and therefore requires a
// user confirmation prompt before saving.
export function needsWatchReapplyConfirm(preview?: Pick<WatchReapplyPreviewReply, "shortenedCount" | "immediateCount"> | null): boolean {
  if (!preview) return false;
  return (preview.shortenedCount ?? 0) > 0 || (preview.immediateCount ?? 0) > 0;
}

export type WatchSaveToastKind = "filters" | "newOnly" | "reapplied" | "reappliedCustom" | "reappliedNone";

export function classifyWatchSaveToast(timingChanged: boolean, applyExisting: boolean, recalculatedCount = 0, skippedCustomCount = 0): WatchSaveToastKind {
  if (!timingChanged) return "filters";
  if (!applyExisting) return "newOnly";
  if (recalculatedCount > 0) {
    return skippedCustomCount > 0 ? "reappliedCustom" : "reapplied";
  }
  return "reappliedNone";
}
