// A small i18n layer: t(key, ...params) over four tables. zh-CN.ts is the
// source; en.ts, zh-TW.ts and ja.ts must have exactly its keys and signatures
// (type-checked). Plurals and interpolation live in the tables as functions.
import { createContext, useContext } from "react";
import { en } from "./en.ts";
import { ja } from "./ja.ts";
import { zh, type Messages } from "./zh-CN.ts";
import { zhTW } from "./zh-TW.ts";

export type Lang = "zh" | "zh-TW" | "ja" | "en";
type Key = keyof Messages;
type Args<K extends Key> = Messages[K] extends (...args: infer A) => string ? A : [];

const tables: Record<Lang, Messages> = { zh, "zh-TW": zhTW, ja, en };

export const toTag = (l: Lang): string => (l === "zh" ? "zh-CN" : l);

// The backend keeps the language in config.toml (Settings.language and
// effectiveLanguage). Its BCP 47 tags normalize to ours; anything else is null.
export function fromTag(tag?: string): Lang | null {
  if (!tag) return null;
  const norm = tag.trim().replaceAll("_", "-").toLowerCase();
  if (!norm) return null;
  if (norm === "zh-tw" || norm === "zh-hk" || norm === "zh-mo" || norm === "zh-hant" || norm.startsWith("zh-hant-")) {
    return "zh-TW";
  }
  if (norm === "zh" || norm === "zh-cn" || norm === "zh-sg" || norm === "zh-hans" || norm.startsWith("zh-hans-") || norm.startsWith("zh-cn-")) {
    return "zh";
  }
  if (norm === "ja" || norm.startsWith("ja-")) {
    return "ja";
  }
  if (norm === "en" || norm.startsWith("en-")) {
    return "en";
  }
  return null;
}

// The language of everything rendered from now on. The root keeps it in
// state and re-renders the window when it changes.
let current: Lang = systemLang();
export const lang = () => current;
export function setLang(next: Lang) {
  current = next;
  if (typeof document !== "undefined") document.documentElement.lang = toTag(next);
}

export function t<K extends Key>(key: K, ...args: Args<K>): string {
  const entry = tables[current][key] as string | ((...a: unknown[]) => string);
  return typeof entry === "function" ? entry(...args) : entry;
}

export function systemLang(): Lang {
  const tag = typeof navigator === "undefined" ? "" : navigator.language ?? "";
  return fromTag(tag) ?? "en";
}

// Only a fallback for when the backend cannot be asked: the last language
// it gave, so a failed start does not flip the language. Never the source.
const CACHE = "obit.language";
export function cachedLang(): Lang | null {
  try { return fromTag(localStorage.getItem(CACHE) ?? undefined); } catch { return null; }
}
export function cacheLang(next: Lang) {
  try { localStorage.setItem(CACHE, toTag(next)); } catch { /* nothing to keep */ }
}

// The window's language, and how the 语言 setting hands it the backend's
// new effectiveLanguage after a change is applied.
export type Platform = "windows" | "darwin" | "linux";

export function normalizePlatform(raw?: string): Platform {
  if (raw === "darwin" || raw === "linux") return raw;
  return "windows";
}

export interface LangChoice {
  lang: Lang;
  platform?: Platform;
  contextMenu?: boolean;
  adopt: (effectiveLanguage?: string) => void;
}
export const LangContext = createContext<LangChoice | null>(null);
export const useLangChoice = () => useContext(LangContext);
export const usePlatform = (): Platform => useLangChoice()?.platform ?? "windows";

const MAC_TRACKING_HINT_KEYS = {
  "up.quietAll": "up.quietAllMac",
  "cal.upQuietText": "cal.upQuietTextMac",
  "nt.quietAll": "nt.quietAllMac",
  "vg.noLitAll": "vg.noLitAllMac",
} as const;

export const useTrackingHint = (key: "up.quietAll" | "cal.upQuietText" | "nt.quietAll" | "vg.noLitAll") => {
  const choice = useLangChoice();
  if (!choice?.contextMenu) return t("up.quietCLI");
  if (choice.platform === "darwin") return t(MAC_TRACKING_HINT_KEYS[key]);
  return t(key);
};
