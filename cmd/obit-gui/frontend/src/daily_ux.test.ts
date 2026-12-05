import assert from "node:assert/strict";
import { test } from "node:test";
import {
  INTERNAL_CARD_DRAG_MIME,
  canAcceptExternalDrop,
  classifyBuryOutcome,
  compareFiniteTimes,
  isExternalFileDragTypes,
  isRecentBurial,
  parseFiniteTime,
  pruneSelection,
  scopeTargetIds,
  shouldPreventExternalDrop,
  sortGraves,
} from "./daily_ux.ts";
import type { Burial } from "./types.ts";

test("pruneSelection and scopeTargetIds strictly drop hidden filtered IDs", () => {
  const picked = new Set([1, 2, 3]);
  const visible = [2, 4];
  assert.deepEqual([...pruneSelection(picked, visible)], [2]);
  assert.deepEqual(scopeTargetIds([1, 2, 3], visible), [2]);
  assert.deepEqual(scopeTargetIds([1, 3], visible), []);
});

test("parseFiniteTime, compareFiniteTimes and sortGraves place invalid timestamps last without NaN", () => {
  assert.equal(parseFiniteTime("not-a-date"), null);
  assert.equal(parseFiniteTime(""), null);
  assert.equal(isRecentBurial("not-a-date", Date.now()), false);

  const now = Date.UTC(2026, 11, 4, 12, 0, 0);
  const graves: Burial[] = [
    { id: 1, path: "a", isDir: false, size: 1, buriedAt: "bad-date", purgeAt: "bad-date" },
    { id: 2, path: "b", isDir: false, size: 1, buriedAt: new Date(now - 3600e3).toISOString(), purgeAt: new Date(now + 48 * 3600e3).toISOString() },
    { id: 3, path: "c", isDir: false, size: 1, buriedAt: new Date(now - 72 * 3600e3).toISOString(), purgeAt: new Date(now + 12 * 3600e3).toISOString() },
  ];

  const byRecent = sortGraves(graves, "recent");
  assert.deepEqual(byRecent.map((g) => g.id), [2, 3, 1]);

  const byPurge = sortGraves(graves, "purge");
  assert.deepEqual(byPurge.map((g) => g.id), [3, 2, 1]);

  assert.equal(compareFiniteTimes("bad", "bad", true), 0);
  assert.equal(compareFiniteTimes("bad", graves[1].buriedAt, true), 1);
  assert.equal(compareFiniteTimes(graves[1].buriedAt, "bad", true), -1);
});

test("classifyBuryOutcome separates refused paths and ignores cleanup errors on already-buried items", () => {
  const out = classifyBuryOutcome(
    {
      results: [
        { ref: "C:\\protected", action: "refused", error: "refusing protected path" },
        { ref: "C:\\ok-warn.tmp", action: "buried", error: "cleanup warning: desktop.ini locked" },
        { ref: "C:\\recycled.tmp", action: "recycled", error: "audit log busy" },
        { ref: "C:\\missing.tmp", error: "file does not exist" },
      ],
      buriedIds: [10],
      buriedCount: 1,
      recycledCount: 1,
      protectedCount: 1,
      failedCount: 1,
    },
    "Protected",
  );
  assert.equal(out.addedCount, 2);
  assert.equal(out.protectedItems.length, 1);
  assert.equal(out.protectedItems[0].ref, "C:\\protected");
  assert.equal(out.failedItems.length, 1);
  assert.equal(out.failedItems[0].ref, "C:\\missing.tmp");
});

test("drag classification prevents external web drops while allowing internal calendar card drags", () => {
  assert.equal(shouldPreventExternalDrop(["Files"]), true);
  assert.equal(shouldPreventExternalDrop(["text/uri-list", "text/html"]), true);
  assert.equal(shouldPreventExternalDrop(["text/plain", INTERNAL_CARD_DRAG_MIME]), false);
  assert.equal(isExternalFileDragTypes(["Files"]), true);
  assert.equal(isExternalFileDragTypes(["text/uri-list"]), false);
  assert.equal(isExternalFileDragTypes(["Files", INTERNAL_CARD_DRAG_MIME]), false);
  assert.equal(canAcceptExternalDrop(["Files"], true, false), true);
  assert.equal(canAcceptExternalDrop(["Files"], true, true), false);
  assert.equal(canAcceptExternalDrop(["Files"], false, false), false);
  assert.equal(canAcceptExternalDrop(["Files", INTERNAL_CARD_DRAG_MIME], true, false), false);
});
