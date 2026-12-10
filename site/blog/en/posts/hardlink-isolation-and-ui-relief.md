---
title: 'How one unrelated hard link froze whole directories: hardlink isolation, batch approval, and desktop UI relief'
description: 'Why did one extra hard link in an unrelated folder block another directory on the same drive from ever entering the graveyard? Starting from that real deadlock, we added HardlinkLocator isolation (6953280), fixed unclickable missing-trusted .obitrules records, built snapshot-scoped Approve All batching, and decluttered Settings and the Calendar board.'
developmentDate: '2026-12-09'
translationKey: hardlink-isolation-and-ui-relief
sequence: 40
draft: false
---

FileTomb enforces a strict safety rule before moving any file into the graveyard or system trash: it verifies the volume serial number and 128-bit file ID through an open handle. If the file has additional hard links elsewhere on the same volume, burying or recycling it through one name breaks or ambiguates the other path, so `FS.Locate` and `FS.Identify` must fail closed with `ErrUnsafe`.

That rule is essential for the hard-linked file itself. In one loop, however, it ended up holding innocent directories hostage.

A user trying to bury an ordinary, single-linked directory A on Windows hit a persistent failure. Directory A contained zero hard links. The culprit was a completely separate tracked file X sitting in a different project elsewhere on the same drive that happened to gain an extra hard link. Because both lived on the same volume, directory A's preflight refused to pass, and automatic registration overlap checks on that drive stalled for the exact same reason.

In [`6953280`](https://github.com/woodfishhhh/obituary/commit/6953280) we isolated unrelated hard-linked entries, and across the surrounding v2.6.0–v2.8.0 changes we cleared four desktop UX bottlenecks that had built up alongside it: stuck `missing-trusted` rule cards, tedious one-by-one proposal approvals, a crowded Settings page, and a rigid Calendar board.

<figure>
  <img src="../../images/hardlink-isolation-and-ui-relief/hardlink-and-batch-approval.en.webp" alt="Diagram of hardlink isolation and snapshot-scoped batch approval: top compares how ErrUnsafe previously bled across same-volume entries versus HardlinkLocator link enumeration and isolation; bottom shows the 4-step Approve All pipeline and four desktop UI improvements" width="1600" height="2072" loading="lazy" decoding="async">
  <figcaption>Isolating unrelated same-volume hard links via HardlinkLocator (top), alongside snapshot-scoped Approve All safety and desktop UI decluttering (bottom).</figcaption>
</figure>

## How one unrelated hard link froze whole directories

Two internal loops triggered the cross-entry blockage:

- During directory A's burial preflight, `preflightContained` scans other active items on the same volume to ensure none of A's descendants holds a later expiry date.
- During automatic registration overlap checks (`Service.checkNew` and `auto.Engine.vetLifespans`), FileTomb likewise walks existing volume items to catch parent/child overlaps.

Whenever an unrelated record X elsewhere on the volume had multiple hard links, calling `FS.Locate` on X returned `ErrUnsafe`. **Instead of checking whether any of X's links actually lived inside directory A, the loop propagated `ErrUnsafe` straight up to directory A's caller.**

Fixing this required keeping our safety invariant untouched: a multiply linked file X itself must never be buried, and if any link of X sits inside directory A (or cannot be verified), directory A must still fail closed. We added an optional `HardlinkLocator` capability in `core/fs` ([`6953280`](https://github.com/woodfishhhh/obituary/commit/6953280)):

1. **Enumerate and re-verify by `FileID` on Windows**: `internal/winfs` implements `LocateHardlinks(id)` using `OpenFileById`, `FindFirstFileNameW` / `FindNextFileNameW`, per-link canonical path and identity checks, and a post-enumeration handle link-count check (`linksAfter == links`) so concurrent link additions during enumeration fail closed.
2. **Isolate outside entries, fail closed on ambiguity**: `preflightHardlinkContained` and `checkNewLookupError` skip X only when every verified hard link lies strictly outside directory A. On POSIX, where volume-wide hardlink enumeration is unavailable, we inspect regular-file link invariants conservatively and keep `walkBurialTree` at commit time rejecting any multi-link descendant inside A.
3. **Zero relaxation on X itself**: Direct burial or sweep of the multiply linked file X continues failing with `ErrUnsafe`.

## Unsticking `missing-trusted` `.obitrules` records

Another dead end lived on the Decisions page: if a user trusted a project's `.obitrules` file and later deleted or moved that project folder, Decisions left behind a card showing raw `missing-trusted`, an empty raw-rules toggle, and a disabled Trust button, with **no way to delete the stale record.**

[`80677f1`](https://github.com/woodfishhhh/obituary/commit/80677f1) fixed both the backend revocation path and the UI:

- `rules.revocationPath` previously assumed the target directory still existed on disk. It now cleans the path and walks up to the nearest surviving ancestor to verify and revoke trust safely (handling trailing separators and short-name aliases without touching sibling trusts).
- `rules.Missing` now feeds consistently into `Summary.DecisionCount` and tray notification fingerprints, all four GUI locales translate `missing-trusted`, `env-override`, and syntax errors, and missing records swap the disabled Trust button for a working **Remove record** action that drops tray and badge counts to zero immediately.

## Snapshot-scoped Approve All: batching without approving unseen proposals

As users accumulated folder policies, containers, and expired subfolders, clicking Approve item by item in Decisions became tedious.

A naive "Approve everything currently pending" button carries an obvious race: **if a background folder scan finishes and queues a brand-new `watch-burial` proposal between the user reading the list and clicking Approve All, a blind batch endpoint would send that newly discovered folder straight to the graveyard without the user ever seeing it.**

`ApproveAllProposals` ([`25313e9`](https://github.com/woodfishhhh/obituary/commit/25313e9)) locks execution strictly to what the user reviewed:

- **Locked to `(ref, fingerprint)` pairs**: The frontend submits the exact references and content fingerprints shown on screen. The backend rejects duplicate refs and runs each item through `ApproveReviewed` with all existing Guard, scope, `IgnoreDirs`, and rule checks. Any proposal created concurrently after the snapshot is never touched.
- **Out-of-scope items excluded automatically**: Graveyard-quota decisions and unavailable-container proposals (when Docker or Podman is down) are skipped from batch approval so they stay open for explicit review.
- **Explicit warning for immediate folder burials**: When the snapshot includes expired `watch-burial` folders that will move straight into the restorable graveyard, a confirmation modal spells out the count and retention window. Partial failures keep already-approved commits intact with per-item reasons, and Explorer labels refresh once after the batch finishes.

## Decluttering Settings and the Calendar board

Alongside those fixes, we cleaned up three everyday rough edges in the desktop window:

- **Five-tab Settings with cross-page deep links ([`e3ee230`](https://github.com/woodfishhhh/obituary/commit/e3ee230))**: Replaced the single long Settings scroll with five tabs (General, Cleanup & policies, Integration, Advanced & AI, About) with keyboard navigation, in-session tab memory, update/legacy-menu dots, and deep links from Notices and Decisions that jump straight to and highlight the relevant card.
- **Calendar column resizing and CJK/ZWJ truncation ([`5c2f1cf`](https://github.com/woodfishhhh/obituary/commit/5c2f1cf), [`fbcf650`](https://github.com/woodfishhhh/obituary/commit/fbcf650))**: Both Upcoming and Graveyard boards now support dragging column borders (`110–480 px` per view, persisted safely in `localStorage`, double-click reset, `Shift+drag` uniform resize) and split long filenames in narrow columns using display-unit budgets and `Intl.Segmenter` grapheme clustering so leading CJK characters and ZWJ emoji sequences stay intact.
- **Same-layout Light/Dark/System mode for Calendar ([`4b8e102`](https://github.com/woodfishhhh/obituary/commit/4b8e102)) and Graveyard stats bar redesign ([`f4ea517`](https://github.com/woodfishhhh/obituary/commit/f4ea517), [`667c331`](https://github.com/woodfishhhh/obituary/commit/667c331))**: Added an obsidian dark palette to the default Calendar look without altering its 8-day board layout, paired with a topbar toggle using View Transitions circular reveal (degrading cleanly under `prefers-reduced-motion`), and split the Graveyard stats bar into zoned KPI metrics and action controls using container queries.

Across hardlink preflight, stale rule cleanup, and batch approvals, the underlying lesson was the same: internal boundaries should never leak onto unrelated user actions as cryptic deadlocks or blind mutations.
