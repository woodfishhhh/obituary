---
title: 'From Issue #37 to 3-Phase Recursive Watch: Why ReadDir to WalkDir Is Never a One-Line Change'
description: 'Community Issue #37 asked for recursive file-level folder policies and empty-subfolder cleanup. Swapping ReadDir for WalkDir would have blown through the 1-second hook lock budget, flooded Explorer and Finder with label writes, self-locked empty folders, and broken POSIX resurrection. Here is how we broke those four walls into three independently shippable phases.'
developmentDate: '2026-12-13'
translationKey: recursive-watch-empty-dirs-and-posix-restore
sequence: 42
draft: false
---

FileTomb's folder policies originally followed a simple rule: point a policy at a directory like Downloads, and each direct child file or subfolder gets its own countdown as a top-level unit. Regular files move to the same-drive graveyard after expiring and staying quiet for 10 minutes; expired subfolders wait for your approval.

That model holds up until someone points it at a multi-level archive or cache tree. In community [Issue #37](https://github.com/woodfishhhh/obituary/issues/37), a user asked to track every descendant file individually and clean up subfolders once their files have all been buried and the folders themselves stay empty for a full lifespan.

On paper, that sounds like replacing `os.ReadDir` with `filepath.WalkDir`. Tracing the actual call path exposes four hard walls:

1. **Per-file exclusive locking blows past the 1-second agent hook budget.**
2. **Writing `desktop.ini` and xattr labels recursively triggers file-manager storms and permanently locks empty folders as non-empty.**
3. **Burying the last file updates the parent folder's `mtime`, and custom-icon folders must stay untouched.**
4. **Removing empty parent folders breaks resurrection of earlier nested files on macOS and Linux.**

Between 11 and 13 December, we split those four walls into three independently shippable phases: first rebuilding the batch ledger and large-list engine, then shipping bounded recursive file tracking, and finally closing the loop with the empty-directory state machine and anchored POSIX restore.

<figure>
  <img src="../../images/recursive-watch-empty-dirs-and-posix-restore/recursive-watch-3phase.en.webp" alt="Architecture diagram of the 3-phase recursive folder policy rollout for Issue #37: Phase 1 shows lock-free ReadCommittedHot preflight, zero-write fast path, and 64-op 40 ms chunked commits; Phase 2 shows bounded depth-8, 500-to-1000 oldest-mtime sliding window, root-only fsnotify, and disabled Explorer/Finder labels; Phase 3 shows the EmptySince leaf empty-folder state machine with desktop.ini protection and WatchRootID trusted-anchor POSIX parent reconstruction" width="1600" height="2147" loading="lazy" decoding="async">
  <figcaption>Three-phase recursive watch architecture: batch engine and large-list foundations (top), bounded recursive tracking with labels off (middle), and leaf empty-folder state machine with POSIX anchored restore (bottom).</figcaption>
</figure>

## Wall 1: Replacing per-item locking with lock-free preflight and 40 ms commit slices

In the original scanner (`internal/watch/reconcile.go`), `scanPolicyTargets` called `svc.RegisterWatchChild` once per discovered entry. Every call acquired the exclusive `store.lock` via `Store.UpdateHot`, decoded all of `store.json`, and ran overlap and Git checks inside the lock.

Even when 800 files had zero changes, the daemon still took 800 exclusive locks and re-encoded the ledger 800 times. Agent hooks only get a 1-second lock budget (with Windows polling every 10 ms), so scanning a thousand files in the background would starve foreground hooks.

In Phase 1 ([`2b5664c`](https://github.com/woodfishhhh/obituary/commit/2b5664c), [`06faa02`](https://github.com/woodfishhhh/obituary/commit/06faa02)), we built one shared batch path for both top-level and recursive policies around a strict rule: **take zero locks when nothing changed, and never hold the lock long when things did.**

- **Lock-free preflight and zero-write fast path**: The scanner opens with `Store.ReadCommittedHot()` to build read-only in-memory indices. Directory traversal, symlink rejection, `.git` pruning, batched `OwnerBatch` Git queries, and timing simulation all happen outside `store.lock`. In steady state with no changes, the scan returns with **0 lock acquisitions and 0 writes to `store.json`**.
- **64-op chunks with a 40 ms lock budget**: Only the minimal diff (`Add`, `Refresh`, `Withdraw`) goes to `RegisterWatchBatch`. Each chunk commits at most `WatchBatchCommitSize = 64` operations and checks elapsed lock time every 8 items, yielding `store.lock` as soon as `WatchBatchLockBudget` (40 ms) is reached, flushing audit entries outside the lock, and leaving breathing room for agent hooks. At 1,000 tracked entries, separating leaf items from directory entries inside `UpdateHot` drops overlap checks from quadratic scans to near-zero while keeping P99 lock hold time far below 1 second.
- **Large-list relief across the pipeline**: Expired folders and empty directories under the same policy now fold into a single `ProposalWatchBurial` card per `WatchID` (up to 200 entries per card, expandable with per-entry Keep, committing in 32-item `commitBurialBatch` cold snapshots). `explorer.json` diffs in memory first and writes at most twice per sync instead of once per folder. Calendar queries switched to `ReadCommittedHot()`, and Graveyard gained server-side sorting plus "Load more" pagination past the first 200 entries.

## Wall 2: Why recursive policies turn off Explorer and Finder labels

For top-level policies, FileTomb writes hidden `desktop.ini` files (plus `READONLY` and `SHChangeNotify`) on Windows and native extended attributes (xattr) on macOS and Linux so due dates appear right inside the file manager.

Running that across 300 subdirectories and 1,000 files breaks down fast: hundreds of `desktop.ini` and xattr writes hammer the disk and Spotlight's `mdworker`, and worse, a `desktop.ini` written by FileTomb makes a subfolder look non-empty after its last real file is buried (while a user's custom-icon `desktop.ini` must never be deleted).

We compared keeping labels on the top level against turning labels off for the entire recursive policy and chose the clean boundary in Phase 2 ([`c84620a`](https://github.com/woodfishhhh/obituary/commit/c84620a), [`c423579`](https://github.com/woodfishhhh/obituary/commit/c423579)). Having dates appear on level one and vanish one folder deeper confuses users and leaves cleanup debt behind. **Any policy with `--scope recursive` disables Windows `desktop.ini` and macOS/Linux xattr writes (cleaning up legacy labels if you switch an existing policy to recursive), leaving Calendar, `obit list`, and `obit watch --list` as the single source of truth for due dates.**

Recursive policies stay opt-in (`top-level` remains the default) and ship with three guardrails:

- **Depth 8, 500-item default cap (up to 1,000), and oldest-first sliding window**: A single walk stops at 20,000 directory entries. When candidates exceed `MaxItems`, FileTomb **tracks the oldest-`mtime` batch first**, so a 3,000-file cache still drains wave by wave as older items move to the graveyard, surfacing an `atCap` hint in Settings and `obit doctor` to narrow the tree with `--ignore-dir` or `--only-ext`.
- **Root-only `fsnotify` watch**: Recursive policies place 0 watches on nested subdirectories (watching only the policy root with a 30-second rescan cooldown and 5-minute periodic reconciliation), avoiding Linux `inotify` fd exhaustion and build-storm thrashing.
- **Calendar group capsules**: When four or more items from the same recursive policy land on the same day column, the desktop Calendar collapses them into a single policy capsule (supporting group selection, batch actions, or expansion) alongside per-column render caps.

## Wall 3: The `EmptySince` leaf state machine for empty folders

Phase 3 ([`efe214d`](https://github.com/woodfishhhh/obituary/commit/efe214d)) tackled the second half of Issue #37: removing empty subfolders once they stay empty long enough. Two traps make naive implementations unsafe.

**First, aging timestamps lie.** Burying the last file inside a folder immediately updates that folder's `mtime`, which would reset the timer to zero if you aged by `mtime`, or bury a freshly emptied 6-month-old folder on the spot if you aged by `CreatedAt`.

**Second, bottom-up cascades destroy folder trees.** If one scan could delete a leaf and its newly emptied parents in a single pass, burying one deep cache file could wipe out an entire `2026/Q4/` skeleton at once and bypass per-level human review.

We added `--clean-empty-dirs` as an opt-in flag (recursive scope only, off by default) governed by INV-17 in `docs/invariants.md`: **non-empty subdirectories never enter `st.Items`; only leaf regular files and leaf empty directories are tracked.**

A directory passes `IsCleanableEmptyDir` only when all six checks hold:

1. It is an ordinary directory on the same volume (never a symlink, NTFS junction, reparse point, or mount point), and is neither the policy root nor another watch root.
2. It matches no `IgnoreDirs` rule or static ancestor, and does not enter nested `.git` repositories or worktrees (if the policy root itself sits inside a Git repository, only `.git` entries and Git-tracked files are skipped, so untracked empty subfolders can still be cleaned).
3. It contains zero subdirectories (strictly leaf empty directories only).
4. It contains no `desktop.ini` (protecting custom folder icons and localization; because recursive mode never writes `desktop.ini`, there is zero self-locking).
5. It contains no real files.
6. Any `.DS_Store` or `Thumbs.db` present must be an ordinary regular file with `Nlink == 1`, size at most `1 MiB`, and neither tracked nor exempted in the ledger.

Verified leaf empty directories start aging from **`EmptySince` (the moment they are first continuously observed empty)**. If a new file or subfolder appears before approval, scanning, sweeping, and the in-lock approval check automatically withdraw the entry (`empty-dir-repopulated`). Expired empty leaves wait in the per-policy aggregated approval card; once buried, if the parent folder becomes a new empty leaf, the next scan cycle starts a fresh `EmptySince` timer for it one level at a time. On the burial path, an $O(1)$ `OpenBurialDirectory` verification lets up to 32 verified empty directories commit into a single cold graveyard snapshot.

## Wall 4: Rebuilding POSIX parents without relaxing non-recursive safety

Once empty folders can be buried, a real workflow breaks unless resurrection adapts: on Tuesday, FileTomb buries `sub/a/b/foo.txt`; on Friday, you approve burying the now-empty `sub/a/b`; on Saturday, you resurrect `foo.txt` from Tuesday.

Windows could already recreate missing ordinary parent folders, whereas POSIX (`restore_parents.go`) refused to rebuild any missing parent on macOS and Linux and insisted that every ancestor match its original inode in `b.Parents`. That prevents a tampered record or unmounted volume from creating directories in the wrong place, so loosening it globally was out of the question.

Inspecting `internal/winfs/restore_unix.go` showed that `MkdirRestoreParent` already had `openat(O_NOFOLLOW|O_DIRECTORY)` and `mkdirat` primitives in place; what was missing was a durable anchor proving the missing suffix lived inside an intact, authorized watched root.

In Phase 3 ([`efe214d`](https://github.com/woodfishhhh/obituary/commit/efe214d)), recursive watch burials record an optional `WatchRootID *Identity` (synchronized across the hot codec, cold fingerprint, and `DisallowUnknownFields` summary struct). **Non-recursive and manual burials (`WatchRootID == nil`) retain 100% of the strict full-chain original inode checks untouched.** Recursive burials may rebuild missing parents on POSIX only when all five fail-closed clauses hold:

1. The original policy root still exists on disk and matches `*b.WatchRootID` (blocking directory creation across unmounted external drives).
2. Every missing ancestor suffix had `Reparse == false` at burial time (never rebuilding paths that used to traverse symlinks).
3. Missing depth is at most 8 levels.
4. `VerifyAndOpenRestorePrefix` walks the existing prefix with `openat(O_DIRECTORY|O_NOFOLLOW|O_CLOEXEC)`, verifies every original inode (and `F_GETPATH` on macOS), and hands the pinned directory `fd` directly to the builder, closing any path-reopen TOCTOU gap.
5. Every rebuilt level passes `Guard.ProtectedReason`, `MkdirRestoreParent` verifies same-volume `Serial`, `0755` permissions, and non-root `EEXIST` `Uid` ownership, and `VerifyRestoreParentChainWithRebuilt` re-verifies the entire chain right before the atomic rename.

We also fixed batch and sequential collisions. `Service.Resurrect` now sorts multi-item file restorations in memory topologically (depth ascending, directories before files, ID ascending, while writing results back to callers' original ref slots), so restoring `sub/a/b` and `sub/a/b/foo.txt` together puts the original directory back first and places `foo.txt` straight into it. And if you restore `foo.txt` first (rebuilding `sub/a/b`) and later restore the empty watched grave for `sub/a/b`, `canMergeExistingEmptyDirGrave` verifies the target is an ordinary same-volume directory and the grave is genuinely empty (no real files, no `desktop.ini`), reuses the existing folder, and purges the empty grave shell cleanly instead of leaving an unwanted `(resurrected)` directory.

## Conditional v20 schema upgrade

Ledgers keep zero-surprise backward compatibility: `targetStateVersion` backs up `store.v19-<sha256>.json.bak` (kept for 30 days) and upgrades to v20 only when a ledger actually persists recursive fields (`Scope == "recursive"`, `CleanEmptyDirs`, `MaxDepth > 0`, `MaxItems > 0`, empty-dir items, aggregated watch burials, or `WatchRootID`). Everyone else stays on v18 or v19.

What started as a feature request in Issue #37 ended up paying down batch locking, aggregated approvals, Calendar group capsules, and Graveyard pagination for top-level policies too. All three phases are now on `main` with property-based tests and cross-platform verification; you can opt in today with `obit watch <folder> <lifespan> --scope recursive` (and `--clean-empty-dirs` when empty leaf folders should follow).
