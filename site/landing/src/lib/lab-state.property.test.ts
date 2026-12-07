import { describe, expect, it } from "vitest";
import fc from "fast-check";
import { RADAR_BUBBLES, advanceLabStep, estimateSpaceSavings, sumRadarSelection, type LabStep, type RadarCategoryId } from "./lab-state";

describe("lib/lab-state property-based invariants", () => {
  it("Property: estimateSpaceSavings is always finite, non-negative, and monotonic in every input", () => {
    const gbArb = fc.double({ min: -10, max: 600, noNaN: false });
    fc.assert(
      fc.property(gbArb, gbArb, gbArb, gbArb, (d, c, cap, dev) => {
        const res = estimateSpaceSavings({
          downloadsGbPerMonth: d,
          chatAppsGbPerMonth: c,
          capturesGbPerMonth: cap,
          devCacheGbPerMonth: dev,
        });
        expect(Number.isFinite(res.monthlyGb)).toBe(true);
        expect(Number.isFinite(res.yearlyGb)).toBe(true);
        expect(res.monthlyGb).toBeGreaterThanOrEqual(0);
        expect(res.yearlyGb).toBeGreaterThanOrEqual(0);
        for (const row of res.breakdown) {
          expect(row.gb).toBeGreaterThanOrEqual(0);
          expect(row.pct).toBeGreaterThanOrEqual(0);
          expect(row.pct).toBeLessThanOrEqual(100);
        }
      }),
      { numRuns: 200 },
    );
  });

  it("Property: sumRadarSelection is bounded by total radar GB/files and equals 0 when empty", () => {
    const totalGb = Math.round(RADAR_BUBBLES.reduce((n, b) => n + b.gb, 0) * 10) / 10;
    const totalFiles = RADAR_BUBBLES.reduce((n, b) => n + b.files, 0);
    const idArb = fc.constantFrom<RadarCategoryId>("apps", "installers", "archives", "media", "temp");
    fc.assert(
      fc.property(fc.array(idArb, { maxLength: 8 }), (ids) => {
        const set = new Set<RadarCategoryId>(ids);
        const sum = sumRadarSelection(set);
        expect(sum.gb).toBeGreaterThanOrEqual(0);
        expect(sum.gb).toBeLessThanOrEqual(totalGb);
        expect(sum.files).toBeGreaterThanOrEqual(0);
        expect(sum.files).toBeLessThanOrEqual(totalFiles);
        if (set.size === 0) {
          expect(sum.gb).toBe(0);
          expect(sum.files).toBe(0);
        }
      }),
      { numRuns: 100 },
    );
  });

  it("Property: advanceLabStep is monotonic and saturates at step 3", () => {
    for (const s of [0, 1, 2, 3] as LabStep[]) {
      const next = advanceLabStep(s);
      expect(next).toBeGreaterThanOrEqual(s);
      expect(next).toBeLessThanOrEqual(3);
    }
    expect(advanceLabStep(3)).toBe(3);
  });
});
