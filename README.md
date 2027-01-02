<p align="center"><a href="README.md"><img src="docs/assets/flags/us.svg" height="14" align="absmiddle" alt="">&nbsp;English</a> | <a href="README.zh-CN.md"><img src="docs/assets/flags/cn.svg" height="14" align="absmiddle" alt="">&nbsp;简体中文</a> | <a href="README.zh-TW.md"><img src="docs/assets/flags/cn.svg" height="14" align="absmiddle" alt="">&nbsp;繁體中文</a> | <a href="README.ja.md"><img src="docs/assets/flags/jp.svg" height="14" align="absmiddle" alt="">&nbsp;日本語</a> | <a href="README.ko.md"><img src="docs/assets/flags/kr.svg" height="14" align="absmiddle" alt="">&nbsp;한국어</a> | <a href="README.es.md"><img src="docs/assets/flags/es.svg" height="14" align="absmiddle" alt="">&nbsp;Español</a> | <a href="README.fr.md"><img src="docs/assets/flags/fr.svg" height="14" align="absmiddle" alt="">&nbsp;Français</a> | <a href="README.de.md"><img src="docs/assets/flags/de.svg" height="14" align="absmiddle" alt="">&nbsp;Deutsch</a> | <a href="README.pt-BR.md"><img src="docs/assets/flags/br.svg" height="14" align="absmiddle" alt="">&nbsp;Português (Brasil)</a> | <a href="README.ru.md"><img src="docs/assets/flags/ru.svg" height="14" align="absmiddle" alt="">&nbsp;Русский</a></p>
<div align="center">
  <h1>
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="docs/assets/brand/obituary-horizontal-dark.png">
      <source media="(prefers-color-scheme: light)" srcset="docs/assets/brand/obituary-horizontal-light.png">
      <img alt="FileTomb 文件墓碑" src="docs/assets/brand/obituary-horizontal-light.png" width="520">
    </picture>
  </h1>
  <p>
    <strong>FileTomb — Give temporary files an expiry date</strong><br>
    Downloads, screenshots and scratch files move to a local graveyard when due and stay restorable for 7 days — no fear of accidental deletes, no manual cleanup chores.<br>
    <sub>Free, open source, local-only · FileTomb (formerly Obituary) — CLI stays <code>obit</code>, 100% compatible with 1.x · <a href="https://filetomb.woodfish.site">filetomb.woodfish.site</a></sub>
  </p>
  <p>
    <a href="https://github.com/woodfishhhh/obituary/releases/latest"><strong>Download (Windows .exe / macOS .dmg / Linux)</strong></a> ·
    <a href="https://filetomb.woodfish.site">Website</a> ·
    <a href="#built-for-everyday-files">Everyday use</a> ·
    <a href="#for-developers-and-ai-agents">Developers &amp; AI</a> ·
    <a href="#install">Install</a> ·
    <a href="#quick-start">Quick start</a> ·
    <a href="docs/usage.en.md">User guide</a>
  </p>
</div>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/demo/demo-en-dark.gif">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/demo/demo-en-light.gif">
    <img alt="FileTomb demo: an agent's rm -rf build is stopped by the delete guard, obit rm -rf build buries it instead, and obit resurrect --last brings it all back" src="docs/assets/demo/demo-en-light.gif" width="100%">
  </picture>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/i18n/en/lifecycle-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/i18n/en/lifecycle-light.svg">
    <img alt="FileTomb lifecycle: register (obit add debug.log 2h, or from the context menu) → expire (obit list shows what is left; obit extend or obit spare before then) → reap into the graveyard (obit graveyard, kept 7 days by default) → resurrect (obit resurrect 3, back where it was, never overwriting), or purge after retention (obit purge, the real delete)" src="docs/assets/readme/i18n/en/lifecycle-light.svg" width="100%">
  </picture>
</p>

FileTomb gives temporary files and folders a shelf life. Right-click an installer or screenshot, drag files into the small window, run a read-only Space Radar checkup, or set automatic expiry rules for Downloads, Desktop, Screenshots, and detected app receive folders (WeChat, QQ, screen captures, Telegram, Feishu) with extension and size filters: when time is up, files move to a local graveyard on the same drive and wait 7 days so you can restore anything in one click without overwriting newer files. Underneath the desktop app sits the open-source `obit` CLI — a lifespan tracker, delete guard and container cleaner for developers and 30+ AI coding agents. How it works inside: [docs/architecture.md](docs/architecture.md) (Chinese).

## Built for everyday files

- **Right-click in one second — and spare important files just as fast.** Right-click files or folders in Windows Explorer (top-level **FileTomb** menu on Windows 11 with Developer Mode enabled, no admin rights needed; classic menu fallback otherwise), Finder Quick Actions on macOS, or Nautilus / Dolphin on Linux to set 1, 7 or 30 days, bury now, or click **Spare** to keep an important file forever. Tracked items show burial dates in Explorer, Finder and Dolphin without changing real file names.
- **Auto-expiry for common & app receive folders, with subfolder/extension protection, opt-in recursive mode, and size filters.** Turn on folder policies for Downloads, Desktop, Screenshots, and read-only detected high-churn app folders (WeChat `FileStorage/File` and `xwechat_files/*/msg/file`, QQ `FileRecv`, screen `Captures`, Telegram Desktop, Feishu — strictly excluding chat databases and configs). Policies track top-level entries by default, or you can opt into recursive mode (`obit watch --scope recursive --max-depth 1..8 --max-items 1..1000`, default depth 8 / 500-item oldest-mtime sliding window; skips `.git`, symlinks/junctions, and graveyards, and turns off Explorer/Finder labels to avoid write storms). Add `--clean-empty-dirs` when you also want leaf empty folders (excluding custom `desktop.ini` folders and non-empty trees) proposed after staying continuously empty for a full lifespan. Protect important subfolders (including multi-level nested directories with `.gitignore` patterns such as `deps`, `android/ndk/deps`, `**/vendor`), documents, or large files (`obit watch --ignore-dir`, `--ignore-ext`, `--only-ext`, `--min-size`, `--max-size`, supporting per-field merging and clearing with `0` or `""`, plus folder picking and quick preset chips in Settings). Parent directories of protected subfolders drill down transparently so sibling folders and files still expire normally. Before the first auto-cleanup or when widening rules, FileTomb asks for confirmation; expired subfolders (including WeChat monthly folders) wait for approval.
- **Space Radar checkup, drag-and-drop window, and pure-local Monthly Review.** Open the strictly read-only, bounded **Space Radar** right from the home view, onboarding, graveyard bar, or system tray menu: it scans Downloads, Desktop, Screenshots, detected app receive folders (WeChat, QQ, screen captures, Telegram, Feishu — strictly excluding chat databases), likely extracted original archives beside their unpacked folders, and opt-in 7-day stale `%TEMP%` items while honoring approved folder filters, letting you set a 7-day lifespan or bury items to the 7-day recoverable graveyard in one click. Drag files into the small window, search and filter, drag calendar cards to extend, select a whole day for batch actions, drag column edges to resize widths (double-click to reset, `Shift`-drag to sync all columns), or open the zero-network redacted **Monthly Review** (SVG/PNG card export and plain-text copy with zero file names or paths). Quiet, muteable reminders stay out of your way. Available in English, Simplified Chinese, Traditional Chinese and Japanese, with eight looks.
- **Bury first, purge later — 7-day undo by default.** Expired items move to a graveyard on the same drive and stay restorable for 7 days (`obit resurrect` or one click in the window / tray), never overwriting a newer file at the old path; recursive watch burials safely rebuild deleted parent folders across Windows, macOS, and Linux via verified policy-root anchors and topological batch restore. Set an optional `[graveyard] max_size` cap (`obit config --max-size` or Settings) to purge the oldest graves first when usage exceeds the limit, while single oversized items stay safely in place for your review.
- **Tracked by file identity, not by name.** Every record stores the volume serial number and 128-bit file ID, so a renamed or moved file is still found, and a different file that later takes the old path is left alone.
- **Fast cold start, resident self-heal & pure local storage.** Launches fast for existing users and keeps resident tray memory gentle when idle (honoring explicit `GOGC` / `GOMEMLIMIT` settings). Built-in resident self-heal diagnostics stay invisible when healthy and surface a compact one-click recovery bar in the small window if the daemon stops, autostart or tray is disabled, a watched folder goes missing, or the graveyard needs attention. Lives quietly in the tray (double-click on Windows or Activate on Linux KDE to open the window, right-click to run Space Checkup, restore recent burials, or pause cleanup). Your files never leave your computer.

## For developers and AI agents

FileTomb started when AI coding agents filled our own repositories with debug scripts, logs, screenshots and `test-results/` faster than anyone could clean them up. Every version since 0.0.1 has been built in repositories watched by FileTomb itself.

- **Let the agent tag its own scratch work.** `obit init` connects FileTomb to 30+ AI coding agents (`OBIT.md`, Agent Skill, optional MCP). The agent knows which debug scripts, logs and screenshots it just wrote, gives them a lifespan with `obit mark`, takes scratch directories from `obit mktemp`, buries uncertain files with `obit bury`, and registers `*.bak` edit backups. If the agent reaches for a buried file during the 7-day window, FileTomb tells it the grave number on the spot so `obit resurrect` brings it back.
- **Delete guard against a single bad `rm -rf`.** With the delete guard enabled, an agent's `rm -rf`, `git clean`, `Remove-Item`, `find -delete` and `xargs rm` are stopped and replaced by the equivalent `obit` command so files go to the graveyard instead of disappearing. Destructive `wsl --unregister` and Podman / Docker / Compose data-deletion commands (`podman volume rm`, `podman system reset`, `docker compose down -v`, `docker rm -v`) are stopped too, pointing to safe backup steps first.
- **Real-path safety even if the shell rewrites the command.** Shell quoting, escaping or a command proxy can turn `rm -rf "$OUT"/` into `rm -rf /`. Before `obit rm` touches anything, it checks the real path on disk, refuses drive roots, system directories and the user profile itself, and buries everything else restorably. On Windows, Codex deletions inside backticks or `$(…)` are caught even inside quotes.
- **Optional automatic registration & end-of-session tidy-up.** Off by default — nothing enters automatically unless you enable it in Settings (tiered, auto, or ask-all modes for rules like `.playwright-mcp/`, `test-results/`, `*.log`, `*.bak`, `*.orig`, `*~`). Dependencies, build outputs and caches are never auto-registered, and Git-tracked files are never touched. Before an agent ends a session, FileTomb can prompt it once to sort unclassified files it created while keeping deliverables.
- **Docker, Podman, nerdctl containers & Docker local volumes.** Give temporary containers a lifespan with `obit docker add <container> 3d`, `obit podman add <container> 3d`, or `obit nerdctl add <container> 3d` (stopped at expiry, restartable via `obit resurrect`, removed only after retention). Manage explicit Docker local volumes with `obit mark --docker-volume cache 3d` or `obit bury --docker-volume -- cache` (never auto-registered; images and networks are untouched).
- **100% compatible with 1.x.** The CLI stays `obit` / `obitd`, keeping 1.x config, ledgers, `.obitrules`, environment variables and MCP tools intact; existing users upgrade smoothly with `obit update`.

## Install

Works on Windows 10 / 11, macOS and Linux (x64 and ARM64).

- **Desktop users (recommended):** download the latest installer from [GitHub Releases](https://github.com/woodfishhhh/obituary/releases/latest) or directly from [filetomb.woodfish.site](https://filetomb.woodfish.site) (includes mainland China mirror acceleration):
  - **Windows:** `FileTomb-Setup-<version>-windows-amd64.exe` — graphical installer, no admin rights required, 30-second first-run setup.
  - **macOS:** universal `.dmg` (drag to `Applications`) — includes the small window, menu bar tray with pending badge, clickable notifications, Finder Quick Actions, date tags, and a one-click CLI symlink guide in Settings → About.
  - **Linux:** `.deb` for Ubuntu 24.04 amd64 (small window, tray, Nautilus / Dolphin actions), or the `install.sh` script for other distros.
- **Package managers & scripts:** WinGet (`winget install woodfishhhh.FileTomb`), Scoop (`obituary`), Homebrew (`woodfishhhh/tap/obituary`), `install.ps1` / `install.sh` — see the [install guide](docs/install.en.md) for commands, manual setup, updating and uninstalling.
- **Let your AI agent install and connect it:** send this sentence to the agent you use; it installs FileTomb, connects itself and stops wherever a decision is yours:

```text
Read https://filetomb.woodfish.site/agent-install.md and follow it to install FileTomb and connect it to yourself.
```

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/readme/agents/agents-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/readme/agents/agents-light.svg">
    <img alt="Agents FileTomb connects to: Claude Code, Codex, Cursor, GitHub Copilot, Gemini CLI, Windsurf, Trae, Qoder, CodeBuddy, Kimi, DeepSeek Harness, WorkBuddy, OpenCode, Cline, Roo Code, Kilo Code, OpenClaw, Hermes, MiniMax Code, Lingma, Google Antigravity, Mistral Vibe, Factory Droid, ZCode, Pi, Oh My Pi" src="docs/assets/readme/agents/agents-light.svg" width="100%">
  </picture>
</p>

Each platform at a glance:

| | Windows | macOS | Linux |
|---|---|---|---|
| Install with | Graphical installer `FileTomb-Setup-<version>-windows-amd64.exe` (no admin, 30s onboarding), WinGet (`winget install woodfishhhh.FileTomb`), Scoop (`obituary`), `install.ps1` | Universal `.dmg`, Homebrew (`woodfishhhh/tap/obituary`), `install.sh` | Ubuntu 24.04 amd64 `.deb`, `install.sh` |
| Expiry checks | resident tray process, Task Scheduler as a fallback | user launchd agent | `systemd --user` timer; a user crontab without systemd |
| CLI, graveyard and resurrection, automatic registration (optional), delete guard, agent integration (Skill, MCP, CLI hooks), Docker / Podman / nerdctl containers, folder policies | yes | yes | yes |
| Tray, small window, context menus, burial dates in file manager | yes (Win11 top-level menu in Developer Mode, no UAC; classic fallback) | Window and menu bar tray (universal DMG) · Finder: Quick Actions, Date tags | Window and tray on Ubuntu 24.04 amd64 (deb) · Nautilus: Scripts · Dolphin: menu, Date tags |
| Recycle Bin mode | yes | yes (macOS Trash) | yes |

With desktop supervision enabled, the tray handles expiries as they occur and an independent job checks once an hour. Editions without a tray check every five minutes.

## Switch language

FileTomb supports English (`en`), Simplified Chinese (`zh-CN`), Traditional Chinese (`zh-TW`) and Japanese (`ja`) across the command line, tray, small window and file-manager menus.

- Temporary: set `OBIT_LANG=en`, `OBIT_LANG=zh-CN`, `OBIT_LANG=zh-TW` or `OBIT_LANG=ja` before a command.
- Save it: run `obit config --language en`, `zh-CN`, `zh-TW`, `ja` or `auto`, or pick a language in Settings.
- Automatic choice: remove `OBIT_LANG` and keep `ui.language = auto`; FileTomb checks the configuration, `LC_ALL`, `LC_MESSAGES`, `LANG` and the operating system UI language.
- Scope: human-facing CLI output, tray, small window and Explorer menu follow this language setting. Hook and MCP protocol text stays English and stable.
- Size unit: FileTomb displays file sizes in decimal `MB` (base 1000) by default across the CLI, small window and desktop notifications; run `obit config --size-unit mib`, set `OBIT_SIZE_UNIT=mib`, or switch in Settings to use binary `MiB` (base 1024).

## Quick start

Common commands (replace `<id>` with the number from an `obit add` or `obit bury` receipt, or from `obit list` / `obit graveyard`):

```powershell
obit add debug.log 2h                       # bury it in 2 hours (alias: mark)
obit add output\shots 1d12h                 # folders work too
obit add report.zip --at "2026-12-01 18:00" # at a given moment
obit watch Downloads 30d --ignore-ext .pdf,.docx --max-size 500MB # folder policy with extension & size filters (--ignore-dir / --only-ext / --min-size; 0 or "" clears a field)
obit watch SDKCache 14d --ignore-dir android/ndk/deps,**/vendor    # protect nested subfolders (.gitignore rules); sibling folders still expire normally
obit watch Archive 30d --scope recursive --clean-empty-dirs --max-depth 8 --max-items 500 # opt-in recursive file + safe empty-dir cleanup (skips .git, links & desktop.ini; labels off)
obit list                                   # what is left and for how long
obit extend <id> 1d                         # one more day
obit spare <id>                             # stop tracking, keep the file (alias: cancel)
obit reap                                   # bury everything that is due now (alias: sweep; --dry-run previews)
obit bury old-build                         # bury right away
obit graveyard                              # what is in the graveyard and when it will be purged (--here: this folder only)
obit resurrect <id>                         # put it back; if the name is taken, it comes back renamed, never overwriting
obit resurrect --last                       # undo the last deletion: everything one obit bury / obit rm buried comes back
obit purge                                  # purge what is past retention (--all for everything, after confirming; --dry-run previews)
obit purge <id>                             # purge this grave now (permanent; asks first, --yes outside a terminal); also abandons an unverifiable interrupted resurrect
obit stats                                  # eulogy: how much was buried, space freed, resurrections (alias: eulogy)
obit log                                    # the full record of everything done
```

Background running, connecting each agent, the delete guard, MCP and the Skill are covered in the [user guide](docs/usage.en.md).

## Documentation

- [User guide](docs/usage.en.md): every feature in detail
- [Install guide](docs/install.en.md): installing by hand, updating and uninstalling
- [Agent coverage](docs/agents.md): how far each of the 30 agents connects
- [Docs index](docs/README.md): every document, including the architecture and code conventions
- [Code signing policy](https://filetomb.woodfish.site/docs/en/code-signing): Free code signing provided by [SignPath.io](https://about.signpath.io/), certificate by [SignPath Foundation](https://signpath.org/)
- [Privacy policy](https://filetomb.woodfish.site/docs/en/privacy)

## Build FileTomb with us

Issues and pull requests are welcome. The most welcome is an issue that comes with its fix: you found it, you fixed it, and once it is merged your avatar shows up here. [CONTRIBUTING.md](CONTRIBUTING.md) says how to start; report anything that could delete the wrong file privately, as [SECURITY.md](SECURITY.md) describes.

<a href="https://github.com/woodfishhhh/obituary/graphs/contributors"><img alt="Contributors" src="https://contrib.rocks/image?repo=woodfishhhh/obituary&max=100"></a>

Chinese-speaking users also chat in the QQ group **1135603207** and on the [LINUX DO](https://linux.do) community.

<p>
  <a href="https://star-history.com/#woodfishhhh/obituary&Date">
    <picture>
      <source media="(prefers-color-scheme: dark)" srcset="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date&theme=dark">
      <img alt="Star history" src="https://api.star-history.com/svg?repos=woodfishhhh/obituary&type=Date" width="100%">
    </picture>
  </a>
</p>

## License

[MIT](LICENSE)
