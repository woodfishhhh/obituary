# Folder policies

A folder policy gives everything that lands in a folder its own lifespan. Downloads is the usual one:

```powershell
obit watch C:\Users\you\Downloads 2w        # files that land in Downloads are buried two weeks later
obit watch C:\Users\you\Archive 30d --scope recursive --clean-empty-dirs --max-depth 8 --max-items 500 # opt-in recursive mode (adds --clean-empty-dirs for safe leaf empty-folder cleanup)
obit watch --list                           # folder policies, their exemptions and quiet periods
obit watch --remove C:\Users\you\Downloads  # remove a policy and the lifespans it registered
```

On macOS and Linux, approving a policy registers each top-level item separately. By default, its age starts when first seen. The policy folder is protected, expired subfolders only generate proposals, and download temporary files are skipped.

By default, a regular file must stay quiet for ten minutes after expiry. A change in size or modification time or an open descriptor restarts the timer and keeps the file in place. Windows holds a handle that excludes writers during the move. On macOS and Linux a writer can still open the file between the check and the rename.

Automatic burial requires access to every process belonging to the file owner. It may ignore unreadable processes of other users, including root, only for your own files with neither group nor other write permission. Choose `propose` for individual review. Approval accepts gaps in the process list. A confirmed open file always stays in place and the reason is shown.

For individual approval, set `file_expiry = "propose"` under `[watch]`. Use `obit proposals` to review and `obit approve <ID>` to approve. Expired subfolders still produce proposals and stay in place even after approval on macOS and Linux.

```sh
obit watch "$HOME/Downloads" 2w
```

## How it takes effect

- **The policy itself needs your approval.** `obit watch` creates a proposal; it takes effect after `obit approve` or approval in the small window's "For you" page.
- **Ten quiet minutes first.** A file is buried once it has expired and has been left untouched for 10 minutes.
- **Subfolders get their own proposal.** An expired subfolder only produces a proposal and is buried after you approve it.
- **Duration edits apply to new files by default (optional recalculation for existing items).** Changing a folder policy's lifespan or age basis affects newly added files only by default; existing items keep their current burial dates. To also recalculate active existing items, check "Also recalculate existing items in this folder" in Settings (shortening previews exact counts and asks for confirmation before saving) or pass `--apply-existing` on the CLI (applied once the policy change is approved). Manually extended or customized items are never overwritten, shortened regular files always keep at least a 10-minute quiet buffer before moving to the graveyard, and expired subfolders still require your approval.
- **Protect specific subfolders (`--ignore-dir`).** Pass relative paths, absolute paths inside the watched folder, or `.gitignore`-style patterns (such as `deps`, `/top-only`, `android/ndk/deps`, `cache/*/deps`, `**/vendor`; pass `""` to clear), or pick nested subfolders in the desktop app under "Protection & filters". Matching directories and everything inside them are pruned from policy scans and never buried by the policy, while their parent folders drill down transparently so sibling folders and files still expire normally. Adding protected folders takes effect immediately; removing one asks for confirmation. This exemption applies only to the folder policy and Space Radar recommendations and never blocks an explicit `obit bury` or `obit mark`.
- **Desktop/Screenshots, app receive folders, filters, and async scans.** Beyond Downloads, Desktop (which automatically exempts `.lnk`, `.url`, `.desktop`, `.appref-ms` shortcuts and OS metadata such as `desktop.ini`, `.DS_Store`, `Thumbs.db`), and Screenshots, the desktop app discovers high-churn app receive folders in read-only mode (WeChat `FileStorage/File` and `xwechat_files/*/msg/file` monthly folders, QQ `FileRecv`, screen `Captures`, Telegram Desktop, and Feishu/Lark, strictly excluding chat databases and configs). Combine `--ignore-ext`, `--only-ext`, `--min-size`, and `--max-size` (or desktop preset chips) to protect documents or skip large files. Adding a policy on a large folder commits immediately and scans asynchronously in the background without freezing the window, cancelling at once if removed.
- Removing a policy cancels the lifespans it registered.

## Age basis & scan scope

- **Tracked by direct children (top-level units)**: By default, a folder policy registers and counts down each direct file or subfolder inside the watched folder as a single unit (`--scope top-level`). Only parent folders above a protected subfolder (`--ignore-dir`) drill down transparently so sibling folders and files continue expiring normally.
- **Opt-in recursive mode & safe empty-folder cleanup (`--scope recursive` / `--clean-empty-dirs`)**: When you want individual descendant files to expire independently, pass `--scope recursive` (or select Recursive subfolders in Settings → Cleanup & policies), with optional `--max-depth` (1–8, default 8) and `--max-items` (1–1000, default 500). Beyond the cap, an oldest-mtime sliding window tracks the oldest batch first and admits newer items as earlier ones expire, surfacing a degraded hint; scans skip nested `.git` repositories/worktrees (if the policy root itself is inside a Git repo, only `.git` entries and Git-tracked files are skipped), symlinks/junctions/reparse points, other policies, and graveyards. Files-only is the default; adding `--clean-empty-dirs` (or checking "Clean empty folders" in Settings) tracks **leaf empty subdirectories**—never containing subdirectories, `desktop.ini` custom-icon configs, or real files, allowing only single-link `.DS_Store` / `Thumbs.db` metadata ≤ 1 MiB—starting from `EmptySince` (when first continuously observed empty), grouping expired folders into one per-policy approval card, auto-withdrawing if repopulated before approval, and advancing bottom-up one level per scan cycle. Changing scope, enabling empty-folder cleanup, or raising limits requires confirmation, and using recursive features backs up the ledger before upgrading to v20 while non-recursive ledgers stay on v18/v19.
- **`first-seen` vs. `modified`**: The default `first-seen` ("counting from when FileTomb finds it") counts down from first detection—**later edits to a file or changes inside a subfolder do not extend its deadline** (regular files still wait for the 10-minute quiet period after expiry before burial, and expired subfolders wait for your approval). If you want active folders you edit frequently to extend automatically, choose `modified` ("counting from its last change", or `--age modified` in CLI).
- **Cross-platform safe resurrection**: Burials from recursive policies rebuild deleted parent directories safely across Windows, macOS, and Linux. Non-recursive records keep strict full-chain original inode verification untouched, whereas recursive records carrying a verified policy-root anchor (`WatchRootID`) rebuild missing parents via `openat`/`mkdirat` and same-volume serial checks only when the policy root is intact, no missing ancestor was a symlink, depth is ≤ 8, and Guard allows it—re-verifying right before the atomic rename. Batch resurrection orders folders before deeper files; restoring a purely empty watched folder onto an existing ordinary folder reuses it and clears the empty grave shell cleanly (directories holding real files or `desktop.ini` keep `(resurrected)` protection).

## Why there is no "last access time (`atime`)" mode? {#why-not-atime}

Safety comes first, so FileTomb deliberately does not support an age basis built on filesystem last-access time (`atime`):

- **Windows disables access-time updates by default**: On larger NTFS volumes, Windows 10 and 11 turn off `LastAccessTime` updates by default. Dependencies or files you read every day can keep a months-old download timestamp and get falsely flagged for cleanup.
- **Other platforms and background scanners distort `atime`**: Common Linux `relatime` / `noatime` mount options and macOS APFS lazy updates skip updating access time on routine reads, while antivirus scanners, desktop search indexers, and thumbnail previews can touch `atime` without you opening the file.
- **Safer alternative**: For tool caches or dependency directories (such as Gradle, Maven, or npm), combine `modified` with protected subfolders (`--ignore-dir`) to exempt core dependency directories, and leave fine-grained internal cache garbage collection to the build tool itself.

## Dates in Explorer

Tracked items in Downloads, on the Desktop and in folders under a policy show in Explorer as "name (11-13 burial)" while the real file name stays the same.

- The dates come from a hidden `desktop.ini` in the folder.
- `[explorer]` in `config.toml` turns them off (`enabled = false`) or on everywhere (`everywhere = true`).
- Removing a folder policy, pruning ignored subfolders (`--ignore-dir`), or rejecting a watched-folder proposal refreshes Explorer `desktop.ini` hints, directory read-only attributes, and Finder/Dolphin tags immediately without waiting for the next background tick.
- **Labels stay off for recursive policies**: To avoid `desktop.ini` / xattr write storms across deep trees and prevent self-written `desktop.ini` files from locking empty-folder detection, `--scope recursive` policies disable Explorer, Finder, and Dolphin labels (and clean up legacy labels when switching an existing policy to recursive); view dates in Calendar, `obit list`, and `obit watch --list`.
- Explorer caches folder views, so after extending a lifespan the same window may show the old date for up to a minute.

Finder and Dolphin show the burial date as a tag without renaming the file. Extending a lifespan updates the date. Untracking or uninstalling removes only tags FileTomb added. Nautilus has no date tag; use `obit list` instead.
