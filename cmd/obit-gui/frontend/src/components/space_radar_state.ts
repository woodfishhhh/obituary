// Pure state machine and action guards for SpaceRadarModal.
// Kept DOM-free so node --test exercises every selection, error, close,
// and recycle/graveyard toast branch directly.
import type {
  AddReply,
  Api,
  BuryPathsReply,
  SpaceRadarCategory,
  SpaceRadarItem,
  SpaceRadarReport,
} from "../types.ts";

export type FilterCategory = "all" | SpaceRadarCategory;
export type RadarDeleteMode = "graveyard" | "recycle";

export interface SpaceRadarState {
  open: boolean;
  includeTemp: boolean;
  category: FilterCategory;
  report: SpaceRadarReport | null;
  scanning: boolean;
  scanError: string | null;
  selected: Set<string>;
  busyAction: "expire" | "bury" | null;
  deleteMode: RadarDeleteMode;
  scanSeq: number;
}

export function initialRadarState(): SpaceRadarState {
  return {
    open: false,
    includeTemp: false,
    category: "all",
    report: null,
    scanning: false,
    scanError: null,
    selected: new Set(),
    busyAction: null,
    deleteMode: "graveyard",
    scanSeq: 0,
  };
}

export function resolveRadarDeleteMode(summaryMode?: string, settingsMode?: string): RadarDeleteMode {
  return (summaryMode || settingsMode) === "recycle" ? "recycle" : "graveyard";
}

export function visibleRadarItems(
  report: SpaceRadarReport | null,
  category: FilterCategory,
): SpaceRadarItem[] {
  const items = report?.items ?? [];
  if (category === "all") return items;
  return items.filter((it) => it.category === category);
}

// Selected items are strictly derived from the currently visible list so
// hidden or filtered-out paths can never be submitted silently.
export function selectedVisibleItems(
  report: SpaceRadarReport | null,
  category: FilterCategory,
  selected: ReadonlySet<string>,
): SpaceRadarItem[] {
  if (selected.size === 0) return [];
  return visibleRadarItems(report, category).filter((it) => selected.has(it.path));
}

export function canSubmitRadarAction(state: SpaceRadarState): boolean {
  if (state.scanning || state.busyAction !== null || Boolean(state.scanError)) {
    return false;
  }
  return selectedVisibleItems(state.report, state.category, state.selected).length > 0;
}

export function getSubmittableRadarPaths(state: SpaceRadarState): string[] {
  if (!canSubmitRadarAction(state)) return [];
  return selectedVisibleItems(state.report, state.category, state.selected).map((it) => it.path);
}

export function openRadarModal(state: SpaceRadarState): SpaceRadarState {
  if (state.open) return state;
  return {
    ...state,
    open: true,
    includeTemp: false,
    category: "all",
    report: null,
    scanError: null,
    selected: new Set(),
    busyAction: null,
  };
}

// Closing the modal resets includeTemp/selection/error and bumps scanSeq so
// any in-flight scan callback is discarded when it eventually resolves.
export function closeRadarModal(state: SpaceRadarState): SpaceRadarState {
  return {
    ...state,
    open: false,
    includeTemp: false,
    category: "all",
    report: null,
    scanning: false,
    scanError: null,
    selected: new Set(),
    busyAction: null,
    scanSeq: state.scanSeq + 1,
  };
}

// Switching category strictly prunes selection down to items visible in nextCategory.
export function selectRadarCategory(
  state: SpaceRadarState,
  nextCategory: FilterCategory,
): SpaceRadarState {
  const visiblePaths = new Set(visibleRadarItems(state.report, nextCategory).map((it) => it.path));
  const nextSelected = new Set<string>();
  for (const path of state.selected) {
    if (visiblePaths.has(path)) nextSelected.add(path);
  }
  return {
    ...state,
    category: nextCategory,
    selected: nextSelected,
  };
}

// Toggling includeTemp clears any prior selection while preserving the user's
// current category tab (e.g. enabling temp scan directly from the Temp tab).
export function setRadarIncludeTemp(
  state: SpaceRadarState,
  includeTemp: boolean,
): SpaceRadarState {
  return {
    ...state,
    includeTemp,
    selected: new Set(),
  };
}

export function toggleRadarItem(state: SpaceRadarState, path: string): SpaceRadarState {
  if (state.busyAction !== null) return state;
  const visible = new Set(visibleRadarItems(state.report, state.category).map((it) => it.path));
  if (!visible.has(path)) return state;
  const next = new Set(state.selected);
  if (next.has(path)) next.delete(path);
  else next.add(path);
  return { ...state, selected: next };
}

export function toggleAllVisibleRadarItems(state: SpaceRadarState): SpaceRadarState {
  if (state.busyAction !== null) return state;
  const visible = visibleRadarItems(state.report, state.category);
  if (visible.length === 0) return state;
  const allSelected = visible.every((it) => state.selected.has(it.path));
  const next = new Set<string>();
  if (!allSelected) {
    for (const it of visible) next.add(it.path);
  }
  return { ...state, selected: next };
}

export function beginRadarScan(
  state: SpaceRadarState,
  explicitSeq?: number,
): { state: SpaceRadarState; seq: number } {
  const seq = explicitSeq ?? state.scanSeq + 1;
  return {
    seq,
    state: {
      ...state,
      scanSeq: seq,
      scanning: true,
      scanError: null,
      selected: new Set(),
    },
  };
}

export function finishRadarScanSuccess(
  state: SpaceRadarState,
  seq: number,
  report: SpaceRadarReport,
): SpaceRadarState {
  if (seq !== state.scanSeq || !state.open) return state;
  return {
    ...state,
    report,
    scanning: false,
    scanError: null,
    selected: new Set(),
  };
}

export function finishRadarScanError(
  state: SpaceRadarState,
  seq: number,
  errorMessage: string,
): SpaceRadarState {
  if (seq !== state.scanSeq || !state.open) return state;
  return {
    ...state,
    report: null,
    scanning: false,
    scanError: errorMessage,
    selected: new Set(),
  };
}

export function pruneProcessedRadarItems(
  state: SpaceRadarState,
  donePaths: ReadonlySet<string>,
): SpaceRadarState {
  if (donePaths.size === 0) return state;
  const nextSelected = new Set<string>();
  for (const p of state.selected) {
    if (!donePaths.has(p)) nextSelected.add(p);
  }
  if (!state.report) {
    return { ...state, selected: nextSelected };
  }
  const remaining = state.report.items.filter((it) => !donePaths.has(it.path));
  const categories: SpaceRadarReport["categories"] = {
    installers: { count: 0, bytes: 0 },
    archives: { count: 0, bytes: 0 },
    large: { count: 0, bytes: 0 },
    screenshots: { count: 0, bytes: 0 },
    app: { count: 0, bytes: 0 },
    temp: { count: 0, bytes: 0 },
  };
  let totalBytes = 0;
  for (const it of remaining) {
    totalBytes += it.size;
    const bucket = categories[it.category];
    if (bucket) {
      bucket.count += 1;
      bucket.bytes += it.size;
    }
  }
  return {
    ...state,
    selected: nextSelected,
    report: {
      ...state.report,
      items: remaining,
      totalCount: remaining.length,
      totalBytes,
      categories,
    },
  };
}

export async function dispatchRadarLifespan(
  state: SpaceRadarState,
  api: Pick<Api, "Add">,
  note: string,
): Promise<AddReply | null> {
  if (!api.Add) return null;
  const paths = getSubmittableRadarPaths(state);
  if (paths.length === 0) return null;
  return api.Add(paths, "7d", note);
}

export async function dispatchRadarBury(
  state: SpaceRadarState,
  api: Pick<Api, "BuryPaths">,
  note: string,
): Promise<BuryPathsReply | null> {
  if (!api.BuryPaths) return null;
  const paths = getSubmittableRadarPaths(state);
  if (paths.length === 0) return null;
  return api.BuryPaths(paths, note);
}

export type RadarBuryToastPlan =
  | { kind: "graveyard"; buriedIds: number[]; recycledCount: 0; skipped: number; showUndo: boolean }
  | { kind: "recycle"; buriedIds: []; recycledCount: number; skipped: number; showUndo: false }
  | { kind: "mixed"; buriedIds: number[]; recycledCount: number; skipped: number; showUndo: boolean }
  | { kind: "error"; buriedIds: []; recycledCount: 0; skipped: number; showUndo: false; error?: string };

export function classifyRadarBuryToast(reply: BuryPathsReply): RadarBuryToastPlan {
  const buriedIds = reply.buriedIds && reply.buriedIds.length > 0
    ? [...reply.buriedIds]
    : (reply.results ?? [])
        .filter((r) => r.action === "buried" && r.burial?.id != null)
        .map((r) => r.burial!.id);

  const recycledFromRows = (reply.results ?? []).filter((r) => r.action === "recycled").length;
  const recycledCount = Math.max(reply.recycledCount || 0, recycledFromRows);
  const buriedCount = Math.max(reply.buriedCount || 0, buriedIds.length);
  const skipped = (reply.protectedCount || 0) + (reply.failedCount || 0);

  if (buriedCount > 0 && recycledCount > 0) {
    return {
      kind: "mixed",
      buriedIds,
      recycledCount,
      skipped,
      showUndo: buriedIds.length > 0,
    };
  }
  if (buriedCount > 0) {
    return {
      kind: "graveyard",
      buriedIds,
      recycledCount: 0,
      skipped,
      showUndo: buriedIds.length > 0,
    };
  }
  if (recycledCount > 0) {
    return {
      kind: "recycle",
      buriedIds: [],
      recycledCount,
      skipped,
      showUndo: false,
    };
  }
  return {
    kind: "error",
    buriedIds: [],
    recycledCount: 0,
    skipped,
    showUndo: false,
    error: reply.error,
  };
}

export type NavigationAction =
  | { kind: "none" }
  | { kind: "page"; page: string }
  | { kind: "radar" };

export function resolveNavigationTarget(raw: unknown, nav: readonly string[]): NavigationAction {
  if (typeof raw !== "string") return { kind: "none" };
  const target = raw.trim().toLowerCase();
  if (!target) return { kind: "none" };
  if (target === "radar") return { kind: "radar" };
  if (nav.includes(target)) return { kind: "page", page: target };
  if ((target === "upcoming" || target === "graveyard") && nav.includes("horizon")) {
    return { kind: "page", page: "horizon" };
  }
  return { kind: "none" };
}

export interface AppModalUiState {
  page: string | null;
  radarOpen: boolean;
}

// Applies an initial or second-instance navigation target to window page and
// radar modal state. Explicit tab navigation closes SpaceRadarModal so the
// target tab is never hidden behind the modal overlay.
export function applyNavigationToUiState(
  state: AppModalUiState,
  raw: unknown,
  nav: readonly string[],
  canOpenRadar: boolean,
): AppModalUiState {
  const action = resolveNavigationTarget(raw, nav);
  if (action.kind === "page") {
    return { page: action.page, radarOpen: false };
  }
  if (action.kind === "radar") {
    if (!canOpenRadar) return state;
    return { ...state, radarOpen: true };
  }
  return state;
}

// Guarantees OnboardingWizard and SpaceRadarModal never mount overlapping
// role="dialog" layers at the same time. While SpaceRadarModal is open,
// onboarding stays suspended and resumes once the radar dialog closes.
export function resolveModalVisibility(
  onboardingWanted: boolean,
  radarOpen: boolean,
): { showOnboarding: boolean; showRadar: boolean } {
  if (radarOpen) {
    return { showOnboarding: false, showRadar: true };
  }
  return { showOnboarding: onboardingWanted, showRadar: false };
}
