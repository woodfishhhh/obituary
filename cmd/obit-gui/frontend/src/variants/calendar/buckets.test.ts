import assert from "node:assert/strict";
import test from "node:test";
import {
  COLUMN_INITIAL_VISIBLE,
  COLUMN_VISIBLE_STEP,
  POLICY_GROUP_INITIAL_VISIBLE,
  POLICY_GROUP_STEP,
  POLICY_GROUP_THRESHOLD,
  bucketEntriesByDay,
  buildColumnLayout,
  sliceVisible,
  type BucketEntry,
} from "./buckets.ts";

const at = (hour: number) => new Date(Date.UTC(2026, 11, 10, hour)).toISOString();
const dayIndex = (iso: string) => Math.floor((+new Date(iso) - +new Date("2026-12-11T00:00:00Z")) / 86400000);

test("single pass fills nine day buckets plus later, preserving ascending time and id", () => {
  const entries = Array.from({ length: 10 }, (_, i) => ({ id: i, at: new Date(Date.UTC(2026, 11, 11, i)).toISOString() }));
  const buckets = bucketEntriesByDay(entries, 8, dayIndex);
  assert.equal(buckets.length, 9);
  assert.deepEqual(buckets.map((b) => b.map((e) => e.id)), [Array.from({ length: 10 }, (_, i) => i), [], [], [], [], [], [], [], []]);
  assert.deepEqual(bucketEntriesByDay([{ id: 2, at: new Date(Date.UTC(2026, 11, 12, 2)).toISOString() }, { id: 1, at: new Date(Date.UTC(2026, 11, 12, 1)).toISOString() }, { id: 3, at: new Date(Date.UTC(2026, 11, 12, 1)).toISOString() }], 8, dayIndex)[1].map((e) => e.id), [1, 3, 2]);
  assert.deepEqual(bucketEntriesByDay([{ id: 1, at: at(-1) }, { id: 2, at: new Date(Date.UTC(2026, 11, 20, 0)).toISOString() }], 8, (iso) => dayIndex(iso)).map((b) => b.map((e) => e.id)), [[1], [], [], [], [], [], [], [], [2]]);
});

test("watch groups form at four entries; smaller and invalid policies stay ungrouped in order", () => {
  const bucket: BucketEntry[] = [
    { id: 1, at: at(4), watchId: 7, groupLabel: "Downloads" },
    { id: 2, at: at(1), watchId: 7 },
    { id: 3, at: at(3), watchId: 7 },
    { id: 4, at: at(2), watchId: 7 },
    { id: 5, at: at(5), watchId: 8, groupLabel: "Small" },
    { id: 6, at: at(0), watchId: 0 },
    { id: 7, at: at(6) },
  ];
  const layout = buildColumnLayout(bucket);
  assert.equal(POLICY_GROUP_THRESHOLD, 4);
  assert.deepEqual(layout.ungrouped.map((e) => e.id), [5, 6, 7]);
  assert.deepEqual(layout.groups, [{ watchId: 7, label: "Downloads", items: [bucket[1], bucket[3], bucket[2], bucket[0]], ids: [2, 4, 3, 1], earliestAt: at(1) }]);
  assert.deepEqual(buildColumnLayout(bucket.slice(0, 3)).groups, []);
  assert.deepEqual(buildColumnLayout(bucket, 5).groups, []);
  assert.deepEqual(layout.allItems, bucket);
  assert.deepEqual(layout.allIds, [1, 2, 3, 4, 5, 6, 7]);
});

test("recursive policies group with one to three entries and keep non-recursive threshold unchanged", () => {
  for (let size = 1; size <= 3; size++) {
    const bucket: BucketEntry[] = Array.from({ length: size }, (_, i) => ({ id: i + 1, at: at(i), watchId: 7, recursive: true }));
    bucket.push({ id: 10, at: at(0.5), watchId: 8 });
    const layout = buildColumnLayout(bucket);
    assert.deepEqual(layout.ungrouped.map((e) => e.id), [10]);
    assert.deepEqual(layout.groups.map((g) => [g.watchId, g.recursive, g.ids]), [[7, true, bucket.slice(0, size).map((e) => e.id)]]);
  }
  assert.deepEqual(buildColumnLayout([{ id: 1, at: at(1), watchId: 7, recursive: false }]).groups, []);
  assert.deepEqual(buildColumnLayout([{ id: 1, at: at(1), watchId: 0, recursive: true }]).groups, []);
});

test("1000 recursive entries across nine days collapse to nine policy capsules with bounded initial DOM", () => {
  const entries: BucketEntry[] = Array.from({ length: 1000 }, (_, i) => ({ id: i + 1, at: new Date(Date.UTC(2026, 11, 11 + (i % 9), 0)).toISOString(), watchId: 7, recursive: true }));
  const buckets = bucketEntriesByDay(entries, 8, dayIndex);
  assert.equal(buckets.length, 9);
  let groupCards = 0;
  let itemIds = 0;
  for (const bucket of buckets) {
    const layout = buildColumnLayout(bucket);
    assert.equal(layout.groups.length, 1);
    assert.equal(layout.groups[0].recursive, true);
    assert.deepEqual(layout.ungrouped, []);
    assert.equal(sliceVisible(layout.groups[0].items, POLICY_GROUP_INITIAL_VISIBLE).visible.length, 20);
    groupCards++;
    itemIds += layout.groups[0].items.length;
  }
  assert.equal(groupCards, 9);
  assert.equal(itemIds, 1000);
});

test("multiple policies sort by earliest time and share no ids with ungrouped entries", () => {
  const bucket: BucketEntry[] = Array.from({ length: 12 }, (_, i) => ({
    id: i + 1,
    at: at(20 - i),
    watchId: i < 4 ? 20 : i < 8 ? 10 : i < 10 ? 20 : undefined,
    groupLabel: i < 4 ? "Late" : i < 8 ? "Early" : undefined,
  }));
  const layout = buildColumnLayout(bucket);
  assert.deepEqual(layout.groups.map((g) => [g.watchId, g.label, g.earliestAt]), [[20, "Late", at(11)], [10, "Early", at(13)]]);
  assert.deepEqual(layout.ungrouped.map((e) => e.id), [11, 12]);
  assert.equal(layout.groups.reduce((n, g) => n + g.items.length, 0) + layout.ungrouped.length, layout.allItems.length);
  assert.deepEqual([...layout.groups.flatMap((g) => g.ids), ...layout.ungrouped.map((e) => e.id)].sort((a, b) => a - b), layout.allIds);
});

test("1000 mixed entries conserve every id and keep first-screen limits bounded", () => {
  let seed = 0x12345678;
  const random = () => { seed = (Math.imul(seed, 1664525) + 1013904223) >>> 0; return seed; };
  const entries: BucketEntry[] = Array.from({ length: 1000 }, (_, i) => ({
    id: i + 1,
    at: at(random() % 240),
    watchId: i % 5 === 0 ? undefined : i % 7 === 0 ? 0 : 1 + (i % 4),
    groupLabel: `Policy ${1 + (i % 4)}`,
  }));
  const buckets = bucketEntriesByDay(entries, 8, dayIndex);
  assert.equal(buckets.flat().length, 1000);
  const ids = new Set<number>();
  let groupCards = 0;
  for (const bucket of buckets) {
    const layout = buildColumnLayout(bucket);
    const groupedIds = layout.groups.flatMap((g) => g.ids);
    const partition = [...groupedIds, ...layout.ungrouped.map((e) => e.id)];
    assert.equal(partition.length, layout.allItems.length);
    assert.equal(new Set(partition).size, partition.length);
    assert.deepEqual([...partition].sort((a, b) => a - b), [...layout.allIds].sort((a, b) => a - b));
    for (const group of layout.groups) {
      assert.ok(group.items.length >= POLICY_GROUP_THRESHOLD);
      assert.equal(group.earliestAt, group.items.map((e) => e.at).sort()[0]);
      assert.equal(sliceVisible(group.items, POLICY_GROUP_INITIAL_VISIBLE).visible.length, Math.min(20, group.items.length));
      groupCards++;
    }
    for (const id of partition) { assert.equal(ids.has(id), false); ids.add(id); }
    assert.ok(sliceVisible(layout.ungrouped, COLUMN_INITIAL_VISIBLE).visible.length <= 30);
  }
  assert.equal(ids.size, 1000);
  assert.ok(groupCards <= 9 * 4);
  assert.equal(POLICY_GROUP_STEP, 50);
  assert.equal(COLUMN_VISIBLE_STEP, 50);
  assert.deepEqual(sliceVisible([1, 2, 3], 0), { visible: [], hiddenCount: 3 });
  assert.deepEqual(sliceVisible([1, 2], 5), { visible: [1, 2], hiddenCount: 0 });
});
