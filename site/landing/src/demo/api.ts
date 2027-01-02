// The backend the window demo talks to. The desktop front end ships an in-memory stand-in
// (@gui/mock) for Settings, rules, logs and proposals; the tracked files, the graveyard and
// the lifetime totals come from ./data, so the calendar is full of believable files.
import { createMockApi } from "@gui/mock";
import type { Api, Burial, GraveResult, Item, Settings } from "@gui/types";
import type { Lang } from "@/locales";
import { demoGraves, demoItems, lifetime, type DemoItem } from "./data";

const HOUR = 3600e3;
const MAX_LIFESPAN_HOURS = 100 * 365 * 24;
const UNIT_HOURS: Record<string, number> = { s: 1 / 3600, m: 1 / 60, h: 1, d: 24, w: 168 };

// Strict positive lifespan parser matching Go's lifespan.ParseDuration subset:
// rejects empty, zero ("0d"), negative ("-3d"), overflowing durations (> 100y),
// or trailing garbage instead of silently falling back to +24h or throwing RangeError.
export function parseLifespanHours(lifespan: string): number | null {
  const trimmed = lifespan.trim().toLowerCase();
  if (!/^(?:\d+[smhdw])+$/.test(trimmed)) return null;
  let total = 0;
  for (const [, count, unit] of trimmed.matchAll(/(\d+)([smhdw])/g)) {
    total += Number(count) * UNIT_HOURS[unit];
  }
  return total > 0 && Number.isFinite(total) && total <= MAX_LIFESPAN_HOURS ? total : null;
}

export function localGraveBytes(burials: readonly Burial[]): number {
  return burials.filter((b) => !b.kind).reduce((n, b) => n + b.size, 0);
}

const idOf = (ref: string) => Number(ref.replace("#", ""));

export interface DemoApiOptions {
  delayMs?: number;
  base?: Api;
}

export function createDemoApi(
  lang: Lang,
  opts: DemoApiOptions = {},
): { api: Api; items: () => DemoItem[]; graves: () => Burial[]; restored: () => GraveResult[] } {
  const base = opts.base ?? createMockApi("normal");
  const delayMs = opts.delayMs ?? 60;
  const wait = <T,>(v: T) => (delayMs <= 0 ? Promise.resolve(v) : new Promise<T>((r) => setTimeout(() => r(v), delayMs)));
  const items: DemoItem[] = demoItems(lang);
  const burials: Burial[] = demoGraves();
  const restored: GraveResult[] = [];

  const api: Api = {
    ...base,
    // The base data counts one failed burial among the decisions; the demo has none.
    Summary: async () => {
      const baseSummary = await base.Summary();
      return {
        ...baseSummary,
        decisionCount: Math.max(0, baseSummary.decisionCount - 1),
        trackedCount: items.length,
        graveCount: burials.length,
        graveBytes: localGraveBytes(burials),
        autoMode: undefined,
      };
    },
    // A page that sells the app has no "new version" banner in its window.
    Update: async () => ({ ...(await base.Update!()), newer: false, latest: "2.10.0" }),
    Settings: async (): Promise<Settings> => ({ ...(await base.Settings()), lifetime }),
    Upcoming: (within) => {
      const limit = within === "24h" ? 24 * HOUR : within === "7d" ? 168 * HOUR : Infinity;
      return wait({ items: items.filter((it) => +new Date(it.expiresAt) - Date.now() < limit).sort((a, b) => +new Date(a.expiresAt) - +new Date(b.expiresAt)) as Item[] });
    },
    Extend: (refs, lifespan) => {
      const hours = parseLifespanHours(lifespan);
      if (hours === null) {
        return wait({ results: refs.map((ref) => ({ ref, error: `invalid lifespan: ${lifespan}` })) });
      }
      const add = hours * HOUR;
      return wait({
        results: refs.map((ref) => {
          const it = items.find((x) => x.id === idOf(ref));
          if (!it) return { ref, error: "not tracked" };
          it.expiresAt = new Date(Math.max(+new Date(it.expiresAt), Date.now()) + add).toISOString();
          return { ref, action: "extended" };
        }),
      });
    },
    Cancel: (refs) => wait({
      results: refs.map((ref) => {
        const i = items.findIndex((x) => x.id === idOf(ref));
        if (i < 0) return { ref, error: "not tracked" };
        items.splice(i, 1);
        return { ref, action: "canceled" };
      }),
    }),
    Bury: (refs) => {
      const buriedIds: number[] = [];
      const results = refs.map((ref) => {
        const i = items.findIndex((x) => x.id === idOf(ref));
        if (i < 0) return { ref, error: "not tracked" };
        const [it] = items.splice(i, 1);
        const nowIso = new Date().toISOString();
        const burial: Burial = {
          id: it.id,
          path: it.path,
          isDir: it.isDir,
          kind: it.kind,
          container: it.container,
          size: it.kind === "container" ? 0 : it.isDir ? 18_874_368 : 2_621_440,
          buriedAt: nowIso,
          purgeAt: new Date(Date.now() + 7 * 24 * HOUR).toISOString(),
          note: it.note,
        };
        burials.unshift(burial);
        buriedIds.push(burial.id);
        return { ref, action: "buried", burial: { ...burial }, path: burial.path };
      });
      return wait({ results, buriedIds });
    },
    Graveyard: ({ filter }) => {
      const rows = burials.filter((b) => !filter || b.path.toLowerCase().includes(filter.toLowerCase()))
        .sort((a, b) => +new Date(b.buriedAt) - +new Date(a.buriedAt)).map((b) => ({ id: b.id, status: "buried", burial: b }));
      return wait({
        rows,
        total: rows.length,
        pendingCount: 0,
        graveBytes: localGraveBytes(burials),
        graveMaxBytes: 0,
        hasMore: false,
        nextAfter: "",
        restored: restored.map((r) => ({ ...r })),
      });
    },
    ExtendGraves: (refs, lifespan) => {
      const hours = parseLifespanHours(lifespan);
      if (hours === null) {
        return wait({ results: refs.map((ref) => ({ ref, error: `invalid lifespan: ${lifespan}` })) });
      }
      const add = hours * HOUR;
      return wait({
        results: refs.map((ref) => {
          const b = burials.find((x) => x.id === idOf(ref));
          if (!b) return { ref, error: "not found" };
          b.purgeAt = new Date(Math.max(+new Date(b.purgeAt), Date.now()) + add).toISOString();
          return { ref, action: "extended", burial: { ...b }, path: b.path };
        }),
      });
    },
    Resurrect: (refs) => wait({
      results: refs.map((ref) => {
        const i = burials.findIndex((b) => b.id === idOf(ref));
        if (i < 0) return { ref, error: "not found" };
        const [b] = burials.splice(i, 1);
        const receipt: GraveResult = { ref, action: "resurrected", burial: { ...b }, path: b.path };
        restored.unshift(receipt);
        return receipt;
      }),
    }),
    Purge: (refs) => wait({
      results: refs.map((ref) => {
        const i = burials.findIndex((b) => b.id === idOf(ref));
        if (i < 0) return { ref, error: "not found" };
        burials.splice(i, 1);
        return { ref, action: "purged" };
      }),
    }),
  };
  return { api, items: () => items, graves: () => burials, restored: () => restored };
}
