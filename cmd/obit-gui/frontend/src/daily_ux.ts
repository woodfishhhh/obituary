// Pure logic helpers for Track B daily UX: selection scoping, finite
// timestamp sorting, and batch bury outcome classification.
import type { Burial, BuryPathsReply } from "./types.ts";

export type GraveSort = "purge" | "recent";
export const INTERNAL_CARD_DRAG_MIME = "application/x-filetomb-card";
const DAY_MS = 86400e3;

// Retain only IDs that remain in the currently visible list.
export function pruneSelection(picked: ReadonlySet<number>, visibleIds: readonly number[]): Set<number> {
  if (picked.size === 0) return new Set();
  const visible = new Set(visibleIds);
  const next = new Set<number>();
  for (const id of picked) {
    if (visible.has(id)) next.add(id);
  }
  return next;
}

export function scopeTargetIds(requested: readonly number[], visibleIds: readonly number[]): number[] {
  if (requested.length === 0 || visibleIds.length === 0) return [];
  const visible = new Set(visibleIds);
  return requested.filter((id) => visible.has(id));
}

// Parse an ISO timestamp into finite epoch ms, or null for missing/invalid input.
export function parseFiniteTime(iso?: string): number | null {
  if (!iso) return null;
  const ms = Date.parse(iso);
  return Number.isFinite(ms) ? ms : null;
}

// Compare two timestamps with invalid/missing values deterministically ordered last.
export function compareFiniteTimes(aIso: string | undefined, bIso: string | undefined, desc: boolean): number {
  const a = parseFiniteTime(aIso);
  const b = parseFiniteTime(bIso);
  if (a === null && b === null) return 0;
  if (a === null) return 1;
  if (b === null) return -1;
  const diff = desc ? b - a : a - b;
  return Number.isFinite(diff) && diff !== 0 ? diff : 0;
}

export function isRecentBurial(buriedAt: string | undefined, now = Date.now()): boolean {
  const ts = parseFiniteTime(buriedAt);
  if (ts === null) return false;
  const elapsed = now - ts;
  return elapsed >= -60e3 && elapsed <= DAY_MS;
}

export function sortGraves(graves: readonly Burial[], sort: GraveSort): Burial[] {
  return [...graves].sort((a, b) => {
    const cmp = sort === "recent"
      ? compareFiniteTimes(a.buriedAt, b.buriedAt, true)
      : compareFiniteTimes(a.purgeAt, b.purgeAt, false);
    if (cmp !== 0) return cmp;
    return sort === "recent" ? b.id - a.id : a.id - b.id;
  });
}

export interface BuryOutcomeSummary {
  addedCount: number;
  buriedCount: number;
  recycledCount: number;
  protectedItems: { ref: string; reason: string }[];
  failedItems: { ref: string; error: string }[];
  error?: string;
}

// Classify BuryPaths results: refused paths go to protectedItems, and cleanup
// warnings attached to already-buried/recycled items are not miscounted as failures.
export function classifyBuryOutcome(reply: BuryPathsReply, fallbackProtectedReason: string): BuryOutcomeSummary {
  const protectedItems: { ref: string; reason: string }[] = [];
  const failedItems: { ref: string; error: string }[] = [];
  for (const r of reply.results ?? []) {
    if (r.action === "refused") {
      protectedItems.push({ ref: r.ref, reason: r.error || fallbackProtectedReason });
    } else if (r.action === "buried" || r.action === "recycled") {
      continue;
    } else if (r.error) {
      failedItems.push({ ref: r.ref, error: r.error });
    }
  }
  return {
    addedCount: reply.buriedCount + reply.recycledCount,
    buriedCount: reply.buriedCount,
    recycledCount: reply.recycledCount,
    protectedItems,
    failedItems,
    error: reply.error,
  };
}

export function shouldPreventExternalDrop(types: readonly string[]): boolean {
  return !types.includes(INTERNAL_CARD_DRAG_MIME);
}

export function isExternalFileDragTypes(types: readonly string[]): boolean {
  return !types.includes(INTERNAL_CARD_DRAG_MIME) && types.includes("Files");
}

export function canAcceptExternalDrop(types: readonly string[], ingestEnabled: boolean, blockedByModal: boolean): boolean {
  return ingestEnabled && !blockedByModal && isExternalFileDragTypes(types);
}
