# w3-routine · m833 — A sandbox from an image whose `WORKDIR` names a file starts, and runs its commands in `/root`, as on Render

**Worker:** worker3 **Goal:** force the OpenSandbox Pod's main container `workingDir` to `/` so a custom image whose `WORKDIR` names a regular file boots and runs commands and relative file transfers in `/root`, removing a sandbox's `WORKDIR` directory at runtime no longer breaks exec or file transfer, `sandboxdir.Decide` tests `[ -d ]` directly without its 10-second heuristic, and agent-session sandboxes still start commands and shells in `/workspace`. **Status:** blocked (t001–t002 done in `ced6637bcd`; waiting for deploy pin carrying `ced6637bcd` for t003)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Carry an OpenSandbox server patch forcing the sandbox main container `working_dir` to `/` — **DONE** | 45m | — |
| [t002](done/t002.md) | Simplify `sandboxdir.Decide` to test `[ -d ]` directly, handle pre-m828 `NULL` builds, and keep agent sessions in `/workspace` — **DONE** | 1h | t001 |
| [t003](t003.md) | Production check under gVisor and Cilium isolation matrix: file `WORKDIR`, removed `WORKDIR`, held/missing/`/` `WORKDIR`, and agent-session `/workspace` | 1h | t002 |
| [t004](t004.md) | Update ADR104 D2, ADR018 `render-operation-omissions.md` and `docs/render-artifacts/docs-pages.md` | 20m | t003 |
| [t005](t005.md) | Render parity — starting directory, file `WORKDIR`, removed `WORKDIR`, and agent-session `/workspace` across every surface | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005, t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

Total: **8 tasks, ~4h20m**.

## Definition of done

1. **File `WORKDIR` starts and falls back to `/root`.** On production (under gVisor, in `bex-canary`, on disposable sandboxes deleted afterwards), a sandbox created from an imported image whose OCI `WORKDIR` names a regular file (e.g. `/etc/passwd`) reaches `running`, prints `/root` for `pwd` on REST `exec`, the connect-token path (`bex sandboxes exec` / SDKs), and MCP `sandbox_exec`, resolves a relative file upload/download in `/root`, and keeps `/root` across suspend and resume.
2. **Removing `WORKDIR` at runtime never breaks exec or file transfer.** In a running sandbox created from an imported image with a real `WORKDIR` (e.g. `caddy:2-alpine`, `/srv`), removing that directory (`rm -rf /srv`) leaves subsequent REST `exec`, connect-token CLI/SDK `exec`, MCP `sandbox_exec`, and relative/absolute file uploads and downloads working (resolving relative paths and `pwd` to `/root`), instead of failing with `503` / `SANDBOX_UNREACHABLE`.
3. **Direct `[ -d ]` decision without runtime-made directories.** Creating a sandbox from an image whose `WORKDIR` does not exist in its filesystem no longer causes the container runtime to create that directory on disk; `sandboxdir.Decide` tests `[ -d "$wd" ]` directly and drops the 10-second `stat`/`ls -A` heuristic. Held `WORKDIR`, `WORKDIR /`, no-`WORKDIR`, default image, pre-m828 `working_dir IS NULL` builds, and restored snapshots all resolve to the expected directory before and after suspend/resume.
4. **Agent sessions stay in `/workspace`.** Agent-session `exec` (`agentExecArgv`), native SSH (`shell`/`exec`), and browser WebShell (`bridgeShell`) still start in `/workspace` (and `TestAgentSessionExecKeepsItsWorkingDirectory` passes).
5. **Server patch and isolation matrix green.** The carried `opensandbox-server` patch applies and self-checks cleanly during `deploy/opensandbox/server.Dockerfile` build, `scripts/opensandbox-server-image.sh` hashes it into the reuse key, and the real gVisor + Cilium adversarial isolation matrix (`isolation-matrix.yml`, required by `deploy/opensandbox/requirements.lock` on any server change) finishes green against production running the patched image.
6. **Docs and parity ledgers in sync.** [ADR104 D2 "Starting directory"](../../../../docs/ADR104-sandbox-render-parity.md#d2--lifecycle-timeouts-and-suspension), the exec row of [ADR018 `render-operation-omissions.md`](../../../../docs/ADR018/render-operation-omissions.md), and the `sandboxes-creating` and `sandboxes-executing` rows of [docs-pages.md](../../../../docs/render-artifacts/docs-pages.md) lose their sentences and open owner citing `w3-routine/196`.

## What triage found (2026-12-07, `/loopx w3-routine`, at `15600623e1`)

- **Premise holds:**
  - `deploy/opensandbox/server.Dockerfile` pins `opensandbox-server==0.2.2` and carries only one patch (`deploy/opensandbox/patches/server-execd-installer-bex-exec.py`, added by `w22/m790` on 2026-12-06). `_build_main_container` in `opensandbox_server/services/k8s/provider_common.py` sets no `working_dir`, and the BatchSandbox template merge (`template_manager.py`, `_deep_merge`) replaces the `containers` list, so the container runtime still starts both PID 1 and every `pods/exec` in the image's `WORKDIR`.
  - When `WORKDIR` names a regular file, containerd/runc and gVisor fail `MkdirAllAt(..., mustBeDir)` at container start (`StartError`, surfaced as an `errored` sandbox since `w22/m791`). When a sandbox's `WORKDIR` directory is removed at runtime, every subsequent `pods/exec` fails before bex's wrapper runs (`503` on REST/CLI/file upload, `SANDBOX_UNREACHABLE` on MCP; observed under gVisor in `w3-routine/m761` t004).
  - `lego/backend/internal/sandboxdir/sandboxdir.go` (`Decide`) still reads `pwd` and uses the 10-second `stat`/`ls -A` heuristic (`age -ge -10 && age -le 10`) to detect runtime-created directories.
  - `docs/ADR104-sandbox-render-parity.md:61`, `docs/ADR018/render-operation-omissions.md:41`, and `docs/render-artifacts/docs-pages.md:77-78` still carry open `w3-routine/196` clauses.
- **Prerequisite `w3-routine/195` (`w3-routine/m828`) already landed its schema and plumbing on `main`:**
  - Commit `f5a8b259ed` (2026-12-07) added migration `0375_sandbox_build_working_dir` (`sandbox_builds.working_dir TEXT`, nullable), persisted `cfg.Config.WorkingDir` on import (`lego/backend/internal/sandbox/images.go`), and passed cleaned `WorkingDir` to the `base` entrypoint as `$1` (`withImageWorkingDir` in `lego/backend/internal/sandbox/service.go`, preserved through `wrapEntrypointWithBrokerCA`).
- **Two design details caught during triage for t001–t002 to settle explicitly:**
  1. **Agent-session `/workspace` preservation:** not only `agentExecArgv` (`lego/backend/internal/sandbox/exec.go:270`), but also native SSH `shell`/`exec` (`lego/backend/internal/sshgateway/nativessh/session.go:138-156`) and WebShell `bridgeShell` (`lego/backend/internal/sshgateway/webshell/websocket.go:568`) currently rely on the agent image's `WORKDIR /workspace` (`lego/agent-image/Dockerfile:498`). Either (a) patch `_build_main_container` to set `working_dir="/"` for every sandbox pod and explicitly `cd /workspace` in all three agent-session exec/shell paths (plus verify `bex-agent-driver` does not rely on inherited cwd), or (b) apply `working_dir="/"` on non-agent sandboxes (e.g. when `bex.co/agent-session-id` is absent or an explicit server/metadata signal is set) while still hardening `agentExecArgv` with `cd /workspace`. Option (a) closes removed-`/workspace` exec crashes on agent sandboxes too, as long as SSH/WebShell/driver are covered; t001 verifies both and picks cleanly.
  2. **Pre-m828 builds (`sandbox_builds.working_dir IS NULL`):** once the Pod's `working_dir` is forced to `/`, `pwd` at boot is always `/`, so a build imported before migration `0375` whose `working_dir` is `NULL` would lose its image `WORKDIR` unless handled. Check whether `createImage` should lazily inspect and backfill `working_dir` from the mirrored Zot image config when `working_dir IS NULL` (saving `""` for no `WORKDIR` so it runs at most once per legacy build), or confirm no legacy builds remain and document the fallback.
  3. **Reuse-key compatibility:** `scripts/opensandbox-server-image.sh:52-63` automatically hashes every `patches/server-*` file and checks `COPY patches/server-[A-Za-z0-9._-]+` in `server.Dockerfile`. Naming the new patch `deploy/opensandbox/patches/server-main-container-workdir.py` plugs straight into the existing reuse key and `scripts/opensandbox-server-image.test.sh`.
- **Why promoted:** work spans a carried `opensandbox-server` Python patch + Docker build self-check, `sandboxdir.Decide` + backend/gateway changes, a production rollout + real gVisor/Cilium isolation matrix run behind a deploy pin, ADR/ledger updates, and standing closing tasks (8 tasks, ~4h20m, exceeding the ~1h inbox-note limit).

## Ship order

1. **t001 and t002 ship together** (with unit/shell tests and `scripts/opensandbox-server-image.test.sh` passing locally). Coordinate the rollout cleanly: `bex-api` and `opensandbox-server` roll on the same deploy pin (`deploy.yml`), and `sandboxdir.Decide` should handle both the patched server (`pwd == /` with `$1` holding `WorkingDir`) and any brief rolling-deploy window safely.
2. **Park on `pin must carry <sha>`** for t003: production must roll both the patched `opensandbox-server` digest and `bex-api` before running the gVisor/Cilium isolation matrix and the live `bex-canary` checks.
3. **After the pin clears**, run t003 (isolation matrix + live gVisor verification), t004 (docs/ledgers — removing only `w3-routine/196` references; leave `w3-routine/195` untouched if `m828` t004 has not yet cleared it), t005 (Render parity), t006 (Simplify), t007 (Test coverage), and t008 (Closeout).

## Out of scope

- **`WORKDIR /` production walk and `w3-routine/195` ledger cleanup:** tracked in [w3-routine/m828](../m828/README.md) (though t003 re-verifies `WORKDIR /` under the new forced-`/` mechanism).
- **`USER` ignored, the eight TLS variables, and Render's six utilities:** tracked in [w3-routine/m765](../m765/README.md).
- **Upgrading `opensandbox-server` past 0.2.2:** stay on reviewed `0.2.2` with a minimal, self-checking carried patch matching `server-execd-installer-bex-exec.py`.

## Source + Goal linkage

- **Source:** inbox note [w3-routine/196](../../done/196.md), filed by [w3-routine/m761](../../done/m761/README.md#candidates) on 2026-12-04 (candidate C) and promoted 2026-12-07 by `/loopx w3-routine`.
- **Goal linkage:** Render parity for sandboxes ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR104 D2 "Starting directory"](../../../../docs/ADR104-sandbox-render-parity.md#d2--lifecycle-timeouts-and-suspension), [ADR018 `render-operation-omissions.md`](../../../../docs/ADR018/render-operation-omissions.md)).
- **Expected outcome:** custom images whose `WORKDIR` is a regular file start and run commands/relative transfers in `/root` as Render documents, removing an image's `WORKDIR` directory never bricks a running sandbox's exec or file transfer, and `sandboxdir.Decide` becomes an exact `[ -d ]` check with no timing heuristic.
- **Why now:** ADR104, ADR018, and two rows of `docs-pages.md` carry an unsigned Render-parity divergence (`w3-routine/196`), its prerequisite build-row column (`sandbox_builds.working_dir`) just landed in `w3-routine/m828` (`f5a8b259ed`), and `deploy/opensandbox/patches/server-*.py` already establishes the carried-patch pattern and reuse-key plumbing.
- **Render parity task included (t005):** the change directly governs customer-facing sandbox boot, command execution, and relative file transfers across REST, connect-token CLI/SDK, file gateway, and MCP (Render reference), plus agent-session exec/SSH/WebShell working directory (Devin reference).
