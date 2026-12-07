import { describe, expect, it } from "vitest";
import fc from "fast-check";
import {
  RADAR_BUBBLES,
  advanceLabStep,
  estimateSpaceSavings,
  sumRadarSelection,
  type EstimatorInput,
  type LabStep,
  type RadarCategoryId,
} from "./lab-state";

describe("lib/lab-state property-based invariants", () => {
  it("Property: estimateSpaceSavings is always finite, non-negative, and monotonic in every input", () => {
    const gbArb = fc.double({ min: -10, max: 600, noNaN: false });
    const deltaArb = fc.double({ min: 0, max: 100, noNaN: true });
    fc.assert(
      fc.property(gbArb, gbArb, gbArb, gbArb, deltaArb, (d, c, cap, dev, delta) => {
        const baseInput: EstimatorInput = {
          downloadsGbPerMonth: d,
          chatAppsGbPerMonth: c,
          capturesGbPerMonth: cap,
          devCacheGbPerMonth: dev,
        };
        const base = estimateSpaceSavings(baseInput);
        expect(Number.isFinite(base.monthlyGb)).toBe(true);
        expect(Number.isFinite(base.yearlyGb)).toBe(true);
        expect(base.monthlyGb).toBeGreaterThanOrEqual(0);
        expect(base.yearlyGb).toBeGreaterThanOrEqual(0);
        for (const row of base.breakdown) {
          expect(row.gb).toBeGreaterThanOrEqual(0);
          expect(row.pct).toBeGreaterThanOrEqual(0);
          expect(row.pct).toBeLessThanOrEqual(100);
        }

        // Coordinate-wise monotonicity for finite non-negative increments: x1 <= x2 => f(x1) <= f(x2).
        if (Number.isFinite(d) && Number.isFinite(c) && Number.isFinite(cap) && Number.isFinite(dev)) {
          const keys: (keyof EstimatorInput)[] = [
            "downloadsGbPerMonth",
            "chatAppsGbPerMonth",
            "capturesGbPerMonth",
            "devCacheGbPerMonth",
          ];
          for (const key of keys) {
            const raised = estimateSpaceSavings({ ...baseInput, [key]: baseInput[key] + delta });
            expect(raised.monthlyGb).toBeGreaterThanOrEqual(base.monthlyGb);
            expect(raised.yearlyGb).toBeGreaterThanOrEqual(base.yearlyGb);
          }
        }
      }),
      { numRuns: 200 },
    );
  });

  it("Property: sumRadarSelection is bounded by total radar GB/files, monotonic under set union, and equals 0 when empty", () => {
    const totalGb = Math.round(RADAR_BUBBLES.reduce((n, b) => n + b.gb, 0) * 10) / 10;
    const totalFiles = RADAR_BUBBLES.reduce((n, b) => n + b.files, 0);
    const idArb = fc.constantFrom<RadarCategoryId>("apps", "installers", "archives", "media", "temp");
    fc.assert(
      fc.property(fc.array(idArb, { maxLength: 8 }), fc.array(idArb, { maxLength: 8 }), (idsA, idsB) => {
        const setA = new Set<RadarCategoryId>(idsA);
        const setUnion = new Set<RadarCategoryId>([...idsA, ...idsB]);
        const sumA = sumRadarSelection(setA);
        const sumUnion = sumRadarSelection(setUnion);
        expect(sumA.gb).toBeGreaterThanOrEqual(0);
        expect(sumA.gb).toBeLessThanOrEqual(totalGb);
        expect(sumA.files).toBeGreaterThanOrEqual(0);
        expect(sumA.files).toBeLessThanOrEqual(totalFiles);
        expect(sumUnion.gb).toBeGreaterThanOrEqual(sumA.gb);
        expect(sumUnion.files).toBeGreaterThanOrEqual(sumA.files);
        if (setA.size === 0) {
          expect(sumA.gb).toBe(0);
          expect(sumA.files).toBe(0);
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
