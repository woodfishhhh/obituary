import assert from "node:assert/strict";
import { test } from "node:test";
import {
  buildGridTemplate,
  clampColumnWidth,
  columnSlotKey,
  columnTemplate,
  loadColumnWidths,
  MAX_COLUMN,
  MIN_COLUMN,
  sanitizeColumnWidths,
  saveColumnWidths,
  splitDisplayName,
} from "./columns.ts";

// The template is a function of the column count alone, so a day with 40 long
// names and a day with none can't get different widths.
for (const cols of [8, 9]) {
  test(`${cols} columns: equal tracks, none under the minimum`, () => {
    const m = columnTemplate(cols).match(/^repeat\((\d+), minmax\((\d+)px, 1fr\)\)$/);
    assert.ok(m, "one repeat() of identical minmax() tracks, each growing at the same rate");
    assert.equal(Number(m[1]), cols);
    assert.equal(Number(m[2]), MIN_COLUMN);
    assert.ok(MIN_COLUMN >= 100, "a card stays readable");
    assert.ok(9 * MIN_COLUMN <= 1040 - 42, "the default window shows every column without scrolling");
  });
}

test("sanitizeColumnWidths clamps bounds and drops corrupt keys or non-finite values", () => {
  const dirty = {
    "day-0": 20,
    "day-1": 339.6,
    "day-7": 9999,
    later: 240,
    "day-00": 200,
    "day-01": 200,
    "day-8": 200,
    "day--1": 200,
    bogus: 200,
    "day-2": Number.NaN,
    "day-3": Number.POSITIVE_INFINITY,
    "day-4": "300",
    "day-5": null,
  };
  assert.deepEqual(sanitizeColumnWidths(dirty, 8), {
    "day-0": MIN_COLUMN,
    "day-1": 340,
    "day-7": MAX_COLUMN,
    later: 240,
  });
  assert.deepEqual(sanitizeColumnWidths(null), {});
  assert.deepEqual(sanitizeColumnWidths([120, 200]), {});
  assert.equal(clampColumnWidth(Number.NaN), MIN_COLUMN);
});

test("loadColumnWidths and saveColumnWidths round-trip cleanly and ignore corrupt storage", () => {
  const store = new Map<string, string>();
  const storage = {
    getItem: (k: string) => store.get(k) ?? null,
    setItem: (k: string, v: string) => { store.set(k, v); },
    removeItem: (k: string) => { store.delete(k); },
  };

  saveColumnWidths("upcoming", { "day-1": 340, later: 900 }, storage);
  assert.deepEqual(loadColumnWidths("upcoming", storage), { "day-1": 340, later: MAX_COLUMN });
  assert.deepEqual(loadColumnWidths("graveyard", storage), {});

  saveColumnWidths("upcoming", {}, storage);
  assert.equal(store.size, 0);

  store.set("obit.calendar.columnWidths.upcoming", "{not-json");
  assert.deepEqual(loadColumnWidths("upcoming", storage), {});
});

test("loadColumnWidths and saveColumnWidths safely handle SecurityError from localStorage getter", () => {
  const prevDesc = Object.getOwnPropertyDescriptor(globalThis, "localStorage");
  Object.defineProperty(globalThis, "localStorage", {
    configurable: true,
    get() {
      throw new DOMException("Access denied", "SecurityError");
    },
  });
  try {
    assert.deepEqual(loadColumnWidths("upcoming"), {});
    assert.doesNotThrow(() => saveColumnWidths("upcoming", { "day-0": 220 }));
  } finally {
    if (prevDesc) {
      Object.defineProperty(globalThis, "localStorage", prevDesc);
    } else {
      delete (globalThis as { localStorage?: unknown }).localStorage;
    }
  }
});

test("buildGridTemplate keeps neighbors unshrunk when resizing a single column", () => {
  assert.equal(buildGridTemplate(9, 8, {}, 170), columnTemplate(9));
  const tpl = buildGridTemplate(9, 8, { [columnSlotKey(1, 8)]: 340 }, 170);
  assert.equal(
    tpl,
    "minmax(170px, 1fr) 340px minmax(170px, 1fr) minmax(170px, 1fr) minmax(170px, 1fr) minmax(170px, 1fr) minmax(170px, 1fr) minmax(170px, 1fr) minmax(170px, 1fr)",
  );
});

test("splitDisplayName keeps CJK tail compact without losing extension or splitting surrogates", () => {
  assert.deepEqual(splitDisplayName("notes.md"), ["notes.md", ""]);
  assert.deepEqual(splitDisplayName("《算法笔记》动态规划1.pdf"), ["《算法笔记》动态规划", "1.pdf"]);
  assert.deepEqual(splitDisplayName("算法设计与分析设计技术.pdf"), ["算法设计与分析设计技", "术.pdf"]);
  assert.deepEqual(splitDisplayName("screenshot-checkout.png"), ["screenshot-checko", "ut.png"]);
  assert.deepEqual(splitDisplayName("application.config"), ["application", ".config"]);
  const emojiName = "🎉".repeat(6) + ".pdf";
  const [head, tail] = splitDisplayName(emojiName);
  assert.equal(head + tail, emojiName);
  const unpaired = /[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?:^|[^\uD800-\uDBFF])[\uDC00-\uDFFF]/;
  assert.ok(!unpaired.test(head) && !unpaired.test(tail));

  const zwjEmoji = "👨‍👩‍👧‍👦";
  const zwjName = `${zwjEmoji.repeat(4)}-family.pdf`;
  const [zwjHead, zwjTail] = splitDisplayName(zwjName);
  assert.deepEqual([zwjHead, zwjTail], [`${zwjEmoji.repeat(4)}-fami`, "ly.pdf"]);
  assert.ok(!zwjHead.endsWith("\u200d") && !zwjTail.startsWith("\u200d"), "ZWJ sequence must not be split");
  const zwjPrefixTail = `notes-${zwjEmoji}.pdf`;
  const [zHead2, zTail2] = splitDisplayName(zwjPrefixTail);
  assert.deepEqual([zHead2, zTail2], ["notes-", `${zwjEmoji}.pdf`]);
  assert.ok(!zHead2.endsWith("\u200d") && !zTail2.startsWith("\u200d"), "trailing ZWJ cluster stays whole");
});
