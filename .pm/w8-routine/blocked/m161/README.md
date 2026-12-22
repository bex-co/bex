# w8-routine · m161 — A Node build reuses its dependencies between builds, and `NODE_MODULES_CACHE` switches it

**Worker:** worker8 **Goal:** a second build of a native Node service whose lockfile did not change reuses the dependencies the previous build installed, as on Render; `NODE_MODULES_CACHE` reads `true` by default and `false` builds without the cache; "Clear build cache & deploy" clears it too. **Status:** blocked on t001

## Tasks (in order)

| id   | title                                                                                         | est | depends_on |
| ---- | --------------------------------------------------------------------------------------------- | --- | ---------- |
| t001 | Measure today's second build of an unchanged lockfile on the mock cluster                      | 30m | —          |
| t002 | Carry the dependency cache: save after a build, restore before the next (design below)         | 2h  | t001       |
| t003 | `NODE_MODULES_CACHE` default `true`; `false` and a clear-cache deploy build without it          | 30m | t002       |
| t004 | Render parity (ADR018 runtime-defaults row; ADR060 amendment for the deferred package cache)  | 15m | t003       |
| t005 | Simplify                                                                                      | 15m | t004       |
| t006 | Test coverage                                                                                 | 45m | t004       |
| t007 | Closeout (live replay on production)                                                          | 30m | t006       |

## Definition of done

- On the mock cluster and then production: a Node service built once, then rebuilt after a source-only change with the same lockfile, spends less time in its install step, and the build log says the dependencies were restored.
- With `NODE_MODULES_CACHE=false`, or a deploy with the build cache cleared, the rebuild installs from nothing.
- `NODE_MODULES_CACHE` reads `true` in a Node build and at runtime unless the service sets it.
- A first build, a build whose lockfile changed and a build whose cache artifact is missing or corrupt all succeed (the cache affects speed, never results, ADR060 D3).

## Design (proposed, to verify in t001–t002)

- **Why not a BuildKit cache mount.** `RUN --mount=type=cache` lives in the builder's local state, and bex's build pods are ephemeral; ADR060 D3 says so and deferred package caches for exactly that reason. The layer cache bex does carry (BuildKit `mode=max` exported to `/cache-out`, carried to Zot by skopeo) cannot help either: the native recipe runs the whole build command after `COPY . .`, so any source change invalidates the install.
- **What to carry.** The dependency directory the build left in the service root (`node_modules`), keyed by the lockfile (`package-lock.json`, `yarn.lock`, `pnpm-lock.yaml`, `bun.lock[b]`) and the Node line, as one per-App OCI artifact next to the layer cache tag (`…/cache:deps`), saved by a phase after a successful build and restored by the existing cache-restore init container into a volume BuildKit reads as a named build context. The Dockerfile then copies it into the source tree before the build command when the key matches. Registry credentials stay in the skopeo containers, never in BuildKit.
- **Why `node_modules` and not the package manager's store.** Render documents only `NODE_MODULES_CACHE`, a node_modules switch, and its default build commands are `npm install` / `yarn` / `pnpm install` / `bun install`, which reuse a present `node_modules`. `npm ci` deletes it; restoring npm's own cache (`~/.npm`) as well would cover that, at the cost of a second artifact; t001 decides.

## Source + Goal linkage

- **Source:** promoted from inbox note w8-routine/275 (`/qa-find-bugs-cli` sweep `965c` via w8-routine/256, 2026-11-11) by `/loopx w8-routine` on 2026-11-12: more than one task and about 3 h, touching the build Job's phases and the registry cache.
- **Goal linkage:** Render parity for native Node builds (ADR018 "Default environment variables" row, `NODE_MODULES_CACHE` listed as not set); ADR060 D3's deferred package-manager cache. Render parity is a task because the defaults row changes.
- **Expected outcome:** Node rebuilds are as fast as Render's when dependencies did not change, and the variable Render documents means the same thing on bex.
- **Why now:** every other per-runtime default Render documents is set since w8-routine/256, w8-routine/272 and w8-routine/274; this is the last one.

## Gate

The build plane must be exercised on a cluster before anything here ships: the save and restore phases run in the build Job, need the registry, and a mistake there fails every Node build. See the dev-8 check below for the current limits and recovery command.

## From the note (w8-routine/275)


Why: Render caches a Node service's `node_modules` between builds and sets `NODE_MODULES_CACHE=true`; a service sets it to `false` to build without the cache. bex reinstalls dependencies whenever the source changes, and the variable is unset. Builds are slower than on Render, and there is nothing for the variable to switch.

**Severity:** minor (build time; no wrong result). **Attribution:** infrastructure/runtime (native build). **Estimate:** ~3h, milestone-sized. **Source:** `/qa-find-bugs-cli` sweep `965c` via w8-routine/256, 2026-11-11.

## Why it was not set with the others (w8-routine/256)

The variable is a switch for a cache. Defaulting it to `true` without the cache would state something untrue, and `false` would change nothing.

## Fix

1. Decide where a dependency cache can live: the native recipe copies the whole source before the build command, so any source change invalidates the install layer. A BuildKit cache mount for the package manager's store (npm, pnpm, Yarn, Bun) is the usual answer; check it against the build cache the registry already keeps (ADR060).
2. Honor `NODE_MODULES_CACHE=false` by building without it, and default the variable to `true` (`nativeBuildDefaults`).

## Acceptance

- A second build of an unchanged `package-lock.json` after a source-only change reuses the dependency cache; with `NODE_MODULES_CACHE=false` it does not.
- `NODE_MODULES_CACHE` reads `true` in a Node build and at runtime unless the service sets it.

## Unverified

- Whether bex's layer cache already makes some second builds fast; not measured.
- What exactly Render caches (the directory, or the package manager's store).

## Dedupe

w8-routine/256 (the other per-runtime defaults). No `.pm` item covers a dependency cache for native builds.

## 2026-12-11 — w7/m1026 verification

Both Docker VM inotify limits read 1048576. All three local CAPD nodes and Machines are Ready and dev-7 passed its verification inventory. Resume the outstanding work on the local cluster in this workstream’s own environment.

## 2026-12-11 — dev-8 baseline outstanding

The Docker Desktop check for dev-7 ran on a different host. On the Linux host for dev-8 the inotify limits are 128 instances and 65,536 watches. `scripts/mock-cluster.sh` requires at least 512 instances for eight containers and stops before provisioning. Neither CAPD worker has joined and the dev-8 endpoints are down. The host administrator can run `sudo sysctl -w fs.inotify.max_user_instances=1024 fs.inotify.max_user_watches=1048576` or provide a working isolated dev-8 cluster, then run `/unblock w8-routine` after verifying the workers and dev-8.

The build cache changed since the proposal. [w9-routine/m494](../../../w9-routine/done/m494/README.md) now carries dependency directories in the per-service S3 archive. Check `nativeSourceDependencyDirs` and `depsCache` in `lego/operator/internal/build/depscache.go` before adding a separate registry artifact. The recipe and runtime default tests still exclude Node dependencies and `NODE_MODULES_CACHE`. The focused build tests passed.

Local control with Node 22.22.0 and npm 10.9.4, a packed file dependency and a fresh npm store for each install. With a source-only edit and the same lockfile, `npm install` kept a marker in `node_modules/fixture-dep` and `npm ci` removed it. This does not measure cross-pod reuse. For t001 time both commands on dev-8 and check whether the installed directory or the package store survives before deciding what to carry.
