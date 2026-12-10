---
title: 'Renaming to FileTomb (v2.0.0): changing the brand while freezing every 1.x contract'
description: 'In early December we renamed Obituary to FileTomb, moved the main site to filetomb.woodfish.site, switched WinGet to woodfishhhh.FileTomb, and shipped a UAC-free Windows 11 top-level context menu. To keep every existing 1.x scheduled task, script, agent integration, and mirror upgrade working without breakage, we split the surface in two: user-facing names changed, while obit/obitd, data directories, .obitrules, MCP tools, and direct HTTP 200 responses on cn.obituary.woodfish.site stayed frozen.'
developmentDate: '2026-12-02'
translationKey: rebrand-filetomb-compat
sequence: 38
draft: false
---

FileTomb gives local files and containers an expiry countdown. When an item expires, it moves into a verifiable graveyard where it can be restored to its original path for 7 days before permanent removal, while a delete guard intercepts destructive `rm` or `Remove-Item` calls from AI coding agents before files vanish.

For its first month, the project was called Obituary. Developers who recognized the Unix nod got it right away, yet the name created real friction the moment we put it in desktop menus and download pages. New visitors could not tell at a glance what the app did, and in multilingual UIs the word carried a heavy funeral tone that looked out of place inside a file manager menu.

In v2.0.0 we renamed the product to **FileTomb**, moved the primary site to `filetomb.woodfish.site`, registered WinGet package ID `woodfishhhh.FileTomb`, and shipped a native C++20 Windows 11 top-level Explorer context menu ([`0e3a6c4`](https://github.com/woodfishhhh/obituary/commit/0e3a6c4), [`758c1ab`](https://github.com/woodfishhhh/obituary/commit/758c1ab), [`9ea1cad`](https://github.com/woodfishhhh/obituary/commit/9ea1cad), [`73f914c`](https://github.com/woodfishhhh/obituary/commit/73f914c), [`5a39394`](https://github.com/woodfishhhh/obituary/commit/5a39394), [`f3c0b70`](https://github.com/woodfishhhh/obituary/commit/f3c0b70), [`34dfdc7`](https://github.com/woodfishhhh/obituary/commit/34dfdc7)).

**The hardest requirement was never the copy change itself. Every 1.x scheduled task, shell hook, MCP server config, and mirror self-update already in the wild had to keep working on upgrade day with zero manual migration.**

<figure>
  <img src="../../images/rebrand-filetomb-compat/rebrand-compat-boundary.en.webp" alt="Architecture split for FileTomb v2.0.0: top compares updated brand surfaces against frozen 1.x compatibility contracts; bottom explains why the mainland China mirror host must return HTTP 200 without a 301 redirect and how filetomb-shell.dll delivers a UAC-free Windows 11 top-level menu" width="1600" height="1885" loading="lazy" decoding="async">
  <figcaption>Two-layer boundary in v2.0.0: user-facing surfaces adopt FileTomb and the Windows 11 top-level menu, while CLI names, directories, MCP schemas, and the cn.obituary.woodfish.site mirror remain frozen on 1.x contracts.</figcaption>
</figure>

## Splitting what humans read from what software depends on

By the end of 1.x, users and agents depended on a wide surface of paths and names: Windows scheduled tasks, Claude Code and Codex hook configs, cross-volume graveyard directory hashes, CI checksum scripts, and package manager receipts. Renaming binaries to `filetomb` and stacking temporary symlinks or wrapper aliases on top would have doubled our support matrix for questionable gain.

We drew a sharp line instead: **update every human-facing and storefront label, and permanently freeze every contract that scripts, agents, and existing binaries read.**

What changed in v2.0.0:

- **Product name and primary web domain**: User-facing strings, docs, and the site moved to `FileTomb` and `https://filetomb.woodfish.site`. On the development blog, we added a header note and left pre-2.0 posts intact as historical record.
- **WinGet and desktop entry points**: WinGet switched to `woodfishhhh.FileTomb` (while the updater continues recognizing existing `woodfishhhh.Obituary` receipts for upgrades). Windows PE metadata updated `ProductName` to `FileTomb 文件墓碑`, and Start Menu shortcuts migrated to the new brand.
- **Ownership-verified menu and shortcut cleanup**: Refreshing desktop integration via `obit init` or an upgrade removes owned 1.x `Obituary.lnk` / `Obituary.*` classic registry verbs while leaving foreign or user-customized shortcuts untouched.

What stayed 100% frozen on 1.x:

- **CLI binaries and state directories**: `obit` and `obitd` keep their names, `obit --version` retains the `obit version ` prefix, and local state and config stay under `%LOCALAPPDATA%\obituary` and `%APPDATA%\obituary` (along with the `.obituary-install.json` receipt and cross-volume graveyard hash).
- **Rules, environment variables, and MCP tools**: `.obitrules`, `.obit/`, `OBIT_*` environment variables, and `obit_*` MCP tool names did not change. `internal/integrate` refreshed agent awareness text while preserving the 1.8.0 SHA-256 fingerprint so upgrades recognize and cleanly update prior installs.
- **GitHub repo and Scoop/Homebrew IDs**: The repository stays `woodfishhhh/obituary`, and Scoop and Homebrew keep `obituary` so existing `scoop update` and `brew upgrade` commands never break.

## Why `cn.obituary.woodfish.site` stays HTTP 200 and never serves a 301

When a project changes domains, the reflex is to slap a `301 Moved Permanently` redirect on the old host. Checking our updater and install scripts showed why a 301 on `cn.obituary.woodfish.site` would break existing users immediately.

Two code paths in `internal/update/installer.go` and `internal/update/check.go` lock this down:

1. **Shipped 1.x binaries hardcode the mirror URL**: Existing clients query `https://cn.obituary.woodfish.site/download/latest.json` and versioned archives directly, and both `install.ps1` and `install.sh` target those exact paths.
2. **Redirect allowlists block external hosts**: `allowedInstallerRedirectHost` permits redirects only to `github.com`, `cn.obituary.woodfish.site`, `objects.githubusercontent.com`, and `release-assets.githubusercontent.com`. If `cn.obituary.woodfish.site` started returning a 301 toward `filetomb.woodfish.site`, shipped clients would reject the redirect as an untrusted host and fail to self-update.

We locked this rule into `site/scripts/check-docs.mjs` and our landing test suite: **`cn.obituary.woodfish.site` serves release archives, `latest.json`, and install scripts directly with HTTP 200 and zero 301 redirects.** Visitors browse `filetomb.woodfish.site`, while programs and mirror installers keep hitting `cn.obituary.woodfish.site`.

## Windows 11 top-level context menu without UAC prompts

The other major piece in v2.0.0 was promoting FileTomb out of Windows 11's "Show more options" submenu into the primary Explorer context menu.

Writing global `HKLM` shell registrations requires an administrator UAC prompt, while packaging the entire app as a full MSIX bundle enables filesystem and registry write virtualization that isolates `%LOCALAPPDATA%\obituary` into a container shadow directory, splitting the GUI and Explorer menu away from the user's terminal `obit` ledger.

Instead, we built a **small native C++20 COM DLL (`windows/shell-ext/filetomb-shell.dll`) registered via a loose-manifest Sparse Package**:

- **Zero external runtime dependencies**: The extension links static `/MT` CRT under MSVC (native `x64` and `arm64` builds) with custom overflow-checked containers in `containers.h`, so Explorer never fails to load it over a missing `libstdc++` or VCRUNTIME DLL.
- **Isolated surrogate and disabled virtualization**: Selection (`{6E8C4D21-7B3A-4F91-9A52-F11E70B00001}`) and folder background (`{6E8C4D21-7B3A-4F91-9A52-F11E70B00002}`) CLSIDs register under `com:SurrogateServer` (`DllHost.exe`) with `AppListEntry="none"` and MSIX registry/filesystem write virtualization disabled. With Windows 11 Developer Mode enabled, WinRT `PackageManager` registers the Sparse Package per-user with **no UAC elevation**.
- **Bypassing the 32 KB command-line limit over an anonymous pipe**: When a user right-clicks a large multi-selection, passing every path on the command line hits Windows' 32,767-character limit. The DLL spawns sibling `obitd.exe --context-menu-stdin <obit.exe> <action>` using `PROC_THREAD_ATTRIBUTE_HANDLE_LIST`, `CREATE_NO_WINDOW`, and MSIX breakaway policy so it escapes the AppX job object, then streams NUL-delimited UTF-8 paths asynchronously over the pipe.
- **Automatic fallback and zero duplicates**: On Windows 10, or Windows 11 with Developer Mode off, `WindowsMenuPlan` falls back cleanly to classic `FileTomb.*` HKCU verbs and offers an `ms-settings:developers` shortcut in CLI, `obit doctor`, and Settings. When the top-level Sparse Package is active, classic verbs and legacy 1.x `Obituary.*` entries are cleaned up automatically.

Our first review pass ([`34dfdc7`](https://github.com/woodfishhhh/obituary/commit/34dfdc7)) caught real edge cases before release: skipping `PackageManager.Find` on pre-Win11 hosts, falling back to a dedicated MTA thread in `withWinRT` when `RoInitialize` returns `RPC_E_CHANGED_MODE` on STA threads, and removing the empty hidden `microsoft.system.package.metadata` folder left behind by Windows after `RemovePackageAsync`.

Renaming the project took a fraction of the time spent verifying compatibility boundaries. The rule we came away with is simple: user-facing names can evolve when clarity demands it, but every path, command, and URL that scripts and installed binaries already trust stays intact.
