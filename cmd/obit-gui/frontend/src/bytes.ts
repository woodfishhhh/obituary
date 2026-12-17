import { createContext, useContext } from "react";

export type SizeUnit = "mb" | "mib";

const DECIMAL_UNITS = ["B", "KB", "MB", "GB", "TB", "PB", "EB"] as const;
const BINARY_UNITS = ["B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"] as const;

export function parseSizeUnit(raw?: string): SizeUnit | null {
  if (!raw) return null;
  switch (raw.trim().toLowerCase()) {
    case "mb":
    case "decimal":
    case "si":
    case "1000":
      return "mb";
    case "mib":
    case "binary":
    case "iec":
    case "1024":
      return "mib";
    default:
      return null;
  }
}

let currentUnit: SizeUnit = "mb";

export const sizeUnit = (): SizeUnit => currentUnit;

export function setSizeUnit(next: SizeUnit) {
  currentUnit = next;
}

const CACHE = "obit.sizeUnit";

export function cachedSizeUnit(): SizeUnit | null {
  try {
    return parseSizeUnit(localStorage.getItem(CACHE) ?? undefined);
  } catch {
    return null;
  }
}

export function cacheSizeUnit(next: SizeUnit) {
  try {
    localStorage.setItem(CACHE, next);
  } catch {
    /* ignore storage errors */
  }
}

export interface SizeUnitChoice {
  unit: SizeUnit;
  adopt: (next?: string) => void;
}

export const SizeUnitContext = createContext<SizeUnitChoice | null>(null);
export const useSizeUnitChoice = () => useContext(SizeUnitContext);

// Matches Go's internal/sizeunit.Format: whole bytes below the radix, one
// decimal place with half-up rounding above it, and promotion across radix
// boundaries (e.g. 999950 B -> "1.0 MB", 1048525 B -> "1.0 MiB").
export function bytes(n: number, unit: SizeUnit = currentUnit): string {
  if (!Number.isFinite(n) || n <= 0) return "0 B";
  const wholeInput = Math.floor(n);
  const base = unit === "mib" ? 1024 : 1000;
  const units = unit === "mib" ? BINARY_UNITS : DECIMAL_UNITS;
  if (wholeInput < base) return `${wholeInput} B`;
  let exp = 1;
  let div = base;
  while (exp < units.length - 1 && Math.floor(wholeInput / div) >= base) {
    div *= base;
    exp++;
  }
  let whole: number;
  let frac: number;
  if (div <= 1e14) {
    whole = Math.floor(wholeInput / div);
    const rem = wholeInput - whole * div;
    frac = Math.floor((rem * 10 + div / 2) / div);
  } else {
    const tenths = Math.round((wholeInput / div) * 10);
    whole = Math.floor(tenths / 10);
    frac = tenths % 10;
  }
  if (frac === 10) {
    whole++;
    frac = 0;
  }
  if (whole >= base && exp < units.length - 1) {
    whole = 1;
    frac = 0;
    exp++;
  }
  return `${whole}.${frac} ${units[exp]}`;
}
