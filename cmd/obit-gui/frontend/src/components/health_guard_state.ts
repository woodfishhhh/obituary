// Pure state machine, banner action planner, and single-dialog exclusivity
// guards for desktop health diagnostics and one-click self-heal.
// Kept DOM-free so node --test exercises every transition directly.
import type { HealthIssue, HealthRepairResult, HealthSummary } from "../types.ts";
import { resolveNavigationTarget } from "./space_radar_state.ts";

export interface HealthGuardState {
  summary: HealthSummary | null;
  checking: boolean;
  busyAction: string | null;
  lastError: string | null;
  fetchSeq: number;
}

export type BannerQuickAction =
  | { kind: "none" }
  | { kind: "repair"; actionId: string }
  | { kind: "open_radar" };

export interface AppDialogFlags {
  page: string | null;
  radarOpen: boolean;
  healthOpen: boolean;
}

export interface ModalVisibility {
  showOnboarding: boolean;
  showRadar: boolean;
  showHealth: boolean;
}

export function initialHealthGuardState(): HealthGuardState {
  return {
    summary: null,
    checking: false,
    busyAction: null,
    lastError: null,
    fetchSeq: 0,
  };
}

export function shouldShowHealthBanner(summary: HealthSummary | null): boolean {
  return Boolean(summary && !summary.healthy && summary.issues.length > 0);
}

export function rankHealthIssue(issue: HealthIssue): number {
  switch (issue.id) {
    case "daemon_stopped":
      return 0;
    case "app_bundle_location":
      return 1;
    case "vault_warning":
      return issue.severity === "error" ? 2 : 6;
    case "tray_stopped":
      return 3;
    case "missing_watch_dirs":
      return 4;
    case "autostart_disabled":
      return 5;
    default:
      return 7;
  }
}

export function sortHealthIssues(issues: readonly HealthIssue[]): HealthIssue[] {
  return [...issues].sort((a, b) => rankHealthIssue(a) - rankHealthIssue(b));
}

export function selectPrimaryHealthIssue(summary: HealthSummary | null): HealthIssue | null {
  if (!shouldShowHealthBanner(summary) || !summary) return null;
  return sortHealthIssues(summary.issues)[0] ?? null;
}

export function listAutoRepairableIssues(summary: HealthSummary | null): HealthIssue[] {
  if (!summary) return [];
  return sortHealthIssues(summary.issues).filter((issue) => issue.canAutoRepair && Boolean(issue.actionId));
}

export function selectBannerQuickAction(
  summary: HealthSummary | null,
  canOpenRadar: boolean,
): BannerQuickAction {
  const autoIssues = listAutoRepairableIssues(summary);
  if (autoIssues.length > 1) {
    return { kind: "repair", actionId: "repair_all" };
  }
  if (autoIssues.length === 1 && autoIssues[0].actionId) {
    return { kind: "repair", actionId: autoIssues[0].actionId };
  }
  const primary = selectPrimaryHealthIssue(summary);
  if (!primary) return { kind: "none" };
  if (primary.id === "vault_warning") {
    if ((primary.reasonCode === "quota_tight" || primary.reasonCode === "low_disk_space") && canOpenRadar) {
      return { kind: "open_radar" };
    }
    if (primary.actionId) {
      return { kind: "repair", actionId: primary.actionId };
    }
  }
  return { kind: "none" };
}

export function beginHealthFetch(
  state: HealthGuardState,
  explicitSeq?: number,
): { state: HealthGuardState; seq: number } {
  const seq = explicitSeq ?? state.fetchSeq + 1;
  return {
    seq,
    state: {
      ...state,
      checking: true,
      fetchSeq: seq,
    },
  };
}

export function finishHealthFetch(
  state: HealthGuardState,
  seq: number,
  summary: HealthSummary,
): HealthGuardState {
  if (seq !== state.fetchSeq) return state;
  return {
    ...state,
    summary,
    checking: false,
    lastError: summary.healthy ? null : state.lastError,
  };
}

export function finishHealthFetchError(
  state: HealthGuardState,
  seq: number,
): HealthGuardState {
  if (seq !== state.fetchSeq) return state;
  return {
    ...state,
    checking: false,
  };
}

// Starting a repair invalidates any older in-flight background fetch so stale
// pre-repair data can never overwrite the verified post-repair snapshot.
export function beginHealthRepair(
  state: HealthGuardState,
  actionId: string,
  explicitSeq?: number,
): HealthGuardState {
  const seq = explicitSeq ?? state.fetchSeq + 1;
  return {
    ...state,
    busyAction: actionId,
    lastError: null,
    fetchSeq: seq,
  };
}

export function finishHealthRepairResult(
  state: HealthGuardState,
  result: HealthRepairResult,
  fallbackError: string,
): HealthGuardState {
  const error = result.error || (!result.repaired ? fallbackError : null);
  return {
    ...state,
    summary: result.health,
    checking: false,
    busyAction: null,
    lastError: error,
  };
}

export function finishHealthRepairError(
  state: HealthGuardState,
  errorMessage: string,
): HealthGuardState {
  return {
    ...state,
    checking: false,
    busyAction: null,
    lastError: errorMessage,
  };
}

// Strictly enforces a single active role="dialog" across OnboardingWizard,
// SpaceRadarModal, and HealthGuardModal.
export function resolveAllModalVisibility(
  onboardingWanted: boolean,
  radarOpen: boolean,
  healthOpen: boolean,
): ModalVisibility {
  if (radarOpen) {
    return { showOnboarding: false, showRadar: true, showHealth: false };
  }
  if (healthOpen) {
    return { showOnboarding: false, showRadar: false, showHealth: true };
  }
  return { showOnboarding: onboardingWanted, showRadar: false, showHealth: false };
}

export function openRadarModalExclusive(state: AppDialogFlags): AppDialogFlags {
  return { ...state, radarOpen: true, healthOpen: false };
}

export function openHealthModalExclusive(state: AppDialogFlags): AppDialogFlags {
  return { ...state, radarOpen: false, healthOpen: true };
}

export function applyNavigationToDialogFlags(
  state: AppDialogFlags,
  raw: unknown,
  nav: readonly string[],
  canOpenRadar: boolean,
): AppDialogFlags {
  const action = resolveNavigationTarget(raw, nav);
  if (action.kind === "page") {
    return { page: action.page, radarOpen: false, healthOpen: false };
  }
  if (action.kind === "radar") {
    if (!canOpenRadar) return state;
    return { ...state, radarOpen: true, healthOpen: false };
  }
  return state;
}
