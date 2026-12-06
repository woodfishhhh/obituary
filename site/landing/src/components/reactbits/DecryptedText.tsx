import { useEffect, useState } from "react";

interface DecryptedTextProps {
  text: string;
  speed?: number;
  sequential?: boolean;
  characters?: string;
  className?: string;
  parentClassName?: string;
  encryptedClassName?: string;
  animateOn?: "view" | "hover" | "both";
}

export default function DecryptedText({
  text,
  speed = 40,
  sequential = true,
  characters = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz!@#$%^&*",
  className = "",
  parentClassName = "",
  encryptedClassName = "",
}: DecryptedTextProps) {
  const chars = Array.from(text);
  const [revealed, setRevealed] = useState(chars.length);
  const [tick, setTick] = useState(0);

  useEffect(() => {
    const reduced =
      typeof window !== "undefined" &&
      typeof window.matchMedia === "function" &&
      window.matchMedia("(prefers-reduced-motion: reduce)").matches;
    if (reduced) {
      setRevealed(chars.length);
      return;
    }
    setRevealed(0);
    let step = 0;
    const total = sequential ? chars.length : 10;
    const id = window.setInterval(() => {
      step += 1;
      setTick(step);
      setRevealed(sequential ? step : step >= total ? chars.length : 0);
      if (step >= total) window.clearInterval(id);
    }, Math.max(12, speed));
    return () => window.clearInterval(id);
  }, [text, chars.length, speed, sequential]);

  const pool = characters || "abcdefghijklmnopqrstuvwxyz";
  return (
    <span className={`inline-block whitespace-pre-wrap ${parentClassName}`}>
      <span className="sr-only">{text}</span>
      <span aria-hidden="true">
        {chars.map((ch, i) => {
          const done = i < revealed || ch === " ";
          const glyph = done ? ch : pool[(i * 7 + tick * 13) % pool.length];
          return (
            <span key={i} className={done ? className : encryptedClassName}>
              {glyph}
            </span>
          );
        })}
      </span>
    </span>
  );
}
