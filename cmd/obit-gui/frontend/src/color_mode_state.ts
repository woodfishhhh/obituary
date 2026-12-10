// Pure color-mode state helpers (light / dark / system) and transition math.
// Kept DOM-free so node --test exercises every rule directly.

export type ColorMode = "light" | "dark" | "system";
export type ResolvedColorMode = "light" | "dark";

export const COLOR_MODE_KEY = "obit.colorMode";

// Single source of truth for look-ID capabilities before a look chunk loads
// and in Appearance controls; once loaded, supportsColorMode(variant) mirrors it.
const COLOR_MODE_LOOKS = new Set(["calendar"]);
const FIXED_DARK_LOOKS = new Set(["night", "vigil", "tunnel"]);

export function lookSupportsColorMode(lookId: string): boolean {
  return COLOR_MODE_LOOKS.has(lookId);
}

export function isFixedDarkLook(lookId: string): boolean {
  return FIXED_DARK_LOOKS.has(lookId);
}

export function parseColorMode(raw: string | null | undefined): ColorMode {
  if (raw === "light" || raw === "dark" || raw === "system") return raw;
  return "system";
}

export function resolveColorMode(mode: ColorMode, systemDark: boolean): ResolvedColorMode {
  if (mode === "dark") return "dark";
  if (mode === "light") return "light";
  return systemDark ? "dark" : "light";
}

export function nextToggledColorMode(resolved: ResolvedColorMode): ResolvedColorMode {
  return resolved === "dark" ? "light" : "dark";
}

export function supportsColorMode(variant: { dark: boolean; darkTokens?: Record<string, string> }): boolean {
  return Boolean(variant.darkTokens);
}

export function effectiveDarkForVariant(
  variant: { dark: boolean; darkTokens?: Record<string, string> },
  resolved: ResolvedColorMode,
): boolean {
  return variant.darkTokens ? resolved === "dark" : variant.dark;
}

export function resolveInitialRootMode(
  lookId: string,
  mode: ColorMode,
  systemDark: boolean,
): ResolvedColorMode {
  if (lookSupportsColorMode(lookId)) return resolveColorMode(mode, systemDark);
  if (isFixedDarkLook(lookId)) return "dark";
  return "light";
}

export function computeTransitionRadius(x: number, y: number, width: number, height: number): number {
  const dx = Math.max(Math.abs(x), Math.abs(width - x));
  const dy = Math.max(Math.abs(y), Math.abs(height - y));
  return Math.hypot(dx, dy);
}
