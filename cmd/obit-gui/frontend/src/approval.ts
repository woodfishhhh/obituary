import type { ApproveAllProposalsReply, BatchReply, Proposal, ProposalFailure, ProposalResult, QuotaEviction } from "./types";

// A transport or settlement error can accompany valid per-candidate results.
export function approvalReceipt(reply: BatchReply<ProposalResult>, noReply: string) {
  const result = reply.results?.[0]; // the GUI submits one reviewed proposal at a time
  const remaining = new Set(result?.remaining);
  const rows = (result?.results ?? []).map(({ ref, error }) => ({ ref, error, pending: remaining.has(ref) }));
  const error = result?.error || reply.error || (!result ? noReply : undefined);
  return { rows, error, code: result?.errorCode ?? reply.errorCode, quotaEviction: result?.quotaEviction, partial: !!error || rows.some(r => r.error || r.pending) };
}

// Proposals eligible for batch "Approve all": includes expired watch folders
// (guarded by an explicit confirmation warning) and excludes oversized quota
// decisions (four-way choice) as well as currently blocked proposals.
export function batchableProposals(proposals: Proposal[]): Proposal[] {
  return proposals.filter((p) => p.kind !== "graveyard-quota" && !p.blocked);
}

// Display target for a proposal line in confirmation dialogs: watch-burial
// proposals may omit project when their watch root is outside Git. Aggregates
// identify the policy root; single expired folders identify the folder itself.
export function proposalDisplayTarget(p: Proposal): string {
  if (p.kind === "watch-burial") {
    if (p.candidates.length > 1) return p.watchBurial?.policyPath || p.project || p.candidates[0]?.path || "";
    return p.candidates[0]?.path || p.project || "";
  }
  return p.project || p.candidates[0]?.path || "";
}

export interface BatchApprovalSnapshotSummary {
  burialProposalCount: number;
  burialItemCount: number;
  otherProposalCount: number;
}

// Count actual expired entries inside watch-burial proposals (an aggregated card
// can hold up to 200 entries) alongside non-burial proposals.
export function summarizeBatchApprovalSnapshot(snapshot: Proposal[]): BatchApprovalSnapshotSummary {
  let burialProposalCount = 0;
  let burialItemCount = 0;
  let otherProposalCount = 0;
  for (const p of snapshot) {
    if (p.kind === "watch-burial") {
      burialProposalCount++;
      burialItemCount += Math.max(1, p.candidates.length);
    } else {
      otherProposalCount++;
    }
  }
  return { burialProposalCount, burialItemCount, otherProposalCount };
}

export interface WatchBurialKindCounts {
  emptyDirs: number;
  nonEmptyDirs: number;
  files: number;
  totalFiles: number;
}

// Summarizes empty leaf folders vs. non-empty folders and files inside a watch-burial card.
export function summarizeWatchBurialKinds(p: Proposal): WatchBurialKindCounts {
  const entries = p.watchBurial?.entries;
  if (entries && entries.length > 0) {
    let emptyDirs = 0;
    let nonEmptyDirs = 0;
    let files = 0;
    let totalFiles = 0;
    for (const e of entries) {
      if (e.emptyDir) emptyDirs++;
      else if (e.isDir) {
        nonEmptyDirs++;
        totalFiles += e.files;
      } else {
        files++;
        totalFiles += Math.max(1, e.files);
      }
    }
    return { emptyDirs, nonEmptyDirs, files, totalFiles };
  }
  if (p.watchBurial?.emptyDir) {
    return { emptyDirs: Math.max(1, p.candidates.length), nonEmptyDirs: 0, files: 0, totalFiles: 0 };
  }
  return { emptyDirs: 0, nonEmptyDirs: p.candidates.length, files: 0, totalFiles: p.watchBurial?.files ?? p.candidates.length };
}

// True when every aggregated watch-burial entry is a directory (or entry kinds
// are omitted by an older backend). False when any POSIX watch file is present.
export function watchBurialAllDirs(p: Proposal): boolean {
  const entries = p.watchBurial?.entries;
  return entries && entries.length > 0 ? entries.every((e) => e.isDir) : true;
}

export function countBuriedResults(res: ProposalResult | undefined, fallback: number): number {
  const rows = res?.results;
  if (!rows || rows.length === 0) return fallback;
  return rows.filter((r) => r.action === "buried").length;
}

export function formatFailureSummary(failures: ProposalFailure[], sep: string, maxItems = 2): string {
  if (!failures.length) return "";
  const shown = failures.slice(0, maxItems).map((f) => `${f.ref} ${f.error}`);
  return failures.length > maxItems ? `${shown.join(sep)}${sep}…` : shown.join(sep);
}

// Aggregate FIFO graveyard quota evictions across all proposals settled in a
// single batch so per-item eviction counts and freed bytes are never dropped.
export function aggregateBatchQuotaEviction(results: ProposalResult[] | undefined): QuotaEviction | undefined {
  let maxBytes = 0;
  let beforeBytes = 0;
  let afterBytes = 0;
  let freedBytes = 0;
  let purgedCount = 0;
  let failedCount = 0;
  let seen = false;
  for (const res of results ?? []) {
    const ev = res.quotaEviction;
    if (!ev || (ev.purgedCount <= 0 && (ev.failedCount ?? 0) <= 0)) continue;
    if (!seen) {
      beforeBytes = ev.beforeBytes;
      seen = true;
    }
    maxBytes = ev.maxBytes;
    afterBytes = ev.afterBytes;
    freedBytes += ev.freedBytes;
    purgedCount += ev.purgedCount;
    failedCount += ev.failedCount ?? 0;
  }
  if (!seen) return undefined;
  return { maxBytes, beforeBytes, afterBytes, freedBytes, purgedCount, failedCount };
}

export function batchApprovalDetails(
  reply: ApproveAllProposalsReply,
  appliedText: string,
  pendingText: (reason: string) => string,
  failedText: (reason: string) => string,
): [string, string][] {
  const details: [string, string][] = [];
  for (const res of reply.results ?? []) {
    const remaining = new Set(res.remaining);
    const rows = (res.results ?? []).map(({ ref, error }) => ({ ref, error, pending: remaining.has(ref) }));
    const failed = !!res.error || rows.some((r) => r.error || r.pending);
    if (!failed) continue;
    for (const r of rows) {
      details.push([`${res.ref}: ${r.ref}`, r.pending ? pendingText(r.error ?? "") : r.error ? failedText(r.error) : appliedText]);
    }
    if (res.error || !rows.length) {
      details.push([res.ref, res.error || appliedText]);
    }
  }
  return details;
}
