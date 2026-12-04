# Installing FileTomb

[中文](install.md) · [Home](../README.md) · [Website](https://filetomb.woodfish.site)

> **Compatibility note:** FileTomb (formerly Obituary) keeps the `obit` / `obitd` CLI, subcommands, flags, `.obitrules`, `.obit/`, data and config paths (`%LOCALAPPDATA%\obituary` / `%APPDATA%\obituary`), `OBIT_*` environment variables, and `obit_*` MCP tools 100% compatible with 1.x. Scoop and Homebrew keep the `obituary` package name for 1.x compatibility; WinGet uses `woodfishhhh.FileTomb`.

The easiest way is to let your agent install it: send it the sentence from the README. This page is for installing by hand.

FileTomb runs on Windows 10 / 11, macOS and Linux (x64 and ARM64). The Windows small window uses WebView2.

| | Windows | macOS | Linux |
|---|---|---|---|
| Install with | Graphical installer `FileTomb-Setup-<version>-windows-amd64.exe` (no admin needed), Scoop (`obituary`), WinGet (`winget install woodfishhhh.FileTomb`), the `install.ps1` script | Universal DMG `FileTomb-<version>-darwin-universal.dmg` (`FileTomb.app`), Homebrew (`woodfishhhh/tap/obituary`), the `install.sh` script | the `install.sh` script |
| Expiry checks | resident tray process, Task Scheduler as a fallback | user launchd agent | `systemd --user` timer; a user crontab without systemd |
| CLI, graveyard and resurrection, automatic registration (optional), delete guard, agent integration (hooks, Skill, MCP), Docker / Podman / nerdctl containers, folder policies | yes | yes | yes |
| Tray, small window, Start menu and desktop shortcuts | yes | Window and menu bar tray on macOS (universal DMG) | Window and tray on Ubuntu 24.04 amd64 (`.deb`); CLI on other distros |
| Context menu and burial dates in the file manager | Explorer (Win11 top-level menu in Developer Mode without UAC; classic fallback) | Finder: Quick Actions, Date tags | Nautilus: Scripts · Dolphin: menu, Date tags |
| Recycle Bin mode | yes | yes (macOS Trash) | yes |

With desktop supervision enabled, the tray handles expiries as they occur and an independent job checks once an hour. Editions without a tray check every five minutes.

## 1. Install the programs

On macOS you can use Homebrew: `brew install --cask woodfishhhh/tap/obituary`.

On macOS / Linux you can also download and read the install script, then run it:

```bash
curl -fsSL https://raw.githubusercontent.com/woodfishhhh/obituary/main/install.sh -o install.sh
bash install.sh
```

The script installs the latest release by default (`--version <version>` picks another). The archive downloads in four parts at once (some routes cap the speed of each connection) and falls back to one connection when that does not work. It verifies SHA-256, installs `obit` and `obitd` into `~/.local/bin`, and prints PATH instructions. Use `--install-dir` for another directory and `--dry-run` for a preview. In mainland China, use `https://cn.obituary.woodfish.site/install.sh` and add `--mirror cn`.

On first use in macOS, run `obit --version` and `obitd --help`. If Gatekeeper asks for approval, open System Settings → Privacy & Security, choose Open Anyway for each executable whose source you verified, then retry the command.

In WSL, keep projects and agent configuration on the native Linux filesystem, for example under `~/projects`. DrvFS mounts such as `/mnt/c` may not support the safe renames needed for installation. Use only the Windows edition of FileTomb to mark, bury or restore files on those mounts.

In Docker, if the container’s overlayfs cannot provide persistent file identities, `obit mark` refuses to register the file and leaves it in place. For lifespans and restoration, keep the files and the FileTomb data directory on a volume or bind mount backed by a filesystem such as ext4 that provides persistent identities.

On Windows, pick any of the four options:

1. **Graphical `.exe` installer (easiest for desktop users)**: download `FileTomb-Setup-<version>-windows-amd64.exe` from [GitHub Releases](https://github.com/woodfishhhh/obituary/releases) and double-click to run the bilingual (Chinese / English) setup wizard. It installs per-user without administrator rights into `%LOCALAPPDATA%\Programs\obituary` (100% compatible with `install.ps1` and 1.x upgrades), adds the directory to your user `PATH`, creates a Start menu shortcut and registers a standard Windows Apps & Features uninstaller. When setup finishes, it launches the tray and opens a 30-second first-run setup wizard (existing users with data, config or folder policies are skipped automatically). Uninstalling from Windows Settings keeps your graveyard data by default.

2. **Package managers or install script**:

```powershell
# Scoop (keeps the obituary package name for 1.x compatibility)
scoop bucket add obituary https://github.com/woodfishhhh/scoop-bucket
scoop install obituary

# WinGet
winget install woodfishhhh.FileTomb

# Install script: download it, read it, then run it
# (installs to %LOCALAPPDATA%\Programs\obituary for 1.x compatibility, adds it to your user PATH, creates a Start menu shortcut)
irm https://raw.githubusercontent.com/woodfishhhh/obituary/main/packaging/install.ps1 -OutFile install.ps1
.\install.ps1          # installs the latest release; -WhatIf previews, -NoPath leaves PATH alone
```

In mainland China, the install script downloads from the mainland mirror:

```powershell
irm https://cn.obituary.woodfish.site/install.ps1 -OutFile install.ps1
.\install.ps1 -Mirror cn
```

- All of them ship the same Windows programs (`obit.exe`, `obitd.exe`, `obit-gui.exe` and the native Win11 shell extension `filetomb-shell.dll`), and `checksums.txt` on the release page covers both the `.exe` installer and the `.zip` archives. The install script downloads the archive in four parts at once and falls back to one connection when that does not work.
- If you download the `.exe` installer or `.zip` archive with a browser, Windows may show "Windows protected your PC"; choose "More info → Run anyway". Scoop, WinGet and the install script go straight through.

Open a new terminal afterwards and check that `obit --version` runs.

## 2. Connect it to your agent

```powershell
obit init --show                          # the agents you can connect, with their names
obit init -g --agent claude --dry-run     # see what would change
obit init -g --agent claude,codex --yes   # do it; several agents at once
obit init -g --agent claude --guard-rm --yes   # also turn on the delete guard: rm -rf becomes a restorable obit rm -rf
```

`-g` applies to all projects; without it only the current project is connected. Restart the agent afterwards. In Codex, run `/hooks` once to trust FileTomb's hooks.

Windows 11 context menu: `obit init` installs the context menu by default. When Windows Developer Mode is enabled (Settings → System → For developers), FileTomb registers a lightweight Sparse Package (backed by `filetomb-shell.dll`) **without administrator/UAC privileges**, displaying a top-level **FileTomb** menu directly while automatically removing classic verbs and legacy 1.x `Obituary.*` entries to avoid duplicates. When Developer Mode is off (or on Windows 10), FileTomb falls back cleanly to the classic FileTomb menu (under "Show more options" on Windows 11) and displays a direct guide (`ms-settings:developers`) in CLI output, `obit doctor` and Settings.

The same `obit init` commands work on macOS / Linux. Claude Code uses `~/.claude`, Codex uses `~/.codex`, and shared Skills use `~/.agents/skills`; `CLAUDE_CONFIG_DIR` / `CODEX_HOME` can override the configuration locations.

Run `obit daemon enable --dry-run` to review the scheduler, then `obit daemon enable` for expiry checks: a user launchd agent on macOS or `systemd --user` on Linux. Without systemd, a user crontab can run the absolute path to `obitd --once --home <data> --config-dir <config>` every 5 minutes. Agent hooks also trigger background checks when needed.

## 3. Check the installation

```powershell
obit doctor              # short summary, one line per area; full details go into a local HTML report (--open, --verbose, --json)
```

It checks PATH, the background process, each agent connection, file manager menus (including Win11 top-level vs. classic fallback state), the data folder and the configuration, printing the reason and a copyable fix under any area that needs attention.

## Updates

FileTomb automatically checks for a stable release at most once a day. This check sends no usage data. If GitHub is unreachable, it checks the mainland China mirror. Installing an update still requires your confirmation.

Existing 1.x (Obituary) users can upgrade seamlessly to `v2.0.0` via `obit update --apply`, Settings → About and updates in the small window, or their package manager: the ledger, graveyard, settings and CLI stay 100% compatible, and re-running `obit init` or refreshing shortcuts/menus automatically cleans up legacy shortcuts and `Obituary.*` context menu entries so there are no duplicates.

When a release is available, install it from Settings > About and updates in the Windows or macOS window. FileTomb closes the window and the running tray, updates through the original install channel, then attempts to restore the tray and reopen the window. Windows graphical installer, Scoop, WinGet, Homebrew (macOS), the FileTomb installer scripts, and user-writable macOS `.app` bundles (such as `~/Applications/FileTomb.app` or a user-writable `/Applications/FileTomb.app`, including smooth migration from legacy `Obituary.app`) are supported — macOS `.app` updates verify the DMG SHA-256 against `checksums.txt`, stage in the same parent folder, swap atomically, and roll back automatically on any failure. When the `.app` parent directory is not writable or mounted read-only, FileTomb explains why and links to the release page.

A copy you unpacked yourself updates in place too, and its button reads "Download and restart to update". FileTomb downloads the release from GitHub (from the mainland China mirror when GitHub does not answer within ten seconds), checks its SHA-256, and only then closes the window and replaces FileTomb's own programs in that folder (`obit.exe`, `obitd.exe`, `obit-gui.exe` and `filetomb-shell.dll` on Windows amd64, without `obit-gui.exe` on arm64; `obit` and `obitd` on macOS and Linux). Every other file stays as it is, no install receipt is written, and PATH and the Start menu are not touched. The previous programs wait for a day in a hidden `.obituary-update-…` folder in the same place, then go to the graveyard, where they can still be resurrected. If any step fails, including a new `obit` that does not start, the previous version is put back, and the page says which step failed and where the log is. This needs a stable release (not a development build), every program of the release in the folder as a plain file, and a folder the current user can write to without administrator rights. When one of these does not hold, the page says which, and you can still download a replacement from the release page. "What changed" shows the notes in the window's language, in English when there is no translation.

In a terminal, use `obit update` for version information and the last result, `obit update --check` to check now, and `obit update --apply` to install the cached newer release. Combine them as `obit update --check --apply` to check first. On Windows, close the window before updating from a terminal. The command returns after handing off to a background process; see About and updates or run `obit update` again for the final result and log path. A manually extracted copy has no update command to show; use `obit update --apply`. On macOS and Linux it runs in the current process and needs no window.

To keep it from going online on its own, turn off "Check for updates automatically" in Settings, or put this in `config.toml`:

```toml
[update]
check = false
```

Checking by hand still works. See the [privacy policy](https://filetomb.woodfish.site/docs/en/privacy) for details about update checks.

## Uninstall

```powershell
obit uninstall --dry-run      # see what would be removed
obit uninstall                # remove everything FileTomb installed, after you confirm
.\install.ps1 -Uninstall      # installed with the script: also remove the program files, PATH entry and Start menu shortcut
```

`obit uninstall` removes only what FileTomb added:
- each agent's hooks, MCP server and Skill, for your user and in the current Git project;
- the login start, the scheduled task and the resident process;
- the context menu (unregistering the Win11 Sparse Package and removing classic / legacy 1.x entries), the date labels in Explorer and folder policies.

The graveyard and the ledger stay by default, and it tells you how much is still in the graveyard and where. If you really want them gone, add `--purge-data`; it lists what is in the graveyard and asks once more.

If you installed project-level hooks in other projects, run `obit uninstall` in each of them before removing the programs. If you installed with the graphical `.exe` installer, uninstall FileTomb directly from Windows Settings → Apps → Installed apps (it removes context menus, autostart and PATH while keeping graveyard data by default). With Scoop or WinGet, run `obit uninstall` first, then their own uninstall command.
