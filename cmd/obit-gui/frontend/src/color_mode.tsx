// Color-mode provider (light / dark / system), localStorage persistence,
// FOUC-free root attribute sync, and circular View Transitions API reveal.
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { flushSync } from "react-dom";
import {
  COLOR_MODE_KEY,
  computeTransitionRadius,
  nextToggledColorMode,
  parseColorMode,
  resolveColorMode,
  resolveInitialRootMode,
  type ColorMode,
  type ResolvedColorMode,
} from "./color_mode_state";

export type { ColorMode, ResolvedColorMode } from "./color_mode_state";

export type TransitionOrigin = { x: number; y: number } | HTMLElement | null | undefined;

export interface ColorModeValue {
  mode: ColorMode;
  resolved: ResolvedColorMode;
  setMode: (next: ColorMode, origin?: TransitionOrigin) => void;
  toggle: (origin?: TransitionOrigin) => void;
}

export const ColorModeContext = createContext<ColorModeValue | null>(null);
export const useColorMode = () => useContext(ColorModeContext);

const DARK_MEDIA = "(prefers-color-scheme: dark)";
const REDUCED_MOTION_MEDIA = "(prefers-reduced-motion: reduce)";

export function savedColorMode(): ColorMode {
  try {
    return parseColorMode(localStorage.getItem(COLOR_MODE_KEY));
  } catch {
    return "system";
  }
}

export function saveColorMode(mode: ColorMode) {
  try {
    localStorage.setItem(COLOR_MODE_KEY, mode);
  } catch {
    // Private / restricted storage: preference lasts for this session.
  }
}

export function systemPrefersDark(): boolean {
  return typeof window !== "undefined" && Boolean(window.matchMedia?.(DARK_MEDIA).matches);
}

export function applyRootColorMode(resolved: ResolvedColorMode) {
  if (typeof document === "undefined") return;
  const root = document.documentElement;
  root.dataset.colorMode = resolved;
  root.style.colorScheme = resolved;
}

// Run synchronously before createRoot so the initial blank document matches the
// saved look & color mode on frame 0 with zero bright flash.
export function initRootColorMode(lookId: string) {
  const mode = savedColorMode();
  applyRootColorMode(resolveInitialRootMode(lookId, mode, systemPrefersDark()));
}

function resolveOriginPoint(origin?: TransitionOrigin): { x: number; y: number } {
  const vw = typeof window !== "undefined" ? window.innerWidth : 0;
  const vh = typeof window !== "undefined" ? window.innerHeight : 0;
  if (origin && "getBoundingClientRect" in origin) {
    const r = origin.getBoundingClientRect();
    if (r.width > 0 || r.height > 0) {
      return { x: r.left + r.width / 2, y: r.top + r.height / 2 };
    }
  } else if (origin && Number.isFinite(origin.x) && Number.isFinite(origin.y) && (origin.x !== 0 || origin.y !== 0)) {
    return { x: origin.x, y: origin.y };
  }
  return { x: vw / 2, y: vh / 2 };
}

type ViewTransitionDoc = Document & {
  startViewTransition?: (cb: () => void) => { ready: Promise<void> };
};

function runWithViewTransition(update: () => void, origin?: TransitionOrigin) {
  if (typeof document === "undefined" || typeof window === "undefined") {
    update();
    return;
  }
  const doc = document as ViewTransitionDoc;
  const reduce = Boolean(window.matchMedia?.(REDUCED_MOTION_MEDIA).matches);
  if (reduce || typeof doc.startViewTransition !== "function") {
    update();
    return;
  }
  const { x, y } = resolveOriginPoint(origin);
  const radius = computeTransitionRadius(x, y, window.innerWidth, window.innerHeight);
  try {
    const transition = doc.startViewTransition(() => {
      flushSync(update);
    });
    transition.ready
      .then(() => {
        document.documentElement.animate(
          { clipPath: [`circle(0px at ${x}px ${y}px)`, `circle(${radius}px at ${x}px ${y}px)`] },
          {
            duration: 420,
            easing: "cubic-bezier(0.22, 1, 0.36, 1)",
            pseudoElement: "::view-transition-new(root)",
          },
        );
      })
      .catch(() => {
        // Transition skipped or aborted; DOM already updated cleanly.
      });
  } catch {
    update();
  }
}

export function ColorModeProvider({
  initialMode,
  persist = true,
  syncRoot = true,
  children,
}: {
  initialMode?: ColorMode;
  persist?: boolean;
  syncRoot?: boolean;
  children: ReactNode;
}) {
  const [mode, setModeState] = useState<ColorMode>(() => initialMode ?? (persist ? savedColorMode() : "system"));
  const [systemDark, setSystemDark] = useState<boolean>(systemPrefersDark);

  useEffect(() => {
    if (typeof window === "undefined" || !window.matchMedia) return;
    const mq = window.matchMedia(DARK_MEDIA);
    const onChange = (e: MediaQueryListEvent) => setSystemDark(e.matches);
    setSystemDark(mq.matches);
    if (typeof mq.addEventListener === "function") {
      mq.addEventListener("change", onChange);
      return () => mq.removeEventListener("change", onChange);
    }
    if (typeof mq.addListener === "function") {
      mq.addListener(onChange);
      return () => mq.removeListener(onChange);
    }
  }, []);

  const resolved = resolveColorMode(mode, systemDark);

  const setMode = useCallback(
    (next: ColorMode, origin?: TransitionOrigin) => {
      const nextResolved = resolveColorMode(next, systemDark);
      const changed = nextResolved !== resolved;
      const commit = () => {
        setModeState(next);
        if (persist) saveColorMode(next);
        if (syncRoot) applyRootColorMode(nextResolved);
      };
      if (changed && syncRoot) {
        runWithViewTransition(commit, origin);
      } else {
        commit();
      }
    },
    [persist, resolved, syncRoot, systemDark],
  );

  const toggle = useCallback(
    (origin?: TransitionOrigin) => {
      setMode(nextToggledColorMode(resolved), origin);
    },
    [resolved, setMode],
  );

  const value = useMemo<ColorModeValue>(
    () => ({ mode, resolved, setMode, toggle }),
    [mode, resolved, setMode, toggle],
  );

  return <ColorModeContext.Provider value={value}>{children}</ColorModeContext.Provider>;
}
