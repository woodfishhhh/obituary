---
title: 'When a Windows Path Check Passes on macOS and Fails on \\nas01\\obitd.exe in CI'
description: 'After v2.8.0 shipped to real machines, four subtle edge cases surfaced: a spaceless malformed UNC path slipped through a 6-argument Windows autostart fast path, one failing check trapped Settings on an infinite loading skeleton, unplugged external drives left dead cards with zero actions, and SpaceRadarModal clipped its footer on short screens. Here is how we traced and fixed all four in v2.8.1.'
developmentDate: '2026-12-15'
translationKey: windows-run-path-trap-and-v281-fixes
sequence: 43
draft: false
---

FileTomb is a local trash bin and lifespan guard for temporary files and AI coding agent clutter: expired items move to a same-drive graveyard for a 7-day grace window before permanent purge, managed through the `obit` CLI, a desktop window, and a system tray daemon.

To avoid ever overwriting a user-edited or third-party Windows `Run` registry value, FileTomb inspects existing autostart commands and touches them only if it can prove ownership. While fixing a real-machine bug where legacy unquoted paths containing spaces failed ownership checks, our unit tests passed completely on macOS and then failed immediately on Windows CI against a single unexpected input:

```text
\\nas01\\obitd.exe --tray --home C:\Users\demo\Data --config-dir C:\Users\demo\Cfg
```

Notice the empty share name between `nas01` and `obitd.exe`. That string is not a valid Windows UNC path and had to be rejected. **The bug was split validation: because `\\nas01\\obitd.exe` contains no spaces, it split into 6 arguments and sailed through a loose fast path instead of hitting the strict unquoted validator.**

Tracking down that CI failure kicked off a sweep of the other post-v2.8.0 rough edges reported on real machines: a Settings page stuck on a loading skeleton whenever a single probe errored, dead diagnostic cards with no buttons for unplugged drives, and a Space Radar modal that clipped its footer actions on compact screens.

<figure>
  <img src="../../images/windows-run-path-trap-and-v281-fixes/run-path-and-v281-fixes.en.webp" alt="Overview of the FileTomb v2.8.1 fixes: top compares the split 6-arg Windows Run fast path vs the unified pure-Go validation gate; middle shows per-check Settings fault isolation in Go and React; bottom shows real-time locked absence checks for missing drives and SpaceRadarModal viewport clamping" width="1560" height="2164" loading="lazy" decoding="async">
  <figcaption>The v2.8.1 fixes: unified Windows Run ownership validation (top), fault-isolated Settings probes (middle), and safe missing-drive dismissal plus Space Radar viewport fixes (bottom).</figcaption>
</figure>

## Why `\\nas01\\obitd.exe` passed on macOS and broke on Windows CI

**Relying on OS-specific `DecomposeCommandLine` and `filepath.IsAbs` hid a gap where the 6-argument fast path never checked UNC structure or traversal segments.**

Originally, `PlanAutostart` recognized only cleanly quoted 6-argument commands: `"<daemon>" --tray --home "<home>" --config-dir "<cfg>"`. Older installations that wrote unquoted paths containing spaces (such as `C:\Program Files\FileTomb\obitd.exe`) split into more than 6 tokens, so FileTomb refused to read or toggle autostart with `preserving unowned Run value`.

In [`857c5ed`](https://github.com/woodfishhhh/obituary/commit/857c5ed) and [`baa8272`](https://github.com/woodfishhhh/obituary/commit/baa8272), we added `ownedUnquotedWindowsStartup` with strict segment rules for unquoted entries:

- The executable prefix must match the installation's canonical daemon path (`sameWindowsExePath`), blocking multi-binary wrappers like `C:\Tools\launcher.js FileTomb\obitd.exe` or `powershell ... obitd.exe`.
- Drive-letter paths cannot carry extra colons, illegal characters, empty segments, or `.` / `..` traversal (such as `C:\Program Files\Evil\..\..\obitd.exe`).
- UNC paths must contain at least server, share, and `obitd.exe`, with no whitespace in server or share names.

All unit and property tests passed on macOS. On Windows CI, our 400-trial property test failed on `\\nas01\\obitd.exe` and `C:\Evil\..\..\obitd.exe`. Two factors masked the flaw locally:

1. **Spaceless malformed commands still yield 6 arguments**: Neither `\\nas01\\obitd.exe` nor `C:\Evil\..\..\obitd.exe` contains spaces, so Win32 `CommandLineToArgvW` returned `len(args) == 6` and routed both straight into the 6-argument fast path, completely bypassing `ownedUnquotedWindowsStartup`.
2. **Host-OS `filepath.IsAbs` diverged between macOS and Windows**: The old fast path checked `filepath.IsAbs(args[0]) && strings.EqualFold(filepath.Base(args[0]), "obitd.exe")`. On macOS, `filepath.IsAbs` returned `false` for Windows backslashes, pushing those test cases into the strict fallback; on Windows, it returned `true` and accepted them.

[`f7f567b`](https://github.com/woodfishhhh/obituary/commit/f7f567b) closed the gap across all platforms:

- **Pure-Go Windows argv splitting**: `splitWindowsCommandLine` in `internal/app/autostart_windows_match.go` parses quotes and backslash escapes identically on macOS, Linux, and Windows.
- **One unified path gate**: `ownedWindowsStartupWithArgs` enforces `isValidWindowsDaemonPath(args[0])` on both the 6-argument branch and the unquoted fallback.
- **Cross-platform 400-trial property tests**: `TestOwnedWindowsStartupProperties` exercises the full gate (both 6-argument and unquoted shapes) against empty-share UNC paths, quoted space-UNC hosts, `..` traversals, and wrapper binaries on every OS.

## How one broken autostart probe froze the entire Settings page

**Running five system inspections inside one unisolated RPC and treating any missing payload as "still loading" turned a single registry error into an infinite skeleton screen.**

When that Windows `Run` check errored before the fix, opening Settings did not display an error message. Instead, the whole Settings page sat frozen on a grey loading skeleton, locking users out of Appearance, Cleanup & policies, and Advanced & AI too.

Tracing `internal/gui/settings.go` and `Settings.tsx` ([`857c5ed`](https://github.com/woodfishhhh/obituary/commit/857c5ed), [`baa8272`](https://github.com/woodfishhhh/obituary/commit/baa8272)) exposed two coupled bugs:

1. **All-or-nothing backend aggregation**: `(*API).Settings()` inspected the context menu, autostart, Start menu shortcut, desktop shortcut, and pause status sequentially. If any single inspection returned an error, the whole method aborted with `Settings{}, err`.
2. **Silent error swallowing in React**: `Settings.tsx` destructured only `{ data }` from `useLoad(() => Promise.all([api.Settings(), api.Watches()]))` and rendered `<Skeleton />` whenever `!data`. A failed request never cleared `!data`, so the skeleton stayed forever.

We separated per-control diagnostics from page availability:

- **Isolated backend probes**: `inspectContextMenuSetting`, `inspectAutostartSetting`, `inspectShortcutSetting`, and `inspectPausedSetting` catch individual failures and populate optional `*Error` fields (`autostartError`, `contextMenuError`, `startMenuError`, `desktopShortcutError`, `pausedError`) while keeping `corefs.ErrUnsupported` silent.
- **Explicit loading vs. error vs. unknown UI states**: `Settings.tsx` renders `<Skeleton />` only while `loading && !data`, shows an alert banner with a Retry button if reading settings fails, and disables the Pause toggle with "Automatic clean-up state unknown" when `pausedError` is set instead of falsely claiming automatic cleanup is active.

## Clearing dead diagnostic cards when an external drive or grave vanishes

**Unplugging an external drive or deleting a partition left an unverifiable pending record with both `canForcePurge` and `canResurrect` set to `false`, giving users a warning card with zero action buttons.**

FileTomb stores graves on the same volume as the original files (a hidden `.obituary` directory on non-home drives). Under our safety rules, background reaping never drops ledger entries just because a volume is unreachable, since a user might simply have unplugged a USB drive temporarily.

However, `DiagnosePendingGraves` previously lacked a category for missing disks or deleted grave directories. If a partition was deleted or an external drive was retired permanently, `RecoveryDiagnosticsCard` rendered a stuck warning card with no buttons and kept the Decisions and tray badges permanently non-zero.

[`b015633`](https://github.com/woodfishhhh/obituary/commit/b015633) and [`22178e4`](https://github.com/woodfishhhh/obituary/commit/22178e4) separated temporary disconnection from verified dismissal:

- **Distinct `volume` vs. `grave` classification**: Missing checks match `os.ErrNotExist`, `corefs.ErrNotFound`, and four Win32 volume/path errors (`ERROR_FILE_NOT_FOUND`, `ERROR_PATH_NOT_FOUND`, `ERROR_INVALID_DRIVE`, `ERROR_DEV_NOT_EXIST`) while keeping `ERROR_ACCESS_DENIED` as a retryable failure. The UI tells users clearly: if a removable drive was only unplugged, plug it back in and click **Refresh status**; otherwise confirm permanent removal.
- **Real-time absence proof under `graveyard.lock`**: Calling `DismissMissingGrave` re-runs `os.Lstat`, `FS.RealPath`, and `FS.Identify` inside the graveyard lock. **If the drive was plugged back in or any live file remains, dismissal fails immediately with `ErrUnsafe`.** Only after confirming the target root (including all burials and pending cleanups under that volume) or single grave directory is absent on disk does FileTomb remove the stale record and align `HasPendingManifests` so badge counts drop to zero.
- **Non-empty fallback actions**: Any diagnostic card without specialized purge/resurrect/dismiss buttons now shows plain-language guidance and a **Refresh status** button rather than an empty action row.

## Fixing Space Radar footer clipping on short viewports and its review regressions

**Locking `min-height: 160px` on the modal list pushed `SpaceRadarModal`'s bottom action bar outside short or scaled viewports.**

Space Radar scans Downloads, Desktop, Screenshots, detected app receive folders, and optional `%TEMP%` files in read-only mode. On laptops using 125%-150% DPI scaling or windows under `560px` tall, a tall header plus a rigid list minimum height pushed the bottom action buttons right off the bottom edge of the dialog.

[`7c64584`](https://github.com/woodfishhhh/obituary/commit/7c64584) compacted the header into a single flex-wrap row, raised the dialog height clamp to `min(90vh, 760px)`, and moved `min-height: 160px` behind a `min-height: 620px` media query so short windows keep `min-height: 0` scrolling with pinned footer actions.

A follow-up pass in [`8dd70c7`](https://github.com/woodfishhhh/obituary/commit/8dd70c7) caught three subtle regressions introduced by that layout edit:

- Removing `.radar-icon-btn` overrides restored the shared `Button` `kind="ghost"` styling that had accidentally lost its transparent hover rules.
- Wiring `useId()` and `aria-describedby` connected the screen-reader hint to the `%TEMP%` checkbox.
- Suppressing the header summary pill and timing metadata whenever `scanError` is set stopped the modal from displaying a misleading "0 items" badge after a failed scan.

None of these four bugs looked related at first glance, yet all of them shared the same pattern: a boundary check that trusted host defaults or a global wrapper too far, letting one local edge case leak across the UI or across platforms. Putting pure-Go validation, per-probe fault isolation, locked absence proofs, and flex-shrink constraints right at each boundary keeps those surprises contained where they belong.
