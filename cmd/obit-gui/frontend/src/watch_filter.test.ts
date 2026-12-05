import assert from "node:assert/strict";
import { test } from "node:test";
import type { WatchPolicy } from "./types.ts";
import {
  commitPendingExts,
  draftToWatchFilters,
  formatBytesAsMbInput,
  isWatchFilterWidening,
  isWeChatMonthlyPath,
  MIB,
  normalizeExtInput,
  policyToFilterDraft,
  policyToFilters,
  watchFiltersEqual,
} from "./watch_filter.ts";

const basePolicy = (extra: Partial<WatchPolicy> = {}): WatchPolicy => ({
  id: 1,
  path: "C:\\Users\\me\\Downloads",
  lifespan: "30d",
  age: "first-seen",
  createdAt: "2026-11-01T00:00:00Z",
  consent: "approved",
  rev: 1,
  approvedRev: 1,
  ...extra,
});

test("policyToFilterDraft preserves small byte thresholds (e.g. 1024 B) verbatim on round-trip", () => {
  const policy = basePolicy({ ignoreExts: [".pdf"], minSizeBytes: 1024, maxSizeBytes: 500 * MIB });
  const draft = policyToFilterDraft(policy);
  assert.notEqual(draft.minSizeMb, "0");
  assert.ok(Number(draft.minSizeMb) > 0, `expected positive display for 1024 B, got ${draft.minSizeMb}`);
  assert.equal(draft.maxSizeMb, "500");
  assert.equal(formatBytesAsMbInput(1), "0.00000095");

  // Untouched size fields return exact byte counts without triggering false widening.
  const parsed = draftToWatchFilters(draft);
  assert.equal(parsed.invalidSizeRange, undefined);
  assert.equal(parsed.filters?.minSizeBytes, 1024);
  assert.equal(parsed.filters?.maxSizeBytes, 500 * MIB);
  assert.equal(watchFiltersEqual(policyToFilters(policy), parsed.filters!), true);
  assert.equal(isWatchFilterWidening(policyToFilters(policy), parsed.filters!), false);
});

test("draftToWatchFilters rejects negative, min > max, sub-byte, and unsafe integer overflow", () => {
  const base = policyToFilterDraft(basePolicy());
  for (const patch of [
    { minSizeMb: "-5", minSizeDirty: true },
    { maxSizeMb: "-1", maxSizeDirty: true },
    { minSizeMb: "500", maxSizeMb: "100", minSizeDirty: true, maxSizeDirty: true },
    { maxSizeMb: "999999999999999", maxSizeDirty: true },
    { minSizeMb: "1e30", minSizeDirty: true },
    { minSizeMb: "0.0000000001", minSizeDirty: true },
  ]) {
    const res = draftToWatchFilters({ ...base, ...patch });
    assert.equal(res.invalidSizeRange, true, `expected invalidSizeRange for ${JSON.stringify(patch)}`);
    assert.equal(res.filters, undefined);
  }
});

test("normalizeExtInput canonicalizes valid extensions and rejects wildcards, spaces, and path separators", () => {
  assert.equal(normalizeExtInput("PDF"), ".pdf");
  assert.equal(normalizeExtInput(" .DocX "), ".docx");
  assert.equal(normalizeExtInput("tar.gz"), ".tar.gz");
  for (const bad of ["", ".", "..", "..pdf", ".pdf.", "*.pdf", "a/b.pdf", "a\\b.pdf", ".a b", ".pdf?"]) {
    assert.equal(normalizeExtInput(bad), null, `should reject ${bad}`);
  }
});

test("commitPendingExts and draftToWatchFilters auto-commit unsubmitted text and block invalid tokens", () => {
  const draft = policyToFilterDraft(basePolicy());
  // User typed ".pdf, docx" and clicked Save without pressing Enter.
  const parsed = draftToWatchFilters({ ...draft, ignoreInput: " .PDF, docx ", onlyInput: "exe" });
  assert.equal(parsed.invalidExt, undefined);
  assert.deepEqual(parsed.filters?.ignoreExts, [".docx", ".pdf"]);
  assert.deepEqual(parsed.filters?.onlyExts, [".exe"]);

  // Blur auto-commit clears input and merges normalized tags.
  const blurred = commitPendingExts({ ...draft, ignoreInput: "md txt" }, "ignore");
  assert.equal(blurred.invalidToken, undefined);
  assert.deepEqual(blurred.draft.ignoreExts, [".md", ".txt"]);
  assert.equal(blurred.draft.ignoreInput, "");

  // Invalid pending token blocks save and preserves user text for editing.
  const bad = draftToWatchFilters({ ...draft, ignoreInput: ".pdf *.exe" });
  assert.equal(bad.invalidExt, "*.exe");
  assert.equal(bad.filters, undefined);
});

test("isWatchFilterWidening and watchFiltersEqual match backend scope rules", () => {
  assert.equal(isWatchFilterWidening({}, { ignoreExts: [".pdf"] }), false);
  assert.equal(isWatchFilterWidening({}, { onlyExts: [".exe"] }), false);
  assert.equal(isWatchFilterWidening({}, { maxSizeBytes: 500 * MIB }), false);
  assert.equal(isWatchFilterWidening({ ignoreExts: [".pdf", ".docx"] }, { ignoreExts: [".pdf"] }), true);
  assert.equal(isWatchFilterWidening({ onlyExts: [".exe"] }, { onlyExts: [".exe", ".zip"] }), true);
  assert.equal(isWatchFilterWidening({ onlyExts: [".exe"] }, {}), true);
  assert.equal(isWatchFilterWidening({ maxSizeBytes: 500 * MIB }, { maxSizeBytes: 0 }), true);
  assert.equal(isWatchFilterWidening({ minSizeBytes: 10 * MIB }, { minSizeBytes: 5 * MIB }), true);
  assert.equal(watchFiltersEqual({ ignoreExts: [".pdf", ".docx"] }, { ignoreExts: [".docx", ".pdf"] }), true);
});

test("isWeChatMonthlyPath detects WeChat received-file directories", () => {
  assert.equal(isWeChatMonthlyPath("C:\\Users\\alice\\Documents\\WeChat Files\\wxid_123\\FileStorage\\File"), true);
  assert.equal(isWeChatMonthlyPath("D:\\xwechat_files\\wxid_123\\msg\\file"), true);
  assert.equal(isWeChatMonthlyPath("/Users/alice/Downloads"), false);
  assert.equal(isWeChatMonthlyPath(""), false);
});
