# User guide

[中文](usage.md) · [Home](../README.md) · [Website](https://filetomb.woodfish.site)

Everything FileTomb (formerly Obituary — CLI stays `obit`, 100% compatible with 1.x) does, in detail. Installing is in the [install guide](install.en.md); the command summary is the README's [Quick start](../README.md#quick-start).

## For people: tray, small window, context menu

```powershell
obit init                                   # Claude Code hooks, and the tray starts at login
obit init --context-menu --yes              # compatibility flag; context menu is enabled by default (Win11 top-level menu in Developer Mode without UAC, classic fallback otherwise; --dry-run lists every entry)
obit watch C:\Users\you\Downloads 2w        # files that land in Downloads are buried two weeks later, once they have been left untouched for 10 minutes (a proposal you approve first; expired subfolders get their own proposal)
obit watch C:\Users\you\Downloads 1w --apply-existing # duration edits apply to new files by default; add --apply-existing to recalculate active existing items once approved (custom lifespans stay untouched and shortened files keep at least a 10-minute quiet buffer)
obit watch C:\Users\you\SDKCache 14d --ignore-dir android/ndk/deps,**/vendor # protect top-level or nested subfolders (.gitignore syntax; "" clears); parent folders drill down transparently so sibling folders still expire normally
obit watch C:\Users\you\Archive 30d --scope recursive --clean-empty-dirs --max-depth 8 --max-items 500 # opt-in recursive mode (tracks nested files; --clean-empty-dirs proposes empty leaf folders after a full lifespan while protecting desktop.ini; file-manager labels off)
obit watch --list                           # folder policies, their exemptions and quiet periods
obit watch --remove C:\Users\you\Downloads  # remove a policy and the lifespans it registered
```

- Context menu:
  - **Windows 11 (Developer Mode enabled):** registered via a small native C++20 COM DLL (`filetomb-shell.dll`) and loose-manifest Sparse Package **without administrator/UAC privileges**, showing a top-level **FileTomb** menu directly (and automatically removing classic verbs and legacy 1.x `Obituary.*` entries to prevent duplicates). Right-click files or folders (multi-select supported) for "Expire in 1 day / 7 days / 30 days", "Spare (Keep forever)", "Bury now (recoverable)" and "Resurrect the most recent burial"; right-click a folder background for "Set folder policy" and "Resurrect the most recent burial".
  - **Windows 11 (Developer Mode off) and Windows 10:** automatically falls back to the classic FileTomb menu (under "Show more options" on Windows 11, including expire, spare, bury and resurrect), with a direct guide (`ms-settings:developers`) in CLI output, `obit doctor` and Settings so you can enable Developer Mode and upgrade to the top-level menu without UAC. Every action shows a notification summarizing how many items succeeded or failed; choosing Spare on an untracked file also protects it from watched-folder cleanup without error.
  - **macOS and Linux:** on macOS under Quick Actions in Finder; on Linux under Scripts → FileTomb in Nautilus (cleaning up the legacy `Obituary` folder on upgrade) or the FileTomb menu in Dolphin (all including "Spare (Keep forever)"). Dolphin shows no entry for a single selected folder; use the commands (`obit mark <path> 7d`, `obit bury <path>`) or Nautilus there.
- Folder policies & first-run onboarding: `Downloads`, `Desktop` and `Pictures/Screenshots` can all be managed by folder policies while the folders themselves remain strictly protected by Guard. Desktop folder policies automatically exempt shortcuts and app launchers (`.lnk`, `.url`, `.desktop`, `.appref-ms`) and OS metadata (`desktop.ini`, `.DS_Store`, `Thumbs.db`) so desktop icons are never cleared. FileTomb can also discover high-churn app receive folders in read-only mode (WeChat `FileStorage/File` and `xwechat_files/*/msg/file`, QQ `FileRecv`, screen `Captures`, Telegram Desktop, and Feishu/Lark, strictly excluding chat databases and configs) and supports extension and size filters (`--ignore-ext`, `--only-ext`, `--min-size`, `--max-size`). First-run onboarding pre-checks the right-click menu, login tray autostart and Downloads (30d) with optional Desktop (14d), activating confirmed policies in one step; Settings → Cleanup & policies offers quick preset cards for Downloads, Desktop and Screenshots, commits large folder policies immediately and scans in the background without freezing the window (cancelling immediately if removed), and supports in-place duration editing for existing policies (new duration applies to newly added files by default, with an optional checkbox to recalculate existing items after confirmation, preserving customized lifespans and enforcing at least a 10-minute quiet buffer).
- Folder policy age basis & top-level unit scanning:
  - **Tracked by top-level entries; edits only extend under `modified`**: A folder policy tracks **direct children (top-level files and subfolders)** inside the watched directory by default—only parent folders above a protected subfolder (`--ignore-dir`) drill down transparently so sibling items continue expiring normally. The default **"counting from when FileTomb finds it" (`first-seen`)** counts down from first detection, and later edits to a file or inside a subfolder **do not** extend its deadline (regular files still wait for a 10-minute quiet period before burial, and expired subfolders wait for your approval). If you want active folders you edit often to extend automatically, choose **"counting from its last change" (`modified`)** (`--age modified` in CLI, or switch it in the desktop policy form).
  - **Opt-in recursive mode & safe empty-folder cleanup (`--scope recursive` / `--clean-empty-dirs`)**: Policies stay `top-level` by default. When you want individual descendant files to expire independently, pass `--scope recursive` (or switch the scan scope in Settings → Cleanup & policies) with optional `--max-depth` (1–8, default 8) and `--max-items` (1–1000, default 500; oldest-mtime sliding window that admits the next oldest batch once tracked files expire, reporting a degraded hint at cap). Recursive mode skips nested `.git` repositories/worktrees (if the watched root itself is inside a Git repo, only Git-tracked files and `.git` entries are skipped), symlinks/junctions/reparse points, nested policies, and graveyards, and disables Explorer/Finder labels (dates stay visible in Calendar, `obit list`, and `obit watch --list`).
    By default recursive policies manage files only; adding `--clean-empty-dirs` (or enabling "Clean empty folders" in Settings) tracks **leaf empty subdirectories**—never containing subdirectories, `desktop.ini` custom-icon configs, or real files, allowing only single-link `.DS_Store` / `Thumbs.db` metadata ≤ 1 MiB—starting from `EmptySince` (when first continuously observed empty, unaffected by OS `mtime` updates when the last file leaves). Expired empty folders wait for approval in an aggregated policy proposal card, withdraw automatically if repopulated before approval, and advance bottom-up one level per scan cycle. Switching scopes, enabling empty-folder cleanup, or raising limits requires explicit confirmation; using recursive features backs up the ledger and upgrades it to v20, while non-recursive ledgers stay on v18/v19.
  - **Why there is no "last access / read time (`atime`)" mode**: Windows 10/11 disables `LastAccessTime` updates by default on larger NTFS volumes, so dependencies or files read every day can keep a months-old download timestamp and get falsely flagged for cleanup; common Linux `relatime` / `noatime` mount options, macOS APFS lazy updates, and background scans by antivirus software or OS search indexers also make access times unreliable. Safety comes first, so FileTomb deliberately does not offer an `atime` age basis. For tool caches or dependency directories (such as Gradle, Maven, or npm), combine `modified` with protected subfolders (`--ignore-dir`) to exempt core dependency directories, and leave fine-grained internal cache garbage collection to the build tool itself.
- Tray menu: on Windows, double-clicking the tray icon opens or focuses the small window directly (the tray loads its icon in memory without writing `%TEMP%` files, waits for the taskbar to be ready at sign-in, and uses single-writer synchronization across Explorer restarts so Windows 10/11 never gets stuck with a blank placeholder icon or stalled startup), and right-clicking opens the tray menu; on macOS, clicking the menu bar icon opens the menu; on Linux desktops that send StatusNotifierItem `Activate` (such as KDE), left-clicking opens the window and right-clicking opens the menu. The menu lists recent burials (click to resurrect; a notification says where it went back), items due within 24 hours (click one to open the small window and extend or spare it there), Space Checkup (`--page radar`), pause / resume, Open FileTomb (the small window), Quit (the scheduled task keeps working).
- `obit-gui.exe` must sit next to `obitd.exe` for the tray to open it. The window has five top-level pages (Expiring, Graveyard, For you, Settings, Logs), and Settings is organized into five category tabs (General, Cleanup & policies, Integration, Advanced & AI, About) with keyboard navigation, in-session tab memory, update/legacy-menu dots, and deep links from Notices and Decisions that scroll to and highlight the target section; individual system checks (context menu, autostart, shortcuts, and pause status) are fault-isolated so a single check failure surfaces an inline warning and disables an unreadable Pause switch without freezing the page on a skeleton (showing a Retry notice if reading fails), while legacy unquoted Windows `Run` commands containing spaces are recognized and normalized on toggle. The default Calendar look keeps the 8-day board layout and adds a Light / Dark / System color mode toggle next to the topbar refresh button (with a circular transition that respects `prefers-reduced-motion`) plus a 3-state selector under Settings → Appearance; click a day column header to select or clear all cards on that day, drag a column edge separator to resize its width (110–480 px, double-click to reset, hold `Shift` to resize all columns together, expanding longer filenames automatically while keeping prefixes, extensions, and ZWJ emoji intact in narrow columns without clipping leading CJK characters), dense recursive-policy items in the same column collapse into policy group capsules to keep large lists responsive, and use the bottom capsule bar to extend, bury, resurrect, or permanently purge in batches (burial and permanent purge use separate confirmations). Decisions aggregates expired folders and empty directories per policy into a single review card (expandable with per-entry "Keep"), and Graveyard supports server-sorted "Load more" pagination beyond the first 200 items.
- Space Radar, self-heal diagnostics, and graveyard tools: open the strictly read-only, bounded **Space Radar** (3s timeout / 5,000-entry cap; adapts cleanly to short and scaled windows with a scrollable item list, pinned footer actions, and hidden summary counts on scan error) from the home view, empty states, onboarding finish card, Graveyard bar, or tray menu (`--page radar`); it scans Downloads, Desktop, Screenshots, detected app receive folders (WeChat monthly folders, QQ, Captures, Telegram, Feishu, strictly excluding chat databases), likely extracted original archives, and opt-in 7-day stale `%TEMP%` items while honoring approved folder filters, letting you set a 7-day lifespan or bury items to the 7-day recoverable graveyard in one click. The Graveyard stats bar separates metrics from actions to fit narrow windows cleanly and hosts the pure-local, zero-network redacted **Monthly Review** and **Space Freed** summary card (exportable as SVG/PNG or text with zero file names or paths). Built-in self-heal diagnostics stay invisible when healthy and surface a compact banner with one-click safe recovery if the daemon stops, autostart or tray is off, watched folders go missing, or the graveyard needs attention. When a graveyard capacity limit is set, Graveyard shows a usage bar, Settings → Cleanup & policies lets you change the limit with a confirmation preview, and oversized items stay in place under For you. When two or more approvable proposals are pending under For you → Proposals (including expired folder burial proposals, excluding oversized quota decisions and unavailable container proposals), an "Approve all" button appears on the right of the section header; confirming shows the exact snapshot count and how many expired folders will move to the graveyard immediately (recoverable during retention), validates each proposal through the same safety checks, and summarizes any partial failures. When background cleanup pauses on graveyard-only hard links, encounters a missing drive or grave directory, or hits a `desktop.ini` permission conflict on an unmanaged folder, For you (and Graveyard) explains the issue in plain language with one-click safe recovery (keeping original files untouched, purging or resurrecting only after real-time verification proves 0 external hard links, or clearing a stale missing-drive/grave record after confirming a permanent removal and re-verifying absence on disk; temporarily unplugged removable drives recover automatically when plugged back in). Every switch shows exactly what it will change and writes only after you confirm; trusting a `.obitrules` file trusts exactly the version shown in the window, and when a previously trusted `.obitrules` file is deleted from disk ("File removed"), you can click **Remove record** directly to clear the stale record and update the Decisions/tray badges at once.
- Explorer dates come from a hidden `desktop.ini` in the folder, refresh in the current interface language, and appear by default only in Downloads, on the Desktop and in folders under a policy; removing a folder policy, pruning ignored subfolders, or rejecting a watched-folder proposal refreshes Explorer hints, directory read-only attributes, and Finder/Dolphin tags immediately without waiting for the next background tick. `[explorer]` in `config.toml` turns them off (`enabled = false`) or on everywhere (`everywhere = true`). If a tracked file is moved into a protected unmanaged folder where writing `desktop.ini` fails with a permission error, background sync backs off automatically and surfaces a one-click option under For you to stop writing labels and untrack the moved files without touching the files on disk. Explorer caches folder views, so after extending a lifespan the same window may show the old date for up to a minute. Finder on macOS and Dolphin on Linux show burial dates with native tags following the same `[explorer]` settings without renaming files.
- The window, tray and context menu follow `[ui] language` in `config.toml` (`auto`, `en`, `zh-CN`, `zh-TW` or `ja`; `auto` follows the system language). You can switch it in Settings.

## Switch Language

FileTomb supports English (`en`), Simplified Chinese (`zh-CN`), Traditional Chinese (`zh-TW`) and Japanese (`ja`). The command line, tray, small window and file manager context menu share one language setting.

- Temporary switch: set `OBIT_LANG=en`, `OBIT_LANG=zh-CN`, `OBIT_LANG=zh-TW` or `OBIT_LANG=ja` before running a command. With `auto` or no variable, FileTomb checks configuration, `LC_ALL`, `LC_MESSAGES`, `LANG` and the system UI language.
- Save the setting: run `obit config --language en`, `obit config --language zh-CN`, `obit config --language zh-TW`, `obit config --language ja` or `obit config --language auto`.
- Inspect it: run `obit config`. `ui.language` is the saved value and `effective_language` is the language used by this run.

## Claude Code

```powershell
obit init -g                         # all projects (~/.claude); obit init alone installs into this project (.claude/)
obit init -g --show --agent claude   # what is installed and what that agent supports (without --agent: a short summary; --verbose adds every agent's details)
obit init -g --uninstall             # remove only what FileTomb added
```

`obit init` installs the selected agent's Agent Skill, context menus, a Start menu shortcut and a desktop shortcut by default. Skip them with `--no-skill` / `--no-context-menu` / `--no-shortcuts`; context menus and shortcuts can also be turned off later in Settings. Settings also controls the tray and taskbar icons; hiding the tray keeps background cleanup running.

`obit init` registers `obit hook claude` in `settings.json` (SessionStart, before each tool call, after writes, Stop, SessionEnd), writes an `OBIT.md` for the agent, and adds one reference line to `CLAUDE.md`: `@OBIT.md` in `~/.claude/CLAUDE.md` for the user scope (`-g`), `@.claude/OBIT.md` in the project's `CLAUDE.md` for a project.

- <details>
  <summary>How <code>obit init</code> edits your configuration</summary>

  - Your settings and key order stay as they are. Running it again adds nothing twice; if `obit.exe` moved, running it again refreshes the path.
  - Every edit is preceded by a backup: `.bak` the first time, then `.bak.1`, `.bak.2` …; old backups are never overwritten. If you save the file between the moment the change is computed and the write, FileTomb refuses to write.
  - Only an `OBIT.md` carrying FileTomb's marker is replaced or removed; your own compound commands that happen to contain `obit hook claude` are not mistaken for FileTomb's. Only a hook whose program is an absolute path to `obit.exe` counts as FileTomb's (`obit init` always writes the absolute path); one written with a relative path or a bare `obit` is never changed or removed.

  </details>

- Any error in a hook lets the agent continue silently (the error goes to `hook.log`). `OBIT_DISABLED=1` turns hooks off temporarily; `OBIT_HOOK_AUDIT=1` records what each hook received and did, readable with `obit hook audit`.

```powershell
obit doctor              # health check, one line per area; the full report is saved as an HTML file (--open opens it, --verbose prints the full text, --json)
```

Once installed:

- **The agent and you decide what goes in** (the default, `[proposals] mode = "off"`). Nothing goes into FileTomb by itself. What does is what an agent registers with `obit mark` / `obit mktemp` / `obit bury`, what you add with "Add to FileTomb" in Explorer's context menu, and what folder policies you approved cover. The delete guard, graveyard notices and the end-of-session tidy-up keep working. Upgrading from an older version switches this setting off once (whatever you set afterwards stands), and the dependencies, build output and caches registered automatically before are spared: they stay where they are, without a lifespan.
- **Turn automatic registration on when you want it**, in the window's Settings or For you page, or with `[proposals] mode` in `config.toml`:
  - `"tiered"`: two kinds are registered directly instead of proposed. The agent is told afterwards, they are listed under "registered without asking" in `obit proposals` and under Handled automatically on the For you page, `obit spare <id>` undoes one (it stays where it is, without a lifespan), `obit extend <id> <lifespan>` keeps it longer, and `obit resurrect <id>` brings back one already buried:
    1. **Files the agent created in its session**: the hook watched it write them, the session's start snapshot lists neither them, a folder above them nor anything inside them, and the file system created them after the session started (an older folder renamed or moved into place keeps its creation time and still counts as yours). Rule matches get the rule's lifespan.
    2. **Containers the session started for the project** (Docker containers, standalone Podman containers and standalone nerdctl containers; see Docker containers, Standalone Podman containers and Standalone nerdctl containers below).

    Everything else is proposed: files that existed before the session, and files the hook did not see the agent write (made by another program during the session), wait for `obit approve <id>`. Approving a project's proposal lets rule matches there register directly from then on; `obit reject <id>` means never register automatically in this project (a declined project is never registered directly, in any mode). Large things (over 1 GB or 200 files) the agent did not create are proposed as well.
  - `"auto"`: whatever automatic registration finds goes in directly, and you are told afterwards.
  - `"ask"`: everything waits as a proposal first.

  Dependencies, build output and caches (`node_modules`, `dist`, `.turbo`, `__pycache__` and the like) are never registered automatically or proposed in any mode; `obit mark` them yourself to clean them up. Git-tracked files are never registered automatically, and burials stay restorable; folder policies and trusting `.obitrules` always wait for you. After a mode change the background runner sorts the proposals still waiting under the new mode: what may go in directly is registered and announced, the rest keeps waiting.
- **Session diff** (with automatic registration on). A snapshot is taken when a session starts (kept in the data directory, nothing is added to your repository) and compared when it ends. Rule matches are handled by the mode above; new files no rule covers are neither registered nor proposed, since they may be code you have not committed yet or local configuration such as `.env`. At the next session start the agent hears what was registered automatically. Items you resurrected or spared are not registered again until they are written again.
- **End-of-session tidy-up.** When a Claude Code or Codex agent is about to stop and files it created this session are still unsorted (no lifespan, not tracked by Git, not in a proposal), FileTomb asks it to go through them: debug scripts, logs, screenshots and temporary output get `obit mark <path> 2d` or `obit bury`, deliverables stay. Only that agent's own new files are listed, at most once per session, and nothing is said when there are none. Agents that cannot be asked to continue hear it at the next session start in the project. Turn it off with "End-of-session tidy-up" in Settings, or `[hooks] session_cleanup = false`.
- **Git is asked again before burial.** Anything registered by rule or proposal is not buried if it has been committed by the time it expires.
- **Proposals expire on their own.** Files that no longer exist are not listed; the background runner asks Git per project in batches, drops entries that were committed or deleted, and withdraws proposals with nothing left (recorded in the audit log, not counted as a rejection). If the project folder or repository is temporarily unreachable (renamed, drive offline), the proposal is kept as is.
- **Grave notices.** When an agent's tool call touches a path that is buried and still restorable (or something inside a buried directory), FileTomb tells it the grave number, when it was buried, how long it stays restorable and `obit resurrect <id>`. It only informs: the tool call is never blocked or changed, and each grave is mentioned once per session. Claude Code and Codex hear it before the tool runs; other agents at the point listed in `obit init --show`. Existing installations get it by running `obit init` again.
- **Session summary (optional).** To save the agent's tokens, a session starts with only the proposals that need your decision and what was just registered automatically. Turn on "Session summary" in the desktop app's Settings, or set `[hooks] session_summary = true` in `config.toml`, and the agent also hears this project's items due within 24 hours and its recent restorable burials (`obit mktemp` scratch directories excluded).
- **Upcoming expiries (with the session summary on).** At session start the agent sees this project's items due within 24 hours.

```powershell
obit proposals           # proposals waiting for you, and what was registered without asking
obit approve 3           # approve: register what it lists
obit reject 3            # reject
obit spare 12            # undo an automatic registration: it stays where it is, without a lifespan
```

## Codex

```powershell
obit init -g --agent codex   # ~/.codex/hooks.json plus a block in AGENTS.md; obit init --agent codex installs into this project
```

- One `hooks.json` serves Windows and WSL: `command` is `/mnt/d/…/obit.exe hook codex` (WSL calls the Windows build through interop) and `commandWindows` is the Windows command in PowerShell form (`& "D:/…/obit.exe" hook codex`), because native Codex runs hooks in PowerShell. `/mnt/<drive>/…` paths from WSL become `<drive>:\…`; paths inside WSL's own file system (`/home/…`) are skipped for now.
- Codex edits files with `apply_patch`; FileTomb reads the patch for added, changed and moved files (deleted ones do not count).
- **Codex runs only hooks you trusted.** After installing, open Codex, run `/hooks` and trust FileTomb's hooks. Project hooks also need the project itself to be trusted.
- A project install refuses to write if `.codex`, `.claude` or a backup file is a link pointing outside the project.

## Other agents

```powershell
obit init -g --show                         # a short summary of every supported agent and what is installed (--verbose: how far each integration goes)
obit init -g --agent gemini,cursor          # install one or several; without -g, into this project only
obit init -g --agent gemini --mcp --skill   # also register the MCP server and install the Skill (where supported)
obit init -g --agent gemini --uninstall     # remove only what FileTomb added
```

Without `--agent` only Claude Code is installed (Codex as in the previous section); FileTomb never installs into other agents on its own.

| Method | Agents |
|---|---|
| Native hooks | GitHub Copilot (VS Code and Copilot CLI), Cursor, Gemini CLI, Factory Droid, Trae / Trae CN, Kimi, Mistral Vibe, Google Antigravity; Tencent CodeBuddy (CLI and IDE), Qoder / Qoder CN / Lingma, Zhipu ZCode |
| Plugin (FileTomb installs a small plugin that calls `obit hook`) | OpenCode, OpenClaw, Pi, Oh My Pi, Hermes, Cline, Kilo Code, MiniMax Code, DeepSeek Harness |
| Rules file and MCP only | Roo Code, Windsurf, WorkBuddy, QoderWork |

- Agents differ in what they support: registration after writes, the session-start notice, the delete guard, MCP and the Skill. The [agent coverage table](agents.md) lists "supported / limited / unsupported" with reasons; it is generated by `obit init --show --format markdown` from the capability declarations in the code, and a test fails if the two disagree. The delete guard is enabled only where the host proves the command runs locally and in which shell.
- Where public documentation is not enough to write safely (OpenClaw's JSON5 config, Windsurf's and Cursor's global rules, some MCP locations), `obit init` prints the complete manual steps and reports "incomplete, manual steps required". It never pretends to have installed something and never writes to guessed folders.
- Plugins need you to confirm they run locally (for example `OBIT_OPENCODE_LOCAL=1` or `OBIT_CLINE_LOCAL_SHELL=bash`); the install output says what to set. Operations that run remotely or in the cloud never register a local file with the same name.

## Docker containers

```powershell
obit docker add web-1 3d       # register a container by name or ID; it expires in three days
obit docker list               # registered containers (--json works too)
obit resurrect <id>            # start a container that was stopped at expiry
```

### Set a lifespan when starting a container

Temporary containers are easiest to forget when no lifespan is set up front. `docker run -d` prints the full container ID to standard output, so you can pass it straight to `obit docker add`:

```powershell
# PowerShell
$cid = docker run -d --name tmp-redis redis:7
if ($LASTEXITCODE -eq 0) { obit docker add $cid 4h }
```

```bash
# Bash / zsh (no name required; pass the returned ID directly)
cid=$(docker run -d redis:7) && obit docker add "$cid" 4h
```

`obit docker add <name-or-id> <lifespan>` accepts a container name, a short ID or the full 64-character ID, and has no `--at` or `--note` flags. It prints the ledger number and expiry time (`#<id> docker:<name> (<12-char-id>)  expires <time>`). Do not pass `--rm` to `docker run`: Docker removes an AutoRemove container as soon as it stops, so `obit docker add` refuses to register it. Before expiry, use the number from `obit docker list` or `obit list` with `obit extend <id> <lifespan>` or `obit spare <id>`.

### Inspect and recover stopped containers during retention

Once a container expires and `docker stop` runs, it leaves `obit docker list` (which shows only active tracked containers) and moves into the graveyard for `[graveyard] retention_days` (7 days by default). Use these commands to review or bring back stopped containers during retention:

```powershell
obit graveyard                 # list all restorable burials; containers show as docker:<name> (<12-char-id>) with purge countdown
obit graveyard --json          # machine-readable output; filter burials where kind == "container"
obit stats                     # total graveyard count and the next purge time
obit resurrect <id>            # start the stopped container by its numeric graveyard ID and stop tracking it
```

Containers added manually with `obit docker add` are not bound to a project directory, so `obit graveyard --here` omits them; only containers registered automatically or approved from a project proposal match `--here`. On desktop, the tray menu shows the graveyard count and up to the 10 most recent burials (click one to resurrect it), and the window's Graveyard page lets you search by name, check remaining retention time and resurrect selected entries. The background runner does not send proactive desktop notifications when a container stops or approaches purge, so check `obit graveyard` or the Graveyard page when you want to review stopped containers before the retention window closes.

Volumes are never registered automatically. FileTomb only handles a volume you explicitly mark or bury; it does not remove images or networks.
- **Expiry means stopping.** After `docker stop` the container and its writable layer remain; `obit resurrect <id>` runs `docker start` and stops tracking its lifespan. Only after the retention period (`[graveyard] retention_days`, 7 days by default) is it removed with `docker rm`, never with `-v` or `-f`. If you start the container during retention, FileTomb keeps it and stops tracking it even if you stop it again (containers stopped by older versions have no recorded start time and are kept as well, still restorable with `obit resurrect <id>`). `obit purge` and `--all` also wait for the retention period for containers. Recycle mode does not apply to containers: they are still stopped first and removed after retention.
- **Containers are identified by full ID.** Names are only for display; before every stop, start or remove the full ID and creation time are checked again, and nothing happens if they differ. FileTomb also records the Docker context and daemon a container lives on and only ever acts on that daemon, so switching `docker context` cannot redirect it. A container you removed outside FileTomb is recorded as removed externally and its record is cleared. A container started with `--rm` (AutoRemove) would be deleted by Docker when stopped, so FileTomb refuses to register it.
- **With automatic registration on, containers from an agent session are registered too.** While it is off (the default) FileTomb does not look for containers; `obit docker add` registers one by hand. With it on, when a session ends FileTomb looks in the background for the containers created during it: only those whose compose working directory or bind mounts are inside the project; others may be ones you started elsewhere and are left alone. Those found get a 3-day lifespan and you are told afterwards; after `obit spare <id>` the session does not register that container again. When the session did not run in a Git project (one opened in your home folder, say), or several sessions claim the same container, it is unclear who started it, so it waits as a proposal for your approval. With `[proposals] mode = "ask"` they are proposed instead and tracked only after `obit approve`. Each container gets one proposal at most. Hooks never call Docker; if Docker is not installed or not running, this is skipped quietly and `obit doctor` explains why; a container proposal cannot be approved while Docker is not running, `obit proposals` and the For you page say so, and it can be approved once Docker is up.

### Give a volume a lifespan or bury it now

Use `obit mark --docker-volume cache 3d` (`add` is an alias) to bury `cache` in three days, or `obit bury --docker-volume -- cache` to bury it now.

Docker must be in Linux container mode. Only local volumes using the `local` driver without extra options are supported. On first use, Docker pulls a pinned Debian helper image if it is not already available.

Leave room in the graveyard for a full archive. FileTomb checks the archive before removing the volume; if archiving fails, the volume stays. A volume referenced even by a stopped container, or whose path overlaps a bind mount, is left alone.

`obit resurrect <id>` recreates the volume under its original name with a permanent `io.obituary.restore` label. If that name already exists, even on an empty volume, nothing is overwritten.

Docker events are checked before and after removal. If deletion cannot be confirmed, keep the verified archive and check `obit doctor`; do not assume the volume was buried successfully.

The delete guard recognizes `docker volume rm`, `docker volume remove`, `docker volume prune`, `docker compose down -v` (or `--volumes`), the standalone `docker-compose down -v`, `docker rm -v` / `docker container rm -v` (which also delete a container's anonymous volumes) and `docker system prune --volumes`, including combined short options such as `-fv` and `-vf`; the `v` in a value such as `-f v.yml` does not count. It suggests `obit bury --docker-volume` only for a plain `docker volume rm` with explicit names; it does not guess what a prune would remove. The denial for `docker rm -v`, `docker compose down -v` and `docker-compose down -v` notes that the same command without `-v` keeps the volumes, and that their data should be backed up by hand first.

### Standalone Podman containers

```bash
obit podman add web-1 3d       # register a standalone Podman container by name or ID
obit podman list               # list tracked standalone Podman containers (--json works too)
obit resurrect <id>            # start a stopped container during retention
```

`obit podman add <name-or-id> <lifespan>` accepts a container name, a short ID or the full 64-character ID, and has no `--at` or `--note` flags. It prints `#<id> podman:<name> (<12-char-id>)  expires <time>`, and before expiry you can run `obit extend <id> <lifespan>` or `obit spare <id>` using the ledger number.

- **Standalone non-Pod containers only.** Pod members, infra containers, `kube play` service containers and containers started with `--rm` (AutoRemove) are refused at registration and never proposed; Pods, images, volumes, build caches and Podman Machine VMs are left untouched.
- **Expiry means stopping, verified by full ID and pinned engine.** At expiry FileTomb runs `podman stop` and keeps the writable layer; the container moves into the graveyard (`kind == "podman-container"` in `obit graveyard --json`) for `[graveyard] retention_days` (7 days by default), where `obit resurrect <id>` starts it and stops tracking it. If you restart the container yourself during retention, FileTomb keeps it and stops tracking it. Only after retention does FileTomb run `podman rm` (never `-v` or `-f`). Recycle mode does not apply to containers. Every stop, start or remove re-verifies the full ID, creation time and pinned Podman engine/storage identity (local rootless/rootful storage root, or the default named Podman Machine connection on Windows/macOS).
- **Auto-discovery, diagnostics and ledger compatibility.** With automatic registration enabled, session finish discovers standalone Podman containers created during the session via compose working directory (`com.docker.compose.project.working_dir` or `io.podman.compose.working_dir`) or a bind mount inside the project (3-day lifespan, following the same tiered/ask proposal rules as Docker). Records coexist with existing Docker container and volume entries in the v18 ledger without breaking backward compatibility. When Podman is not installed or unavailable, FileTomb skips it quietly and `obit doctor` reports `podman` as `INFO` (and checks `podman-targets` when records exist); Podman proposals cannot be approved until Podman is running.

### Standalone nerdctl containers (containerd / Rancher Desktop)

```bash
obit nerdctl add web-1 3d      # register a standalone nerdctl container by name or ID
obit nerdctl list              # list tracked standalone nerdctl containers (--json works too)
obit resurrect <id>            # start a stopped container during retention
```

`obit nerdctl add <name-or-id> <lifespan>` accepts a container name, a short ID or the full 64-character ID, and has no `--at` or `--note` flags. Before expiry you can run `obit extend <id> <lifespan>` or `obit spare <id>` using the ledger number.

- **Standalone non-Compose, non-Kubernetes containers only.** Containers in the `k8s.io` namespace or with `io.kubernetes.*` / `io.cri-containerd.*` labels, Compose project containers, orchestrated/service containers and containers started with `--rm` (AutoRemove) are refused at registration and never proposed; images, volumes, build caches and Kubernetes workloads are left untouched.
- **Expiry means stopping, verified by full ID and pinned namespace.** At expiry FileTomb runs `nerdctl stop` and keeps the writable layer; the container moves into the graveyard (`kind == "nerdctl-container"` in `obit graveyard --json`) for `[graveyard] retention_days` (7 days by default), where `obit resurrect <id>` starts it and stops tracking it. If you restart the container yourself during retention, FileTomb keeps it and stops tracking it. Only after retention does FileTomb run `nerdctl rm` (never `-v` or `-f`). Recycle mode does not apply to containers. Every stop, start or remove re-verifies the full ID, creation time and pinned containerd engine and namespace.
- **Auto-discovery and diagnostics.** With automatic registration enabled, session finish discovers standalone nerdctl containers created during the session via bind mounts inside the project (3-day lifespan, following the same tiered/ask proposal rules as Docker and Podman). When nerdctl / containerd is not installed or unavailable, FileTomb skips it quietly and `obit doctor` reports `nerdctl` as `INFO` (and checks `nerdctl-targets` when records exist); nerdctl proposals cannot be approved until nerdctl is reachable.

## Delete guard: anything an agent deletes can come back

```powershell
obit init -g --guard-rm                 # Claude Code; add --agent codex for Codex. Off by default
```

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="assets/readme/i18n/en/delete-guard-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="assets/readme/i18n/en/delete-guard-light.svg">
    <img alt="Delete guard: the agent issues rm -rf build; FileTomb stops this one execution (deny, never rewrite) and tells the agent the equivalent obit rm -rf build; the agent runs that, the folder goes to the graveyard, and obit resurrect &lt;id&gt; puts it back" src="assets/readme/i18n/en/delete-guard-light.svg" width="100%">
  </picture>
</p>

When it is on and an agent runs `rm -rf build`, `rmdir`, `git clean -fdx`, `Remove-Item -Recurse` or a similar delete, FileTomb stops that execution and tells the agent the equivalent command, such as `obit rm -rf build`. Once the agent uses it, things go to the graveyard instead of disappearing, and `obit resurrect <id>` puts them back.

- **Deny, never rewrite.** FileTomb does not rewrite the agent's command: Claude Code checks permissions against the rewritten command, so rewriting would defeat your `deny` rules. Denying and letting the agent issue the equivalent command keeps all your permission rules in force.
- **A literal delete is stopped.** When `rm`, `rmdir`, `git clean` or `Remove-Item` (including aliases such as `del`, `rd`, `ri`) appears at any command position, whether after `&&`, `||`, `;`, in a pipeline, `$(…)`, a subshell, a condition or a loop, that execution is stopped: for example `rm -rf build && npm run build`, `rm -rf build 2>/dev/null` or `git clean -fdx && npm ci`. `rm` inside strings, comments or `echo` arguments does not count; neither do previews such as `rm --help`, `git clean -n` and `Remove-Item -WhatIf`.
- **`wsl --unregister` is stopped.** The delete guard also stops `wsl --unregister` (including `wsl.exe`, full paths, `=` flags, and invocations through `cmd /c` or `powershell -Command`), which permanently destroys an entire WSL distribution and its virtual disk (`ext4.vhdx`). FileTomb does not bury or resurrect WSL distributions; the denial points to `wsl --export <distro> <backup.tar>` as the backup step before manual confirmation. Read-only and non-destructive commands such as `wsl --list`, `wsl --status`, `wsl --export`, `wsl --terminate` and `wsl --shutdown` pass through.
- **Podman data deletion is stopped.** The delete guard also stops Podman commands that destroy data: `podman volume rm` (or `remove`), `podman volume prune`, `podman compose down -v`, the standalone `podman-compose down -v`, `podman system prune --volumes`, `podman rm -v` / `podman container rm -v`, and `podman system reset`, which deletes every container, image, pod and volume on the machine (including `podman.exe`, full paths, global options such as `--connection`, `--url` and `--root`, combined short options such as `-fv`, and invocations through `cmd /c` or `powershell -Command`). FileTomb does not bury or resurrect Podman volumes and never rewrites these commands to `obit bury --docker-volume`; the denial points to `podman volume export <name> -o <backup.tar>` as the backup step before manual confirmation. `podman volume ls`, `podman compose down` without `-v`, `podman rm <container>`, `podman --version` and commands with `--help`, `--dry-run` or `--volumes=false` pass through.
- **List targets selected at runtime before burying them.** Bash `find -delete`, `find -exec rm` (including `-execdir`) and `xargs rm`, as well as PowerShell `Get-ChildItem … | Remove-Item`, are denied without a rewrite. List and review the matches first, then pass the explicit paths to `obit rm -- <path>...`, individually or as a batch. A `find` that only searches or lists paths still runs. The guard does not inspect arbitrary wrappers such as `sudo rm` or `bash -c '…'`.
- **Codex on Windows: substitutions count even inside quotes.** Codex on Windows passes the command through another shell, where quoting can fail, so text that Bash would keep literal may run. In a Codex command on Windows, every backtick span and `$(…)` is therefore read as Bash and as PowerShell wherever it appears, including quotes, quoted heredocs and comments, and a deletion inside one stops that execution. Text containing backticks passes when an editing tool writes it to a file and the command receives the file path.
- **Never falls back to a real delete.** Every path given to `obit rm` / `obit remove-item` / `obit git-clean` is buried; when the guard refuses one (drive roots, system folders, the user profile itself and so on) the error follows `rm`'s format and the exit code is non-zero.
- Files tracked by Git are buried too, so uncommitted changes can be recovered (this is a deliberate delete by the agent, unlike automatic registration, which never touches tracked files).
- `obit rm -rf` on a folder that contains `.git` buries the whole repository: a real `rm -rf` would destroy it, burial can at least be undone, and refusing might push the agent to `/bin/rm`. Protections that cannot be forced (system folders, user folders) still apply.
- **The equivalent command is deliberately narrow.** It must never select more than the original, so FileTomb does not translate across shells and only offers one for the forms in the table below. Otherwise the delete is still stopped; the reason says why no equivalent applies and that `obit bury <path>` (literal paths) and `obit git-clean` delete restorably, and the agent rewrites the command with them.

  <details>
  <summary>What is stopped and what passes, per host</summary>

  | Host | Stopped, with an equivalent command | Stopped, with the reason and general guidance | Passes |
  |---|---|---|---|
  | Claude Code (Bash tool) | `rm`, `rmdir`, `git clean`, optionally preceded by a literal `cd x` (joined with `&&`, `;` or a newline); `rm -f *.log` (when no file in the folder starts with `-`), `rm -rf ../dist`, `rm -- "$target"` (variables after `--`) | Every other literal delete: other statements before or after (`npm …`, `trap`, `hash`), variables before `--` (they may expand to options), POSIX absolute paths starting with `/`, redirections, `\|\|`, pipelines, `$(…)`, interactive deletes, `/usr/bin/rm` with a path | Commands that do not delete |
  | Codex, under WSL's `/mnt/<drive>` | A single `rm` / `rmdir` whose arguments are relative paths without `..`, `~`, wildcards or quotes (use `obit.exe` through interop) | Every other literal delete, including `git clean` and paths into WSL's own file system | A working directory inside WSL's own file system |
  | Codex, declared Windows PowerShell | A single `Remove-Item` or alias with one literal path (`-Recurse`, `-Force` allowed) | Every other literal delete: multiple statements, pipelines, other parameters such as `-ErrorAction`, provider paths, `~`, wildcards, backticks | Text inside curly-quoted strings |
  | Codex on Windows with an unknown shell | — | Deletion inside raw backtick or `$(…)` fragments | Other commands |
  | pwsh on Linux, `git rm` | — | — | Everything |

  More rules for the equivalent command: the delete must be the **last segment** of the command, joined only with `&&`, `;` or newlines (`obit rm` and `rm` do not succeed and fail in exactly the same cases, so a later command that depends on the exit code could diverge). File names ending in a dot or space get none (Windows would normalise them into another name), and neither do Bash commands containing carriage returns, NUL bytes, backticks, or both a backslash continuation and a `#` comment, or more than one continuation. A literal delete in any of these is still stopped. Use the same `obit` path in commands as the installed hook.

  </details>

- You can use them yourself: `obit rm`, `obit rmdir` and `obit git-clean` accept the common non-interactive options of `rm`, `rmdir` and `git clean` (unsupported ones such as `-i` or `rmdir -p` are errors, not silently ignored). `obit remove-item` takes one literal path (no wildcards, ignores `$WhatIfPreference`) and is not a full `Remove-Item`; for wildcards use `obit rm *.log` in bash. Known limits: [docs/architecture.md](architecture.md#威胁模型).
- Turn it off temporarily with `OBIT_GUARD_RM=0`. `obit stats` shows how many deletes were stopped and how much was buried.

## MCP server and Agent Skill

```powershell
obit init -g --mcp --skill                 # Claude Code; add --agent codex for Codex. Skill is installed by default; MCP is optional
obit init -g --show                        # also shows whether mcp / skill are installed and current
```

- **`obit mcp`** is a stdio MCP server exposing FileTomb's operations as tools the agent can call: `obit_mark`, `obit_mktemp`, `obit_bury`, `obit_resurrect`, `obit_extend`, `obit_spare`, and the queries `obit_list`, `obit_graveyard`, `obit_proposals`, `obit_stats` (`obit_graveyard` also records verified interrupted resurrections; the rest are read-only).
- **Your decisions stay yours.** Approving or rejecting proposals, trusting `.obitrules`, purging the graveyard and changing configuration have no MCP tools; the tool list is fixed by tests. The agent can only pass a proposal on to you.
- Paths must be absolute: the MCP server's working directory is not necessarily the agent's, so relative paths are not guessed. IDs are written `5` or `#5`; an unknown ID is an error and never falls back to a file name. At most 100 items per call; notes and session text up to 4 KiB (the same as the CLI); `obit_list`, `obit_graveyard` and `obit_proposals` return up to 200 entries per page, paged by ID with `limit` / `after`. Receipts carry a `version`; pass it back when paging, and if the list changed between pages you get `changed: true` and should read again from the start. Overlong text in receipts is truncated and marked, so receipts always fit the protocol's size limit.
- <details>
  <summary>Where it is registered</summary>

  - For Claude Code's user scope FileTomb uses the official command (`claude mcp add --scope user --transport stdio obituary -- <obit.exe> mcp` / `claude mcp remove --scope user obituary`; `--dry-run` prints the full command). This needs Claude Code 2.1.318 or newer (`claude update`): older versions write that file without taking a lock. `~/.claude.json` is a state file Claude Code rewrites constantly, so FileTomb only reads it. Project scope writes `.mcp.json` directly.
  - Codex gets `[mcp_servers.obituary]` in `config.toml`, wrapped in `# obit:mcp:begin` / `# obit:mcp:end` comments. Uninstalling removes the whole marked block, including options you added inside it (such as `enabled` or `env`). If the command or arguments inside the block were changed, or `obituary` is also defined outside it, FileTomb does not recognise the block and neither installs nor removes it.

  </details>

- The **Agent Skill** is a `SKILL.md` telling the agent when to give its output a lifespan, how to delete restorably, and which decisions belong to you. Claude Code gets it in `~/.claude/skills/obituary/`, Codex in `~/.agents/skills/obituary/` (projects: `.claude/skills/`, `.agents/skills/`). A `.obituary-skill` file next to it records the hash at install time: once you edit the Skill, FileTomb no longer overwrites or removes it.
- A plain `obit init -g` installs or refreshes the Skill (`--no-skill` skips it) and refreshes an existing Codex MCP block (for example after `obit.exe` moved). MCP registration remains opt-in. Claude Code's user-scope MCP registration is the exception: the official command can only remove and re-add, which is not atomic, so a plain refresh only reports "outdated" with the manual command; pass `--mcp` to replace it. A broken extension config never blocks installing the hooks; it only produces a warning.
- The installer runs only a `claude.exe` from an absolute PATH directory (for npm installs it follows `claude.cmd` to the exe behind it) and refuses one in the current folder or repository, so running `obit init` inside someone else's repository cannot execute a program planted there. The check uses the folder's identity on disk, not its spelling, so another name (a junction, `\\localhost\C$`, a short name, a hard link) does not get around it. Manual commands whose arguments contain double quotes need PowerShell 7.3 or newer.
- With `mode = "recycle"` in `config.toml`, restore ordinary files from the system Recycle Bin. Directories go to the graveyard and can be restored with `obit resurrect <id>`.
- Restart the agent after installing. `obit doctor` checks whether both are installed and point at the current `obit.exe` (not installed is fine; they are optional). It only shows the configuration is right, not that the agent has connected.

## Lifespans for agent output by rule

```powershell
obit rules                       # the rules in effect here (built-in plus a trusted .obitrules)
obit rules check debug.log out/  # preview what would be registered and by which rule (changes nothing)
obit rules apply debug.log       # register by rule
$dir = obit mktemp 1d            # a temporary folder that buries itself: .obit/tmp/ in a project (not in Git), otherwise the system temp folder; in bash: dir=$(obit mktemp 1d)
```

`obit rules apply` registers by rule at any time; with automatic registration on, the hooks register by these rules too. Built-in rules cover common agent clutter: `.playwright-mcp/`, `test-results/`, `*.log` and more; backups left when editing (`*.bak`, `*.bak.*`, `*.orig`, `*.rej`, `*.old`, `*.backup`, `*~`) are kept 7 days, while LevelDB's `LOG.old` is left alone. A `.obitrules` file at the project root uses `.gitignore` syntax with a lifespan after each pattern:

```
output/**        7d      # every item under output gets its own lifespan
!output/keep/**          # never touch (negation wins, even over registering a parent folder)
test-results/    off     # turn off a built-in rule
```

Unlike `.gitignore`: negation wins rather than the last match; on Windows matching ignores case (including non-ASCII letters, regardless of Git's `core.ignorecase`); an invalid pattern (such as an unclosed `[`) is an error naming the file and line, and automatic registration in that project pauses instead of quietly treating it as no match. The same happens if a trusted `.obitrules` is deleted, until you run `obit untrust`.

**Hard rules for automatic registration:** only untracked items inside a Git work tree; a folder with even one tracked file is never touched; if Git cannot answer, skip; an existing lifespan is never shortened.

**Project rules must be trusted first.** A repository's own `.obitrules` has no effect until you have reviewed it and run `obit trust` (so someone else's repository cannot use rules to take your private files). Trust records the file's SHA-256; any change needs a new review. Non-interactive sessions need `--yes`; in CI you can set `OBIT_TRUST_PROJECT_RULES=1`.

Durations: `s` `m` `h` `d` `w`, combinable (`1d12h`). Query and result commands (`list`, `graveyard`, `proposals`, `stats`, `mark`, `bury`, `resurrect` and others) support `--json` for scripts and agents; delete wrappers such as `obit rm` keep their original command's output format and have no `--json`.

A bare number in `resurrect` and `purge` (`5`, `#5`) is always an ID; an unknown ID is an error and never falls back to a file name. For a file whose name is a number, write `./5` or an absolute path. Paths given with short names (such as `DIRECT~1`) are expanded to long names first.

## Safety

On a local Windows drive, `obit bury ./NUL` buries the actual file named `NUL` in the current directory, not the null device. `CON`, `PRN`, `AUX`, `COM1`–`COM9`, `LPT1`–`LPT9` and their extensions (such as `con.txt`) work the same way. You can mark these files, restore them under their original names without overwriting an existing file, or purge their graves. A drive-qualified literal path such as `\\?\C:\work\NUL` also works. Use graveyard mode: the Windows Recycle Bin, device paths such as `\\.\NUL`, UNC paths with reserved leaves, and reserved names in parent directories are not supported for these operations.

- **Bury, then purge.** Expired items move to the graveyard and are kept for 7 days (`retention_days` under `[graveyard]` in `config.toml`) before the real delete; until then, `obit resurrect` brings them back. The graveyard is on the same drive (the data directory's graveyard on that drive, a hidden `.obituary` at the root of other drives), so burial is a rename: fast, and never half done. With `mode = "recycle"` under `[graveyard]`, restore ordinary files from the system Recycle Bin and directories from the graveyard with `obit resurrect`.
- **Purging is the only permanent delete.** Every burial creates its own grave folder and records its file ID. Before purging or resurrecting, FileTomb checks that the grave is still that folder, holds exactly one item, and that item is the object that was buried. A damaged ledger or a graveyard swapped for a link therefore cannot delete anything outside the graveyard.
- **Resurrection only goes back to where it came from.** If the name is taken there, nothing is overwritten: the item comes back next to it as `name (resurrected).ext`, both are kept, and the receipt shows the real path. The original path is the original location: on Windows a deleted parent folder is recreated; on macOS and Linux, manual and non-recursive burials retain strict full-chain original inode verification untouched, while recursive watch burials carrying a verified policy-root anchor (`WatchRootID`) safely rebuild missing parent directories via `openat`/`mkdirat` + same-volume serial checks only when the policy root is intact, no missing ancestor was a symlink, depth is ≤ 8, and Guard allows it—re-verifying the chain right before the atomic rename. Batch resurrection executes in topological order (shallower folders before deeper files) so original parent directories land first; if a nested file is restored first and an empty watched folder is restored later onto an existing ordinary directory of the same name, FileTomb reuses the existing folder and clears the empty grave shell cleanly (directories containing real files or `desktop.ini` still keep `(resurrected)` protection). What is refused is being redirected: a parent that became a junction or symbolic link, a junction retargeted, a drive letter now on another volume (the grave stays as it is). The target folder is pinned for the final move, so a rename or relink after the check cannot change where it lands. Resurrecting by path prefers an exact match; a match that differs only in letter case must be unique, otherwise use the ID.
- **Files, not file names.** Every record keeps the volume serial number and 128-bit file ID: renamed or moved files are still found, and a different file now at the old path is left alone. Identity is checked again right before deleting. Files with more than one hard link are refused by default; only when every hard link resides inside verified graves and you explicitly confirm in the window will FileTomb re-verify 0 external hard links in real time before purging, while any external hard link always remains blocked. Unrelated same-volume multi-linked files whose hard links all lie outside a target directory no longer block directory burial preflight or automatic registration overlap checks.
- **Protected paths.** Drive roots, `C:\Windows`, Program Files, ProgramData, and the user profile, Desktop, Documents, Downloads and similar folders themselves (and their parents) are refused, including redirected ones. Their contents can be given lifespans. Short names and junctions in parent folders are resolved to real paths first; links themselves are always refused.
- **Git repositories.** `obit add` and `obit bury` on a folder containing `.git` at any depth need `--force`, and the check is repeated at expiry; if it cannot finish, the burial is refused. The exception is the delete guard's `obit rm -rf`, which buries the whole thing exactly as a real `rm -rf` would delete it (see [Delete guard](#delete-guard-anything-an-agent-deletes-can-come-back)).
- **When unsure, don't delete.** A record is given up only when the file is known to be gone. Access denied, a removed volume and similar cases are retried later. Retries start a minute apart and wait longer each time, up to a day; after 12 failures in a row FileTomb stops and waits for you, with the reason in `obit list` and under "Burials that failed" on the window's For you page: `obit extend <id> 1m` (Retry in the window) tries again, `obit spare <id>` (Stop tracking) leaves it where it is. Before a large folder is buried, FileTomb searches it for Git repositories for up to 30 seconds and buries it only once the search is done, trying again later if it is not; a folder holding a repository is not buried.
- **Everything is recorded.** Every add, extension, cancellation and deletion goes into the audit log (`obit log`).

## Background

With desktop supervision enabled, the tray handles expiries as they occur and an independent job checks once an hour. Editions without a tray check every five minutes.

Windows starts the tray with a scheduled task at sign-in (and after an in-place update, restarts it detached from the parent process group / Job Object with health probing, falling back to a direct tray launch with one automatic retry if the scheduled task cannot bring it up), macOS uses a user LaunchAgent, and Linux uses a user systemd service in a graphical session. After a crash the system waits 60 seconds before restarting; after the third crash in 15 minutes, it stops trying.

On Windows, an old scheduled task is migrated only if it matches the one FileTomb created for this installation. Its original definition is saved for rollback; modified or disabled tasks stay as they are.

The task is hidden, runs on battery, and catches up on missed runs (shutdown, sleep). Agent hooks also do a round at session start and end; `obit reap` runs one now. Queries such as `list`, `graveyard`, `stats` and `log` are read-only and never bury anything.

```powershell
obit init                       # tray starts at login; --uninstall removes it
obit daemon enable              # tray at login plus the fallback scheduled task (--dry-run lists what would be installed)
obit daemon status              # current mode and the next expiry (--json)
obit daemon disable             # remove the scheduled task and login start, and stop the running daemon (--dry-run previews)
```

After registering (`add`, `approve`, `mktemp`, `rules apply`) or burying, if no runner serves your data directory, FileTomb starts a temporary resident process and suggests `enable`. A scheduled task serving a different data directory (for example after moving it with `OBIT_HOME`) counts as none; `obit daemon status` points this out.

When automatic registration is enabled, a healthy resident accepts the write event and finishes registration in the background. A new file can take a moment to appear in `obit list`. Without a resident, hooks register directly and queue the event on disk if the ledger lock is busy. `obit doctor` reports a backlog.

Data lives in `%LOCALAPPDATA%\obituary`: `store.json` (ledger), `audit.jsonl` (audit log), `obitd.log` (daemon log), `graveyard\` (this drive's graveyard); the full list is in [docs/architecture.md](architecture.md#数据布局). Configuration is `%APPDATA%\obituary\config.toml`; `obit config` shows it and `obit config --create` writes a commented default:

```toml
[graveyard]
mode = "graveyard"      # or "recycle": files go to the system Recycle Bin, directories to the graveyard for recovery with obit resurrect
retention_days = 7      # days the graveyard keeps things
max_size = ""           # optional graveyard capacity limit, e.g. "500MB", "5GB", "10GiB"; empty, "0" or "unlimited" disables it

[ui]
language = "auto"       # interface language: "auto", "en", "zh-CN", "zh-TW" or "ja"
size_unit = "mb"        # file size display unit: "mb" (default, decimal 1000) or "mib" (binary 1024); switch via obit config --size-unit or OBIT_SIZE_UNIT
```

When `max_size` is set (or via `obit config --max-size 5GB`), FileTomb tracks the disk usage of local file and directory burials currently in the graveyard (recursively summing actual bytes without following symbolic links; container burials without a disk payload are excluded):

- **FIFO auto-purge when total usage exceeds the limit**: when burying a normal item pushes graveyard usage over `max_size`, FileTomb purges the oldest graves first (`buried_at` ascending, then ID ascending) through the verified purge path until usage is back within the limit, recording `graveyard_capacity_fifo` in the audit log. Lowering the limit via `obit config --max-size` or the desktop Settings page previews which graves would be purged and asks for confirmation before saving and purging (`--dry-run` previews without changes; `--yes` skips the prompt in scripts).
- **Single item larger than the limit stays in place**: if an item itself exceeds `max_size`, FileTomb leaves it untouched at its original path, neither burying it nor evicting existing graves, and sends it to the **For you** queue (`obit proposals` or the window's For you page) so you can permanently delete it, extend its lifespan, stop tracking it, or raise the limit.

A misspelled key makes the configuration invalid instead of being ignored: the error and `obit doctor` name the file, line and key, and suggest the closest correct key (for example `retention` → `retention_days`). Otherwise a typo would leave the default in force and graves would be purged earlier than you expect.

`OBIT_HOME` (data), `OBIT_CONFIG_DIR` (configuration) and `OBIT_USER_HOME` (user home) move these locations; when looking for Claude Code and Codex configuration, `obit init` also honours `CLAUDE_CONFIG_DIR` and `CODEX_HOME`. The tests use these variables for isolation.

## Build

Go 1.26+. On Windows:

```bash
go build -o bin/obit.exe ./cmd/obit
go build -ldflags=-H=windowsgui -o bin/obitd.exe ./cmd/obitd   # required, or a console window appears at login
CGO_ENABLED=0 go build -tags desktop,production -ldflags "-H windowsgui" -o bin/obit-gui.exe ./cmd/obit-gui
go test -short ./...                                           # the fast tier; the full suite runs in CI
```

On macOS / Linux there are two programs, the command line and the daemon:

```bash
go build -o bin/obit ./cmd/obit
go build -o bin/obitd ./cmd/obitd
```

Keep the three Windows executables (and `filetomb-shell.dll` from `windows/shell-ext/` for the Windows 11 top-level context menu, built via `windows/shell-ext/build.ps1`) in one folder, and the two macOS / Linux programs likewise. The small window's frontend is in `cmd/obit-gui/frontend` (React, pnpm); the built `dist/` is committed, so changing Go code needs no Node. When changing the UI: `pnpm install`, `pnpm dev` for a preview, `pnpm build` to update `dist/`. Real Recycle Bin tests are skipped unless `OBIT_TEST_RECYCLE=1`, in which case test files go to your Recycle Bin.

