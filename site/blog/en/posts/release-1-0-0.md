---
title: '1.0.0: the first release'
description: 'Obituary 1.0.0 shipped less than four days after our first commit, followed by 1.0.1 under five hours later. Here is why we skipped v0.1 and shipped Windows-first, why install.ps1 offers no flag to bypass SHA-256 verification, why our top install option is a single sentence for your AI agent, and why Go 1.26.11 triggered an immediate rebuild.'
developmentDate: '2026-11-11'
translationKey: release-1-0-0
sequence: 11
draft: false
---

At 19:50 on 11 November 2026, Obituary shipped **1.0.0**—less than four days after the first commit. Under five hours later, at 00:38 on 12 November, **1.0.1** followed.

Shipping a local file-lifecycle tool to real machines is less about zipping binaries than making four crisp release calls: drawing an honest platform boundary, refusing unsafe installer shortcuts, tailoring installation to AI agents, and reacting immediately to toolchain security patches.

## Why ship 1.0.0 directly—and Windows-only at first

Our original roadmap labeled the first cut `v0.1`. Taking stock on the evening of 10 November showed an uneven split:

- **Windows was end-to-end ready**: CLI, private graveyard, delete guard, resident tray, desktop calendar window, classic context menus, File Explorer date labels, folder policies, and installers were all working together.
- **macOS and Linux were only partway there**: core platform primitives were partial, with file-manager menus, folder watchers, and desktop notifications not started.
- **Internal package splitting could wait**: we deliberately postponed large mechanical refactors until after launch so they would not collide with pre-release fixes.

Rather than stamping `v0.1` onto half-baked cross-platform archives, we named the release **1.0.0** and stated the scope plainly: official Windows `amd64` and `arm64` archives with `checksums.txt`, while **macOS and Linux users on 1.0.0 had to build from source for partial features.**

## Packaging and `install.ps1`: draft releases and mandatory SHA-256

Releases build via GoReleaser under strict guardrails:

- Only `v*` tags trigger a build, producing Windows `amd64`/`arm64` zips (`obit.exe`, `obitd.exe`, plus `obit-gui.exe` on amd64, `README`, and `LICENSE`) alongside `checksums.txt`.
- The workflow creates a draft GitHub Release only—never publishing channels automatically—until human-written release notes are in place.
- Scoop manifests, a portable-zip winget manifest, and a standalone `install.ps1` shipped alongside.

`install.ps1` enforces one hard rule: **verify SHA-256 before extraction, with zero opt-out flag.**

- Both archive and `checksums.txt` always fetch from the same origin; a hash mismatch aborts immediately.
- Installs to `%LOCALAPPDATA%\Programs\obituary`, adds the folder to user `PATH`, supports `-WhatIf`, and runs idempotently.
- CI executes `install.ps1` against snapshot manifests on every packaging build without modifying host `PATH`.

<figure>
  <img src="../../images/release-1-0-0/installer-run.webp" alt="Terminal output running the released install.ps1 for 1.0.0 into a temporary demo folder: SHA-256 verified, binaries extracted, and obit --version prints 1.0.0" width="1600" height="648" loading="lazy" decoding="async">
  <figcaption>Real output from running the shipped install.ps1 for 1.0.0 into a temporary demo directory: checksum verification succeeds before extraction.</figcaption>
</figure>

One small detail for agent ergonomics: while Microsoft reviewed our winget pull request, human-facing docs listed winget as "under review," whereas agent-facing instructions omitted it completely so agents would not stall on a missing package.

## Handing step one directly to the agent

Because Obituary exists for AI coding agents, installation starts with the agent too. Early on 11 November we wrote `agent-install.md` and replaced the top of the README and landing page with one copyable sentence telling the agent to read `agent-install.md`, install Obituary, and integrate itself.

The agent downloads the binary, runs `obit init` to register hooks, MCP, and the Skill, and pauses wherever human consent is required (such as enabling the delete guard). Manual Scoop, winget, script, China-mirror, and uninstall guides live cleanly under `docs/install`.

<figure>
  <img src="../../images/release-1-0-0/agent-sentence.en.webp" alt="Screenshot of the landing page install card displaying one copyable prompt telling an AI agent to read agent-install.md, install Obituary, and connect itself" width="1600" height="465" loading="lazy" decoding="async">
  <figcaption>The copyable agent prompt on Obituary's home page: the agent handles download and integration, stopping for user confirmation on opt-in settings.</figcaption>
</figure>

## Final-night dogfooding, and why 1.0.1 landed five hours later

Dogfooding through the early hours of 11 November added four finishing touches: real-time grave notices when an agent touches a buried path, Docker container lifespans, turning session-start expiry summaries off by default to save tokens, and UI copy fixes (stopping Docker containers from displaying `0 B` and aligning labels to "Expiring soon").

Because automated tests are banned from touching real `~/.claude`, `~/.codex`, or host registry keys, release sign-off included a 30–40 minute manual checklist exercising live Claude Code and Codex in a fresh scratch repo.

Before tagging, full tests and compile-time mutations had to go green; serial mutations took over 20 minutes, so at 19:18 we sharded them across 8 CI runners, tagged `v1.0.0` at 19:33, and published at 19:50.

### Why we rebuilt 1.0.1 the same night

Go 1.26.11 had been released on 10 November with security fixes spanning `cgo`, the `go` command, compiler, linker, and `net/http`. Even though Obituary uses zero CGO, Go links the standard library statically into every executable—the only way to deliver stdlib fixes to users is rebuilding with the patched toolchain.

We upgraded to Go 1.26.11, refreshed dependencies, tagged `v1.0.1` at 00:22 on 12 November, and shipped at 00:38. **Between 11 and 21 November, that same automated release pipeline shipped 15 releases.**
