import { useRef, useState, type CSSProperties, type HTMLAttributes, type ReactNode } from "react";

interface SpotlightCardProps extends HTMLAttributes<HTMLDivElement> {
  children: ReactNode;
  theme?: "light" | "dark";
  spotlightColor?: string;
  spotlightSize?: number;
  intensity?: number;
  borderGlow?: number;
  softness?: number;
  proximity?: number;
  shape?: "circle" | "beam";
  ambient?: boolean;
  flare?: boolean;
}

export default function SpotlightCard({
  children,
  spotlightColor = "#0048e8",
  spotlightSize = 220,
  intensity = 0.5,
  borderGlow = 0.6,
  softness = 0.7,
  shape = "circle",
  ambient = false,
  className = "",
  style,
  ...rest
}: SpotlightCardProps) {
  const ref = useRef<HTMLDivElement>(null);
  const [pos, setPos] = useState<{ x: number; y: number } | null>(null);

  const active = pos !== null || ambient;
  const x = pos?.x ?? 50;
  const y = pos?.y ?? 50;
  const stop = Math.round(Math.max(20, Math.min(100, softness * 100)));
  const bg =
    shape === "beam"
      ? `linear-gradient(90deg, transparent ${Math.max(0, x - 35)}%, ${spotlightColor} ${x}%, transparent ${Math.min(100, x + 35)}%)`
      : `radial-gradient(${spotlightSize}px circle at ${x}px ${y}px, ${spotlightColor}, transparent ${stop}%)`;

  return (
    <div
      ref={ref}
      onMouseMove={(e) => {
        const rect = ref.current?.getBoundingClientRect();
        if (rect) setPos({ x: e.clientX - rect.left, y: e.clientY - rect.top });
      }}
      onMouseLeave={() => setPos(null)}
      className={`relative overflow-hidden border bg-(--spotlight-card-surface,transparent) border-(--spotlight-card-border,currentColor) ${className}`}
      style={style}
      {...rest}
    >
      <div
        aria-hidden="true"
        className="pointer-events-none absolute inset-0 transition-opacity duration-200"
        style={{
          opacity: active ? Math.min(0.45, intensity * 0.45) : 0,
          background: bg,
          boxShadow: active && borderGlow > 0 ? `inset 0 0 0 1px ${spotlightColor}` : undefined,
        } as CSSProperties}
      />
      <div className="relative z-10">{children}</div>
    </div>
  );
}
