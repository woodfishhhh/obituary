# Docker & Podman containers and volumes

Docker containers and standalone Podman containers started in an agent session can have a lifespan too.

```powershell
obit docker add web-1 3d       # register a container by name or ID; it expires in three days
obit docker list               # registered containers (--json works too)
obit resurrect <id>            # start a container that was stopped at expiry
```

## Set a lifespan when starting a container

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

## Inspect and recover stopped containers during retention

Once a container expires and `docker stop` runs, it leaves `obit docker list` (which shows only active tracked containers) and moves into the graveyard for `[graveyard] retention_days` (7 days by default). Use these commands to review or bring back stopped containers during retention:

```powershell
obit graveyard                 # list all restorable burials; containers show as docker:<name> (<12-char-id>) with purge countdown
obit graveyard --json          # machine-readable output; filter burials where kind == "container"
obit stats                     # total graveyard count and the next purge time
obit resurrect <id>            # start the stopped container by its numeric graveyard ID and stop tracking it
```

Containers added manually with `obit docker add` are not bound to a project directory, so `obit graveyard --here` omits them; only containers registered automatically or approved from a project proposal match `--here`. On desktop, the tray menu shows the graveyard count and up to the 10 most recent burials (click one to resurrect it), and the window's Graveyard page lets you search by name, check remaining retention time and resurrect selected entries. The background runner does not send proactive desktop notifications when a container stops or approaches purge, so check `obit graveyard` or the Graveyard page when you want to review stopped containers before the retention window closes.

## Give a volume a lifespan or bury it now

Volumes are never registered automatically. FileTomb only handles a volume you explicitly mark or bury; it does not remove images or networks.

Use `obit mark --docker-volume cache 3d` (`add` is an alias) to bury `cache` in three days, or `obit bury --docker-volume -- cache` to bury it now.

Docker must be in Linux container mode. Only local volumes using the `local` driver without extra options are supported. On first use, Docker pulls a pinned Debian helper image if it is not already available.

Leave room in the graveyard for a full archive. FileTomb checks the archive before removing the volume; if archiving fails, the volume stays. A volume referenced even by a stopped container, or whose path overlaps a bind mount, is left alone.

`obit resurrect <id>` recreates the volume under its original name with a permanent `io.obituary.restore` label. If that name already exists, even on an empty volume, nothing is overwritten.

Docker events are checked before and after removal. If deletion cannot be confirmed, keep the verified archive and check `obit doctor`; do not assume the volume was buried successfully. Each `docker-volume-recovery` warning identifies one entry to check. Inspect the volume on the original Docker daemon as directed. Neither `obit resurrect` nor `obit purge` accepts an uncommitted archive.

The delete guard recognizes `docker volume rm`, `docker volume remove`, `docker volume prune`, `docker compose down -v` (or `--volumes`) and `docker system prune --volumes`. It suggests `obit bury --docker-volume` only for a plain `docker volume rm` with explicit names; it does not guess what a prune would remove.

## Expiry means stopping

- After `docker stop` the container and its writable layer remain; `obit resurrect <id>` runs `docker start` and stops tracking its lifespan.
- Only after the retention period (`[graveyard] retention_days`, 7 days by default) is it removed with `docker rm`, never with `-v` or `-f`.
- If you start the container during retention, FileTomb keeps it and stops tracking it, even if you stop it again. Older versions did not record the start time: FileTomb leaves those containers alone, and you can still run `obit resurrect <id>`.
- `obit purge` and `--all` also wait for the retention period for containers. Recycle mode does not apply to containers: they are still stopped first and removed after retention.

## Identified by full ID

- Names are only for display; before every stop, start or remove the full ID and creation time are checked again, and nothing happens if they differ.
- FileTomb records the Docker context and daemon a container lives on and only ever acts on that daemon, so switching `docker context` cannot redirect it.
- A container you removed outside FileTomb is recorded as removed externally and its record is cleared.
- A container started with `--rm` (AutoRemove) would be deleted by Docker when stopped, so FileTomb refuses to register it.

## With automatic registration on, containers from a session are registered too

While automatic registration is off (the default) FileTomb does not look for containers; `obit docker add` above registers one. With it on, when a session ends FileTomb looks in the background for the containers created during it: only those whose compose working directory or bind mounts are inside the project; others may be ones you started elsewhere and are left alone. Those found get a 3-day lifespan and you are told afterwards; after `obit spare <id>` the session does not register that container again. When the session did not run in a Git project (one opened in your home folder, say), or several sessions claim the same container, it is unclear who started it, so it waits as a proposal for your approval. With `[proposals] mode = "ask"` they are proposed instead and tracked only after `obit approve`.

Each container gets one proposal at most. Hooks never call Docker; if Docker is not installed or not running, this is skipped quietly and `obit doctor` explains why. A container proposal cannot be approved while Docker is not running; `obit proposals` and the window's For you page say so, and it can be approved once Docker is up.

## Standalone Podman containers

Standalone non-Pod Podman containers share the same lifespan flow (`kind: "podman-container"`) and coexist with existing Docker container and volume records in the v18 ledger without breaking backward compatibility.

```bash
obit podman add web-1 3d       # register a standalone Podman container by name or ID
obit podman list               # list tracked standalone Podman containers (--json works too)
obit resurrect <id>            # start a stopped container during retention
```

`obit podman add <name-or-id> <lifespan>` accepts a container name, a short ID or the full 64-character ID, with no `--at` or `--note` flags. It prints `#<id> podman:<name> (<12-char-id>)  expires <time>`. Before expiry, use `obit extend <id> <lifespan>` or `obit spare <id>` with the ledger number.

- **Standalone non-Pod containers only.** Pod members, infra containers, `kube play` service containers and containers started with `--rm` (AutoRemove) are refused at registration and never proposed; Pods, images, volumes, build caches and Podman Machine VMs are left untouched.
- **Expiry means stopping, verified by full ID and pinned engine.** At expiry FileTomb runs `podman stop` and keeps the writable layer; the container enters the graveyard (`kind == "podman-container"` in `obit graveyard --json`) for `[graveyard] retention_days` (7 days by default), where `obit resurrect <id>` starts it and stops tracking it. If you restart the container yourself during retention, FileTomb keeps it and stops tracking it. Only after retention does FileTomb run `podman rm` (never `-v` or `-f`). Recycle mode does not apply to containers. Every stop, start or remove re-verifies the full 64-character ID, creation time and pinned Podman engine/storage target (local rootless/rootful storage root, or the default named Podman Machine connection on Windows/macOS).
- **Auto-discovery and diagnostics.** With automatic registration enabled, session finish discovers standalone Podman containers created during the session via compose working directory (`com.docker.compose.project.working_dir` or `io.podman.compose.working_dir`) or a bind mount inside the project (3-day lifespan, following the same tiered/ask proposal rules as Docker). When Podman is not installed or unavailable, FileTomb skips it quietly and `obit doctor` reports `podman` as `INFO` (and checks `podman-targets` when records exist); Podman proposals cannot be approved until Podman is running.

## Standalone nerdctl containers

When using containerd or Rancher Desktop, standalone non-Compose, non-Kubernetes `nerdctl` containers support the same lifespan flow (`kind: "nerdctl-container"`):

```bash
obit nerdctl add web-1 3d      # register a standalone nerdctl container by name or ID
obit nerdctl list              # list tracked standalone nerdctl containers (--json works too)
obit resurrect <id>            # start a stopped container during retention
```

- **Standalone containers only.** Kubernetes (`k8s.io` namespace), Compose, service and `--rm` (AutoRemove) containers are refused at registration; volumes and images are left untouched.
- **Expiry means stopping, verified by full ID and namespace.** At expiry FileTomb stops the container while keeping its writable layer and moves it to the graveyard for `[graveyard] retention_days` (7 days by default). Use `obit resurrect <id>` to start it during retention; after retention, purge removes the stopped container without touching volumes or images. Every operation re-verifies the immutable 64-character ID, namespace and creation time.
