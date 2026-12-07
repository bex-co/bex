# w3-routine · m828 — An imported image whose `WORKDIR` is `/` starts its sandbox's commands in `/`, as on Render

**Worker:** worker3 **Goal:** an imported sandbox image whose OCI config defines `WORKDIR /` starts commands and resolves relative file paths in `/`, matching Render's documented starting-directory rule, while an image with no `WORKDIR` (and pre-migration builds) still starts in `/root` and restored snapshots keep their recorded directory. **Status:** done (t001–t002 in `f5a8b259ed`; t003–t008 verified and closed 2026-12-07 at production pin `ed5c0c6e3a15`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Save the image config's `WorkingDir` on `sandbox_builds` at import (migration, store, and importer) — **DONE** | 40m | — |
| [t002](done/t002.md) | Pass `WorkingDir` as an entrypoint positional argument and record `/` in `sandboxdir.Decide` — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Production check under gVisor: `WORKDIR /` and no-`WORKDIR` images across REST `exec`, connect-token CLI/SDK, file copy and MCP `sandbox_exec` — **DONE** | 40m | t002 |
| [t004](done/t004.md) | Update ADR104 D2, ADR018 `render-operation-omissions.md` and `docs/render-artifacts/docs-pages.md` — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Render parity — starting directory across REST `exec`, connect-token CLI/SDK, file copy and MCP `sandbox_exec` — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 25m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~3h35m**.

## Definition of done

1. **`WORKDIR /` starts in `/` across every surface.** On production (under gVisor, in `bex-canary`, on disposable sandboxes deleted afterwards), a sandbox created from an imported image whose OCI config defines `WorkingDir: "/"` prints `/` for `pwd` and resolves a relative file upload/download from `/` on REST `exec`, the connect-token path (`bex sandboxes exec` / SDKs), and MCP `sandbox_exec`, and keeps `/` after a suspend and a resume.
2. **No `WORKDIR` still starts in `/root`.** A sandbox from an imported image with no `WORKDIR` (and the default image) still prints `/root` for `pwd` and resolves relative uploads from `/root`.
3. **Compatibility preserved.** A build imported before the migration has `working_dir IS NULL` and keeps today's answer (`/root`); a sandbox restored from a snapshot keeps the starting directory already recorded in `/etc/bex/start-directory`; agent-session sandboxes are untouched.
4. **No environment variable leak.** `WorkingDir` reaches the `base` entrypoint as a positional argument to `/bin/sh -c`, never as an environment variable visible to tenant commands (`env` contains no bex workdir variable).
5. **Automated tests.** Real-Postgres store tests (`lego/backend/internal/store`), shell tests (`lego/backend/internal/sandboxdir`, `lego/backend/cmd/api`), and sandbox unit tests (`lego/backend/internal/sandbox`) cover saving `working_dir` on `sandbox_builds`, passing it on sandbox create (including through `wrapEntrypointWithBrokerCA`), and recording `/` vs `/root`.
6. **Docs and parity ledgers in sync.** [ADR104 D2 "Starting directory"](../../../../docs/ADR104-sandbox-render-parity.md#d2--lifecycle-timeouts-and-suspension), the exec row of [ADR018 `render-operation-omissions.md`](../../../../docs/ADR018/render-operation-omissions.md), and the `sandboxes-creating`, `sandboxes-executing` and `sandboxes-files` rows of [docs-pages.md](../../../../docs/render-artifacts/docs-pages.md) lose their sentences and open owner citing `w3-routine/195`.

## What triage found (2026-12-07, `/loopx w3-routine`, at `7b295d9968`)

- **Premise holds:**
  - `lego/backend/internal/sandboxdir/sandboxdir.go:64-85` (`Decide`) runs `decide_start_dir <record>` with one argument (`$1`); `case $start in /?*) ;; *) start= ;; esac` turns `/` into empty and writes `/root`, pinned by `TestAnImageWithNoWorkdirStartsInRoot` (`sandboxdir_test.go:112`).
  - `lego/backend/internal/sandbox/images.go:543-579` (`resolveSource`) already fetches and parses `cfg` via `img.RawConfigFile()` / `v1.ParseConfigFile`, checks `cfg.OS` / `cfg.Architecture`, and discards `cfg.Config.WorkingDir`.
  - `lego/backend/internal/store/sandbox_builds.go:46-65` and migrations through `0374` have no `working_dir` column on `sandbox_builds`.
  - `lego/backend/internal/sandbox/images.go:893-936` (`createImage`) returns only the stored image URI, and `lego/backend/internal/sandbox/service.go:939-945` replaces `tmpl.Image` without passing `WorkingDir` to `tmpl.Entrypoint`.
  - `lego/backend/cmd/api/main.go:114-117,144` defines `baseEntrypoint` as `decide_start_dir /etc/bex/start-directory` with `Entrypoint: []string{"/bin/sh", "-c", baseEntrypoint}`.
  - `docs/ADR104-sandbox-render-parity.md:61`, `docs/ADR018/render-operation-omissions.md:41`, and `docs/render-artifacts/docs-pages.md:77-79` (`sandboxes-creating`, `sandboxes-executing`, `sandboxes-files`) all still carry open `w3-routine/195` sentences.
- **Verified downstream behavior (no changes needed there):**
  - `sandboxdir.Resolve` (`sandboxdir.go:99-111`) matches `/*)` and `[ -d "$start" ]` for `/`, returning `start=/`.
  - `cdParent` (`lego/backend/internal/sshgateway/sandboxfiles/sandboxfiles.go:347-364`) already has an explicit `elif [ "$home" = / ]; then dir=/$1` branch for `/`.
- **Implementation detail caught during triage:**
  - `wrapEntrypointWithBrokerCA` (`lego/backend/internal/sandbox/broker_wiring.go:367-379`) special-cases `len(entry) == 3 && (entry[0] == "/bin/sh" || entry[0] == "sh") && entry[1] == "-c"`. When `create` appends `"_"` and `workingDir` so `len(entry) == 5`, `wrapEntrypointWithBrokerCA` should handle `len(entry) >= 3` preserving `entry[3:]` (and verify `brokerCABootstrapScript`'s `( ... )` subshell never disturbs `$1`).
  - Save the full `WorkingDir` string (`working_dir TEXT`, nullable) rather than a boolean `workdir_is_root`: [w3-routine/196](../196.md) explicitly relies on `sandbox_builds.working_dir` holding the image's `WORKDIR` string.
- **Why promoted:** `w3-routine/195` spans a Postgres migration + store/importer wiring, entrypoint/create/broker-wrapper changes, a production check under gVisor behind a deploy pin, doc/ledger updates, and the standing closing tasks (8 tasks, ~3h35m, exceeding the ~1h inbox-note limit).

## Ship order

1. **t001 and t002 ship together** (with t006/t007 runnable ahead of the pin if desired, keeping t003–t005 and t008 for after the pin). Ensure the new migration numbers strictly above `origin/main`'s highest (`scripts/migration_order_guard.py`).
2. **Park on `pin must carry <sha>`** for t003: production must roll `bex-api` with the migration, importer and entrypoint changes before the gVisor live check can run.
3. **After the pin clears**, run t003 (production check), t004 (docs/ledgers), t005 (Render parity), t006 (Simplify), t007 (Test coverage), and t008 (Closeout).

## Out of scope

- **A `WORKDIR` that names a regular file, or removing a `WORKDIR` directory at runtime** ([w3-routine/196](../196.md)): needs an OpenSandbox server patch forcing the Pod's `workingDir` to `/`. Saving the full `working_dir` text here prepares the build row for it.
- **`USER` ignored, the eight TLS variables, and Render's six utilities** ([w3-routine/m765](../../blocked/m765/README.md)): separate milestone; keep any changes to `images.go` and `baseEntrypoint` clean and easy to rebase with it.

## Source + Goal linkage

- **Source:** inbox note [w3-routine/195](../195.md), filed by [w3-routine/m761](../m761/README.md#candidates) on 2026-12-04 (candidate B) and promoted 2026-12-07 by `/loopx w3-routine`.
- **Goal linkage:** Render parity for sandboxes ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR104 D2 "Starting directory"](../../../../docs/ADR104-sandbox-render-parity.md#d2--lifecycle-timeouts-and-suspension), [ADR018 `render-operation-omissions.md`](../../../../docs/ADR018/render-operation-omissions.md)).
- **Expected outcome:** an imported image whose Dockerfile sets `WORKDIR /` starts commands and resolves relative file transfers in `/` on bex, matching Render's documented rule instead of falling back to `/root`, and `sandbox_builds` persists the image's `WorkingDir` for [w3-routine/196](../196.md).
- **Why now:** ADR104, ADR018, and three rows of `docs-pages.md` carry an unsigned Render-parity divergence for `WORKDIR /`, and [w3-routine/196](../196.md) explicitly waits on this build-row column.
- **Render parity task included (t005):** the starting directory affects every tenant-facing sandbox command and file-copy surface (REST `exec`, connect-token CLI/SDK `exec` and `copy_to`/`copy_from`, and MCP `sandbox_exec`).

## Unblock record (2026-12-07, `/loopx w3-routine`)

- **Affected IDs:** `w3-routine/m828`, `w3-routine/m828/t003`–`t008`.
- **Source:** verified repository evidence (no user decision needed).
- **Finding:** production deploy pin `0f194fa69a` (`chore(deploy): pin platform images to ed5c0c6e3a15 [skip ci]`) carries `f5a8b259ed` (`git merge-base --is-ancestor f5a8b259ed ed5c0c6e3a15` exits 0; it also carries `w3-routine/m833`'s `ced6637bcd`, which builds on `sandbox_builds.working_dir`).
- **Remaining gates:** none.
- **Next steps:** run t003's production gVisor check in `bex-canary` across REST `exec`, connect-token CLI/SDK (`bex sandboxes exec` / `copy`), MCP `sandbox_exec`, and suspend/resume; then update docs/ledgers (t004) and finish t005–t008.

## Production check and closeout (2026-12-07 UTC, pin `ed5c0c6e3a15`)

- **Setup (t003):** `bex-canary` (`tea-daif693dqjvc73e7as3g`), Default group (`sbg-dbpugr7bq3ic73c0acmg`, Frankfurt), signed in as the QA user via `scripts/qa-login.sh` with a scoped temporary API key (`scripts/qa-mcp.py mint-key`, revoked after) and `bex` CLI built from checkout. Both sandboxes were created with default brokered egress (`networkPolicy: allow-all`), exercising `wrapEntrypointWithBrokerCA`; `dmesg | head -n 1` in both confirmed `[ 0.000000] Starting gVisor...`.
- **`WORKDIR /` fixture (`docker.io/library/alpine:3.20`, `sha256:d9e853e87e55526f6b2917df91a2115c36dd7c696a35be12163d44e6e2a4b6bc`, OCI `WorkingDir: "/"`):**
  - Imported as `qa-20261207-m828-root` (`sbb-dcba7f6itvac73f9fvjg`, `succeeded`), sandbox `sbx-dcba7s3loh3s73blqpkg` (disposable).
  - Pre-suspend: `pwd` printed `/` and `/etc/bex/start-directory` held `/` on REST `POST /v1/sandboxes/{id}/exec`, connect-token CLI `bex sandboxes exec`, and MCP `sandbox_exec`; `env | sort` showed `HTTPS_PROXY`/`SSL_CERT_FILE` (broker CA ran) and zero internal bex workdir env vars; `bex sandboxes copy` uploaded `w3-m828-probe.txt` to `/w3-m828-probe.txt` and downloaded identical bytes by relative path.
  - Suspend & resume: `POST …/suspend` (`202` → `suspended`), `POST …/resume` (`204` → `running`); `pwd` still printed `/` across REST `exec`, `bex sandboxes exec`, and MCP `sandbox_exec`, `/etc/bex/start-directory` remained `/`, and `w3-m828-probe.txt` survived at `/w3-m828-probe.txt` and downloaded back by relative path.
- **No-`WORKDIR` fixture (`docker.io/library/debian:bookworm-slim`, `sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e`, OCI `WorkingDir: ""`):**
  - Imported as `qa-20261207-m828-none` (`sbb-dcba7fbloh3s73blqpj0`, `succeeded`), sandbox `sbx-dcba7seitvac73f9fvl0` (disposable).
  - `pwd` printed `/root` and `/etc/bex/start-directory` held `/root` across REST `exec`, `bex sandboxes exec`, and MCP `sandbox_exec`; `bex sandboxes copy` uploaded `w3-m828-probe.txt` to `/root/w3-m828-probe.txt` and downloaded identical bytes by relative path.
- **Cleanup:** both sandboxes terminated (`POST …/terminate` → `204`, both read `terminated`, default list `[]`), both builds deleted (`204`, both read `404`), temporary API keys revoked, and QA sessions logged out.
- **Docs and parity ledgers (t004):** updated `docs/ADR104-sandbox-render-parity.md` (D2 "Starting directory"), `docs/ADR018/render-operation-omissions.md` (How `exec` runs a command), and `docs/render-artifacts/docs-pages.md` (`sandboxes-creating`, `sandboxes-executing`, `sandboxes-files`, `sandboxes-sdk-typescript`, `sandboxes-sdk-python`); zero remaining `w3-routine/195` citations in `docs/`.
- **Render parity walk (t005):** confirmed all four surfaces (REST `exec`, connect-token CLI/SDK `exec` via `homeExecScript` and `cmd/bex-exec`'s `enterStartDir`, file gateway `sandboxfiles.cdParent`, and MCP `sandbox_exec`) share the `/etc/bex/start-directory` contract and agree on `/` vs `/root`; confirmed REST, GraphQL (`sandboxImageGQLType`), and MCP (`list_sandbox_images`) `Build` payloads expose no `workingDir` field; edge cases (`//`, `/.`, relative, newline) all handled, no new drift found.
- **Simplify & Test coverage (t006–t007):** three-lens `/simplify` review over `store/sandbox_builds.go`, `sandbox/images.go`, `sandbox/service.go`, `sandbox/broker_wiring.go`, `sandboxdir/sandboxdir.go`, and `cmd/api/main.go` found the code already clean and minimal; audited all six test files (`store/sandbox_builds_pg_test.go`, `sandboxdir/sandboxdir_test.go`, `cmd/api/main_test.go`, `sandbox/images_test.go`, `sandbox/broker_wiring_test.go`, `sshgateway/sandboxfiles/shell_test.go`) and verified the full real-Postgres backend suite and `make lint` (0 issues across all four Go modules).
