import assert from "node:assert/strict";
import test from "node:test";
import {
  createGravesPaginationController,
  type GravesFetchRequest,
  type GravesPaginationState,
} from "./graves_pagination.ts";
import type { GraveRow, GraveyardPage } from "./types.ts";

interface Deferred<T> {
  promise: Promise<T>;
  resolve: (value: T) => void;
  reject: (reason?: unknown) => void;
}

function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

function makeRow(id: number, path = `D:\\tmp\\item-${id}`, status = "buried"): GraveRow {
  return {
    id,
    status,
    burial: status === "buried"
      ? { id, path, isDir: false, size: 100 * id, buriedAt: "2026-12-10T00:00:00Z", purgeAt: "2026-12-17T00:00:00Z" }
      : undefined,
  };
}

function makePage(rows: GraveRow[], opts: Partial<GraveyardPage> = {}): GraveyardPage {
  return {
    rows,
    total: opts.total ?? rows.length,
    pendingCount: opts.pendingCount ?? 0,
    hasMore: opts.hasMore ?? false,
    nextAfter: opts.nextAfter ?? "",
    restored: opts.restored ?? [],
    ...opts,
  };
}

function setupHarness() {
  const requests: GravesFetchRequest[] = [];
  const pending: Deferred<GraveyardPage>[] = [];
  const states: GravesPaginationState[] = [];
  const ctrl = createGravesPaginationController({
    fetchPage: (req) => {
      requests.push(req);
      const d = deferred<GraveyardPage>();
      pending.push(d);
      return d.promise;
    },
    formatError: (e) => (e instanceof Error ? e.message : String(e)),
    onChange: (s) => states.push(s),
  });
  return { ctrl, requests, pending, states };
}

test("loadMore while reset is in flight is ignored so stale cursor is never sent and reset completes", async () => {
  const { ctrl, requests, pending } = setupHarness();

  const first = ctrl.reset({ filter: "alpha", sort: "recent" });
  pending[0].resolve(makePage([makeRow(1), makeRow(2)], { total: 4, hasMore: true, nextAfter: "cursor-alpha-1" }));
  await first;
  assert.equal(ctrl.getState().loading, false);
  assert.equal(ctrl.getState().data?.nextAfter, "cursor-alpha-1");

  // Switch filter: old data with hasMore=true stays visible while reset is loading.
  const second = ctrl.reset({ filter: "beta", sort: "purge" });
  assert.equal(ctrl.getState().loading, true);
  assert.equal(ctrl.getState().loadingMore, false);

  // Calling loadMore during reset must be a complete no-op: no request, no reset cancellation.
  await ctrl.loadMore();
  assert.equal(requests.length, 2);
  assert.deepEqual(requests[1], { filter: "beta", limit: 200, after: "", sort: "purge" });

  pending[1].resolve(makePage([makeRow(10, "D:\\beta\\10")], { total: 1, hasMore: false, nextAfter: "" }));
  await second;

  assert.equal(ctrl.getState().loading, false);
  assert.equal(ctrl.getState().loadingMore, false);
  assert.equal(ctrl.getState().error, undefined);
  assert.deepEqual(ctrl.getState().data?.rows.map((r) => r.id), [10]);
});

test("filter or sort change while loadMore is in flight discards late resolve and reject without corrupting state", async () => {
  for (const settleLate of ["resolve", "reject"] as const) {
    const { ctrl, requests, pending } = setupHarness();

    const p1 = ctrl.reset({ filter: "old", sort: "recent" });
    pending[0].resolve(makePage([makeRow(1)], { total: 3, hasMore: true, nextAfter: "c1" }));
    await p1;

    const loadMorePromise = ctrl.loadMore();
    assert.equal(ctrl.getState().loadingMore, true);
    assert.deepEqual(requests[1], { filter: "old", limit: 200, after: "c1", sort: "recent" });

    // Switch query before loadMore settles.
    const nextReset = ctrl.reset({ filter: "new", sort: "purge" });
    assert.equal(ctrl.getState().loading, true);
    assert.equal(ctrl.getState().loadingMore, false);

    // Resolve the new reset first, then settle the stale loadMore.
    pending[2].resolve(makePage([makeRow(99, "D:\\new\\99")], { total: 1, hasMore: false, nextAfter: "" }));
    await nextReset;

    if (settleLate === "resolve") {
      pending[1].resolve(makePage([makeRow(2, "D:\\old\\2")], { total: 3, hasMore: true, nextAfter: "c2" }));
    } else {
      pending[1].reject(new Error("stale cursor rejected"));
    }
    await loadMorePromise;

    const finalState = ctrl.getState();
    assert.equal(finalState.loading, false);
    assert.equal(finalState.loadingMore, false);
    assert.equal(finalState.error, undefined);
    assert.deepEqual(finalState.data?.rows.map((r) => r.id), [99]);
  }
});

test("double-clicking loadMore only issues a single API request", async () => {
  const { ctrl, requests, pending } = setupHarness();

  const p1 = ctrl.reset({ filter: "", sort: "recent" });
  pending[0].resolve(makePage([makeRow(1)], { total: 2, hasMore: true, nextAfter: "c1" }));
  await p1;

  const firstClick = ctrl.loadMore();
  const secondClick = ctrl.loadMore();
  assert.equal(requests.length, 2);
  assert.equal(ctrl.getState().loadingMore, true);

  pending[1].resolve(makePage([makeRow(2)], { total: 2, hasMore: false, nextAfter: "" }));
  await Promise.all([firstClick, secondClick]);

  assert.equal(requests.length, 2);
  assert.equal(ctrl.getState().loadingMore, false);
  assert.deepEqual(ctrl.getState().data?.rows.map((r) => r.id), [1, 2]);
});

test("loadMore error clears loadingMore and keeps existing rows and valid cursor for retry", async () => {
  const { ctrl, requests, pending } = setupHarness();

  const p1 = ctrl.reset({ filter: "logs", sort: "recent" });
  pending[0].resolve(makePage([makeRow(1), makeRow(2)], { total: 4, hasMore: true, nextAfter: "c1" }));
  await p1;

  const failedLoad = ctrl.loadMore();
  pending[1].reject(new Error("temporary timeout"));
  await failedLoad;

  assert.equal(ctrl.getState().loading, false);
  assert.equal(ctrl.getState().loadingMore, false);
  assert.equal(ctrl.getState().error, "temporary timeout");
  assert.deepEqual(ctrl.getState().data?.rows.map((r) => r.id), [1, 2]);
  assert.equal(ctrl.getState().data?.nextAfter, "c1");

  // Retry succeeds using the preserved cursor and clears the error.
  const retryLoad = ctrl.loadMore();
  assert.deepEqual(requests[2], { filter: "logs", limit: 200, after: "c1", sort: "recent" });
  pending[2].resolve(makePage([makeRow(3), makeRow(4)], { total: 4, hasMore: false, nextAfter: "" }));
  await retryLoad;

  assert.equal(ctrl.getState().loading, false);
  assert.equal(ctrl.getState().loadingMore, false);
  assert.equal(ctrl.getState().error, undefined);
  assert.deepEqual(ctrl.getState().data?.rows.map((r) => r.id), [1, 2, 3, 4]);
});

test("loadMore deduplicates overlapping rows across pages and within the next page", async () => {
  const { ctrl, pending } = setupHarness();

  const pendingRowA: GraveRow = { id: 0, status: "pending", pending: { manifest: "m1", status: "pending" } };
  const pendingRowB: GraveRow = { id: 0, status: "pending", pending: { manifest: "m2", status: "pending" } };

  const p1 = ctrl.reset({ filter: "", sort: "recent" });
  pending[0].resolve(makePage([makeRow(1), makeRow(2), pendingRowA], { total: 4, hasMore: true, nextAfter: "c1" }));
  await p1;

  const p2 = ctrl.loadMore();
  pending[1].resolve(makePage([makeRow(2), makeRow(3), makeRow(3), pendingRowA, pendingRowB], { total: 4, hasMore: false, nextAfter: "" }));
  await p2;

  assert.deepEqual(
    ctrl.getState().data?.rows.map((r) => `${r.status}:${r.id}:${r.pending?.manifest ?? ""}`),
    ["buried:1:", "buried:2:", "pending:0:m1", "buried:3:", "pending:0:m2"],
  );
});

test("cancel on unmount suppresses state updates from in-flight reset or loadMore", async () => {
  const { ctrl, pending, states } = setupHarness();

  const p1 = ctrl.reset({ filter: "", sort: "recent" });
  const countBeforeCancel = states.length;
  ctrl.cancel();
  pending[0].resolve(makePage([makeRow(1)], { total: 1 }));
  await p1;

  assert.equal(states.length, countBeforeCancel);
});
