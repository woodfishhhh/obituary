import assert from "node:assert/strict";
import { test } from "node:test";
import { en } from "./i18n/en.ts";
import { ja } from "./i18n/ja.ts";
import { zh } from "./i18n/zh-CN.ts";
import { zhTW } from "./i18n/zh-TW.ts";
import { createMockApi } from "./mock.ts";
import {
  buildMonthlyCardSvg,
  formatMonthlyShareText,
  monthlyFontStackFor,
  parseMonthKey,
  sanitizeMonthlyReview,
  type MonthlyCardLabels,
} from "./monthly_review.ts";
import type { MonthlyCategoryKey, MonthlyReview } from "./types.ts";

function labelsFrom(table: typeof zh | typeof en | typeof zhTW | typeof ja, langCode: string, year: number, month: number): MonthlyCardLabels {
  const monthLabel = table["monthly.monthLabel"](year, month);
  return {
    brandTitle: langCode === "zh" || langCode === "zh-TW" ? "文件墓碑 FileTomb" : "FileTomb",
    monthLabel,
    headline: table["monthly.cardHeadline"](monthLabel),
    tagline: table["monthly.cardTagline"],
    subtitle: table["monthly.subtitle"],
    freedLabel: table["monthly.freed"],
    recoverableLabel: table["monthly.recoverable"],
    trackedLabel: table["monthly.tracked"],
    buriedLabel: table["monthly.buried"],
    sparedLabel: table["monthly.spared"],
    categoriesTitle: table["monthly.categoriesTitle"],
    categoriesEmpty: table["monthly.categoriesEmpty"],
    emptyTitle: table["monthly.emptyTitle"](monthLabel),
    emptyDesc: table["monthly.emptyDesc"],
    itemCount: (n: number) => table["monthly.itemCount"](n),
    categoryLabel: (key: MonthlyCategoryKey) => table[`monthly.cat.${key}`],
    shareText: (ml, freed, tracked, spared) => table["monthly.shareText"](ml, freed, tracked, spared),
    shareTextEmpty: (ml) => table["monthly.shareTextEmpty"](ml),
    fontFamily: monthlyFontStackFor(langCode),
  };
}

test("monthly review SVG and share text render populated stats with strict redaction", () => {
  const review: MonthlyReview = {
    year: 2026,
    month: 11,
    monthKey: "2026-11",
    isEmpty: false,
    trackedCount: 42,
    buriedCount: 28,
    purgedCount: 19,
    sparedCount: 3,
    resurrectedCount: 2,
    extendedCount: 6,
    freedBytes: 1_932_735_283,
    recoverableBytes: 419_430_400,
    lifetimeFreedBytes: 5_000_000_000,
    categories: [
      { key: "downloads", count: 20, percent: 50 },
      { key: "screenshots", count: 12, percent: 30 },
      // Untrusted/raw path key must be collapsed to "other" and never emitted.
      { key: "C:\\Users\\alice_secret\\PrivateDocs\\tax.pdf", count: 8, percent: 20 },
    ],
    availableMonths: ["2026-12", "2026-11"],
    prevMonthKey: "2026-10",
    nextMonthKey: "2026-12",
  };

  const clean = sanitizeMonthlyReview(review);
  assert.deepEqual(clean.categories.map((c) => c.key), ["downloads", "screenshots", "other"]);

  const labels = labelsFrom(zh, "zh", 2026, 11);
  const svg = buildMonthlyCardSvg(review, labels);
  const text = formatMonthlyShareText(review, labels);

  assert.ok(svg.startsWith("<svg "));
  assert.ok(svg.endsWith("</svg>"));
  assert.ok(svg.includes("2026-11"));
  assert.ok(svg.includes("42 项"));
  assert.ok(svg.includes("28 项"));
  assert.ok(svg.includes("5 项")); // spared (3) + resurrected (2)
  assert.ok(svg.includes("下载"));
  assert.ok(svg.includes("截图"));
  assert.ok(svg.includes("其他目录"));
  assert.ok(text.includes("42 项"));
  assert.ok(text.includes("5 项"));

  // Strict privacy & zero-network assertions.
  for (const output of [svg, text]) {
    const lower = output.toLowerCase();
    for (const forbidden of ["alice_secret", "privatedocs", "tax.pdf", "c:\\", "c:/", "fonts.googleapis.com", "@import", "<image"]) {
      assert.ok(!lower.includes(forbidden), `unexpected token ${forbidden} in output`);
    }
  }
});

test("monthly review handles empty month state cleanly", () => {
  const emptyReview: MonthlyReview = {
    year: 2026,
    month: 10,
    monthKey: "2026-10",
    isEmpty: true,
    trackedCount: 0,
    buriedCount: 0,
    purgedCount: 0,
    sparedCount: 0,
    resurrectedCount: 0,
    extendedCount: 0,
    freedBytes: 0,
    recoverableBytes: 0,
    lifetimeFreedBytes: 0,
    categories: [],
    availableMonths: ["2026-12", "2026-11"],
    prevMonthKey: "2026-09",
    nextMonthKey: "2026-11",
  };
  const labels = labelsFrom(en, "en", 2026, 10);
  const svg = buildMonthlyCardSvg(emptyReview, labels);
  const text = formatMonthlyShareText(emptyReview, labels);

  assert.ok(svg.includes("No cleanup activity in 2026-10"));
  assert.ok(text.includes("2026-10"));
  assert.ok(text.includes("filetomb.woodfish.site"));
});

test("parseMonthKey validates YYYY-MM strictly", () => {
  assert.deepEqual(parseMonthKey("2026-11"), { year: 2026, month: 11 });
  assert.equal(parseMonthKey("2026-00"), null);
  assert.equal(parseMonthKey("2026-13"), null);
  assert.equal(parseMonthKey("../2026-11"), null);
});

test("monthly.* i18n keys are strictly aligned across 4 languages, emoji-free, and zh-TW has zero simplified characters", () => {
  const monthlyKeys = Object.keys(zh).filter((k) => k.startsWith("monthly.")).sort();
  assert.ok(monthlyKeys.length >= 25, "expected complete monthly.* key set");

  const emojiPattern = /\p{Extended_Pictographic}/u;
  // Simplified-only Chinese characters that must never appear in zh-TW copy.
  const simplifiedOnlyChars = /[这为从仅时闭静战绩图储复类载暂档户录径数据体阅览换显报发现网络项顾释归简个检视历纪汇产贴败试读无还记]/;

  for (const [locale, table] of [["zh-CN", zh], ["en", en], ["zh-TW", zhTW], ["ja", ja]] as const) {
    const keys = Object.keys(table).filter((k) => k.startsWith("monthly.")).sort();
    assert.deepEqual(keys, monthlyKeys, `${locale} monthly.* keys mismatch`);

    for (const key of monthlyKeys) {
      const val = table[key as keyof typeof zh];
      const rendered = typeof val === "function"
        ? (val as (...args: unknown[]) => string)(2026, 11, "1.8 GB", 42, 5)
        : val;
      assert.equal(typeof rendered, "string");
      assert.ok(rendered.trim().length > 0, `${locale}.${key} must not be empty`);
      assert.ok(!emojiPattern.test(rendered), `${locale}.${key} must not contain emoji: ${rendered}`);
      if (locale === "zh-TW") {
        const match = simplifiedOnlyChars.exec(rendered);
        assert.equal(match, null, `zh-TW.${key} contains simplified character "${match?.[0]}": ${rendered}`);
      }
    }
  }
});

test("mock API banner dismiss and permanent mute lifecycle", async () => {
  const api = createMockApi("normal");
  const initial = await api.LatestMonthlyReview!();
  assert.equal(initial.reminderEnabled, true);
  assert.equal(initial.shouldShowBanner, true);
  assert.ok(initial.bannerMonthKey);

  const dismissed = await api.DismissMonthlyBanner!(initial.bannerMonthKey!);
  assert.equal(dismissed.shouldShowBanner, false);
  assert.equal(dismissed.dismissedMonth, initial.bannerMonthKey);
  assert.equal(dismissed.reminderEnabled, true);

  const muted = await api.SetMonthlyReminderEnabled!(false);
  assert.equal(muted.reminderEnabled, false);
  assert.equal(muted.shouldShowBanner, false);

  const explicit = await api.MonthlyReview!(initial.review.year, initial.review.month);
  assert.equal(explicit.review.monthKey, initial.review.monthKey);
  assert.equal(explicit.reminderEnabled, false);

  const emptyApi = createMockApi("empty");
  const emptyState = await emptyApi.LatestMonthlyReview!();
  assert.equal(emptyState.review.isEmpty, true);
  assert.equal(emptyState.shouldShowBanner, false);
});
