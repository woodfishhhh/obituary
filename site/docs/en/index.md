# Quick start

FileTomb gives files and folders a lifespan. When it runs out they are buried in a graveyard; you can resurrect them at any time during the retention period (7 days by default), and only after that are they really deleted. It is built for AI agents: the debug scripts, logs, screenshots and test output an agent produces carry a lifespan from the moment they are created. Nobody has to remember to clean up, and an agent's `rm -rf` no longer destroys anything for good.

> **FileTomb (formerly Obituary)** — the CLI command stays `obit`, and configs, data directories and MCP tools are 100% compatible with 1.x.

## 1. Install

Windows 10 / 11, macOS and Linux (x64 and ARM64):

| | Windows | macOS | Linux |
|---|---|---|---|
| Install with | Graphical installer `FileTomb-Setup-<version>-windows-amd64.exe` (no admin needed), Scoop (`obituary`), WinGet (`winget install woodfishhhh.FileTomb`), the `install.ps1` script | Universal DMG `FileTomb-<version>-darwin-universal.dmg`, Homebrew (`woodfishhhh/tap/obituary`), the `install.sh` script | the `install.sh` script |
| Expiry checks | resident tray process, Task Scheduler as a fallback | user launchd agent | `systemd --user` timer; a user crontab without systemd |
| CLI, graveyard and resurrection, automatic registration (optional), delete guard, agent integration (hooks, Skill, MCP), Docker / Podman / nerdctl containers, folder policies | yes | yes | yes |
| Tray, small window, Start menu and desktop shortcuts | yes | macOS universal DMG: [window and menu bar tray](./desktop) | Ubuntu 24.04 amd64: [window and tray](./desktop) |
| Context menu and burial dates in the file manager | Explorer (Win11 top-level menu in Developer Mode without UAC; classic fallback) | Finder: Quick Actions, Date tags | Nautilus: Scripts · Dolphin: menu, Date tags |
| Recycle Bin mode | yes | yes (macOS Trash) | yes |

**Easiest: let your agent do it.** Send this sentence to the agent you use (Claude Code, Codex, Cursor…). It installs FileTomb, connects it to itself and stops wherever a decision is yours:

```text
Read https://filetomb.woodfish.site/agent-install.md and follow it to install FileTomb and connect it to yourself.
```

**By hand:** choose your operating system below, then run `obit doctor` to check the installation.

### macOS / Linux

On macOS, Homebrew installs it in one line:

```bash
brew install --cask woodfishhhh/tap/obituary
```

Or download and read the install script, then run it (macOS and Linux):

```bash
curl -fsSL https://raw.githubusercontent.com/woodfishhhh/obituary/main/install.sh -o install.sh
bash install.sh
# Custom directory: --install-dir "$HOME/bin"; preview only: --dry-run
```

The script installs the latest release by default (`--version <version>` picks another). The archive downloads in four parts at once (some routes cap the speed of each connection) and falls back to one connection when that does not work. It detects the OS and architecture, verifies SHA-256 from the same download source, and installs `obit` and `obitd` into `~/.local/bin`. Follow its PATH instructions, then run `obit --version`. Use `--mirror cn` for the mainland China mirror; its script is at `https://cn.obituary.woodfish.site/install.sh`.

On first use in macOS, run `obit --version` and `obitd --help`. If Gatekeeper asks for approval, open System Settings → Privacy & Security, choose Open Anyway for each executable whose source you verified, then retry the command.

In WSL, keep projects and agent configuration on the native Linux filesystem, for example under `~/projects`. DrvFS mounts such as `/mnt/c` may not support the safe renames needed for installation. Use only the Windows edition to mark, bury or restore files on those mounts.

In Docker, if the container’s overlayfs cannot provide persistent file identities, `obit mark` refuses to register the file and leaves it in place. For lifespans and restoration, keep the files and the FileTomb data directory on a volume or bind mount backed by a filesystem such as ext4 that provides persistent identities.

### Windows

For desktop users, download the graphical installer `FileTomb-Setup-<version>-windows-amd64.exe` from [GitHub Releases](https://github.com/woodfishhhh/obituary/releases/latest) or [filetomb.woodfish.site](https://filetomb.woodfish.site) (with mainland China mirror acceleration) and double-click to install without administrator rights and run the 30-second onboarding wizard (installs to `%LOCALAPPDATA%\Programs\obituary`, compatible with `install.ps1` and 1.x). Or use a package manager or the install script:

::: code-group

```powershell [Scoop]
scoop bucket add obituary https://github.com/woodfishhhh/scoop-bucket
scoop install obituary
```

```powershell [winget]
winget install woodfishhhh.FileTomb
```

```powershell [Install script]
# Install script: download it, read it, then run it
# (installs to %LOCALAPPDATA%\Programs\obituary, adds it to your user PATH, creates a Start menu shortcut)
irm https://raw.githubusercontent.com/woodfishhhh/obituary/main/packaging/install.ps1 -OutFile install.ps1
.\install.ps1          # installs the latest release; -WhatIf previews, -NoPath leaves PATH alone
```

:::

- All of these ship the same Windows programs from GitHub Releases (`checksums.txt` covers both the `.exe` installer and the `.zip` archives) and check SHA-256 before installing; a mismatch stops the install.
- Code signing: Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by [SignPath Foundation](https://signpath.org/). See the [code signing policy](code-signing) and the [privacy policy](privacy).
- If you download the `.exe` installer or `.zip` archive with a browser, Windows may show "Windows protected your PC"; verify the SHA-256 first, then choose "More info → Run anyway". Scoop, WinGet and the install script usually do not trigger this.
- The small window `obit-gui.exe` needs the WebView2 runtime (built into Windows 11 and present on most Windows 10 machines) and is x64 only; the ARM64 build has the command line and the tray.

Then check the installation:

```powershell
obit doctor              # health check: short summary, full HTML report (--open, --verbose, --json)
```

## 2. Connect your agents

```powershell
obit init -g                 # Claude Code, all projects; also the Skill (and desktop integration on Windows)
obit init -g --agent codex   # Codex
```

Restart the agent afterwards. Other agents, the MCP server and the Agent Skill: [Connect agents](./agents).

On macOS / Linux, Claude Code uses `~/.claude`, Codex uses `~/.codex`, and shared Skills use `~/.agents/skills`. `CLAUDE_CONFIG_DIR` and `CODEX_HOME` overrides are also respected.

With desktop supervision enabled, the tray handles expiries as they occur and an independent job checks once an hour. Without tray supervision for this data directory, the job runs every five minutes.

```bash
obit daemon enable --dry-run
obit daemon enable
obit doctor
```

macOS uses the signed-in user's launchd; Linux uses `systemd --user`. On Linux without systemd, schedule `obitd --once` every 5 minutes in the user's crontab, supplying absolute paths for `obitd`, the `--home` data directory and the `--config-dir` configuration directory. Agent hooks also start a background check when work is due.

## 3. Common commands

Replace `<id>` with the number from an `obit add` or `obit bury` receipt, or from `obit list` / `obit graveyard`.

```powershell
obit add debug.log 2h        # bury it in 2 hours (alias: mark)
obit list                    # what is left and for how long
obit extend <id> 1d          # one more day
obit bury old-build          # bury right away
obit graveyard               # what is in the graveyard and when it will be purged
obit resurrect <id>          # put it back, never overwriting
obit resurrect --last        # undo the last deletion
```

Everything else: [Commands](./commands).

## Next

| To find out | Read |
|---|---|
| How registering, burying, resurrecting and purging work, and where the graveyard is | [How it works](./how-it-works) |
| Connecting Claude Code, Codex and other agents | [Connect agents](./agents) |
| What goes in: agent registrations, the context menu, optional automatic registration | [What goes in](./auto-register) |
| Turning an agent's `rm -rf` into a burial you can undo | [Delete guard](./delete-guard) |
| What happens when an agent reaches for a buried file | [Grave notices](./grave-notices) |
| Lifespans for folders such as Downloads and Desktop | [Folder policies](./folder-policies) |
| Using FileTomb without the command line | [Window, tray and context menu](./desktop) |
| Docker and standalone Podman containers, plus Docker local volumes | [Docker & Podman containers and volumes](./docker) |
| Every command | [Commands](./commands) |
| Removing FileTomb | [Uninstall](./uninstall) |
| Anything else | [FAQ](./faq) |
