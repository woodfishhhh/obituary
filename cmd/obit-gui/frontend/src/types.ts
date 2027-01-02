// JSON shapes of internal/gui (Go), field names as the backend sends them.

export interface Summary {
  trackedCount: number;
  graveCount: number;
  graveBytes: number;
  graveQuotaBytes?: number;
  graveMaxBytes?: number;
  quotaPendingCount?: number;
  pendingGraveCount: number;
  recoveryCount?: number;
  decisionCount: number;
  paused: boolean;
  error?: string;
  // [proposals] mode; missing on an older backend.
  autoMode?: ProposalMode | string;
  // [graveyard] mode ("graveyard" | "recycle"); missing on an older backend.
  mode?: "graveyard" | "recycle" | string;
}

// A Docker container tracked by full ID (core.KindContainer); path is
// "docker:<name> (<short ID>)" and size is always 0.
export interface ContainerRef {
  id: string;
  created: string;
  name: string;
  shortId: string;
}

export interface Burial {
  id: number;
  path: string;
  isDir: boolean;
  kind?: string;
  container?: ContainerRef;
  size: number;
  buriedAt: string;
  purgeAt: string;
  note?: string;
}

export interface PendingGrave {
  manifest: string;
  status: string;
  error?: string;
  path?: string;
}

export interface GraveRow {
  id: number;
  status: string;
  burial?: Burial;
  pending?: PendingGrave;
}

export interface GraveyardPage {
  rows: GraveRow[];
  total: number;
  pendingCount: number;
  graveBytes?: number;
  graveMaxBytes?: number;
  hasMore: boolean;
  nextAfter: string;
  restored: GraveResult[];
  error?: string;
}

export interface Item {
  id: number;
  path: string;
  isDir: boolean;
  kind?: string;
  container?: ContainerRef;
  createdAt: string;
  expiresAt: string;
  note?: string;
  source?: string;
  project?: string;
  watchId?: number;
  lastError?: string;
  // When a failed burial is tried again; year 9999 once retries stopped.
  nextAttempt?: string;
}

export interface Candidate {
  path: string;
  kind?: string;
  container?: ContainerRef;
  lifespan: string;
  rule?: string;
  size: number;
}

export interface QuotaBurialReview {
  itemId?: number;
  itemRev?: number;
  itemBytes: number;
  maxBytes: number;
  reason?: string;
  isDir?: boolean;
}

export interface QuotaEvictionItem {
  id: number;
  path: string;
  size: number;
  buriedAt: string;
}

export interface QuotaEviction {
  maxBytes: number;
  beforeBytes: number;
  afterBytes: number;
  freedBytes: number;
  purgedCount: number;
  failedCount?: number;
  items?: QuotaEvictionItem[];
}

export interface WatchBurialEntry {
  itemId: number;
  itemRev: number;
  path: string;
  isDir: boolean;
  emptyDir?: boolean;
  files: number;
  size: number;
  kept?: string[];
  ignoredExtFiles?: number;
}

export interface WatchBurialReview {
  itemId?: number;
  itemRev?: number;
  emptyDir?: boolean;
  files?: number;
  kept?: string[];
  ignoredExtFiles?: number;
  policyPath?: string;
  entries?: WatchBurialEntry[];
}

export interface Proposal {
  id: number;
  kind: string;
  project: string;
  createdAt: string;
  candidates: Candidate[];
  quotaReview?: QuotaBurialReview;
  watchId?: number;
  watchBurial?: WatchBurialReview;
  // The version the user is looking at (internal/gui ReviewedProposal).
  // Approve and Reject send it back; a proposal that changed since is refused.
  fingerprint: string;
  // Why it cannot be decided now ("docker-unavailable"); missing when it can.
  blocked?: string;
}

// Something the proposal mode let in without asking (core.AutoHandled),
// listed while it is still tracked so it can be undone or kept longer.
export interface AutoHandled {
  item: Item;
  class: "created" | "regenerable" | "container" | "auto" | string;
  at: string;
}

// [proposals] mode in config.toml.
export type ProposalMode = "off" | "tiered" | "auto" | "ask";

// One proposal's outcome (core.ProposalResult). On approval, results holds
// one entry per candidate, ref being the candidate's path; any of them can
// fail while the proposal itself succeeds.
export interface ProposalResult {
  remaining?: string[];
  ref: string;
  proposal?: Proposal;
  results?: Result[];
  quotaEviction?: QuotaEviction;
  error?: string;
  errorCode?: string;
}

export interface ProposalFailure {
  ref: string;
  error: string;
  errorCode?: string;
}

export interface ApproveAllProposalsReply {
  results: ProposalResult[];
  approvedCount: number;
  buriedCount: number;
  failedCount: number;
  failures: ProposalFailure[];
  errorCode?: string;
  error?: string;
}

export interface RuleFile {
  path: string;
  status: "untrusted" | "trusted" | "changed" | "missing-trusted" | "env-override" | string;
  sha256?: string;
  warning?: string;
  content: string;
  parseError?: string;
}

export interface WatchFilters {
  ignoreDirs?: string[];
  ignoreExts?: string[];
  onlyExts?: string[];
  minSizeBytes?: number;
  maxSizeBytes?: number;
}

export interface ResolveWatchIgnoreDirReply {
  pattern?: string;
  error?: string;
}

export interface WatchPolicy {
  id: number;
  path: string;
  lifespan: string;
  age: string;
  createdAt: string;
  // Active once approved at its current revision; missing on older backends.
  consent?: string;
  rev?: number;
  approvedRev?: number;
  aliases?: string[];
  ignoreDirs?: string[];
  ignoreExts?: string[];
  onlyExts?: string[];
  minSizeBytes?: number;
  maxSizeBytes?: number;
  scope?: "top-level" | "recursive" | string;
  cleanEmptyDirs?: boolean;
  maxDepth?: number;
  maxItems?: number;
}

export interface WatchScanStatus {
  policyId: number;
  rev: number;
  state: "scanning" | "ready" | "degraded" | string;
  total?: number;
  scanned?: number;
  warningCount?: number;
  sampleError?: string;
  trackedCount?: number;
  cap?: number;
  truncated?: boolean;
  depthTruncatedCount?: number;
}

export interface WatchReply {
  policy: WatchPolicy;
  scan?: WatchScanStatus;
  unchanged?: boolean;
  recalculatedCount?: number;
  shortenedCount?: number;
  immediateCount?: number;
  skippedCustomCount?: number;
  skippedErrorCount?: number;
  error?: string;
}

export interface WatchReapplyPreviewReply {
  affectedCount: number;
  shortenedCount: number;
  immediateCount: number;
  skippedCustomCount: number;
  skippedErrorCount: number;
  error?: string;
}

export interface WatchCreateRequest {
  path: string;
  lifespan: string;
  age: string;
  scope?: string;
  cleanEmptyDirs?: boolean;
  maxDepth?: number;
  maxItems?: number;
  filters?: WatchFilters;
  approved?: boolean;
}

export interface WatchUpdateRequest {
  lifespan: string;
  age: string;
  scope?: string;
  cleanEmptyDirs?: boolean;
  maxDepth?: number;
  maxItems?: number;
  filters?: WatchFilters;
  confirmed?: boolean;
  applyToExisting?: boolean;
  reapplyConfirmed?: boolean;
}

export interface SuggestedFolder {
  id: string;
  appKey: "wechat" | "wecom" | "qq" | "captures" | "telegram" | "feishu" | string;
  path: string;
  recommendedDays: number;
  recommendedAge?: "first-seen" | "modified" | string;
  fileCount: number;
  totalBytes: number;
  alreadyWatched: boolean;
}

export type WindowsMenuMode = "none" | "classic" | "win11_top_level" | string;
export type ContextMenuFallbackReason = "" | "win10" | "developer_mode_off" | "missing_dll" | string;

export interface Settings {
  capabilities?: {
    platform?: "windows" | "darwin" | "linux" | string;
    recycle?: boolean;
    trayVisibility?: boolean;
    contextMenu: boolean;
    taskbar: boolean;
    startMenu: boolean;
    desktopShortcut: boolean;
  };
  mode: "graveyard" | "recycle" | string;
  retentionDays: number;
  graveyardMaxSize?: string;
  graveyardMaxBytes?: number;
  graveCount?: number;
  graveBytes?: number;
  configPath: string;
  contextMenuInstalled: boolean;
  contextMenuCurrent: boolean;
  contextMenuDetail: string;
  contextMenuMode?: WindowsMenuMode;
  contextMenuFallbackReason?: ContextMenuFallbackReason;
  isWindows11?: boolean;
  developerMode?: boolean;
  shellExtPresent?: boolean;
  legacyMenuDetected?: boolean;
  contextMenuError?: string;
  autostart: boolean;
  autostartError?: string;
  startMenuError?: string;
  desktopShortcutError?: string;
  paused: boolean;
  pausedError?: string;
  // The interface language, kept in config.toml so the tray and the context
  // menu follow it too. language is the user's choice; effectiveLanguage is
  // what "auto" resolves to from the Windows display language. Both are
  // missing on an older backend.
  language?: "auto" | "zh-CN" | "zh-TW" | "ja" | "en" | string;
  effectiveLanguage?: "zh-CN" | "zh-TW" | "ja" | "en" | string;
  // [ui] size_unit: "mb" (decimal, 1000-based, default) or "mib" (binary, 1024-based).
  sizeUnit?: "mb" | "mib" | string;
  effectiveSizeUnit?: "mb" | "mib" | string;
  // The user's common folders, offered for folder policies when present.
  downloads?: string;
  desktop?: string;
  screenshots?: string;
  // [hooks] session_summary; missing on an older backend.
  sessionSummary?: boolean;
  // [hooks] session_cleanup; missing on an older backend.
  sessionCleanup?: boolean;
  // What FileTomb has buried so far; missing on an older backend.
  lifetime?: Lifetime;
  // Where FileTomb shows up: the tray icon, the window on the taskbar, and
  // the shortcuts FileTomb made. Missing on an older backend.
  trayIcon?: boolean;
  taskbar?: boolean;
  startMenu?: boolean;
  desktopShortcut?: boolean;
  // [proposals] mode; missing on an older backend.
  proposalMode?: ProposalMode | string;
  // [notifications] gentle reminder settings; missing on an older backend.
  notifications?: NotificationSettings;
}

export interface NotificationSettings {
  enabled: boolean;
  upcomingDigest: boolean;
  attentionAlerts: boolean;
  spaceMilestones: boolean;
  spaceMilestoneMb: number;
}

export interface Plan {
  id: string;
  action: string;
  changes: { key?: string; target: string; before: string; after: string }[];
  quotaPreview?: QuotaEviction;
}

// What ApplyPlan did (internal/gui PlanReceipt). For the context menu,
// applied and remaining are registry keys; changed is true once any key was
// written, so remaining or error mean it stopped part way.
export interface PlanReceipt {
  action: string;
  path?: string;
  changed: boolean;
  applied?: string[] | null;
  remaining?: string[] | null;
  quotaEviction?: QuotaEviction;
  error?: string;
}

export interface Lifetime {
  buried: number;
  buriedBytes: number;
  purgedBytes: number;
  resurrected: number;
}

// The release check (internal/gui UpdateInfo). latest is empty until a check
// has succeeded; channel says how this copy was installed, and command is the
// one to run for it ("" when there is none, e.g. a hand-copied zip).
export interface UpdateInfo {
  current: string;
  latest?: string;
  newer: boolean;
  name?: string;
  notes?: string;
  url?: string;
  published?: string;
  checkedAt?: string;
  error?: string;
  enabled: boolean;
  channel: "scoop" | "winget" | "homebrew" | "script" | "installer" | "appbundle" | "other" | string;
  command?: string;
  cliSymlinkCommand?: string;
  // In-app update: whether this channel supports it, and how the last one went.
  canApply?: boolean;
  // A manual install that cannot update itself: the condition that fails
  // ("dev", "platform", "bundle", "files" or "write") and its detail.
  applyBlocked?: string;
  applyDetail?: string;
  lastApply?: LastApply;
}

// What the update helper is doing. The window stays open through the download
// and closes once the phase is "ready"; "failed" carries the error.
export interface ApplyProgress {
  phase: "starting" | "downloading" | "verifying" | "ready" | "installing" | "done" | "failed" | string;
  done?: number;
  total?: number;
  error?: string;
}

export interface LastApply {
  targetVersion: string;
  logPath: string;
  at: string;
  version?: string;
  success: boolean;
  error?: string;
}

export interface LogLine {
  text: string;
  time?: string;
  level: string;
  // Audit entries only; missing on an older backend.
  action?: string;
  id?: number;
  path?: string;
  detail?: string;
}

export interface LogPage {
  lines: LogLine[];
  truncated: boolean;
  scannedLines: number;
}

export interface GraveResult { ref: string; action?: string; burial?: Burial; path?: string; detail?: string; error?: string }
export interface Result { ref: string; action?: string; error?: string }
export interface BatchReply<T> { results: T[]; error?: string; errorCode?: string }
export interface BuryReply extends BatchReply<GraveResult> { buriedIds?: number[] }

export interface AddItemResult {
  ref: string;
  action?: string;
  item?: Item;
  protected?: boolean;
  reason?: string;
  error?: string;
}

export interface AddReply {
  results: AddItemResult[];
  addedCount: number;
  protectedCount: number;
  failedCount: number;
  error?: string;
}

export interface BuryPathsReply extends BuryReply {
  buriedCount: number;
  recycledCount: number;
  protectedCount: number;
  failedCount: number;
}

export interface SpaceStats {
  purgedBytes: number;
  graveBytes: number;
  graveCount: number;
  buried: number;
  buriedBytes: number;
  resurrected: number;
}

export type SpaceRadarCategory = "installers" | "archives" | "large" | "screenshots" | "app" | "temp";

export interface SpaceRadarOptions {
  includeTemp: boolean;
}

export interface SpaceRadarItem {
  path: string;
  name: string;
  category: SpaceRadarCategory;
  size: number;
  modTime: string;
  ageDays: number;
  isDir: boolean;
  source: string;
  appKey?: string;
  reason?: string;
}

export interface SpaceRadarCategorySummary {
  count: number;
  bytes: number;
}

export interface SpaceRadarReport {
  items: SpaceRadarItem[];
  totalBytes: number;
  totalCount: number;
  scannedEntries: number;
  durationMs: number;
  truncated: boolean;
  includeTemp: boolean;
  categories: Record<SpaceRadarCategory, SpaceRadarCategorySummary>;
  scannedRoots: string[];
  permissionDeniedRoots?: string[];
}

export interface GraveDiagnostic {
  id: number;
  path: string;
  grave?: string;
  manifest?: string;
  isDir: boolean;
  size: number;
  status: string;
  kind: "internal_hardlink" | "external_hardlink" | "purging_stuck" | "empty" | "pending" | "missing" | "other" | string;
  error?: string;
  hardlinkFiles?: number;
  externalLinks?: number;
  externalSamples?: string[];
  peerBurialIds?: number[];
  peerPaths?: string[];
  canForcePurge: boolean;
  canResurrect: boolean;
  canDismissMissing?: boolean;
  volume?: string;
  missingScope?: "volume" | "grave" | string;
}

export interface AffectedExplorerItem {
  id: number;
  path: string;
  name: string;
  source?: string;
  watchId?: number;
}

export interface ExplorerPermissionConflict {
  directory: string;
  error: string;
  failureCount: number;
  hasOwnedLabel: boolean;
  canDismiss: boolean;
  items: AffectedExplorerItem[];
}

export interface ExplorerDismissResult {
  directory: string;
  cancelledIds: number[];
  cancelledPaths: string[];
  removedTarget: boolean;
}

export interface RecoveryDiagnostics {
  graves: GraveDiagnostic[];
  explorerConflicts: ExplorerPermissionConflict[];
  error?: string;
}

export type HealthIssueId =
  | "daemon_stopped"
  | "app_bundle_location"
  | "autostart_disabled"
  | "tray_stopped"
  | "missing_watch_dirs"
  | "vault_warning"
  | string;

export interface MissingWatchDir {
  id: number;
  path: string;
  reason?: string;
}

export interface HealthIssue {
  id: HealthIssueId;
  severity: "error" | "warning" | string;
  actionId?: string;
  canAutoRepair: boolean;
  reasonCode?:
    | "readonly"
    | "quota_tight"
    | "low_disk_space"
    | "store_error"
    | "supervision"
    | "readonly_volume"
    | "translocation"
    | "login_item_disabled"
    | string;
  detail?: string;
  path?: string;
  paths?: string[];
  missingWatches?: MissingWatchDir[];
  freeBytes?: number;
  usedBytes?: number;
  limitBytes?: number;
}

export interface HealthSummary {
  healthy: boolean;
  daemonRunning: boolean;
  autostartEnabled: boolean;
  traySupported: boolean;
  trayRunning: boolean;
  vaultPath: string;
  issues: HealthIssue[];
  checkedAt: string;
}

export interface HealthRepairResult {
  actionId: string;
  repaired: boolean;
  changed: boolean;
  removedPaths?: string[];
  message?: string;
  error?: string;
  health: HealthSummary;
}

export type MonthlyCategoryKey = "downloads" | "desktop" | "screenshots" | "temp" | "containers" | "other";

export interface MonthlyCategory {
  key: MonthlyCategoryKey | string;
  count: number;
  percent: number;
}

export interface MonthlyReview {
  year: number;
  month: number;
  monthKey: string;
  isEmpty: boolean;
  trackedCount: number;
  buriedCount: number;
  purgedCount: number;
  sparedCount: number;
  resurrectedCount: number;
  extendedCount: number;
  freedBytes: number;
  freedBytesEstimated?: boolean;
  recoverableBytes: number;
  lifetimeFreedBytes: number;
  categories: MonthlyCategory[];
  availableMonths: string[];
  prevMonthKey?: string;
  nextMonthKey?: string;
}

export interface MonthlyReviewState {
  review: MonthlyReview;
  reminderEnabled: boolean;
  dismissedMonth?: string;
  bannerMonthKey?: string;
  shouldShowBanner: boolean;
}

export interface Api {
  Summary(): Promise<Summary>;
  Graveyard(q: { filter: string; limit: number; after: string; sort?: "recent" | "purge" | "" }): Promise<GraveyardPage>;
  Resurrect(refs: string[]): Promise<BatchReply<GraveResult>>;
  Purge(refs: string[]): Promise<BatchReply<GraveResult>>;
  // Missing on an older backend.
  ExtendGraves?(refs: string[], lifespan: string): Promise<BatchReply<GraveResult>>;
  Upcoming(within: "" | "24h" | "7d"): Promise<{ items: Item[]; mode?: "graveyard" | "recycle" | string }>;
  Add?(paths: string[], lifespan: string, note: string): Promise<AddReply>;
  BuryPaths?(paths: string[], note: string): Promise<BuryPathsReply>;
  SpaceStats?(): Promise<SpaceStats>;
  ScanSpaceRadar?(opts: SpaceRadarOptions): Promise<SpaceRadarReport>;
  Extend(refs: string[], lifespan: string): Promise<BatchReply<Result>>;
  Cancel(refs: string[]): Promise<BatchReply<Result>>;
  // Missing on an older backend.
  Bury?(refs: string[]): Promise<BuryReply>;
  // Missing on an older backend.
  Retry?(refs: string[]): Promise<BatchReply<Result>>;
  // handled, mode, graveMaxBytes, and retentionDays are missing on an older backend.
  Proposals(): Promise<{ proposals: Proposal[]; handled?: AutoHandled[]; mode?: ProposalMode | string; graveMaxBytes?: number; retentionDays?: number }>;
  Approve(refs: string[], fingerprints: string[]): Promise<BatchReply<ProposalResult>>;
  ApproveAllProposals?(refs: string[], fingerprints: string[]): Promise<ApproveAllProposalsReply>;
  Reject(refs: string[], fingerprints: string[]): Promise<BatchReply<ProposalResult>>;
  PurgeQuotaProposal?(ref: string, fingerprint: string): Promise<BatchReply<ProposalResult>>;
  ExtendQuotaProposal?(ref: string, fingerprint: string, lifespan: string): Promise<BatchReply<ProposalResult>>;
  Rules(): Promise<{ rules: RuleFile[] }>;
  Trust(path: string, reviewedSHA256: string): Promise<RuleFile>;
  Untrust(path: string): Promise<{ action: string; path?: string; changed: boolean }>;
  Watches(): Promise<{ policies: WatchPolicy[]; scans?: WatchScanStatus[] }>;
  SuggestedFolders?(): Promise<{ folders: SuggestedFolder[]; error?: string }>;
  SetWatch(path: string, lifespan: string, age: string): Promise<WatchReply>;
  SetWatchApproved?(path: string, lifespan: string, age: string): Promise<WatchReply>;
  SetWatchWithOptions?(req: WatchCreateRequest): Promise<WatchReply>;
  UpdateWatch?(id: number, lifespan: string, age: string): Promise<WatchReply>;
  UpdateWatchFilters?(id: number, filters: WatchFilters, confirmed: boolean): Promise<WatchReply>;
  UpdateWatchWithFilters?(id: number, lifespan: string, age: string, filters: WatchFilters, confirmed: boolean): Promise<WatchReply>;
  PreviewWatchReapply?(id: number, lifespan: string, age: string): Promise<WatchReapplyPreviewReply>;
  UpdateWatchWithOptions?(id: number, req: WatchUpdateRequest): Promise<WatchReply>;
  ResolveWatchIgnoreDir?(policyId: number, pickedPath: string): Promise<ResolveWatchIgnoreDirReply>;
  PickWatchIgnoreDir?(policyId: number): Promise<ResolveWatchIgnoreDirReply>;
  // The native folder/file dialogs; empty when cancelled. Missing on older backends.
  PickFolder?(): Promise<string>;
  PickFiles?(): Promise<string[]>;
  ResetOnboarding?(): Promise<void>;
  // Opens Explorer at the item's folder with it selected. Missing on older backends.
  ShowInFolder?(path: string): Promise<void>;
  RemoveWatch(path: string): Promise<{ action: string; changed: boolean }>;
  Settings(): Promise<Settings>;
  PlanSettings(mode: string, retentionDays: number): Promise<Plan>;
  PreviewGraveyardQuotaEviction?(maxSize: string): Promise<QuotaEviction>;
  PlanGraveyardMaxSize?(maxSize: string): Promise<Plan>;
  PlanContextMenu(enabled: boolean): Promise<Plan>;
  OpenDeveloperSettings?(): Promise<void>;
  OpenPrivacySettings?(target?: string): Promise<void>;
  PlanAutostart(enabled: boolean): Promise<Plan>;
  PlanPause(paused: boolean): Promise<Plan>;
  // Missing on an older backend.
  PlanLanguage?(language: string): Promise<Plan>;
  PlanSizeUnit?(unit: string): Promise<Plan>;
  PlanSessionSummary?(enabled: boolean): Promise<Plan>;
  PlanSessionCleanup?(enabled: boolean): Promise<Plan>;
  PlanProposalMode?(mode: ProposalMode): Promise<Plan>;
  PlanTrayIcon?(enabled: boolean): Promise<Plan>;
  PlanTaskbar?(enabled: boolean): Promise<Plan>;
  PlanStartMenu?(enabled: boolean): Promise<Plan>;
  PlanDesktopShortcut?(enabled: boolean): Promise<Plan>;
  // Release checks; missing on an older backend.
  Update?(): Promise<UpdateInfo>;
  CheckUpdate?(): Promise<UpdateInfo>;
  PlanUpdateCheck?(enabled: boolean): Promise<Plan>;
  // Starts the update helper; the window quits once it returns.
  ApplyUpdate?(): Promise<{ targetVersion: string; logPath: string }>;
  // Progress of that helper; missing on an older backend.
  UpdateProgress?(): Promise<ApplyProgress>;
  ApplyPlan(id: string): Promise<PlanReceipt>;
  Logs(q: { source: string; lines: number; text: string; from: string; to: string; level: string }): Promise<LogPage>;
  // Background recovery diagnostics & one-click resolution; missing on older backends.
  RecoveryDiagnostics?(): Promise<RecoveryDiagnostics>;
  ForcePurgeInternalHardlink?(id: number): Promise<BatchReply<GraveResult>>;
  ResurrectStuckBurial?(id: number): Promise<BatchReply<GraveResult>>;
  DismissMissingGrave?(target: string): Promise<BatchReply<GraveResult>>;
  DismissExplorerConflict?(dir: string): Promise<ExplorerDismissResult>;
  // Desktop daemon/tray/watch/vault health diagnostics & one-click safe self-heal.
  HealthSummary?(): Promise<HealthSummary>;
  RepairHealthAction?(actionId: string): Promise<HealthRepairResult>;
  InitialPage?(): Promise<string>;
  UpdateNotifications?(next: NotificationSettings): Promise<NotificationSettings>;
  MonthlyReview?(year: number, month: number): Promise<MonthlyReviewState>;
  LatestMonthlyReview?(): Promise<MonthlyReviewState>;
  DismissMonthlyBanner?(monthKey: string): Promise<MonthlyReviewState>;
  SetMonthlyReminderEnabled?(enabled: boolean): Promise<MonthlyReviewState>;
}

export interface OnboardingState {
  platform?: "windows" | "darwin" | "linux" | string;
  shouldShow: boolean;
  forced: boolean;
  completed: boolean;
  downloadsPath?: string;
  desktopPath?: string;
  defaultAutostart: boolean;
  defaultContextMenu?: boolean;
  defaultWatchDownloads: boolean;
  defaultWatchDesktop?: boolean;
  autostartEnabled: boolean;
  downloadsWatchExists: boolean;
  desktopWatchExists?: boolean;
  contextMenuSupported: boolean;
  contextMenuInstalled: boolean;
  contextMenuMode?: WindowsMenuMode;
  isWindows11: boolean;
  developerMode: boolean;
  shellExtPresent: boolean;
}

export interface OnboardingApplyRequest {
  enableAutostart: boolean;
  enableContextMenu: boolean;
  watchDownloads: boolean;
  watchDesktop: boolean;
}

export interface OnboardingApplyResult {
  completed: boolean;
  autostartApplied: boolean;
  contextMenuApplied?: boolean;
  downloadsWatchApplied: boolean;
  downloadsNeedsApprove: boolean;
  desktopWatchApplied?: boolean;
  desktopNeedsApprove?: boolean;
  warnings?: string[];
}

export interface OnboardingApi {
  Status(): Promise<OnboardingState>;
  Complete(req: OnboardingApplyRequest): Promise<OnboardingApplyResult>;
  Skip(): Promise<void>;
  Reset?(): Promise<void>;
}
