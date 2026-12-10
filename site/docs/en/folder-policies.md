# Folder policies

A folder policy gives everything that lands in a folder its own lifespan. Downloads is the usual one:

```powershell
obit watch C:\Users\you\Downloads 2w        # files that land in Downloads are buried two weeks later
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

## Age basis & top-level unit scanning

- **Tracked by direct children (top-level units)**: By default, a folder policy registers and counts down each direct file or subfolder inside the watched folder as a single unit. Only parent folders above a protected subfolder (`--ignore-dir`) drill down transparently so sibling folders and files continue expiring normally.
- **`first-seen` vs. `modified`**: The default `first-seen` ("counting from when FileTomb finds it") counts down from first detection—**later edits to a file or changes inside a subfolder do not extend its deadline** (regular files still wait for the 10-minute quiet period after expiry before burial, and expired subfolders wait for your approval). If you want active folders you edit frequently to extend automatically, choose `modified` ("counting from its last change", or `--age modified` in CLI).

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
- Explorer caches folder views, so after extending a lifespan the same window may show the old date for up to a minute.

Finder and Dolphin show the burial date as a tag without renaming the file. Extending a lifespan updates the date. Untracking or uninstalling removes only tags FileTomb added. Nautilus has no date tag; use `obit list` instead.
