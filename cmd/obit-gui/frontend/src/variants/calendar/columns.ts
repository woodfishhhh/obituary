// Every day is one column of the same width, the "later" column too, until a
// column is manually resized. A column never shrinks below what a card needs to
// stay readable; a window too narrow for all of them scrolls the board sideways.
export const MIN_COLUMN = 110; // px; eight days and "later" fit the 1040 px window the app opens at
export const MAX_COLUMN = 480;

export type BoardView = "upcoming" | "graveyard";
export type ColumnWidths = Record<string, number>;

const STORAGE_PREFIX = "obit.calendar.columnWidths";
const MAX_TAIL_UNITS = 6;
const MAX_EXT_UNITS = 7;

export const columnTemplate = (cols: number) => `repeat(${cols}, minmax(${MIN_COLUMN}px, 1fr))`;

export function columnSlotKey(index: number, days: number): string {
  return index >= days ? "later" : `day-${index}`;
}

export function clampColumnWidth(width: number): number {
  if (!Number.isFinite(width)) return MIN_COLUMN;
  return Math.round(Math.min(MAX_COLUMN, Math.max(MIN_COLUMN, width)));
}

function isValidSlotKey(key: string, days: number): boolean {
  if (key === "later") return true;
  const match = /^day-(\d+)$/.exec(key);
  if (!match) return false;
  const index = Number(match[1]);
  return Number.isInteger(index) && index >= 0 && index < days;
}

/** Filters and clamps persisted column widths, dropping invalid keys or values. */
export function sanitizeColumnWidths(raw: unknown, days = 8): ColumnWidths {
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return {};
  const clean: ColumnWidths = {};
  for (const [key, value] of Object.entries(raw as Record<string, unknown>)) {
    if (!isValidSlotKey(key, days)) continue;
    if (typeof value !== "number" || !Number.isFinite(value)) continue;
    clean[key] = clampColumnWidth(value);
  }
  return clean;
}

function storageKey(view: BoardView): string {
  return `${STORAGE_PREFIX}.${view}`;
}

/** Loads persisted column widths for a board view; falls back to {} on corrupt data. */
export function loadColumnWidths(
  view: BoardView,
  storage: Pick<Storage, "getItem"> | null = typeof localStorage !== "undefined" ? localStorage : null,
  days = 8,
): ColumnWidths {
  if (!storage) return {};
  try {
    const raw = storage.getItem(storageKey(view));
    if (!raw) return {};
    return sanitizeColumnWidths(JSON.parse(raw), days);
  } catch {
    return {};
  }
}

/** Persists sanitized column widths for a board view without throwing on restricted storage. */
export function saveColumnWidths(
  view: BoardView,
  widths: ColumnWidths,
  storage: Pick<Storage, "setItem" | "removeItem"> | null = typeof localStorage !== "undefined" ? localStorage : null,
  days = 8,
): void {
  if (!storage) return;
  const clean = sanitizeColumnWidths(widths, days);
  try {
    if (Object.keys(clean).length === 0) {
      storage.removeItem(storageKey(view));
    } else {
      storage.setItem(storageKey(view), JSON.stringify(clean));
    }
  } catch {
    // Ignore storage quota / privacy mode errors.
  }
}

/** Builds grid-template-columns so resized columns keep exact px and neighbors never shrink. */
export function buildGridTemplate(
  cols: number,
  days: number,
  widths: ColumnWidths,
  baseWidth = MIN_COLUMN,
): string {
  const hasVisibleCustom = Array.from({ length: cols }, (_, i) => {
    const w = widths[columnSlotKey(i, days)];
    return typeof w === "number" && Number.isFinite(w);
  }).some(Boolean);
  if (!hasVisibleCustom) return columnTemplate(cols);

  const safeBase = Math.max(MIN_COLUMN, Math.round(Number.isFinite(baseWidth) ? baseWidth : MIN_COLUMN));
  return Array.from({ length: cols }, (_, i) => {
    const w = widths[columnSlotKey(i, days)];
    if (typeof w === "number" && Number.isFinite(w)) return `${clampColumnWidth(w)}px`;
    return `minmax(${safeBase}px, 1fr)`;
  }).join(" ");
}

function charUnits(ch: string): number {
  return (ch.codePointAt(0) ?? 0) > 0x7f ? 2 : 1;
}

/**
 * Splits a filename into [head, tail] so narrow columns keep the start + "…"
 * + extension without starving the head span into clipped glyphs or missing ellipses.
 * As the column widens, the flex head span expands smoothly until the full name fits.
 */
export function splitDisplayName(name: string): [string, string] {
  const chars = Array.from(name);
  let totalUnits = 0;
  for (const ch of chars) totalUnits += charUnits(ch);
  if (totalUnits <= 10) return [name, ""];

  const dot = chars.lastIndexOf(".");
  const hasExt = dot > 0 && !chars.slice(dot).includes(" ");
  let extUnits = 0;
  if (hasExt) {
    for (let i = dot; i < chars.length; i++) extUnits += charUnits(chars[i]);
  }

  let cut = chars.length;
  let tailUnits = 0;

  if (hasExt && extUnits <= MAX_EXT_UNITS) {
    tailUnits = extUnits;
    cut = dot;
    while (cut > 0 && tailUnits + charUnits(chars[cut - 1]) <= MAX_TAIL_UNITS) {
      cut--;
      tailUnits += charUnits(chars[cut]);
    }
  } else {
    while (cut > 0 && tailUnits + charUnits(chars[cut - 1]) <= MAX_TAIL_UNITS) {
      cut--;
      tailUnits += charUnits(chars[cut]);
    }
  }

  let headUnits = 0;
  for (let i = 0; i < cut; i++) headUnits += charUnits(chars[i]);
  if (headUnits < 4 || cut === 0 || cut === chars.length) return [name, ""];
  return [chars.slice(0, cut).join(""), chars.slice(cut).join("")];
}
