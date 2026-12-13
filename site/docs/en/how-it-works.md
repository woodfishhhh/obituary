# How it works

## The life of a file

1. **Register**: give a file or folder a lifespan, an agent with `obit add debug.log 2h`, you with "Add to FileTomb" in Explorer's context menu; see [What goes in](./auto-register).
2. **Expire**: `obit list` shows what is left. Before then, `obit extend` adds time and `obit spare` stops tracking it while keeping the file.
3. **Bury**: when time is up it is reaped into the graveyard (`obit graveyard`), kept 7 days by default.
4. **Resurrect or purge**: during retention, `obit resurrect <id>` puts it back where it was and never overwrites; after retention it is purged (`obit purge`), the real delete.

Not sure something is still needed? `obit bury` it now: it stays restorable as it was for seven days.

## Where the graveyard lives

The graveyard is on the same drive (the data directory's graveyard on that drive, a hidden `.obituary` at the root of other drives), so burial is a rename: fast, and never half done.

Retention is set in the configuration. You can also send burials straight to the system Recycle Bin; then you restore from the Recycle Bin and `obit resurrect` cannot help:

```toml
[graveyard]
mode = "graveyard"      # or "recycle": files go to system Trash, directories to the graveyard
retention_days = 7      # days the graveyard keeps things
max_size = ""           # optional capacity limit, e.g. "5GB"; purges oldest graves first, oversized items wait for your review
```

Configuration is `%APPDATA%\obituary\config.toml`; `obit config` shows it and `obit config --create` writes a commented default.

## Why nothing else can be deleted

- **Purging is the only permanent delete.** Every burial creates its own grave folder and records its file ID. Before purging or resurrecting, FileTomb checks that the grave is still that folder, holds exactly one item, and that item is the object that was buried. A damaged ledger or a graveyard swapped for a link therefore cannot delete anything outside the graveyard.
- **Resurrection only goes back to where it came from.** If the name is taken there, nothing is overwritten: the item comes back next to it as `name (resurrected).ext`, both are kept, and the receipt shows the real path. Deleted parent folders are recreated on Windows; on macOS and Linux, non-recursive burials retain strict full-chain original inode checks, while recursive watch burials carrying a verified policy-root anchor (`WatchRootID`) safely rebuild missing parents only when the root is intact, missing ancestors were never symlinks, depth is ≤ 8, and Guard allows it. Batch resurrection restores folders before files, and restoring a purely empty watched directory onto an existing ordinary folder reuses it and clears the empty grave shell cleanly; a parent that became a junction or symbolic link, a junction retargeted, or a drive letter now on another volume is refused (the grave stays as it is).
- **Files, not file names.** Every record keeps the volume serial number and 128-bit file ID: renamed or moved files are still found, and a different file now at the old path is left alone. Identity is checked again right before deleting. Burying a file with multiple hard links is refused, as is a folder when any hard link lies inside it or link verification is incomplete; an unrelated multi-linked file wholly outside the folder no longer blocks folder preflight or auto-registration checks.
- **Protected paths.** Drive roots, `C:\Windows`, Program Files, ProgramData, and the user profile, Desktop, Documents, Downloads and similar folders themselves (and their parents) are refused, including redirected ones. Their contents can be given lifespans.
- **Git repositories.** `obit add` and `obit bury` on a folder containing `.git` at any depth need `--force`, and the check is repeated at expiry; if it cannot finish, the burial is refused.
- **When unsure, don't delete.** A record is given up only when the file is known to be gone. Access denied, a removed volume and similar cases are retried later. Retries start a minute apart and wait longer each time, up to a day; after 12 failures in a row FileTomb stops and waits for you, with the reason in `obit list` and under "Burials that failed" on the window's For you page: `obit extend <id> 1m` (Retry in the window) tries again, `obit spare <id>` (Stop tracking) leaves it where it is. Before a large folder is buried, FileTomb searches it for Git repositories for up to 30 seconds and buries it only once the search is done, trying again later if it is not; a folder holding a repository is not buried.
- **Everything is recorded.** Every add, extension, cancellation and deletion goes into the audit log (`obit log`).

## Background

With desktop supervision enabled, the tray handles expiries as they occur and an independent job checks once an hour. Without tray supervision for this data directory, the job runs every five minutes.

Windows starts the tray with a scheduled task at sign-in, macOS uses a user LaunchAgent, and Linux uses a user systemd service in a graphical session. After a crash the system waits 60 seconds before restarting; after the third crash in 15 minutes, it stops trying.

Agent hooks also do a round at session start and end; `obit reap` runs one now.

```powershell
obit daemon enable              # tray at login plus the fallback scheduled task (--dry-run lists what would be installed)
obit daemon status              # current mode and the next expiry (--json)
obit daemon disable             # remove the scheduled task and login start, and stop the running daemon (--dry-run previews)
```

Queries such as `list`, `graveyard`, `stats` and `log` are read-only and never bury anything.

## Where the data lives

Data lives in `%LOCALAPPDATA%\obituary`: `store.json` (ledger), `audit.jsonl` (audit log), `obitd.log` (daemon log), `graveyard\` (this drive's graveyard).

`OBIT_HOME` (data), `OBIT_CONFIG_DIR` (configuration) and `OBIT_USER_HOME` (user home) move these locations.

Opening the window again brings the window for the same data directory to the front. A different `OBIT_HOME` opens a separate window. Non-default directories are shown in the window title.
