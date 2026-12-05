import { bytes } from "./bytes.ts";
import type { MonthlyCategory, MonthlyCategoryKey, MonthlyReview, MonthlyReviewState } from "./types.ts";

export const BLOB_REVOKE_DELAY_MS = 10_000;

export interface RequestTracker {
  next(): number;
  invalidate(): number;
  isCurrent(seq: number): boolean;
}

// Monotonic sequence guard used to drop stale out-of-order async replies.
export function createRequestTracker(): RequestTracker {
  let seq = 0;
  return {
    next: () => ++seq,
    invalidate: () => ++seq,
    isCurrent: (id: number) => id === seq,
  };
}

// Merges updated preference/banner fields without overriding the month the
// user is currently inspecting in the dialog.
export function mergeMonthlyPrefsState(
  current: MonthlyReviewState | null,
  next: MonthlyReviewState,
): MonthlyReviewState {
  if (!current) return next;
  return {
    ...current,
    reminderEnabled: next.reminderEnabled,
    dismissedMonth: next.dismissedMonth,
    bannerMonthKey: next.bannerMonthKey,
    shouldShowBanner: next.shouldShowBanner,
  };
}

export const ALLOWED_MONTHLY_CATEGORIES: readonly MonthlyCategoryKey[] = [
  "downloads",
  "desktop",
  "screenshots",
  "temp",
  "containers",
  "other",
];

const ALLOWED_SET = new Set<string>(ALLOWED_MONTHLY_CATEGORIES);

export interface MonthlyCardLabels {
  brandTitle: string;
  monthLabel: string;
  headline: string;
  tagline: string;
  subtitle: string;
  freedLabel: string;
  recoverableLabel: string;
  trackedLabel: string;
  buriedLabel: string;
  sparedLabel: string;
  categoriesTitle: string;
  categoriesEmpty: string;
  emptyTitle: string;
  emptyDesc: string;
  itemCount: (n: number) => string;
  categoryLabel: (key: MonthlyCategoryKey) => string;
  shareText: (monthLabel: string, freed: string, tracked: number, spared: number) => string;
  shareTextEmpty: (monthLabel: string) => string;
  fontFamily: string;
}

export function safeNonNegativeInt(n: number): number {
  return Number.isFinite(n) && n > 0 ? Math.floor(n) : 0;
}

export function parseMonthKey(key: string): { year: number; month: number } | null {
  const m = /^(\d{4})-(0[1-9]|1[0-2])$/.exec(key.trim());
  if (!m) return null;
  return { year: Number(m[1]), month: Number(m[2]) };
}

export function normalizeCategoryKey(raw: string): MonthlyCategoryKey {
  return ALLOWED_SET.has(raw) ? (raw as MonthlyCategoryKey) : "other";
}

export function sanitizeMonthlyReview(review: MonthlyReview): MonthlyReview {
  const merged = new Map<MonthlyCategoryKey, number>();
  for (const cat of review.categories ?? []) {
    const key = normalizeCategoryKey(cat.key);
    const count = safeNonNegativeInt(cat.count);
    if (count > 0) merged.set(key, (merged.get(key) ?? 0) + count);
  }
  const total = [...merged.values()].reduce((sum, n) => sum + n, 0);
  const categories: MonthlyCategory[] = [...merged.entries()]
    .map(([key, count]) => ({
      key,
      count,
      percent: total > 0 ? Math.max(1, Math.round((count * 100) / total)) : 0,
    }))
    .sort((a, b) => b.count - a.count || ALLOWED_MONTHLY_CATEGORIES.indexOf(a.key as MonthlyCategoryKey) - ALLOWED_MONTHLY_CATEGORIES.indexOf(b.key as MonthlyCategoryKey));

  const trackedCount = safeNonNegativeInt(review.trackedCount);
  const buriedCount = safeNonNegativeInt(review.buriedCount);
  const purgedCount = safeNonNegativeInt(review.purgedCount);
  const sparedCount = safeNonNegativeInt(review.sparedCount);
  const resurrectedCount = safeNonNegativeInt(review.resurrectedCount);
  const extendedCount = safeNonNegativeInt(review.extendedCount);
  const freedBytes = safeNonNegativeInt(review.freedBytes);
  const recoverableBytes = safeNonNegativeInt(review.recoverableBytes);
  const lifetimeFreedBytes = safeNonNegativeInt(review.lifetimeFreedBytes);
  const isEmpty =
    Boolean(review.isEmpty) &&
    trackedCount === 0 &&
    buriedCount === 0 &&
    purgedCount === 0 &&
    sparedCount === 0 &&
    resurrectedCount === 0 &&
    recoverableBytes === 0;

  return {
    year: safeNonNegativeInt(review.year) || new Date().getFullYear(),
    month: Math.min(12, Math.max(1, safeNonNegativeInt(review.month) || 1)),
    monthKey: parseMonthKey(review.monthKey) ? review.monthKey : `${safeNonNegativeInt(review.year) || 2026}-${String(Math.min(12, Math.max(1, safeNonNegativeInt(review.month) || 1))).padStart(2, "0")}`,
    isEmpty,
    trackedCount,
    buriedCount,
    purgedCount,
    sparedCount,
    resurrectedCount,
    extendedCount,
    freedBytes,
    freedBytesEstimated: Boolean(review.freedBytesEstimated),
    recoverableBytes,
    lifetimeFreedBytes,
    categories,
    availableMonths: (review.availableMonths ?? []).filter((k) => parseMonthKey(k) !== null),
    prevMonthKey: review.prevMonthKey && parseMonthKey(review.prevMonthKey) ? review.prevMonthKey : undefined,
    nextMonthKey: review.nextMonthKey && parseMonthKey(review.nextMonthKey) ? review.nextMonthKey : undefined,
  };
}

export function totalSparedCount(review: MonthlyReview): number {
  return safeNonNegativeInt(review.sparedCount) + safeNonNegativeInt(review.resurrectedCount);
}

export function formatMonthlyShareText(review: MonthlyReview, labels: MonthlyCardLabels): string {
  const clean = sanitizeMonthlyReview(review);
  if (clean.isEmpty) {
    return labels.shareTextEmpty(labels.monthLabel);
  }
  return labels.shareText(
    labels.monthLabel,
    bytes(clean.freedBytes),
    clean.trackedCount,
    totalSparedCount(clean),
  );
}

export function escapeXml(raw: string): string {
  return raw
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&apos;");
}

export function monthlyFontStackFor(langCode: string): string {
  switch (langCode) {
    case "zh-TW":
      return "Segoe UI, Microsoft JhengHei UI, PingFang TC, sans-serif";
    case "ja":
      return "Segoe UI, Yu Gothic UI, Hiragino Sans, sans-serif";
    case "zh":
      return "Segoe UI, Microsoft YaHei UI, PingFang SC, sans-serif";
    default:
      return "Segoe UI, system-ui, -apple-system, sans-serif";
  }
}

// Builds a purely local, redacted, zero-external-font SVG monthly recap card.
export function buildMonthlyCardSvg(review: MonthlyReview, labels: MonthlyCardLabels): string {
  const clean = sanitizeMonthlyReview(review);
  const W = 720;
  const H = 456;
  const font = escapeXml(labels.fontFamily);
  const mono = "Cascadia Mono, Consolas, ui-monospace, monospace";
  const sparedTotal = totalSparedCount(clean);
  const topCats = clean.categories.slice(0, 4);

  const catBars = topCats.length
    ? topCats.map((cat, idx) => {
        const y = 304 + idx * 24;
        const barMaxW = 360;
        const barW = Math.max(8, Math.round((Math.min(100, cat.percent) / 100) * barMaxW));
        const label = escapeXml(labels.categoryLabel(normalizeCategoryKey(cat.key)));
        const countStr = escapeXml(`${cat.percent}% · ${labels.itemCount(cat.count)}`);
        return [
          `<text x="44" y="${y + 11}" fill="#D6E4FF" font-size="12" font-weight="500" font-family="${font}">${label}</text>`,
          `<rect x="164" y="${y}" width="${barMaxW}" height="12" rx="6" fill="rgba(255,255,255,0.08)" />`,
          `<rect x="164" y="${y}" width="${barW}" height="12" rx="6" fill="url(#barGrad)" />`,
          `<text x="676" y="${y + 11}" text-anchor="end" fill="#B6CDF8" font-size="11.5" font-weight="600" font-family="${font}">${countStr}</text>`,
        ].join("");
      }).join("")
    : `<text x="44" y="328" fill="rgba(210,224,255,0.68)" font-size="12.5" font-family="${font}">${escapeXml(clean.isEmpty ? labels.emptyDesc : labels.categoriesEmpty)}</text>`;

  const headline = escapeXml(clean.isEmpty ? labels.emptyTitle : labels.headline);

  return [
    `<svg xmlns="http://www.w3.org/2000/svg" width="${W}" height="${H}" viewBox="0 0 ${W} ${H}" role="img" aria-label="${escapeXml(labels.headline)}">`,
    `<defs>`,
    `<linearGradient id="cardBg" x1="0" y1="0" x2="1" y2="1">`,
    `<stop offset="0%" stop-color="#0B1221" /><stop offset="55%" stop-color="#101C36" /><stop offset="100%" stop-color="#0D162B" />`,
    `</linearGradient>`,
    `<linearGradient id="brandGrad" x1="0" y1="0" x2="1" y2="1">`,
    `<stop offset="0%" stop-color="#0048E8" /><stop offset="100%" stop-color="#0078F8" />`,
    `</linearGradient>`,
    `<linearGradient id="heroGrad" x1="0" y1="0" x2="1" y2="1">`,
    `<stop offset="0%" stop-color="rgba(0,72,232,0.34)" /><stop offset="100%" stop-color="rgba(0,120,248,0.14)" />`,
    `</linearGradient>`,
    `<linearGradient id="barGrad" x1="0" y1="0" x2="1" y2="0">`,
    `<stop offset="0%" stop-color="#1D75FF" /><stop offset="100%" stop-color="#60A5FA" />`,
    `</linearGradient>`,
    `</defs>`,
    `<rect x="0" y="0" width="${W}" height="${H}" rx="24" fill="url(#cardBg)" />`,
    `<rect x="1" y="1" width="${W - 2}" height="${H - 2}" rx="23" fill="none" stroke="rgba(255,255,255,0.12)" stroke-width="1.5" />`,
    // Brand arch mark
    `<g transform="translate(40,30)">`,
    `<path d="M6 28 L6 14 A10 10 0 0 1 26 14 L26 28 Z" fill="url(#brandGrad)" />`,
    `<rect x="4" y="26" width="24" height="3.5" rx="1.75" fill="#F8E000" />`,
    `<rect x="11" y="13" width="10" height="2.4" rx="1.2" fill="rgba(255,255,255,0.9)" />`,
    `<rect x="13" y="18" width="6" height="2.2" rx="1.1" fill="rgba(255,255,255,0.9)" />`,
    `</g>`,
    `<text x="82" y="51" fill="#F5F8FF" font-size="17" font-weight="700" font-family="${font}">${escapeXml(labels.brandTitle)}</text>`,
    `<rect x="572" y="34" width="108" height="26" rx="13" fill="rgba(248,224,0,0.14)" stroke="rgba(248,224,0,0.38)" stroke-width="1" />`,
    `<text x="626" y="51" text-anchor="middle" fill="#F8E000" font-size="12.5" font-weight="700" font-family="${mono}">${escapeXml(clean.monthKey)}</text>`,
    `<text x="42" y="106" fill="#FFFFFF" font-size="22" font-weight="700" font-family="${font}">${headline}</text>`,
    // Primary metric card: Freed Space
    `<rect x="40" y="126" width="320" height="122" rx="16" fill="url(#heroGrad)" stroke="rgba(80,160,255,0.42)" stroke-width="1" />`,
    `<text x="60" y="156" fill="#8BC2FF" font-size="13" font-weight="600" font-family="${font}">${escapeXml(labels.freedLabel)}</text>`,
    `<text x="60" y="206" fill="#FFFFFF" font-size="38" font-weight="800" font-family="${font}">${escapeXml(bytes(clean.freedBytes))}</text>`,
    `<text x="60" y="232" fill="rgba(210,224,255,0.75)" font-size="12" font-family="${font}">${escapeXml(`${labels.recoverableLabel}: ${bytes(clean.recoverableBytes)}`)}</text>`,
    // Three secondary stat tiles on the right
    `<rect x="374" y="126" width="306" height="36" rx="12" fill="rgba(255,255,255,0.06)" stroke="rgba(255,255,255,0.1)" />`,
    `<circle cx="392" cy="144" r="4" fill="#60A5FA" />`,
    `<text x="406" y="148" fill="rgba(210,224,255,0.82)" font-size="12.5" font-weight="500" font-family="${font}">${escapeXml(labels.trackedLabel)}</text>`,
    `<text x="664" y="149" text-anchor="end" fill="#F5F8FF" font-size="16" font-weight="700" font-family="${font}">${escapeXml(labels.itemCount(clean.trackedCount))}</text>`,
    `<rect x="374" y="169" width="306" height="36" rx="12" fill="rgba(255,255,255,0.06)" stroke="rgba(255,255,255,0.1)" />`,
    `<circle cx="392" cy="187" r="4" fill="#93C5FD" />`,
    `<text x="406" y="191" fill="rgba(210,224,255,0.82)" font-size="12.5" font-weight="500" font-family="${font}">${escapeXml(labels.buriedLabel)}</text>`,
    `<text x="664" y="192" text-anchor="end" fill="#F5F8FF" font-size="16" font-weight="700" font-family="${font}">${escapeXml(labels.itemCount(clean.buriedCount))}</text>`,
    `<rect x="374" y="212" width="306" height="36" rx="12" fill="rgba(255,255,255,0.06)" stroke="rgba(255,255,255,0.1)" />`,
    `<circle cx="392" cy="230" r="4" fill="#F8E000" />`,
    `<text x="406" y="234" fill="rgba(210,224,255,0.82)" font-size="12.5" font-weight="500" font-family="${font}">${escapeXml(labels.sparedLabel)}</text>`,
    `<text x="664" y="235" text-anchor="end" fill="#F8E000" font-size="16" font-weight="700" font-family="${font}">${escapeXml(labels.itemCount(sparedTotal))}</text>`,
    // Category breakdown section
    `<text x="42" y="284" fill="#8BC2FF" font-size="12.5" font-weight="600" font-family="${font}">${escapeXml(labels.categoriesTitle)}</text>`,
    catBars,
    // Footer
    `<line x1="40" y1="408" x2="${W - 40}" y2="408" stroke="rgba(255,255,255,0.1)" stroke-width="1" />`,
    `<text x="42" y="434" fill="rgba(186,206,245,0.7)" font-size="11.5" font-family="${font}">${escapeXml(labels.tagline)}</text>`,
    `<text x="${W - 42}" y="434" text-anchor="end" fill="#F8E000" font-size="12.5" font-weight="600" font-family="${mono}">filetomb.woodfish.site</text>`,
    `</svg>`,
  ].join("");
}
