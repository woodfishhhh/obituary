import { Children, createContext, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { useInView } from "motion/react";
import { cn } from "@/lib/utils";

interface SeqCtx {
  active: number;
  done: (index: number) => void;
  started: boolean;
}

const SequenceContext = createContext<SeqCtx | null>(null);
const ItemIndexContext = createContext<number>(0);

export function Terminal({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  const ref = useRef<HTMLDivElement>(null);
  const inView = useInView(ref, { amount: 0.3, once: true });
  const [active, setActive] = useState(0);
  const ctx = useMemo<SeqCtx>(
    () => ({
      active,
      started: inView,
      done: (idx) => setActive((cur) => (cur === idx ? idx + 1 : cur)),
    }),
    [active, inView],
  );

  return (
    <SequenceContext.Provider value={ctx}>
      <div
        ref={ref}
        className={cn("z-0 flex h-full w-full flex-col rounded-xl border border-line bg-paper", className)}
      >
        <div className="flex items-center gap-2 border-b border-line px-4 py-2.5">
          <span className="size-2.5 rounded-full bg-red-400/80" />
          <span className="size-2.5 rounded-full bg-amber-400/80" />
          <span className="size-2.5 rounded-full bg-emerald-400/80" />
        </div>
        <pre className="p-4">
          <code className="grid gap-y-1.5 overflow-auto">
            {Children.map(children, (child, i) => (
              <ItemIndexContext.Provider value={i}>{child}</ItemIndexContext.Provider>
            ))}
          </code>
        </pre>
      </div>
    </SequenceContext.Provider>
  );
}

export function TypingAnimation({
  children,
  className,
  duration = 35,
}: {
  children: string;
  className?: string;
  duration?: number;
}) {
  const seq = useContext(SequenceContext);
  const idx = useContext(ItemIndexContext);
  const [shown, setShown] = useState("");
  const canStart = !seq || (seq.started && seq.active >= idx);

  useEffect(() => {
    if (!canStart) return;
    let i = 0;
    const id = window.setInterval(() => {
      i += 1;
      setShown(children.slice(0, i));
      if (i >= children.length) {
        window.clearInterval(id);
        seq?.done(idx);
      }
    }, Math.max(10, duration));
    return () => window.clearInterval(id);
  }, [canStart, children, duration, idx]);

  if (!canStart) return null;
  return <span className={cn("block", className)}>{shown}</span>;
}

export function AnimatedSpan({
  children,
  className,
}: {
  children: ReactNode;
  className?: string;
}) {
  const seq = useContext(SequenceContext);
  const idx = useContext(ItemIndexContext);
  const visible = !seq || (seq.started && seq.active >= idx);

  useEffect(() => {
    if (!seq || !seq.started || seq.active !== idx) return;
    const id = window.setTimeout(() => seq.done(idx), 120);
    return () => window.clearTimeout(id);
  }, [seq, idx]);

  if (!visible) return null;
  return <span className={cn("block transition-opacity duration-200", className)}>{children}</span>;
}
