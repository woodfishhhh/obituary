# Window, tray and context menu

Resurrect files, approve proposals and change settings without the command line.

## What each of the three platforms has

The window, the tray and desktop notifications exist on Windows, macOS and Ubuntu 24.04. The Ubuntu 24.04 desktop edition is a preview for now; other Linux distributions have no desktop edition and use the command line.

| | Windows | macOS | Ubuntu 24.04 |
| --- | --- | --- | --- |
| Window | `obit-gui.exe`, x64 only | `FileTomb.app` (migrates smoothly from legacy `Obituary.app`), universal for Intel and Apple silicon | a `.deb` package, amd64 only |
| Tray | notification area | menu bar | tray, needs a desktop that provides StatusNotifierItem |
| Tray at login | on by default after `obit init` | switch in Settings | switch in Settings |
| Expiry check | resident tray process | LaunchAgent | systemd |
| Desktop notifications | yes | yes | yes |
| Context menu | in Explorer | Finder: Quick Actions | Nautilus: Scripts · Dolphin |
| Date tags | yes | Finder | Dolphin |
| Recycle Bin mode | yes | yes (macOS Trash) | yes |
| Installed with | the `.exe` installer, install script, Scoop, WinGet or the archive | the universal DMG (`FileTomb-<version>-darwin-universal.dmg`) | the `.deb` |
| First opening | a browser-downloaded `.exe` installer or archive may meet a SmartScreen warning | needs manual approval, see [below](#first-opening-an-unsigned-app) | opens directly |
| Requirements | the WebView2 runtime | 1.6.0 needs macOS 26, fixed in 1.6.1 | GTK 3 and WebKitGTK 4.1, installed by apt |

Windows starts the tray with a scheduled task at sign-in, macOS uses a user LaunchAgent, and Linux uses a user systemd service in a graphical session. After a crash the system waits 60 seconds before restarting; after the third crash in 15 minutes, it stops trying.

With desktop supervision enabled, the tray handles expiries as they occur and an independent job checks once an hour. Without tray supervision for this data directory, the job runs every five minutes.

On Windows, an old scheduled task is migrated only if it matches the one FileTomb created for this installation. Its original definition is saved for rollback; modified or disabled tasks stay as they are.

## macOS app and menu bar icon

Download the universal DMG (`FileTomb-<version>-darwin-universal.dmg`) and `checksums.txt` from the release page, check the SHA-256, open the DMG, and drag `FileTomb.app` onto the `Applications` shortcut inside (or into `~/Applications`; upgrades migrate cleanly from legacy `Obituary.app` and legacy LaunchAgent labels), eject the DMG, and open the app from Applications. Drag it out first because the login startup entry records where the app lives; if opened directly from `/Volumes/` or a read-only macOS App Translocation path, the health banner prompts you to move it into `/Applications` or `~/Applications` before enabling startup or in-app updates.

The app contains the window, the menu bar icon, and matching `obit` and `obitd` programs. The menu bar displays a lightweight pending badge (`· N`) when items need attention, and clicking a macOS notification jumps directly to the matching page in `FileTomb.app` (Expiring, Decisions, or Graveyard). Turning on "Start the tray at sign-in" in Settings installs FileTomb's own user LaunchAgent; if the background item is turned off in System Settings → General → Login Items & Extensions, FileTomb logs the reason to `obitd.log`, falls back to running the menu bar guard directly for the current session, and distinguishes "Login Item disabled" from "process stopped" in Protection Health.

In-app atomic updates (verifying DMG SHA-256 with automatic rollback on failure) require the current user to have write permission on the app's parent folder: administrator accounts can update directly in `/Applications/FileTomb.app`, while standard (non-admin) accounts should place the app in `~/Applications/FileTomb.app`. When Finder Quick Actions are installed, self-update also refreshes their `.workflow` paths automatically in your current UI language.

- **Finder Quick Actions and TCC permissions**: the right-click integration registers native Finder Quick Actions (`com.apple.Automator.quickAction`), refreshes the macOS services cache automatically, and shows a completion notification. When macOS TCC restricts Desktop, Downloads, Documents, or removable volumes, Space Radar and `obit doctor` highlight the blocked folders and offer a direct shortcut to System Settings → Privacy & Security.
- **Terminal CLI (`obit`)**: the bundled `obit` binary is not placed on `PATH` and FileTomb never edits `.zshrc`; Settings → About provides a one-click copyable `ln -sf` command to symlink it into `~/.local/bin/obit`.

Install the independent expiry job with `obit daemon enable`. Closing the window or the menu bar icon does not disable it.

Removing `FileTomb.app` leaves your data in `~/Library/Application Support/obituary/` by default: `store.json` is the ledger, `config.toml` holds your settings, and `graveyard/` holds files buried on that volume.

### First opening an unsigned app

The release has no Developer ID signature and is not notarized, so macOS stops it the first time. After making sure the download came from a trusted release page and checking the SHA-256, open it normally once. If the system says it cannot verify the developer, open System Settings, then Privacy & Security, find FileTomb at the bottom of the page, choose Open Anyway, confirm once more, and open the app again. Do not turn off Gatekeeper globally for this, and do not clear the quarantine attribute recursively. If the system reports that the app is damaged or contains malware, or a company policy forbids opening it, stop there.

### 1.6.0 needs macOS 26

The macOS window in 1.6.0 needs macOS 26. On macOS 15 and earlier the system says the app is not compatible with this version, and it does not open. This is fixed in 1.6.1.

## Ubuntu 24.04 (amd64)

Download the desktop package `obituary_<version>_linux_amd64.deb` and `checksums.txt` from the release page. From the download directory, run the commands below, replacing `VERSION` with the version you downloaded; the package is installed only if the check succeeds:

```bash
file=obituary_VERSION_linux_amd64.deb
grep -F "  $file" checksums.txt | sha256sum --check --strict - && sudo apt install "./$file"
```

Afterwards open FileTomb from the application list. The window uses GTK 3 and WebKitGTK 4.1, and apt installs them with the package. The programs live in `/usr/libexec/obituary/`, which is not on your PATH; to use `obit` in a terminal, install the command line separately with the install script.

The tray needs a desktop that provides StatusNotifierItem, and GNOME does not by default. There you open the same window from the application list, with no extension, but there is no tray icon. On desktops that send StatusNotifierItem `Activate` (such as KDE), left-clicking the tray icon opens the window directly and right-clicking opens the menu. To have the tray appear at your next login, turn on "Start the tray at sign-in" in Settings; turning it off deletes the startup entry FileTomb wrote. For uninstalling, see [Uninstall](./uninstall).

## The Windows tray

`obit init` starts a tray icon at login. The tray loads its icon in memory without writing temporary files to `%TEMP%`, waits for the Explorer taskbar to become ready at sign-in, and uses single-writer synchronization across Explorer restarts so Windows 10/11 boot races never leave a blank placeholder icon or stalled background startup. Double-click the tray icon to open or focus the small window directly, and right-click it to open the tray menu. Its menu has:

- recent burials (click one to resurrect it);
- items due within 24 hours;
- Space Checkup (jumps straight to Space Radar in the window, `--page radar`);
- pause / resume automatic cleanup;
- Open FileTomb (the small window; a notification explains when `obit-gui.exe` is not next to `obitd.exe`);
- Quit (the scheduled task keeps working).

## The Windows window

`obit-gui.exe` has five top-level pages: Expiring, Graveyard, For you, Settings and Logs. "FileTomb" in Start, the desktop shortcut, double-clicking the tray icon and "Open FileTomb" in the tray menu all open it. On a fresh install, a 30-second onboarding wizard pre-checks the right-click menu, login tray autostart and a 30-day Downloads policy (plus optional 14-day Desktop policy); existing users are skipped automatically.

- **Five-tab Settings with deep-link routing**: Settings is organized into five category tabs (General, Cleanup & policies, Integration, Advanced & AI, and About), supporting keyboard navigation, in-session tab memory, update and legacy-menu indicator dots, and deep links from Notices and Decisions that jump to and highlight the target section. System checks (context menu, autostart, shortcuts, and pause status) are fault-isolated so a single inspection failure shows an inline warning without stalling Settings on a loading skeleton (with an explicit Retry prompt on read failure and a disabled "state unknown" Pause switch if pause inspection fails), while legacy unquoted Windows `Run` autostart entries containing spaces are recognized and normalized on toggle.
- **Space Radar checkup**: open the strictly read-only, bounded **Space Radar** (3s timeout / 5,000-entry cap) from the home view, empty states, onboarding finish card, Graveyard bar, or tray menu (`--page radar`). The modal keeps the scan list scrollable without clipping footer actions on compact or scaled viewports and hides summary counts on scan errors. It scans Downloads, Desktop, Screenshots, detected app receive folders (WeChat 3.x/4.x monthly folders, QQ `FileRecv`, screen `Captures`, Telegram Desktop, and Feishu/Lark, strictly excluding chat databases and caches), likely extracted original archives beside unpacked folders, and opt-in 7-day stale `%TEMP%` items while honoring approved folder filters, letting you set a 7-day lifespan or bury items to the 7-day recoverable graveyard in one click.
- **Resident self-heal diagnostics**: stays invisible when healthy, and surfaces a compact first-screen banner with a single recovery dialog if the daemon stops, autostart or tray is disabled, watched folders go missing, or the graveyard hits storage, permission, or ledger warnings, offering safe one-click fixes without deleting personal files or graves.
- **Automatic registration**: the home page's top bar says "Auto registration: off" or "on"; click it to open Settings → Advanced & AI. Both the top of For you and Settings switch it: Off (the default: only what agents and you register goes in), Tiered, Fully automatic and Ask about everything; see [What goes in](./auto-register). What went in without asking is listed further down under Handled automatically, each with one-click Undo (the countdown stops, it stays where it is) and Keep longer.
- **Non-blocking background folder scans & opt-in recursive scope**: adding a folder policy on a large directory tree commits immediately under Settings → Cleanup & policies and scans in the background with live progress without freezing the window (cancelling immediately if the policy is removed). Switch a policy to **Recursive subfolders** when nested files need independent lifespans (configurable depth 1–8 and cap 1–1000, plus optional **Clean empty folders** that protects `desktop.ini` custom icons; Explorer/Finder labels stay disabled), with clear badges and guidance when depth or cap limits are reached.
- **Burials that failed and missing-disk cleanup**: items that were due but could not be buried (another program holding a file open, say) are listed under "Burials that failed" on For you, with the reason and when it is tried next. FileTomb tries again after a while, waiting longer each time, and after repeated failures it stops and waits for you: Retry buries it again now, Stop tracking leaves it where it is. When a removable drive is unplugged or a graveyard directory no longer exists on disk, For you and Graveyard show a **Missing disk or grave** card: plug a temporarily unplugged drive back in and click **Refresh status** to recover automatically, or click **Confirm disk removed & clear record** only when the drive or directory is permanently gone (FileTomb re-verifies absence on disk under lock before removing the stale record).
- **Graveyard stats bar, capacity limit, pagination and Monthly Review**: the Graveyard stats bar separates KPI metrics from action buttons to adapt cleanly to narrow and sidebar windows, supports server-sorted "Load more" pagination beyond the first 200 graves, and includes the pure-local, zero-network redacted **Monthly Review** and **Space Freed** summary card (exportable as SVG/PNG or plain-text summary with zero file names or paths). Under Settings → Cleanup & policies you can set a graveyard capacity limit (presets or a custom size); lowering the limit previews which graves will be purged and asks for confirmation first. When a limit is active, Graveyard shows a usage bar, and any single item larger than the limit stays in place under For you so you can permanently delete, extend, stop tracking, or raise the limit.
- **Aggregated folder-burial cards and Approve all**: expired folders or empty directories under the same folder policy fold into one per-policy review card (showing empty-folder/file counts and size, expandable with per-entry "Keep", committing up to 200 entries per card). When two or more approvable proposals are waiting under For you → Proposals (including expired folder burial proposals, excluding oversized quota items and unavailable containers), an "Approve all" button appears on the right of the section header: a confirmation dialog lists the reviewed snapshot and highlights how many expired folders will move to the graveyard immediately (recoverable within the retention period), approves only that snapshot item by item through all safety checks, and reports any partial failures clearly while keeping succeeded items committed.
- **Containers and `.obitrules` trust management**: while Docker or Podman is not running, Approve on that engine's container proposal is unavailable and the card says why; approve it once the engine is up. Trusting a `.obitrules` file trusts exactly the version shown in the window; if a previously trusted `.obitrules` file has since been removed from disk ("File removed"), click **Remove record** on the card to clean up the stale record safely and clear the Decisions/tray attention badge at once.
- **Resurrection and four interface languages**: after resurrecting an item, the toast offers "Open folder" to reveal it in Explorer. The interface supports English (`en`), Simplified Chinese (`zh-CN`), Traditional Chinese (`zh-TW`) and Japanese (`ja`); the window, tray and context menu follow `[ui] language` in `config.toml` (`auto` follows the system language), or can be switched under Settings → General.
- It needs the WebView2 runtime (built into Windows 11 and present on most Windows 10 machines) and is x64 only.

### Updates

Install a newer stable release from Settings → About. FileTomb closes the window and the running tray, updates through the original graphical `.exe` installer, Scoop, WinGet or script channel, then attempts to restore the tray and reopen the window. Failures and log paths are shown on the same page.

A copy you unpacked yourself updates in place too, and its button reads "Download and restart to update". FileTomb downloads the release from GitHub (from the mainland China mirror when GitHub does not answer within ten seconds), checks its SHA-256, and only then closes the window and replaces FileTomb's own programs in that folder (`obit`, `obitd`, `obit-gui`, and `filetomb-shell.dll`). Every other file in the folder stays as it is, and PATH and the Start menu are not touched. The previous programs wait for a day in a hidden `.obituary-update-…` folder in the same place, then go to the graveyard, where they can still be resurrected; if any step fails, including a new `obit` that does not start, the previous version is put back. This needs a stable release (not a development build), every program of the release in the folder as a plain file, and a folder the current user can write to without administrator rights. When one of these does not hold, the page says which, and you can still download a replacement from the release page. From a terminal, `obit update --apply` does the same. "What changed" shows the notes in the window's language, in English when there is no translation.

### Eight looks

Switch under Settings → General → Appearance. It changes only how the window looks on this computer, at once. The default **Calendar** look supports a same-layout **Light / Dark / System** color mode toggle next to the topbar refresh button (with a smooth circular reveal respecting `prefers-reduced-motion`) and a 3-state selector in Appearance settings; the other seven looks keep their fixed palettes.

| Look | What it is |
|---|---|
| Calendar | A column per day; each file sits on the day it is buried or cremated. Drag it to a later day to extend it, or click a day header to select all items for that day and extend, bury, resurrect, or permanently purge them in a batch from the bottom capsule bar (with separate confirmations for burial and permanent purge). Four or more items from the same recursive policy in one column collapse into a policy group capsule (supporting group selection, batch actions, or expansion) alongside per-column render caps so 500–1,000 items stay smooth. Drag column edge handles to resize column widths independently (110–480 px, saved per view), double-click to reset a column, `Shift+drag` to resize all columns together, or `Shift+double-click` to reset all; widened columns reveal full filenames while narrow columns preserve prefixes, extensions, and ZWJ emoji without clipping leading CJK characters. |
| One line | One line of input, all from the keyboard: find a file, press Enter to resurrect or extend. |
| Tunnel | A 3D tunnel of time: the closer, the sooner it expires. Scroll to move through time. |
| Vigil | Dark, with a lamp for each file; the dimmer the lamp, the sooner it expires. |
| Notices | A newspaper's obituary page: serif columns, a stamp when you resurrect. |
| Horizon | Tracked files above the ground, the graveyard below. |
| Mica | Native Windows 11 feel with a sidebar. |
| Night | Quiet dark theme with a top bar. |

## Context menu

`obit init` installs the Explorer context menu by default (for the current user only). Right-click a file or folder, choose "Add to FileTomb", then:

- **1 day / 7 days / 30 days**: buried when the time is up; use it as usual until then;
- **Spare (Keep forever)**: cancels the active countdown and protects the file from folder-policy cleanup;
- **Bury now (recoverable)**: into the graveyard right away, restorable during the retention period (7 days by default).

Select many files and add them at once. A notification says how many went in, when they will be buried, and how many failed. On Windows 11 with Developer Mode enabled, `obit init` registers the top-level "FileTomb" entry directly in the modern context menu without administrator privileges (covering both selected files/folders and folder backgrounds, while automatically clearing duplicate classic entries). When Developer Mode is off, it falls back cleanly to the classic menu ("Show more options", or Shift+right-click), and Settings includes a one-click shortcut to Windows Developer settings so you can enable it and refresh. `obit init --dry-run` lists every entry and its command, and `obit doctor` checks that it is installed correctly.

If all Explorer menu labels are in another supported language after an upgrade, the menu still works. `obit doctor` reports this as information (`installation: label-language-mismatch` in JSON). Run `obit init --context-menu --yes` to switch the labels to the current interface language.

Use Quick Actions in Finder or Scripts → FileTomb in Nautilus. Dolphin passes the same target for empty space and a single selected folder, so neither offers FileTomb actions. In Dolphin, the FileTomb submenu appears for a file or a multiple selection, and a folder policy requires at least two selected folders. For a single selected folder, use the CLI or Nautilus. Run `obit init --context-menu --yes` to update an existing menu.

## Icons and menus

`obit init` sets all of these up by default, and each has a switch under Settings → Integration → Icons and menus:

| Switch | What it covers |
|---|---|
| Tray icon | FileTomb in the notification area; hidden, cleanup keeps running |
| Taskbar icon | Whether the window takes a taskbar slot while open |
| Start menu | "FileTomb" in Start |
| Desktop shortcut | "FileTomb" on the desktop |
| Context menu | The "Add to FileTomb" menu in Explorer |

To skip them at install time, add `obit init --no-context-menu` to leave out the context menu or `--no-shortcuts` to leave out the Start menu and desktop shortcuts. The same options apply when you uninstall: `obit init --uninstall --no-shortcuts` leaves the existing shortcuts in place and removes the rest as usual, and `--no-context-menu` does the same for the context menu.

Burial dates shown in Explorer are covered in [Folder policies](./folder-policies#dates-in-explorer).
