---
title: 'A 100% Blank Windows 11 Tray Slot and a Resident Process Idling for 22 Hours'
description: 'After a normal Windows 11 sign-in reboot, FileTomb left a blank overflow tray slot while its background daemon neither crashed nor ran cleanup for 22 hours. Here is how GetGuiResources USER=4 exposed fyne.io/systray entering nativeLoop without onReady, how TaskbarCreated overwrote icons with Icon=0, and how v2.8.2 fixed it.'
developmentDate: '2026-12-16'
translationKey: windows-tray-boot-race-blank-slot-and-v282
sequence: 44
draft: false
---

FileTomb is a local trash bin and lifespan guard: expired files move to a same-drive graveyard for a 7-day grace period before permanent deletion. On Windows, the resident daemon `obitd.exe --tray` is supervised by a user scheduled task and carries two jobs inside one process: **driving the system tray icon and menu, and running the background filesystem watchers, IPC server, and expiry cleanup loop.**

After a routine Windows 11 reboot, a machine booted into a bizarre state. The taskbar overflow area held a 100% blank transparent tray slot with no tooltip, no context menu, and no double-click response. Worse, Task Manager showed `obitd.exe --tray` still alive—and when checked 22 hours later, it had sat completely idle the entire time without burying a single expired file, while the supervisor still considered the process healthy.

**The icon renderer was fine; a Windows sign-in boot race had dropped `fyne.io/systray` into a silent zombie message loop, and a later `TaskbarCreated` broadcast painted the blank slot on top of it.**

<figure>
  <img src="../../images/windows-tray-boot-race-blank-slot-and-v282/tray-boot-race-architecture.en.webp" alt="Overview of the FileTomb v2.8.2 Windows tray boot-race fix: top compares fyne.io/systray failing NIM_ADD and entering nativeLoop without onReady against the pre-tray Shell_TrayWnd host gate and 5s watchdog; middle shows traySubclassProc swallowing TaskbarCreated for single-writer traySyncer recovery; bottom shows the three review-caught boundaries covering obitd.stop 10s handoff cancellation, LockOSThread with PostThreadMessageW retries, and direct return to supervisor backoff on timeout" width="1560" height="2239" loading="lazy" decoding="async">
  <figcaption>The v2.8.2 Windows tray boot-race fix: taskbar readiness gate and 5s watchdog (top), single-writer TaskbarCreated interception (middle), and handoff/thread shutdown boundaries (bottom).</figcaption>
</figure>

## The forensic clue: a `USER=4` zombie process

Comparing a stalled `obitd.exe --tray` instance against a healthy one pointed straight to Win32 `GetGuiResources` user-object counts before anything else:

- **Healthy resident**: `USER = 11` (the hidden window, cached in-memory `HICON`, native menu handles, and subclass hook).
- **22-hour stalled resident**: `USER = 4` (only the bare `SystrayClass` window and thread message queue—no icon handle, no menu handles).

That single number pinned the failure to the exact handoff inside `internal/tray/desktop_tray.go`. FileTomb launches `r.Run(ctx)`—the background expiry loop, `fsnotify` watcher, and IPC listener—inside the `onReady` callback passed to `systray.Run(onReady, onExit)`.

**If `onReady` never fires, `obitd.exe --tray` stays trapped inside `systray.Run`: it holds the resident lock so the supervisor thinks it is healthy, yet the cleanup loop never starts.**

## Why `fyne.io/systray` skipped `onReady()` and left an empty slot behind

Tracing `fyne.io/systray` v1.12.2 on Windows showed how two behaviors combined into the symptom:

1. **Failed initial `NIM_ADD` skips `systrayReady()` yet still enters `nativeLoop()`**: When `obitd.exe --tray` starts at login milliseconds before `explorer.exe` finishes bringing up the taskbar, `Shell_NotifyIconW(NIM_ADD)` fails. On that error path, `fyne.io/systray` returns early before invoking `systrayReady()`, **skipping `onReady()` silently—and then enters `GetMessageW` (`nativeLoop`) indefinitely.** `r.Run(ctx)` never launches, turning the daemon into a 22-hour zombie.
2. **Later `TaskbarCreated` broadcasts register `Icon=0`**: Seconds later, once `explorer.exe` finishes initializing (or whenever Explorer restarts), Windows broadcasts `TaskbarCreated`. `fyne.io/systray`'s own `WndProc` handles `TaskbarCreated` by calling `NIM_ADD` with an uninitialized `Icon=0`, placing a 100% blank, unresponsive slot in the tray overflow area.

Even after a clean boot, our earlier 2.6.0 fix had left a subtle **dual-writer race** on Explorer restarts. Because `traySubclassProc` forwarded `TaskbarCreated` via `CallWindowProcW(prev, ...)` before notifying `traySyncer`, `fyne.io/systray` still raced to emit an `Icon=0` `NIM_ADD` right ahead of `traySyncer`'s real `HICON` update—capable of overwriting the icon with a blank slot or briefly flashing a tray icon the user had chosen to hide.

## The fix: pre-tray taskbar gate, 5s watchdog, and single-writer subclass interception

In [`eda98150`](https://github.com/woodfishhhh/obituary/commit/eda98150), we closed the race across three layers inside `internal/tray`:

- **Wait for the Explorer taskbar before calling `systray.Run`**: `waitForShellTray` (`internal/tray/icon_sync_windows.go`) checks that `Shell_TrayWnd` and `TrayNotifyWnd` exist and that `Shell_TrayWnd` answers `SendMessageTimeoutW(WM_NULL, SMTO_BLOCK|SMTO_ABORTIFHUNG, 500ms)`. **On a warm desktop this succeeds with zero delay; during a cold sign-in race it polls every 250 ms up to 30 seconds and waits 500 ms to settle before entering `systray.Run`.**
- **5-second readiness watchdog around `systray.Run`**: `runTrayLoop` (`internal/tray/desktop_tray.go`) starts a `trayReadyTimeout = 5s` watchdog guarded by a mutex so `onReady` cannot fire twice or run after abort. If `onReady` fails to fire within 5 seconds (or `ctx` cancels), the watchdog logs the stall and calls `abortUnreadyTray` to break the native loop and exit for retry.
- **Swallow `TaskbarCreated` in `traySubclassProc`**: Whenever `traySyncer` owns the cached in-memory `HICON` (`swallowTaskbar = run.hIcon != 0`), `traySubclassProc` (`internal/tray/click_windows.go`) triggers `traySyncer.notifyTaskbarCreated()` and returns `0` without calling `prev`. `traySyncer` remains the sole writer to `Shell_NotifyIconW`, syncing `NIF_MESSAGE | NIF_ICON | NIF_TIP | NIF_STATE` immediately and settling `1.5 s` later (while checking `ctx.Err()` before any `NIM_ADD` fallback so shutdown never resurrects a deleted icon).

## Three real-world boundaries caught in independent review

Independent review of the initial patch caught three subtle lifecycle and Win32 threading edges that would break real updates or recovery:

1. **Boundary 1: `obitd.stop` 10-second handoff blocked by startup waiting**
   During `obit daemon disable` or self-updates (`obit update --apply`), `stopForHandoff` (`internal/app/daemon_windows.go`) writes `obitd.stop` and waits **at most 10 seconds** for the resident to exit. Because `r.Run(ctx)` has not started yet while `waitForShellTray` is waiting up to 30 seconds (or settling for 500 ms), ignoring `obitd.stop` during that window would stall updates past the 10-second deadline.
   **Fix**: `app.StopRequested(home)` is checked before waiting, on every 250 ms poll tick, and every 100 ms inside `waitShellSettle`, returning `nil` cleanly (`errTrayHostStopped`) before `systray.Run` ever starts.

2. **Boundary 2: `systray.Quit()` alone cannot break an unready `nativeLoop`, and Go goroutine migration breaks `PostThreadMessageW`**
   When `onReady` never ran or `SystrayClass` is not ready yet, `systray.Quit()` alone may not exit `GetMessageW`. Meanwhile, `PostThreadMessageW(WM_QUIT)` fails until the target thread has created its Win32 message queue, and Go's runtime can migrate an unlocked goroutine onto a different OS thread mid-startup.
   **Fix**: `prepareTrayRun()` calls `runtime.LockOSThread()` immediately (paired with `UnlockOSThread()` in an idempotent cleanup closure) and records `mainThreadID` on that pinned thread. `abortUnreadyTray` calls `systray.Quit()` once and then retries `PostMessageW(WM_CLOSE)` and `PostThreadMessageW(WM_QUIT)` every 100 ms (up to 50 attempts) until `runTrayLoop` exits and closes `stopWatch`.

3. **Boundary 3: Direct return to supervisor backoff on timeout**
   If the Explorer taskbar stays absent for the full 30 seconds (such as a headless session or stalled shell), entering `systray.Run` anyway only wastes time spinning up and tearing down a doomed Win32 loop.
   **Fix**: `runTraySession` returns the timeout error straight to the supervisor, letting its existing 60-second backoff and 3-strikes-in-15-minutes budget handle retries cleanly.

## Verification down to pixels and locked Win32 queues

Regression tests in `internal/tray/icon_sync_windows_test.go` and `click_windows_test.go` verify every link in the chain without relying on guesswork:

- **`TestEmbeddedIconHasVisibleNonBlankPixelsAcrossDPISizes`**: Calls `CreateIconFromResourceEx` and `GetDIBits` across six DPI sizes (`16×16` through `48×48`), asserting real non-zero alpha and RGB pixel coverage, zero `GetGuiResources` GDI/USER handle leaks after 100 load/destroy cycles, and zero writes to `%TEMP%`.
- **`TestWaitForShellTrayImmediateDelayedTimeoutAndCancel`**: Covers zero-delay warm-desktop pass-through, delayed taskbar readiness, bounded 30s timeout return, and prompt `obitd.stop` abort during both polling and the settle window.
- **`TestAbortUnreadyTrayBoundedRetryAndThreadPairing`**: Locks a real OS thread, intentionally delays message-queue creation so the first `PostThreadMessageW` fails, and verifies bounded 100 ms retries break `GetMessageW` cleanly with `WM_QUIT` (`0`).

From v2.8.2 onward, neither a sign-in boot race nor an Explorer restart can leave a blank ghost slot in the taskbar or trap `obitd.exe --tray` in a `USER=4` zombie state.
