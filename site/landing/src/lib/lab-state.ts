export type LabStep = 0 | 1 | 2 | 3;

export type ScenarioId = "desktop" | "agent";

export type RadarCategoryId = "apps" | "installers" | "archives" | "media" | "temp";

export interface RadarBubble {
  id: RadarCategoryId;
  gb: number;
  files: number;
  cx: number;
  cy: number;
  r: number;
}

export const RADAR_BUBBLES: readonly RadarBubble[] = [
  { id: "apps", gb: 14.6, files: 1840, cx: 118, cy: 108, r: 62 },
  { id: "media", gb: 9.8, files: 126, cx: 242, cy: 96, r: 52 },
  { id: "archives", gb: 6.4, files: 48, cx: 186, cy: 192, r: 44 },
  { id: "installers", gb: 4.2, files: 31, cx: 294, cy: 182, r: 38 },
  { id: "temp", gb: 2.9, files: 912, cx: 74, cy: 198, r: 33 },
] as const;

export interface EstimatorInput {
  downloadsGbPerMonth: number;
  chatAppsGbPerMonth: number;
  capturesGbPerMonth: number;
  devCacheGbPerMonth: number;
}

export interface EstimatorResult {
  monthlyGb: number;
  yearlyGb: number;
  breakdown: { key: "downloads" | "chat" | "captures" | "dev"; gb: number; pct: number }[];
}

function clampGb(v: number): number {
  if (!Number.isFinite(v) || v < 0) return 0;
  return Math.min(500, v);
}

// Conservative estimate of C-drive space reclaimed by giving temporary clutter
// automatic lifespans (75% of monthly transient churn is safely reclaimed).
export function estimateSpaceSavings(input: EstimatorInput): EstimatorResult {
  const downloads = clampGb(input.downloadsGbPerMonth) * 0.75;
  const chat = clampGb(input.chatAppsGbPerMonth) * 0.7;
  const captures = clampGb(input.capturesGbPerMonth) * 0.8;
  const dev = clampGb(input.devCacheGbPerMonth) * 0.85;
  const monthlyGb = Math.round((downloads + chat + captures + dev) * 10) / 10;
  const yearlyGb = Math.round(monthlyGb * 12);
  const total = downloads + chat + captures + dev;
  const pct = (v: number) => (total > 0 ? Math.round((v / total) * 100) : 0);
  return {
    monthlyGb,
    yearlyGb,
    breakdown: [
      { key: "downloads", gb: Math.round(downloads * 12), pct: pct(downloads) },
      { key: "chat", gb: Math.round(chat * 12), pct: pct(chat) },
      { key: "captures", gb: Math.round(captures * 12), pct: pct(captures) },
      { key: "dev", gb: Math.round(dev * 12), pct: pct(dev) },
    ],
  };
}

export function sumRadarSelection(selected: ReadonlySet<RadarCategoryId>): { gb: number; files: number } {
  let gb = 0;
  let files = 0;
  for (const b of RADAR_BUBBLES) {
    if (selected.has(b.id)) {
      gb += b.gb;
      files += b.files;
    }
  }
  return { gb: Math.round(gb * 10) / 10, files };
}

export function advanceLabStep(current: LabStep): LabStep {
  if (current >= 3) return 3;
  return (current + 1) as LabStep;
}
