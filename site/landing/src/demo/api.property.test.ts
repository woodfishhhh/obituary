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

  it("Counterexample 4: Extend and ExtendGraves reject zero, negative, or invalid lifespans instead of silently adding 24h", async () => {
    await fc.assert(
      fc.asyncProperty(
        fc.constantFrom("0d", "0h", "0m", "0s", "-3d", "bogus", "", "1x", "1d foo", "  "),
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
      { numRuns: 20 },
    );
  });

  it("Property: positive lifespans parse strictly and advance timestamps monotonically", () => {
    fc.assert(
      fc.property(
        fc.integer({ min: 1, max: 30 }),
        fc.constantFrom("s", "m", "h", "d", "w"),
        (n, unit) => {
          const parsed = parseLifespanHours(`${n}${unit}`);
          expect(parsed).not.toBeNull();
          expect(parsed!).toBeGreaterThan(0);
        },
      ),
      { numRuns: 100 },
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
              await demo.api.Cancel([`#${it.id}`]);
              canceled++;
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
              await demo.api.Purge([`#${g.id}`]);
              purged++;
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
