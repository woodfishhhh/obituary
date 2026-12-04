import { useId } from "react";

// Inline SVG national flags with exact statutory aspect ratios (no emoji, no
// external image requests). Both Simplified Chinese (zh-CN) and Traditional
// Chinese (zh-TW) use the Chinese flag (3:2); Japanese uses Japan (3:2);
// English uses the United States (19:10).
export type FlagId = "cn" | "jp" | "us";

const HEIGHT = 14;

const starPoints = (x: number, y: number, r: number): string =>
  Array.from({ length: 10 }, (_, i) => {
    const a = ((i * 36 - 90) * Math.PI) / 180;
    const d = i % 2 ? r * 0.381966 : r;
    return `${(x + d * Math.cos(a)).toFixed(1)},${(y + d * Math.sin(a)).toFixed(1)}`;
  }).join(" ");

// The 50 stars of the United States flag on the standard 7410x3900 grid.
const US_STARS = Array.from({ length: 11 }, (_, k) =>
  Array.from({ length: k % 2 ? 4 : 5 }, (_, j) => [247 + 247 * k, (k % 2 ? 420 : 210) + 420 * j] as const),
).flat();

const RATIOS: Record<FlagId, { w: number; h: number }> = {
  cn: { w: 3, h: 2 },
  jp: { w: 3, h: 2 },
  us: { w: 19, h: 10 },
};

export function flagForLanguage(code: string): FlagId | null {
  switch (code) {
    case "zh-CN":
    case "zh-TW":
      return "cn";
    case "ja":
      return "jp";
    case "en":
      return "us";
    default:
      return null;
  }
}

export function LangFlag({ flag }: { flag: FlagId }) {
  const starId = useId();
  const { w, h } = RATIOS[flag];
  const width = Math.round(((HEIGHT * w) / h) * 100) / 100;

  return (
    <span className="lang-flag-slot" aria-hidden="true">
      {flag === "cn" ? (
        <svg className="lang-flag-svg" width={width} height={HEIGHT} viewBox="0 0 900 600" preserveAspectRatio="xMidYMid meet" focusable="false" data-flag="cn">
          <defs>
            <path id={starId} d="m0-30 17.634 54.27-46.166-33.54h57.064l-46.166 33.54Z" fill="#FF0" />
          </defs>
          <path fill="#EE1C25" d="M0 0h900v600H0" />
          <use href={`#${starId}`} transform="matrix(3 0 0 3 150 150)" />
          <use href={`#${starId}`} transform="rotate(23.036 2.784 766.082)" />
          <use href={`#${starId}`} transform="rotate(45.87 38.201 485.396)" />
          <use href={`#${starId}`} transform="rotate(69.945 29.892 362.328)" />
          <use href={`#${starId}`} transform="rotate(20.66 -590.66 957.955)" />
        </svg>
      ) : flag === "jp" ? (
        <svg className="lang-flag-svg" width={width} height={HEIGHT} viewBox="0 0 900 600" preserveAspectRatio="xMidYMid meet" focusable="false" data-flag="jp">
          <rect width="900" height="600" fill="#fff" />
          <circle cx="450" cy="300" r="180" fill="#bc002d" />
        </svg>
      ) : (
        <svg className="lang-flag-svg" width={width} height={HEIGHT} viewBox="0 0 7410 3900" preserveAspectRatio="xMidYMid meet" focusable="false" data-flag="us">
          <path d="M0,0h7410v3900H0" fill="#b31942" />
          <path d="M0,450H7410m0,600H0m0,600H7410m0,600H0m0,600H7410m0,600H0" stroke="#FFF" strokeWidth="300" />
          <path d="M0,0h2964v2100H0" fill="#0a3161" />
          {US_STARS.map(([x, y], i) => (
            <polygon key={i} points={starPoints(x, y, 120)} fill="#fff" />
          ))}
        </svg>
      )}
    </span>
  );
}
