import { useEffect, useRef, type CSSProperties, type ReactNode } from "react";

interface ElectricBorderProps {
  children?: ReactNode;
  active?: boolean;
  intro?: boolean;
  interactive?: boolean;
  theme?: "light" | "dark";
  color?: string;
  glowColor?: string;
  thickness?: number;
  intensity?: number;
  glow?: number;
  chaos?: number;
  arcs?: number;
  borderRadius?: number;
  className?: string;
  style?: CSSProperties;
}

export default function ElectricBorder({
  children,
  active = true,
  color = "#0048e8",
  glowColor = "#0078f8",
  thickness = 2,
  intensity = 1,
  glow = 1,
  chaos = 0.5,
  arcs = 2,
  borderRadius = 16,
  className = "",
  style,
}: ElectricBorderProps) {
  const hostRef = useRef<HTMLDivElement>(null);
  const canvasRef = useRef<HTMLCanvasElement>(null);

  useEffect(() => {
    const host = hostRef.current;
    const canvas = canvasRef.current;
    if (!host || !canvas || !active) return;
    const ctx = canvas.getContext("2d");
    if (!ctx) return;

    const pad = 12;
    let raf = 0;
    const draw = (now: number) => {
      const rect = host.getBoundingClientRect();
      const w = Math.max(1, Math.round(rect.width + pad * 2));
      const h = Math.max(1, Math.round(rect.height + pad * 2));
      const dpr = Math.min(window.devicePixelRatio || 1, 2);
      if (canvas.width !== w * dpr || canvas.height !== h * dpr) {
        canvas.width = w * dpr;
        canvas.height = h * dpr;
        canvas.style.width = `${w}px`;
        canvas.style.height = `${h}px`;
      }
      ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
      ctx.clearRect(0, 0, w, h);

      const t = now * 0.004;
      const rw = rect.width;
      const rh = rect.height;
      const r = Math.min(borderRadius, rw / 2, rh / 2);
      const perim = 2 * (rw + rh - 4 * r) + 2 * Math.PI * r;
      const steps = Math.max(48, Math.round(perim / 6));

      const pointAt = (u: number) => {
        let d = ((u % 1) + 1) % 1 * perim;
        const tw = rw - 2 * r;
        const th = rh - 2 * r;
        const arc = (Math.PI * r) / 2;
        if (d < tw) return [pad + r + d, pad];
        d -= tw;
        if (d < arc) { const a = -Math.PI / 2 + d / r; return [pad + rw - r + Math.cos(a) * r, pad + r + Math.sin(a) * r]; }
        d -= arc;
        if (d < th) return [pad + rw, pad + r + d];
        d -= th;
        if (d < arc) { const a = d / r; return [pad + rw - r + Math.cos(a) * r, pad + rh - r + Math.sin(a) * r]; }
        d -= arc;
        if (d < tw) return [pad + rw - r - d, pad + rh];
        d -= tw;
        if (d < arc) { const a = Math.PI / 2 + d / r; return [pad + r + Math.cos(a) * r, pad + rh - r + Math.sin(a) * r]; }
        d -= arc;
        if (d < th) return [pad, pad + rh - r - d];
        d -= th;
        const a = Math.PI + d / r;
        return [pad + r + Math.cos(a) * r, pad + r + Math.sin(a) * r];
      };

      const count = Math.max(1, Math.min(3, arcs));
      for (let k = 0; k < count; k++) {
        ctx.beginPath();
        for (let i = 0; i <= steps; i++) {
          const u = i / steps;
          const [px, py] = pointAt(u);
          const jitter = Math.sin(u * 42 + t * (2.2 + k) + k * 2.1) * Math.cos(u * 19 - t * 3.1) * chaos * 3.6 * intensity;
          const nx = px + jitter;
          const ny = py + Math.cos(u * 37 + t * 2.7 + k) * chaos * 3.6 * intensity;
          if (i === 0) ctx.moveTo(nx, ny);
          else ctx.lineTo(nx, ny);
        }
        ctx.closePath();
        ctx.strokeStyle = k === 0 ? color : glowColor;
        ctx.lineWidth = k === 0 ? thickness : Math.max(1, thickness * 0.65);
        ctx.shadowColor = glowColor;
        ctx.shadowBlur = 10 * glow;
        ctx.globalAlpha = k === 0 ? 0.95 : 0.6;
        ctx.stroke();
      }
      raf = requestAnimationFrame(draw);
    };
    raf = requestAnimationFrame(draw);
    return () => cancelAnimationFrame(raf);
  }, [active, color, glowColor, thickness, intensity, glow, chaos, arcs, borderRadius]);

  return (
    <div ref={hostRef} className={`relative inline-block ${className}`} style={{ borderRadius, ...style }}>
      {active && (
        <canvas
          ref={canvasRef}
          aria-hidden="true"
          className="pointer-events-none absolute -inset-3 z-10"
        />
      )}
      {children}
    </div>
  );
}
