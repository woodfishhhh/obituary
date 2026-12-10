---
title: 'Shipping for desktop users: COM surrogate locks, Windows 11 tray boot races, and async policy scans'
description: 'Once FileTomb shipped a UAC-free Windows .exe installer for everyday desktop users, real-world machines exposed three concurrency and OS-lifecycle bugs unit tests never hit: DllHost.exe holding filetomb-shell.dll during upgrades, blank Windows 11 tray icons during login boot races, and UI white-screen freezes when adding folder policies on large directory trees.'
developmentDate: '2026-12-06'
translationKey: consumer-installer-tray-async-scan
sequence: 39
draft: false
---

FileTomb attaches expiry countdowns to files and folders. Expired items move into a restorable graveyard for 7 days before final removal, and users who do not want to tag files one by one can attach an automatic policy to whole folders like Downloads or Screenshots.

When FileTomb was mostly installed via CLI, Scoop, or `install.ps1`, users knew how to open a terminal and inspect logs. Starting with v2.1.0 we shipped a graphical Windows installer and a 30-second first-run wizard ([`ec3be1d`](https://github.com/woodfishhhh/obituary/commit/ec3be1d)), putting the app in front of people who double-click an `.exe`, reboot, and never touch a shell.

Real desktop machines immediately surfaced three problems that mock-based unit tests miss: Explorer's COM surrogate locking our shell DLL during upgrades, blank tray slots on Windows 11 login boot races, and frozen windows when adding a policy on a huge folder.

<figure>
  <img src="../../images/consumer-installer-tray-async-scan/installer-tray-async.en.webp" alt="Three desktop reliability fixes: top contrasts Windows 11 tray boot races before and after the in-memory HICON and single-writer traySyncer; middle shows removing synchronous Guard walks from API.mu into the INV-16 async watchScanner; bottom summarizes the UAC-free Inno Setup installer and targeted DllHost.exe release" width="1600" height="1986" loading="lazy" decoding="async">
  <figcaption>Three desktop reliability fixes across v2.1–v2.6: single-writer Win11 tray sync (top), INV-16 non-blocking folder policy scanning (middle), and targeted COM surrogate release across installers (bottom).</figcaption>
</figure>

## 1. UAC-free installer and releasing `filetomb-shell.dll` without killing unrelated processes

To install cleanly without a UAC elevation prompt, we built `FileTomb-Setup-*-windows-amd64.exe` with Inno Setup 6 ([`ec3be1d`](https://github.com/woodfishhhh/obituary/commit/ec3be1d), [`2e0b873`](https://github.com/woodfishhhh/obituary/commit/2e0b873), [`fc82966`](https://github.com/woodfishhhh/obituary/commit/fc82966)):

- It installs per-user into `%LOCALAPPDATA%\Programs\obituary`, writes a UTF-8 `.obituary-install.json` receipt (safe for non-ASCII Windows usernames), keeps full compatibility with `install.ps1` and 1.x layouts, and leaves graveyard and ledger data intact on uninstall.
- Before updating user `PATH`, it checks `RegValueExists` so a read error never wipes existing entries. In-app self-updates recognize Inno Setup receipts as a dedicated `installer` channel, verify SHA-256 against `checksums.txt`, and launch the silent upgrade from a non-reparse temp directory.

Upgrade testing quickly hit a Windows Explorer snag: **if a user had right-clicked even once, Explorer loaded `filetomb-shell.dll` into a COM surrogate (`DllHost.exe`), and that surrogate stayed alive locking the DLL long after the tray exited.**

Killing every `DllHost.exe` is reckless because Windows runs unrelated surrogates for thumbnails and devices. Across Inno Setup, `install.ps1`, Scoop `pre_uninstall`, and manual in-app updates (`internal/update`), we unified one strict filter ([`9a46ef7`](https://github.com/woodfishhhh/obituary/commit/9a46ef7), [`e3c483a`](https://github.com/woodfishhhh/obituary/commit/e3c483a)): match only `DllHost.exe` processes whose command line contains `/Processid:{6E8C4D21-7B3A-4F91-9A52-F11E70B00001}` or `/Processid:{6E8C4D21-7B3A-4F91-9A52-F11E70B00002}` (case-insensitive), releasing only FileTomb's own shell extension without elevated privileges.

In [`e3c483a`](https://github.com/woodfishhhh/obituary/commit/e3c483a) we also closed a subtle diagnostic false positive: because the installer stops the running tray before swapping files, `obitd` previously kept the stale intentional-stop `Reason` around after restarting, causing `obit doctor` to emit a bogus `tray-startup` warning. Both supervised restarts (serialized via `obitd.attempt.lock`) and direct Windows tray starts now clear stale intentional-stop markers once healthy while preserving real crash-budget diagnostics.

## 2. The Windows 11 login boot race: why the tray icon showed up as a blank slot

The second issue only appeared right at desktop login: FileTomb had a space in the Windows 11 notification area, and hovering over it showed the tooltip, **but the icon itself was invisible.**

Tracing `internal/tray` uncovered two root causes ([`9b51ba1`](https://github.com/woodfishhhh/obituary/commit/9b51ba1), [`16069d7`](https://github.com/woodfishhhh/obituary/commit/16069d7)):

1. **Taskbar initialization race**: In the first seconds of Windows 11 login, Explorer's taskbar shell is still coming up. Registering an icon before the tray bar finishes settling can drop the bitmap silently while leaving an empty slot behind.
2. **Temp-file icons and concurrent `Shell_NotifyIconW` writers**: The old code wrote temp `.ico` files into `%TEMP%` via `systray`, while startup icon sync, config visibility reloads, and tooltip updates each called `Shell_NotifyIconW` independently.

We replaced Windows tray icon handling with an in-memory, single-writer state machine (`internal/tray/icon_sync_windows.go`):

- **Single cached in-memory `HICON`**: At startup we decode the embedded ICO at the exact system small-icon dimensions (`SM_CXSMICON` / `SM_CYSMICON`, falling back to `SM_CXICON` or 16 px), create one `HICON` in memory with `CreateIconFromResourceEx`, and destroy it on exit with zero `%TEMP%` writes and zero handle leaks.
- **Strict single-writer `traySyncer`**: Boot retries, `fsnotify` config visibility reloads (armed synchronously before initial read), `TaskbarCreated` broadcasts, and tooltip changes all feed one event loop that pushes atomic `NIF_MESSAGE | NIF_ICON | NIF_TIP | NIF_STATE` updates, falling back from `NIM_MODIFY` to `NIM_ADD` only when `ctx.Err() == nil` so shutdown can never race an icon back onto the taskbar.
- **Bounded retries, zero steady-state polling**: Startup uses three bounded retries (`2s`, `6s`, `15s`) paired with `TaskbarCreated` listener recovery, burning zero background CPU once settled.

## 3. Keeping large-tree folder policies responsive (`INV-16` async scanning)

The third issue came from a real user report (Issue #31): picking a large folder containing tens of thousands of files in Settings froze the window into a white screen, and clicking again out of impatience stacked duplicate mutations and toast floods once the scan finished.

Before [`2b95237`](https://github.com/woodfishhhh/obituary/commit/2b95237), `API.SetWatch*` and `API.UpdateWatch*` held the global `API.mu` lock while running `watch.Reconcile` synchronously. Inside it, `Guard.Check(context.Background())` walked up to 200,000 entries per subfolder looking for `.git` repositories. Every UI request stalled behind `API.mu`, and `SetWatchApproved` incremented `Rev` on duplicate submissions instead of treating unchanged approved configs as idempotent.

In [`2b95237`](https://github.com/woodfishhhh/obituary/commit/2b95237) we split policy persistence from directory scanning and documented the contract as `INV-16` in [the invariants spec](https://github.com/woodfishhhh/obituary/blob/main/docs/invariants.md):

1. **Fast commit under strict lock ordering**: Inside `API.mu`, the handler checks path safety, writes the hot ledger in milliseconds (`SetWatchApproved` is idempotent when policy fields have not changed), enqueues a scan, and returns immediately. Lock ordering stays strictly `API.healthMu -> API.mu -> watchScanner.mu`, with `watchScanner.mu` as a pure leaf lock that never touches disk or calls back into `API.mu`.
2. **Bounded concurrency and generation isolation (`watchScanner`)**: `internal/gui/watch_scan.go` caps concurrent scans at 2 goroutines, deduplicates by `(policyID, rev)` while `scanning` or `ready`, and assigns a monotonic generation `gen` to every run.
3. **No resurrection after removal**: Removing a policy cancels its `context.Context` immediately, propagating cancellation straight into `Guard.CheckContext` (`filepath.WalkDir`). Even inside tight race windows, `RegisterWatchChild` verifies `(ID, Rev, ConsentApproved)` under `store.lock`, and final status writes check `cur.gen == gen` so a deleted policy can never come back.
4. **Stateless rule rechecking**: While auditing concurrent scans we found `auto.Engine.RecheckRules` mutated a cached rule map on the engine struct, creating a data race with foreground sweeps. Making it stateless eliminated the race, locked down by a 2,020-file deep-tree test, a 12-goroutine double-click test, removal-cancellation checks, and randomized `-race` property tests.

Fixing these three pieces together made the desktop app behave the way non-terminal users expect: upgrades swap cleanly without file-in-use prompts, boot login never drops the tray icon, and pointing FileTomb at a massive directory keeps the window responsive.
