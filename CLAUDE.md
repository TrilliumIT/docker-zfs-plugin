# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Build & Development

- Build: `./make.sh` runs `go build -ldflags "-X main.version=$(git describe --tags --always --dirty)" -o bin/docker-zfs-plugin .`. Direct `go build ./...` works for iteration but produces a binary reporting `version = "dev"`.
- Versioning: `var version = "dev"` in `main.go` is overwritten at link time from `git describe`. There is no source-of-truth version constant to keep in sync — git tags are authoritative. The CLI exposes it via `--version`.
- Lint: `go vet ./...` is the project's static check and is currently clean. The repo predates `golangci-lint`; adopt it if richer checks are wanted. (The legacy `.gometalinter.json` was removed — gometalinter has been archived since 2018.)
- Tests: there are no test files in this repo. Do not assume a test suite exists — add tests under the relevant package if introducing them.
- Run locally (requires root + ZFS): `sudo ./bin/docker-zfs-plugin --dataset-name <pool>/docker-volumes [--verbose]`.

## Architecture

Two-package Go project implementing a Docker volume plugin backed by ZFS datasets.

- `main.go` — CLI entry (`urfave/cli/v3`, `cli.Command` model). Constructs a `ZfsDriver`, wraps it with `volume.NewHandler` from `docker/go-plugins-helpers`, and serves on either:
  1. systemd-activated socket (via `coreos/go-systemd/activation.Listeners()` — only the first listener is used; extras log a warning), or
  2. a self-managed unix socket at `/run/docker/plugins/zfs.sock` (`h.ServeUnix("zfs", 0)`).
  Graceful shutdown: SIGINT/SIGTERM via `signal.NotifyContext` triggers `h.Shutdown(ctx)` with a 10s timeout (`shutdownTimeout`); `http.ErrServerClosed` from the serve goroutine is treated as clean exit. `errCh` is buffered (cap 1) so the serve goroutine never blocks if shutdown is initiated by signal.

- `zfs/driver.go` — `ZfsDriver` implements the `volume.Driver` interface. Holds one or more **root datasets** (`rds`) supplied via repeatable `--dataset-name` flags; each is created with `zfs.CreateDatasetRecursive` if missing on startup. Volume operations call into `github.com/clinta/go-zfs`:
  - `Create`: `zfs.CreateDatasetRecursive(req.Name, req.Options)` — `req.Options` map passes ZFS properties straight through (e.g. `docker volume create -d zfs -o compression=lz4 -o dedup=on --name=tank/docker-volumes/data`).
  - `List`: walks `DatasetList()` of every root dataset and returns name + mountpoint.
  - `Get`/`Path`/`Mount`: resolve mountpoint via `zfs.GetDataset(name).GetMountpoint()`. `Mount`/`Unmount` are essentially no-ops because ZFS auto-mounts datasets.
  - `Remove`: `ds.Destroy()`.
  - `Capabilities`: scope is always `"local"`.

### Naming convention (no legacy support)

Volume names must be **fully qualified ZFS dataset paths** (e.g. `tank/docker-volumes/myvol`), not bare names. The legacy short-name behavior was removed; the v0.4.x line is the last release supporting it. Don't reintroduce name munging.

### Dependency note

`go.mod` pins `docker/go-plugins-helpers` to a `clinta` fork via `replace` because upstream lacked a `Shutdown` method when graceful shutdown was added. Be aware when bumping that dependency — the fork is what provides `h.Shutdown(ctx)` used in `main.go`.

## Deployment artifacts

- `docker-zfs-plugin.service` — systemd unit. Ordered `After=zfs-mount.service zfs-import-cache.service` and `Before=docker.service`; `WantedBy=docker.service`. The `ConditionPathIsMountPoint=` line must be edited per-host to match the pool mountpoint.
- `docker-zfs-plugin.socket` — systemd socket activation at `/run/docker/plugins/zfs.sock`. When this is used, `main.go` picks up the listener via `activation.Listeners()` instead of opening its own socket.
- `docker-zfs-plugin.initd` + `docker-zfs-plugin.confd` — Alpine OpenRC service. Uses `supervise-daemon` (relies on the SIGTERM/graceful-shutdown path in `main.go`); declares `need zfs-import zfs-mount` and `before docker`. Config knobs: `DATASET_NAME` (single fully-qualified dataset) and `EXTRA_ARGS` (free-form, e.g. `--verbose` or additional `--dataset-name`). On Alpine `activation.Listeners()` returns empty (no `LISTEN_FDS` env), so the plugin opens `/run/docker/plugins/zfs.sock` itself — no source changes needed across init systems.
