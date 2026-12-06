import { useEffect, useRef, useState, type CSSProperties } from "react";

interface CountUpProps {
  to: number;
  from?: number;
  delay?: number;
  duration?: number;
  className?: string;
  style?: CSSProperties;
  startWhen?: boolean;
  separator?: string;
  prefix?: string;
  suffix?: string;
  decimals?: number;
  trigger?: "view" | "load";
  onStart?: () => void;
  onEnd?: () => void;
}

export default function CountUp({
  to,
  from = 0,
  delay = 0,
  duration = 1,
  className = "",
  style,
  startWhen = true,
  separator = "",
  prefix = "",
  suffix = "",
  decimals = 0,
  onStart,
  onEnd,
}: CountUpProps) {
  const [val, setVal] = useState(from);
  const cbRef = useRef({ onStart, onEnd });
  cbRef.current = { onStart, onEnd };

  useEffect(() => {
    if (!startWhen) return;
    let raf = 0;
    const ms = Math.max(0.05, duration) * 1000;
    const timer = window.setTimeout(() => {
      cbRef.current.onStart?.();
      const t0 = performance.now();
      const step = (now: number) => {
        const p = Math.min(1, (now - t0) / ms);
        const eased = 1 - Math.pow(1 - p, 3);
        setVal(from + (to - from) * eased);
        if (p < 1) {
          raf = requestAnimationFrame(step);
        } else {
          setVal(to);
          cbRef.current.onEnd?.();
        }
      };
      raf = requestAnimationFrame(step);
    }, delay * 1000);
    return () => {
      clearTimeout(timer);
      cancelAnimationFrame(raf);
    };
  }, [from, to, duration, delay, startWhen]);

  const formatted = decimals > 0 ? val.toFixed(decimals) : String(Math.round(val));
  const text = separator ? formatted.replace(/\B(?=(\d{3})+(?!\d))/g, separator) : formatted;
  return <span className={className} style={style}>{prefix}{text}{suffix}</span>;
}
