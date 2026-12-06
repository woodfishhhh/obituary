import { useRef, useState, type ReactNode } from "react";

export interface DockItemData {
  icon: ReactNode;
  label: string;
  active?: boolean;
  onClick?: () => void;
}

interface DockProps {
  items: DockItemData[];
  theme?: "light" | "dark";
  baseItemSize?: number;
  magnification?: number;
  distance?: number;
  gap?: number;
  panelHeight?: number;
  roundness?: number;
  bounce?: boolean;
  tiles?: boolean;
  showLabels?: boolean;
  showIndicators?: boolean;
  accentColor?: string;
  className?: string;
}

export default function Dock({
  items,
  theme = "light",
  baseItemSize = 48,
  magnification = 76,
  distance = 200,
  gap = 8,
  panelHeight = 64,
  roundness = 0.5,
  bounce = true,
  tiles = true,
  showLabels = true,
  showIndicators = false,
  accentColor = "#0048e8",
  className = "",
}: DockProps) {
  const rowRef = useRef<HTMLDivElement>(null);
  const itemRefs = useRef<(HTMLButtonElement | null)[]>([]);
  const [mouseX, setMouseX] = useState<number | null>(null);
  const [hovered, setHovered] = useState<number | null>(null);
  const [bouncing, setBouncing] = useState<number | null>(null);

  const dark = theme === "dark";
  const radius = Math.round(baseItemSize * 0.5 * Math.max(0.1, Math.min(1, roundness)));

  const sizeFor = (idx: number) => {
    if (mouseX === null) return baseItemSize;
    const el = itemRefs.current[idx];
    if (!el) return baseItemSize;
    const rect = el.getBoundingClientRect();
    const dist = Math.abs(mouseX - (rect.left + rect.width / 2));
    if (dist >= distance) return baseItemSize;
    const factor = 0.5 * (1 + Math.cos((Math.PI * dist) / distance));
    return baseItemSize + (magnification - baseItemSize) * factor;
  };

  return (
    <div
      ref={rowRef}
      onMouseMove={(e) => setMouseX(e.clientX)}
      onMouseLeave={() => { setMouseX(null); setHovered(null); }}
      style={{ height: panelHeight, gap }}
      className={`mx-auto flex w-fit items-end rounded-2xl border px-3 pb-2 transition-colors ${
        dark ? "border-white/10 bg-zinc-900/80" : "border-black/10 bg-white/80"
      } backdrop-blur-md ${className}`}
    >
      {items.map((item, idx) => {
        const sz = sizeFor(idx);
        return (
          <div key={item.label} className="relative flex flex-col items-center">
            {showLabels && hovered === idx && (
              <span
                className={`pointer-events-none absolute -top-8 z-20 rounded-md px-2 py-0.5 text-xs whitespace-nowrap shadow ${
                  dark ? "bg-zinc-800 text-zinc-100" : "bg-zinc-900 text-white"
                }`}
              >
                {item.label}
              </span>
            )}
            <button
              ref={(el) => { itemRefs.current[idx] = el; }}
              type="button"
              aria-label={item.label}
              onMouseEnter={() => setHovered(idx)}
              onMouseLeave={() => setHovered((h) => (h === idx ? null : h))}
              onClick={() => {
                if (bounce) {
                  setBouncing(idx);
                  window.setTimeout(() => setBouncing((b) => (b === idx ? null : b)), 280);
                }
                item.onClick?.();
              }}
              style={{
                width: sz,
                height: sz,
                borderRadius: radius,
                transform: bouncing === idx ? "translateY(-8px)" : undefined,
              }}
              className={`flex items-center justify-center transition-[width,height,transform] duration-150 ease-out ${
                tiles ? (dark ? "bg-zinc-800/90 ring-1 ring-white/10" : "bg-white ring-1 ring-black/10") : ""
              }`}
            >
              {item.icon}
            </button>
            {showIndicators && item.active && (
              <span className="mt-1 size-1 rounded-full" style={{ backgroundColor: accentColor }} />
            )}
          </div>
        );
      })}
    </div>
  );
}
