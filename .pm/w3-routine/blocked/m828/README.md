# w3-routine · m828 — An imported image whose `WORKDIR` is `/` starts its sandbox's commands in `/`, as on Render

**Worker:** worker3 **Goal:** an imported sandbox image whose OCI config defines `WORKDIR /` starts commands and resolves relative file paths in `/`, matching Render's documented starting-directory rule, while an image with no `WORKDIR` (and pre-migration builds) still starts in `/root` and restored snapshots keep their recorded directory. **Status:** blocked (t001, t002 done in `f5a8b259ed`; t003 waiting for deploy pin carrying `f5a8b259ed`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Save the image config's `WorkingDir` on `sandbox_builds` at import (migration, store, and importer) — **DONE** | 40m | — |
| [t002](done/t002.md) | Pass `WorkingDir` as an entrypoint positional argument and record `/` in `sandboxdir.Decide` — **DONE** | 45m | t001 |
| [t003](t003.md) | Production check under gVisor: `WORKDIR /` and no-`WORKDIR` images across REST `exec`, connect-token CLI/SDK, file copy and MCP `sandbox_exec` | 40m | t002 |
| [t004](t004.md) | Update ADR104 D2, ADR018 `render-operation-omissions.md` and `docs/render-artifacts/docs-pages.md` | 20m | t003 |
| [t005](t005.md) | Render parity — starting directory across REST `exec`, connect-token CLI/SDK, file copy and MCP `sandbox_exec` | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 25m | t005, t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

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
  - Save the full `WorkingDir` string (`working_dir TEXT`, nullable) rather than a boolean `workdir_is_root`: [w3-routine/196](../../done/196.md) explicitly relies on `sandbox_builds.working_dir` holding the image's `WORKDIR` string.
- **Why promoted:** `w3-routine/195` spans a Postgres migration + store/importer wiring, entrypoint/create/broker-wrapper changes, a production check under gVisor behind a deploy pin, doc/ledger updates, and the standing closing tasks (8 tasks, ~3h35m, exceeding the ~1h inbox-note limit).

## Ship order

1. **t001 and t002 ship together** (with t006/t007 runnable ahead of the pin if desired, keeping t003–t005 and t008 for after the pin). Ensure the new migration numbers strictly above `origin/main`'s highest (`scripts/migration_order_guard.py`).
2. **Park on `pin must carry <sha>`** for t003: production must roll `bex-api` with the migration, importer and entrypoint changes before the gVisor live check can run.
3. **After the pin clears**, run t003 (production check), t004 (docs/ledgers), t005 (Render parity), t006 (Simplify), t007 (Test coverage), and t008 (Closeout).

## Out of scope

- **A `WORKDIR` that names a regular file, or removing a `WORKDIR` directory at runtime** ([w3-routine/196](../../done/196.md)): needs an OpenSandbox server patch forcing the Pod's `workingDir` to `/`. Saving the full `working_dir` text here prepares the build row for it.
- **`USER` ignored, the eight TLS variables, and Render's six utilities** ([w3-routine/m765](../m765/README.md)): separate milestone; keep any changes to `images.go` and `baseEntrypoint` clean and easy to rebase with it.

## Source + Goal linkage

- **Source:** inbox note [w3-routine/195](../../done/195.md), filed by [w3-routine/m761](../../done/m761/README.md#candidates) on 2026-12-04 (candidate B) and promoted 2026-12-07 by `/loopx w3-routine`.
- **Goal linkage:** Render parity for sandboxes ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR104 D2 "Starting directory"](../../../../docs/ADR104-sandbox-render-parity.md#d2--lifecycle-timeouts-and-suspension), [ADR018 `render-operation-omissions.md`](../../../../docs/ADR018/render-operation-omissions.md)).
- **Expected outcome:** an imported image whose Dockerfile sets `WORKDIR /` starts commands and resolves relative file transfers in `/` on bex, matching Render's documented rule instead of falling back to `/root`, and `sandbox_builds` persists the image's `WorkingDir` for [w3-routine/196](../../done/196.md).
- **Why now:** ADR104, ADR018, and three rows of `docs-pages.md` carry an unsigned Render-parity divergence for `WORKDIR /`, and [w3-routine/196](../../done/196.md) explicitly waits on this build-row column.
- **Render parity task included (t005):** the starting directory affects every tenant-facing sandbox command and file-copy surface (REST `exec`, connect-token CLI/SDK `exec` and `copy_to`/`copy_from`, and MCP `sandbox_exec`).
