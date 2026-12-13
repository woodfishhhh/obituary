export const POLICY_GROUP_THRESHOLD = 4;
export const POLICY_GROUP_INITIAL_VISIBLE = 20;
export const POLICY_GROUP_STEP = 50;
export const COLUMN_INITIAL_VISIBLE = 30;
export const COLUMN_VISIBLE_STEP = 50;

export interface BucketEntry { id: number; at: string; watchId?: number; groupLabel?: string; recursive?: boolean }
export interface PolicyGroup<T extends BucketEntry> {
  watchId: number;
  recursive?: boolean;
  label: string;
  items: T[];
  ids: number[];
  earliestAt: string;
}
export interface ColumnLayout<T extends BucketEntry> {
  allItems: T[];
  allIds: number[];
  groups: PolicyGroup<T>[];
  ungrouped: T[];
}

const byTime = (a: BucketEntry, b: BucketEntry) => +new Date(a.at) - +new Date(b.at) || a.id - b.id;

export function bucketEntriesByDay<T extends BucketEntry>(entries: readonly T[], days: number, dayIndexOf: (iso: string) => number): T[][] {
  const buckets: T[][] = Array.from({ length: days + 1 }, () => []);
  for (const entry of entries) {
    const index = dayIndexOf(entry.at);
    buckets[Math.max(0, Math.min(days, index))].push(entry);
  }
  for (const bucket of buckets) bucket.sort(byTime);
  return buckets;
}

export function buildColumnLayout<T extends BucketEntry>(bucket: readonly T[], threshold = POLICY_GROUP_THRESHOLD): ColumnLayout<T> {
  const allItems = [...bucket];
  const counts = new Map<number, number>();
  for (const item of bucket) {
    if (item.watchId != null && item.watchId > 0) counts.set(item.watchId, (counts.get(item.watchId) ?? 0) + 1);
  }
  const grouped = new Map<number, T[]>();
  const ungrouped: T[] = [];
  for (const item of bucket) {
    const watchId = item.watchId;
    if (watchId != null && watchId > 0 && (item.recursive || (counts.get(watchId) ?? 0) >= threshold)) {
      const items = grouped.get(watchId);
      if (items) items.push(item);
      else grouped.set(watchId, [item]);
    } else ungrouped.push(item);
  }
  const groups = [...grouped].map(([watchId, items]) => {
    const sorted = items.sort(byTime);
    return {
      watchId,
      label: sorted.find((item) => item.groupLabel)?.groupLabel ?? `#${watchId}`,
      items: sorted,
      ids: sorted.map((item) => item.id),
      earliestAt: sorted[0].at,
      ...(items.some((item) => Boolean(item.recursive)) ? { recursive: true } : {}),
    };
  }).sort((a, b) => +new Date(a.earliestAt) - +new Date(b.earliestAt) || a.watchId - b.watchId);
  return { allItems, allIds: allItems.map((item) => item.id), groups, ungrouped };
}

export function sliceVisible<T>(items: readonly T[], limit: number): { visible: T[]; hiddenCount: number } {
  const count = Math.max(0, Math.floor(limit));
  return { visible: items.slice(0, count), hiddenCount: Math.max(0, items.length - count) };
}
