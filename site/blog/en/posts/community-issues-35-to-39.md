---
title: 'Four community issues (#35–#39) in one day: from the atime trap to lock-free Explorer hint sync'
description: 'On 10 December we resolved four real user issues across folder policies: #35 protected subfolder exemptions (IgnoreDirs) with transparent ancestor drill-down, #36 opt-in recalculation on policy edits (--apply-existing), #37 why modern operating systems break atime-based cleanup, and #39 lock-free AfterChange Explorer refresh when removing or pruning policies.'
developmentDate: '2026-12-10'
translationKey: community-issues-35-to-39
sequence: 41
draft: false
---

FileTomb's folder policies started with a simple model: attach a policy to a folder like Downloads, and every direct child file or subfolder counts down independently as a top-level unit. Files move to the graveyard after a 10-minute quiet period; expired subfolders wait for approval.

That model is clean until real users point it at nested SDK caches, active project trees, and cluttered downloads. On 10 December, four connected community issues (#35, #36, #37, and #39) forced us to tighten the policy scanner, recalculation guardrails, age-basis rules, and Explorer refresh hooks end to end.

<figure>
  <img src="../../images/community-issues-35-to-39/issues-35-to-39-pipeline.en.webp" alt="Engineering flow for community issues #35 to #39: top shows the three-way IgnoreDirs boundary (prune, transparent drill-down, top-level unit), why atime is unsupported, and conditional v19 ledger upgrade; bottom compares #36 opt-in recalculation rails with #39 lock-free batched AfterChange sync" width="1600" height="1578" loading="lazy" decoding="async">
  <figcaption>How issues #35–#39 fit together: three-way IgnoreDirs boundary and atime rejection (top), plus opt-in policy recalculation rails and lock-free Explorer hint refresh (bottom).</figcaption>
</figure>

## #35: Exempting nested subfolders without shielding their siblings

The first request (#35) came from a common setup: watching a cache root where most directories expire on schedule, while specific nested folders like `android/ndk/deps` or `**/vendor` must never be touched.

With pure top-level tracking, that breaks down immediately. If `android` is tracked as one unit, either the whole folder expires (taking `deps` with it) or exempting `android` stops sibling folders like `android/tmp-sdk` from ever expiring.

In [`a107ee1`](https://github.com/woodfishhhh/obituary/commit/a107ee1) and [`000a015`](https://github.com/woodfishhhh/obituary/commit/000a015) (v2.7.0), we extracted the `.gitignore` pattern compiler from `internal/rules` into a shared `internal/globmatch` package so `.obitrules` and `IgnoreDirs` share one property-tested matcher, and implemented a three-way branch in `classifyDirChild` (`internal/watch/reconcile.go`):

1. **Matches `IgnoreDirs`**: Pruned immediately (`SkipDir`), withdrawing any previously registered item or pending burial proposal for that subtree.
2. **Ancestor of a protected descendant**: Matched either statically (`IsStaticAncestor`) or via a bounded descendant probe (capped by `WatchIgnoreWalkLimit` and 64 levels of depth). The ancestor folder itself is never buried; instead, FileTomb drills down transparently so sibling files and subfolders continue expiring normally.
3. **No protected descendants below**: Keeps normal top-level unit tracking intact.

We added TOCTOU re-verification inside `checkWatchScope` and `ApproveWatchBurial`, excluded protected subtrees from Space Radar, and kept ledger compatibility conditional: **a ledger upgrades to v19 (with a v18 rollback backup) only when non-empty `IgnoreDirs` rules are actually persisted**, preventing older binaries from silently dropping protections while leaving everyone else on v18.

## #37: Why we refuse to add a "last access time (`atime`)" mode

Right behind #35 came #37: if build caches and dependencies are read every day, why not offer an `atime` ("last access time") age mode so frequently read files never expire?

**In [`af0499b`](https://github.com/woodfishhhh/obituary/commit/af0499b) we explicitly rejected `atime` and documented why across all 10 documentation locales and 4 GUI languages:**

- **Windows turns off `LastAccessTime` updates by default**: On larger NTFS volumes, Windows 10 and 11 leave access timestamps frozen on the day a file was downloaded. Dependencies imported every morning still look months old and would be swept straight into the graveyard.
- **Linux, macOS, and background scanners skew `atime` both ways**: Linux `relatime`/`noatime` mounts and macOS APFS lazy updates skip updating read timestamps, while antivirus scanners, OS search indexers, and thumbnail generators touch files in the background without user involvement.

Because `atime` produces both false expirations and false extensions, FileTomb intentionally limits folder policies to `first-seen` (with a clearer UI note that edits do not postpone expiry) and `modified`. For tool caches, pairing `modified` with `--ignore-dir` from #35 protects core dependencies safely while leaving internal cache GC to the build tool itself. Alongside #37, we also documented the three-way recursive boundary (`IgnoreDirs` match / transparent drill-down / top-level unit) across all 10 site docs locales.

## #36: Should changing a policy's lifespan rewrite existing deadlines?

Issue #36 asked what happens when a user shortens an existing folder policy from 30 days to 7 days (or switches `first-seen` to `modified`): should existing tracked items keep their original dates or recalculate immediately?

Recalculating automatically by default is a trap. A two-week-old archive in Downloads with 16 days left would suddenly become 7 days overdue the moment you save the edit and move into the graveyard on the very next tick. Refusing recalculation altogether, on the other hand, forces users to delete and re-add policies whenever clearing a backlog.

In [`4ed0b1b`](https://github.com/woodfishhhh/obituary/commit/4ed0b1b) and [`58c8fd8`](https://github.com/woodfishhhh/obituary/commit/58c8fd8) we kept **new-files-only as the safe default** and added an opt-in checkbox plus CLI `--apply-existing` wrapped in four guardrails:

1. **Preserve manual overrides**: Any item whose `ExpiresAt` diverges from `Watch.Automatic` (`obit extend` or `obit mark`) is skipped automatically (`SkippedCustomCount`).
2. **Reset the 10-minute quiet buffer**: Whenever recalculation shortens an item or pulls its deadline inside 10 minutes, `Watch.StableSince` resets to `now` so existing files never bypass the quiet window; expired subfolders still require explicit approval.
3. **Read-only preview and atomic confirmation**: `PreviewWatchReapply` computes exact affected, shortened, and immediate-expiry counts beforehand, requiring secondary confirmation whenever items shorten (`RequireShortenConfirm` stays strictly isolated from filter-widening confirmation). `modified` tree probes run outside `store.lock` and fail-safe skip unreadable or >4,096-object directories.
4. **Prune stale proposals**: Pushing deadlines forward atomically drops outdated `ProposalWatchBurial` and graveyard-quota proposals.

## #39: Why Explorer burial labels lingered after removing a folder policy

Issue #39 caught a visible sync gap: after removing a folder policy, its tracked items disappeared from `obit list`, yet Windows Explorer kept showing `(12-18 burial)` hints from `desktop.ini` and directory `READONLY` attributes until a later background tick.

Checking `internal/core/lifecycle/watch_remove.go` and `proposals.go` showed why: **`RemoveWatch` and `RemoveWatchID` never called `trackChanges()` / `notifyChange()`.** The same gap affected `pruneWatchItemsForIgnoreDirs` when new `IgnoreDirs` rules withdrew items, and `Reject` when rejecting a proposal mutated `st.Items`.

Invoking `AfterChange` synchronously inside the transaction was off the table too, because the Explorer synchronizer reads ledger state and cannot run while `store.lock` or `proposals.lock` is held.

In [`1a048db`](https://github.com/woodfishhhh/obituary/commit/1a048db) (v2.8.0) we closed every path cleanly outside all ledger locks:

- `RemoveWatch` and `RemoveWatchID` now wrap mutations with `s, notify := s.trackChanges(); defer notify()` so `AfterChange` fires once after `store.lock` releases on real commits, while dropping orphaned graveyard-quota proposals for removed items.
- `pruneWatchItemsForIgnoreDirs` and `Reject` (via `Store.WithChangeFlag(&committed)`) trigger `notifyChange()` only when `st.Items` actually mutated and only after releasing `proposals.lock` and `store.lock`.
- `watch.Reconcile`, `ReconcilePolicy`, and resident `watch.Run` batch `AfterChange` once per scan instead of refreshing Explorer per file inside `RegisterWatchChild`, while `internal/cli/uninstall/plan.go` explicitly sets `svc.AfterChange = nil` so uninstall never re-triggers tag writes.

Landing #35 through #39 in one push turned folder policies from a coarse top-level timer into something safe enough for messy real-world directories: nested caches stay exempt, `atime` traps stay closed, policy edits never ambush old files, and deleting a policy clears Explorer labels right away.
