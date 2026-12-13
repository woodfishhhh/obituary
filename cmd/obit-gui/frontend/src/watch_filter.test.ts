import assert from "node:assert/strict";
import { test } from "node:test";
import type { WatchPolicy } from "./types.ts";
import {
  addIgnoreDirPattern,
  classifyWatchSaveToast,
  commitPendingExts,
  commitPendingIgnoreDirs,
  DEFAULT_RECURSIVE_MAX_DEPTH,
  DEFAULT_RECURSIVE_MAX_ITEMS,
  draftToWatchFilters,
  effectiveCleanEmptyDirs,
  effectiveMaxDepth,
  effectiveMaxItems,
  effectiveWatchScope,
  formatBytesAsMbInput,
  HARD_RECURSIVE_MAX_DEPTH,
  HARD_RECURSIVE_MAX_ITEMS,
  isWatchScopeWidening,
  hasAnyWatchFilter,
  isWatchFilterWidening,
  isWeChatMonthlyPath,
  MIB,
  needsWatchReapplyConfirm,
  normalizeExtInput,
  normalizeIgnoreDirInput,
  policyToFilterDraft,
  policyToFilters,
  parseWatchScopeInputs,
  WATCH_SCOPE_RECURSIVE,
  WATCH_SCOPE_TOP_LEVEL,
  watchFiltersEqual,
  watchScopeEqual,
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

test("watch scope defaults, equality, and effective bounds match ledger rules", () => {
  assert.equal(WATCH_SCOPE_TOP_LEVEL, "top-level");
  assert.equal(WATCH_SCOPE_RECURSIVE, "recursive");
  assert.equal(DEFAULT_RECURSIVE_MAX_DEPTH, 8);
  assert.equal(HARD_RECURSIVE_MAX_DEPTH, 8);
  assert.equal(DEFAULT_RECURSIVE_MAX_ITEMS, 500);
  assert.equal(HARD_RECURSIVE_MAX_ITEMS, 1000);
  assert.equal(effectiveWatchScope({}), WATCH_SCOPE_TOP_LEVEL);
  assert.equal(effectiveWatchScope({ scope: "unknown" }), WATCH_SCOPE_TOP_LEVEL);
  assert.equal(effectiveWatchScope({ scope: "recursive" }), WATCH_SCOPE_RECURSIVE);
  assert.equal(effectiveMaxDepth({}), 0);
  assert.equal(effectiveMaxDepth({ scope: "recursive" }), 8);
  assert.equal(effectiveMaxDepth({ scope: "recursive", maxDepth: 0 }), 8);
  assert.equal(effectiveMaxDepth({ scope: "recursive", maxDepth: 4 }), 4);
  assert.equal(effectiveMaxDepth({ scope: "recursive", maxDepth: 100 }), 8);
  assert.equal(effectiveMaxDepth({ scope: "top-level", maxDepth: 4 }), 0);
  assert.equal(effectiveMaxItems({ scope: "recursive" }), 500);
  assert.equal(effectiveMaxItems({ scope: "recursive", maxItems: 1000 }), 1000);
  assert.equal(effectiveMaxItems({ scope: "recursive", maxItems: 2000 }), 1000);
  assert.equal(effectiveMaxItems({ scope: "top-level", maxItems: 100 }), 0);
  assert.equal(watchScopeEqual({ scope: "recursive" }, { scope: "recursive", maxDepth: 8, maxItems: 500 }), true);
  assert.equal(watchScopeEqual({ scope: "top-level" }, { maxDepth: 0, maxItems: 0 }), true);
  assert.equal(watchScopeEqual({ scope: "recursive", maxDepth: 4 }, { scope: "recursive", maxDepth: 5 }), false);
  assert.equal(watchScopeEqual({ scope: "recursive", maxItems: 100 }, { scope: "recursive", maxItems: 101 }), false);
});

test("parseWatchScopeInputs validates bounds, defaults blanks, and clears limits for top-level", () => {
  assert.deepEqual(parseWatchScopeInputs("top-level", "invalid", "invalid"), { scope: "top-level", cleanEmptyDirs: false, maxDepth: 0, maxItems: 0 });
  assert.deepEqual(parseWatchScopeInputs("recursive", "", ""), { scope: "recursive", cleanEmptyDirs: false, maxDepth: 8, maxItems: 500 });
  assert.deepEqual(parseWatchScopeInputs("recursive", "1", "1"), { scope: "recursive", cleanEmptyDirs: false, maxDepth: 1, maxItems: 1 });
  assert.deepEqual(parseWatchScopeInputs("recursive", " 8 ", " 1000 "), { scope: "recursive", cleanEmptyDirs: false, maxDepth: 8, maxItems: 1000 });
  assert.deepEqual(parseWatchScopeInputs("recursive", "4", ""), { scope: "recursive", cleanEmptyDirs: false, maxDepth: 4, maxItems: 500 });
  assert.deepEqual(parseWatchScopeInputs("recursive", "", "250"), { scope: "recursive", cleanEmptyDirs: false, maxDepth: 8, maxItems: 250 });
  for (const raw of ["0", "9", "-1", "1.5", "1e2", "abc", "Infinity"]) {
    assert.deepEqual(parseWatchScopeInputs("recursive", raw, "500"), { errorKey: "invalidMaxDepth" }, raw);
  }
  for (const raw of ["0", "1001", "-1", "1.5", "1e2", "abc", "Infinity"]) {
    assert.deepEqual(parseWatchScopeInputs("recursive", "8", raw), { errorKey: "invalidMaxItems" }, raw);
  }
});

test("isWatchScopeWidening covers both scope transitions and only larger recursive bounds", () => {
  const top = { scope: "top-level", maxDepth: 0, maxItems: 0 };
  const recursive = { scope: "recursive", maxDepth: 8, maxItems: 500 };
  assert.equal(isWatchScopeWidening(top, recursive), true);
  assert.equal(isWatchScopeWidening(recursive, top), true);
  assert.equal(isWatchScopeWidening({}, recursive), true);
  assert.equal(isWatchScopeWidening(recursive, {}), true);
  assert.equal(isWatchScopeWidening(recursive, { scope: "recursive", maxDepth: 9, maxItems: 400 }), false);
  assert.equal(isWatchScopeWidening(recursive, { scope: "recursive", maxDepth: 4, maxItems: 400 }), false);
  assert.equal(isWatchScopeWidening(recursive, { scope: "recursive", maxDepth: 8, maxItems: 501 }), true);
  assert.equal(isWatchScopeWidening({ scope: "recursive", maxDepth: 4, maxItems: 400 }, { scope: "recursive", maxDepth: 5, maxItems: 400 }), true);
  assert.equal(isWatchScopeWidening({ scope: "recursive", maxDepth: 4, maxItems: 400 }, { scope: "recursive", maxDepth: 4, maxItems: 401 }), true);
  assert.equal(isWatchScopeWidening(recursive, recursive), false);
  assert.equal(isWatchScopeWidening(top, top), false);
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

test("normalizeIgnoreDirInput canonicalizes relative/.gitignore rules and rejects unsafe paths", () => {
  assert.equal(normalizeIgnoreDirInput("deps/"), "deps");
  assert.equal(normalizeIgnoreDirInput("/deps/"), "/deps");
  assert.equal(normalizeIgnoreDirInput("./deps"), "deps");
  assert.equal(normalizeIgnoreDirInput("android\\ndk\\deps\\"), "android/ndk/deps");
  assert.equal(normalizeIgnoreDirInput("/android/ndk/deps/"), "android/ndk/deps");
  assert.equal(normalizeIgnoreDirInput("**/node_modules/"), "**/node_modules");
  assert.equal(normalizeIgnoreDirInput("My SDK/v1/deps"), "My SDK/v1/deps");
  assert.equal(normalizeIgnoreDirInput("cache/[0-9]/deps"), "cache/[0-9]/deps");
  for (const bad of [
    "", "   ", ".", "..", "/", "./", "../deps", "a/../b", "a/./b",
    "C:\\sdk\\deps", "C:deps", "deps:stream", "\\\\server\\share", "//server/share",
    "deps\nother", "deps\x00x", "cache/[unclosed/deps",
    "[a/b]", "a/[b/c]/d", "[!a/b]",
  ]) {
    assert.equal(normalizeIgnoreDirInput(bad), null, `should reject ${JSON.stringify(bad)}`);
  }
});

test("commitPendingIgnoreDirs, draftToWatchFilters, and widening handle ignoreDirs consistently", () => {
  const base = policyToFilterDraft(basePolicy({ ignoreDirs: ["android/ndk/deps"] }));
  assert.equal(hasAnyWatchFilter(basePolicy({ ignoreDirs: ["deps"] })), true);

  // Comma-separated pending input preserves spaces inside folder names.
  const committed = commitPendingIgnoreDirs({ ...base, ignoreDirInput: "My SDK/deps, **/vendor/" });
  assert.equal(committed.invalidToken, undefined);
  assert.deepEqual(committed.draft.ignoreDirs, ["**/vendor", "My SDK/deps", "android/ndk/deps"]);
  assert.equal(committed.draft.ignoreDirInput, "");

  // Invalid pending dir blocks draft conversion.
  const bad = draftToWatchFilters({ ...base, ignoreDirInput: "ok, ../escape" });
  assert.equal(bad.invalidDir, "../escape");
  assert.equal(bad.filters, undefined);

  // Adding a protected folder tightens (not widening); removing one widens!
  assert.equal(isWatchFilterWidening({}, { ignoreDirs: ["deps"] }), false);
  assert.equal(
    isWatchFilterWidening({ ignoreDirs: ["deps"] }, { ignoreDirs: ["android/ndk/deps", "deps"] }),
    false,
  );
  assert.equal(
    isWatchFilterWidening({ ignoreDirs: ["android/ndk/deps", "deps"] }, { ignoreDirs: ["deps"] }),
    true,
  );
  assert.equal(isWatchFilterWidening({ ignoreDirs: ["deps"] }, {}), true);

  // addIgnoreDirPattern deduplicates and sorts.
  const added = addIgnoreDirPattern(base, "/top-keep/");
  assert.deepEqual(added.ignoreDirs, ["/top-keep", "android/ndk/deps"]);
  assert.equal(
    watchFiltersEqual({ ignoreDirs: ["b", "a"] }, { ignoreDirs: ["a", "b"] }),
    true,
  );
});

test("watch reapply confirmation gate and save toast classification cover all outcomes", () => {
  assert.equal(needsWatchReapplyConfirm(null), false);
  assert.equal(needsWatchReapplyConfirm({ shortenedCount: 0, immediateCount: 0 }), false);
  assert.equal(needsWatchReapplyConfirm({ shortenedCount: 2, immediateCount: 0 }), true);
  assert.equal(needsWatchReapplyConfirm({ shortenedCount: 0, immediateCount: 1 }), true);

  assert.equal(classifyWatchSaveToast(false, false, 0, 0), "filters");
  assert.equal(classifyWatchSaveToast(true, false, 0, 0), "newOnly");
  assert.equal(classifyWatchSaveToast(true, true, 3, 0), "reapplied");
  assert.equal(classifyWatchSaveToast(true, true, 3, 2), "reappliedCustom");
  assert.equal(classifyWatchSaveToast(true, true, 0, 1), "reappliedNone");
  assert.equal(classifyWatchSaveToast(true, true, 0, 0), "reappliedNone");
});

test("recursive cleanEmptyDirs scope equality, widening confirmation, and parsing", () => {
  const recOff = { scope: WATCH_SCOPE_RECURSIVE, cleanEmptyDirs: false, maxDepth: 8, maxItems: 500 };
  const recOn = { scope: WATCH_SCOPE_RECURSIVE, cleanEmptyDirs: true, maxDepth: 8, maxItems: 500 };
  assert.equal(effectiveCleanEmptyDirs({ scope: WATCH_SCOPE_TOP_LEVEL, cleanEmptyDirs: true }), false);
  assert.equal(effectiveCleanEmptyDirs(recOn), true);
  assert.equal(watchScopeEqual(recOff, recOn), false);
  assert.equal(isWatchScopeWidening(recOff, recOn), true);
  assert.equal(isWatchScopeWidening(recOn, recOff), false);
  assert.deepEqual(parseWatchScopeInputs(WATCH_SCOPE_RECURSIVE, "6", "300", true), {
    scope: WATCH_SCOPE_RECURSIVE,
    cleanEmptyDirs: true,
    maxDepth: 6,
    maxItems: 300,
  });
  assert.deepEqual(parseWatchScopeInputs(WATCH_SCOPE_TOP_LEVEL, "6", "300", true), {
    scope: WATCH_SCOPE_TOP_LEVEL,
    cleanEmptyDirs: false,
    maxDepth: 0,
    maxItems: 0,
  });
});
