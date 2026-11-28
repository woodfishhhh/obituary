---
title: 'Doing nothing when idle: zero wakeups for a resident process'
description: 'Our resident tray daemon obitd was burning 0.37 CPU cores while seemingly idle—then 0.02 cores seconds later. Profiling with pprof exposed an unexpected culprit: Explorer date-label syncing walking node_modules on every sweep. Here is how we rebuilt obitd around pure event-driven wakeups, cutting burst CPU per commit from 2.9 s to 0.15 s.'
developmentDate: '2026-11-14'
translationKey: idle-wakeups
sequence: 15
draft: false
---

Obituary's resident tray daemon (`obitd`) exists to wait: wait for new files in watched folders, and wait for the next lifespan timer to expire. When nothing is changing on disk, its CPU usage should stay near zero.

During a routine check on the evening of 14 November, telemetry reported something jarring: **`obitd` was consuming roughly 0.37 CPU cores while apparently idle.** Measuring again seconds later dropped to **0.02 cores**.

## A 20× swing means an idle check will never catch the bug

A twenty-fold swing pointed away from steady background polling and toward a load-triggered storm. Watching Task Manager on a quiet desktop would never reproduce it.

We set a three-step investigation plan:

1. **Reproduce reliably**: measure `obitd` alongside a mature resident file-search daemon while creating and deleting 10,000 files in bulk.
2. **Profile with `pprof` instead of guessing**: capture real CPU samples to see whether tray refreshes, periodic sweeps, watch scope, or per-event full scans owned the spike.
3. **Fix the root cause, never throttle polling as camouflage**: re-run the exact same benchmark before and after.

## `pprof` disproved our first hunch

Reading the code, we first suspected a 1-second tray polling loop. The `pprof` profile showed tray polling was noise; the real flame tower sat somewhere nobody had guessed:

**Windows File Explorer burial-label synchronization was walking the entire directory tree—including massive `node_modules` folders—looking for `.git` inside every tracked directory on every single periodic check.**

Had we merely slowed down tray polling based on intuition, CPU would have kept spiking under real work. Fixing the root cause decoupled forced Explorer label syncs from recursive repository walks completely.

## Pure event-driven wakeups: three triggers, one timer

With the main bottleneck gone, we rebuilt the daemon's wakeup architecture so it sleeps until work actually arrives:

- File changes inside the data or config directory.
- The next scheduled expiry timer.
- **One 5-minute full reconciliation pass**—the sole periodic timer in the entire daemon.

Five supporting safeguards eliminated wakeup loops:

- Event coalescing: bursts of filesystem events wait for 300 ms of quiet (capped at 2 s max delay) before running one pass.
- **Self-commit suppression**: `obitd` tracks ledger mtime so its own commits never wake itself back up.
- Unchanged graveyard snapshot hashes skip re-reads; deferred observation events settle without full sweeps.
- The tray watches `config.toml` directly instead of polling on a timer.
- Folder-policy watchers settle after write bursts subside and stop rescanning on ledger commits.

### Locking "zero idle wakeups" into regression tests

We wrote the invariant straight into our contributor rules: every new wakeup source requires a zero-wakeup test. Two regression tests guard both extremes:

- **Zero self-wakeup**: the daemon buries one expired file (its own commit), logs and audit writes land in the data directory, and across two full max-coalescing windows the daemon must stay at exactly one processed cycle.
- **Burst coalescing**: an external process fires **1,000 back-to-back ledger commits**; the test caps daemon processing at 3 cycles maximum—in practice it runs just **2**.

<figure>
  <img src="../../images/idle-wakeups/resident-tests.webp" alt="Terminal output running two resident daemon tests: zero idle wakeups passes, and 1,000 consecutive external ledger commits trigger only 2 processing cycles" width="1600" height="342" loading="lazy" decoding="async">
  <figcaption>Real test output: zero extra wakeups when idle, and 1,000 back-to-back external ledger commits coalesced into 2 daemon cycles.</figcaption>
</figure>

## Before and after: burst CPU dropped by ~20×

Measured on the same machine against the same multi-hundred-entry real ledger, comparing 1.2.1 against 1.3.0:

| Workload | 1.2.1 (before) | 1.3.0 (after) |
|---|---:|---:|
| Active agent burst (200 ledger commits), CPU time per commit | 2.9 s | 0.15 s |
| Effective background CPU during burst | ~2.9 cores | 0.2 cores |
| Idle average (including 5-minute full reconcile) | 0.15 cores | 0.03 cores |

<figure>
  <img src="../../images/idle-wakeups/cpu.en.webp" alt="Bar chart comparing obitd CPU usage between 1.2.1 and 1.3.0: per-commit CPU during 200 writes fell from 2.9 s to 0.15 s, and idle average fell from 0.15 to 0.03 cores" width="1600" height="422" loading="lazy" decoding="async">
  <figcaption>Same machine, same real ledger: burst CPU per commit fell nearly 20× and idle average dropped 5×.</figcaption>
</figure>

The redesign shipped in 1.3.0 at 03:30 on 15 November, turning `obitd` into a genuinely quiet background citizen.
