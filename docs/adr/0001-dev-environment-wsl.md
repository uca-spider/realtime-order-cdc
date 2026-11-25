# ADR 0001: Development environment — WSL2 with the repo on /mnt/c

- Status: Accepted
- Date: 2026-11-25

## Context

Development happens on a Windows 11 machine. The stack is Linux-native
(Docker, Make, Go toolchain, Kafka, ClickHouse) and we want an environment as
close to production as possible. There are two practical options for where the
working copy lives:

- **A. Repo on the Windows filesystem** (`/mnt/c/Portofolio/realtime-order-cdc`
  from inside WSL). Editable by Windows-side tools; Docker bind mounts across
  the `/mnt/c` boundary are slower.
- **B. Repo on the Linux-native filesystem** (`~/projects/...`). Faster Docker
  bind mounts, but not reachable by Windows-side editing tools.

The pair-programming workflow for this project (see `CLAUDE.md`) requires that
the assistant edits files while the developer runs all commands. The assistant
operates on the Windows filesystem, so option B would prevent it from editing
project files at all.

## Decision

- Use **WSL2 (Ubuntu)** as the shell for all commands (`make`, `docker`, `go`,
  tests, migrations).
- Keep the working copy on the **Windows filesystem** at
  `/mnt/c/Portofolio/realtime-order-cdc` (Option A), so the assistant can edit
  files and the developer runs everything from WSL.
- Enable **Docker Desktop → WSL Integration** for the Ubuntu distro so `docker`
  and `docker compose` work inside WSL.
- Normalize line endings to **LF** via `.gitattributes` to avoid CRLF breaking
  the Makefile and shell scripts.

Pinned toolchain for this environment:

| Tool           | Version |
|----------------|---------|
| Go             | 1.27.4  |
| Docker         | 29.8.0  |
| Docker Compose | v5.5.1  |
| GNU Make       | 4.4.1   |
| sqlc           | v1.31.1 |
| goose          | v3.22.1 |
| golangci-lint  | v1.62.2 |

## Consequences

- The assistant can read and write project files directly; the developer keeps
  full control of execution (and of `git`).
- Docker bind mounts over `/mnt/c` are slower than Linux-native storage. This is
  acceptable for a learning/portfolio project; if performance becomes a problem
  we can revisit (e.g. move volumes to named Docker volumes, or switch to
  Option B and change the editing workflow).
- `golangci-lint v1.62.2` is older than Go 1.27.4; it builds and runs, but may
  not fully understand the newest language features. Bump it if `make lint`
  misbehaves.
- Anyone cloning on Linux/macOS natively gets the faster path for free; only the
  Windows-host workflow pays the `/mnt/c` cost.
