import { describe, expect, it } from "vitest";
import fc from "fast-check";
import { createMockApi } from "@gui/mock";
import { createDemoApi, parseLifespanHours } from "./api";

function zeroDelayBase(decisionCount = 0) {
  const real = createMockApi("normal");
  return {
    ...real,
    Summary: async () => ({
      trackedCount: 0,
      graveCount: 0,
      graveBytes: 0,
      pendingGraveCount: 0,
      decisionCount,
      paused: false,
    }),
  };
}

describe("demo/api property-based invariants", () => {
  it("Counterexample 1: Summary().graveBytes always equals Graveyard().graveBytes even with typed burials (kind + size > 0)", async () => {
    await fc.assert(
      fc.asyncProperty(
        fc.array(
          fc.record({
            kind: fc.constantFrom<string | undefined>(undefined, "container", "docker-volume"),
            size: fc.integer({ min: 0, max: 50_000_000 }),
          }),
          { minLength: 1, maxLength: 6 },
        ),
        async (extras) => {
          const demo = createDemoApi("zh", { delayMs: 0, base: zeroDelayBase(2) });
          const graves = demo.graves();
          extras.forEach((e, idx) => {
            graves.push({
              id: 9000 + idx,
              path: e.kind ? `${e.kind}:extra-${idx}` : `C:\\tmp\\extra-${idx}.bin`,
              isDir: false,
              kind: e.kind,
              size: e.size,
              buriedAt: new Date().toISOString(),
              purgeAt: new Date(Date.now() + 7 * 86400e3).toISOString(),
            });
          });
          const summary = await demo.api.Summary();
          const page = await demo.api.Graveyard({ filter: "", limit: 100, after: "" });
          expect(summary.graveBytes).toBe(page.graveBytes);
        },
      ),
      { numRuns: 50 },
    );
  });

  it("Counterexample 2: Summary().decisionCount is never negative for any base decisionCount >= 0", async () => {
    await fc.assert(
      fc.asyncProperty(fc.integer({ min: 0, max: 20 }), async (baseDecisions) => {
        const demo = createDemoApi("zh", { delayMs: 0, base: zeroDelayBase(baseDecisions) });
        const summary = await demo.api.Summary();
        expect(summary.decisionCount).toBeGreaterThanOrEqual(0);
        expect(summary.decisionCount).toBe(Math.max(0, baseDecisions - 1));
      }),
      { numRuns: 25 },
    );
  });

  it("Counterexample 3: Bury -> Resurrect conserves objects by recording restored receipts in Graveyard().restored", async () => {
    const demo = createDemoApi("zh", { delayMs: 0, base: zeroDelayBase(1) });
    const first = demo.items()[0];
    expect(first).toBeDefined();
    const buryReply = await demo.api.Bury!([`#${first.id}`]);
    expect(buryReply.results[0].action).toBe("buried");

    const beforeResurrect = await demo.api.Graveyard({ filter: "", limit: 100, after: "" });
    expect(beforeResurrect.rows.some((r) => r.id === first.id)).toBe(true);

    const resReply = await demo.api.Resurrect([`#${first.id}`]);
    expect(resReply.results[0].action).toBe("resurrected");

    const afterResurrect = await demo.api.Graveyard({ filter: "", limit: 100, after: "" });
    expect(afterResurrect.rows.some((r) => r.id === first.id)).toBe(false);
    expect(afterResurrect.restored.some((r) => r.path === first.path && r.action === "resurrected")).toBe(true);
  });

  it("Counterexample 4: Extend and ExtendGraves reject zero, negative, overflowing, or invalid lifespans without throwing or adding 24h", async () => {
    await fc.assert(
      fc.asyncProperty(
        fc.constantFrom("0d", "0h", "0m", "0s", "-3d", "bogus", "", "1x", "1d foo", "  ", "999999999999d", "99999999999w"),
        async (badLifespan) => {
          expect(parseLifespanHours(badLifespan)).toBeNull();
          const demo = createDemoApi("en", { delayMs: 0, base: zeroDelayBase(1) });
          const it0 = demo.items()[0];
          const origExpires = it0.expiresAt;
          const extItem = await demo.api.Extend([`#${it0.id}`], badLifespan);
          expect(extItem.results[0].error).toBeTruthy();
          expect(it0.expiresAt).toBe(origExpires);

          const g0 = demo.graves()[0];
          const origPurge = g0.purgeAt;
          const extGrave = await demo.api.ExtendGraves!([`#${g0.id}`], badLifespan);
          expect(extGrave.results[0].error).toBeTruthy();
          expect(g0.purgeAt).toBe(origPurge);
        },
      ),
      { numRuns: 25 },
    );
  });

  it("Property: Cancel and Purge report errors on missing or duplicate refs so response counts conserve objects", async () => {
    const demo = createDemoApi("zh", { delayMs: 0, base: zeroDelayBase(1) });
    const itemId = demo.items()[0].id;
    const cancelReply = await demo.api.Cancel([`#${itemId}`, `#${itemId}`, "#999999"]);
    expect(cancelReply.results[0].action).toBe("canceled");
    expect(cancelReply.results[1].error).toBeTruthy();
    expect(cancelReply.results[2].error).toBeTruthy();

    const graveId = demo.graves()[0].id;
    const purgeReply = await demo.api.Purge([`#${graveId}`, `#${graveId}`, "#999999"]);
    expect(purgeReply.results[0].action).toBe("purged");
    expect(purgeReply.results[1].error).toBeTruthy();
    expect(purgeReply.results[2].error).toBeTruthy();
  });

  it("Property: positive lifespans parse strictly and advance item & grave timestamps monotonically", async () => {
    await fc.assert(
      fc.asyncProperty(
        fc.integer({ min: 1, max: 30 }),
        fc.integer({ min: 1, max: 30 }),
        fc.constantFrom("s", "m", "h", "d", "w"),
        async (a, b, unit) => {
          const small = Math.min(a, b);
          const large = Math.max(a, b);
          const hSmall = parseLifespanHours(`${small}${unit}`);
          const hLarge = parseLifespanHours(`${large}${unit}`);
          expect(hSmall).not.toBeNull();
          expect(hLarge).not.toBeNull();
          expect(hSmall!).toBeGreaterThan(0);
          expect(hLarge!).toBeGreaterThanOrEqual(hSmall!);

          const futureIso = new Date(Date.now() + 86400e3).toISOString();
          const d1 = createDemoApi("en", { delayMs: 0, base: zeroDelayBase(1) });
          const d2 = createDemoApi("en", { delayMs: 0, base: zeroDelayBase(1) });
          const it1 = d1.items()[0];
          const it2 = d2.items()[0];
          it1.expiresAt = futureIso;
          it2.expiresAt = futureIso;
          const r1 = await d1.api.Extend([`#${it1.id}`], `${small}${unit}`);
          const r2 = await d2.api.Extend([`#${it2.id}`], `${large}${unit}`);
          expect(r1.results[0].error).toBeUndefined();
          expect(r2.results[0].error).toBeUndefined();
          expect(+new Date(it1.expiresAt)).toBeGreaterThan(+new Date(futureIso));
          expect(+new Date(it2.expiresAt)).toBeGreaterThanOrEqual(+new Date(it1.expiresAt));

          const g1 = d1.graves()[0];
          const g2 = d2.graves()[0];
          g1.purgeAt = futureIso;
          g2.purgeAt = futureIso;
          const gr1 = await d1.api.ExtendGraves!([`#${g1.id}`], `${small}${unit}`);
          const gr2 = await d2.api.ExtendGraves!([`#${g2.id}`], `${large}${unit}`);
          expect(gr1.results[0].error).toBeUndefined();
          expect(gr2.results[0].error).toBeUndefined();
          expect(+new Date(g1.purgeAt)).toBeGreaterThan(+new Date(futureIso));
          expect(+new Date(g2.purgeAt)).toBeGreaterThanOrEqual(+new Date(g1.purgeAt));
        },
      ),
      { numRuns: 60 },
    );
  });

  it("Property: random sequences of Extend, Cancel, Bury, ExtendGraves, Resurrect, Purge preserve counts, non-negativity, and byte conservation", async () => {
    await fc.assert(
      fc.asyncProperty(
        fc.array(fc.constantFrom("extend", "cancel", "bury", "extendGrave", "resurrect", "purge"), { minLength: 5, maxLength: 20 }),
        async (ops) => {
          const demo = createDemoApi("zh", { delayMs: 0, base: zeroDelayBase(0) });
          const initialTotal = demo.items().length + demo.graves().length;
          let canceled = 0;
          let purged = 0;
          for (const op of ops) {
            if (op === "extend" && demo.items().length > 0) {
              const it = demo.items()[0];
              const prev = +new Date(it.expiresAt);
              const res = await demo.api.Extend([`#${it.id}`], "2d");
              expect(res.results[0].error).toBeUndefined();
              expect(+new Date(it.expiresAt)).toBeGreaterThan(prev);
            } else if (op === "cancel" && demo.items().length > 0) {
              const it = demo.items()[0];
              const res = await demo.api.Cancel([`#${it.id}`]);
              if (!res.results[0].error) canceled++;
            } else if (op === "bury" && demo.items().length > 0) {
              const it = demo.items()[0];
              await demo.api.Bury!([`#${it.id}`]);
            } else if (op === "extendGrave" && demo.graves().length > 0) {
              const g = demo.graves()[0];
              const prev = +new Date(g.purgeAt);
              const res = await demo.api.ExtendGraves!([`#${g.id}`], "3d");
              expect(res.results[0].error).toBeUndefined();
              expect(+new Date(g.purgeAt)).toBeGreaterThan(prev);
            } else if (op === "resurrect" && demo.graves().length > 0) {
              const g = demo.graves()[0];
              await demo.api.Resurrect([`#${g.id}`]);
            } else if (op === "purge" && demo.graves().length > 0) {
              const g = demo.graves()[0];
              const res = await demo.api.Purge([`#${g.id}`]);
              if (!res.results[0].error) purged++;
            }
            const summary = await demo.api.Summary();
            const page = await demo.api.Graveyard({ filter: "", limit: 200, after: "" });
            expect(summary.decisionCount).toBeGreaterThanOrEqual(0);
            expect(summary.trackedCount).toBe(demo.items().length);
            expect(summary.graveCount).toBe(demo.graves().length);
            expect(summary.graveBytes).toBe(page.graveBytes);
            expect(demo.items().length + demo.graves().length + page.restored.length + canceled + purged).toBe(initialTotal);
          }
        },
      ),
      { numRuns: 50 },
    );
  });
});
