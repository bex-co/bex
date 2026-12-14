# w35 · m1080 — A rollback runs on the current native runtime, as Render's does

**Worker:** worker35 **Goal:** a rollback of a native-runtime service runs the target deploy's app on the native base bex ships today, so a rollback never brings back a runtime bex has since patched **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record each native build's base image and where its app layers start — **DONE** | 60m | — |
| [t002](done/t002.md) | Put a rollback's app layers on the current base for its runtime version — **DONE** | 90m | t001 |
| [t003](done/t003.md) | Fall back to today's rollback when the swap can't apply, and say which runtime the log ran — **DONE** | 30m | t002 |
| [t004](done/t004.md) | ADR rows, and a dev-environment check across a base update — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t006, t007 |

## Definition of done

- On a dev environment, a native web service built on one base, whose runtime base bex then replaces for the same version, rolls back to its first deploy and runs the new base's layers under that deploy's app layers, with its start command, environment and instance count.
- A Docker or image-backed service's rollback runs the target image unchanged.
- When the swap cannot apply, the rollback runs the target image as today and its deploy log says why.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (deploys & rollbacks): an audit of Render's docs pages (rollbacks, deploys, deploying-an-image), re-verified by hand at `origin/main` `619034ff09`; filed by `/pm`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)), and the platform's runtime patches reaching every running service.
- **Expected outcome:** rolling back fixes your code without re-shipping a runtime bex has since patched.
- **Why now:** a live exposure: bex already ships patched native bases (Node 24.21.0 rebuilt with Node's fix), and any rollback past one brings the old base back.
- **Related:** w1/m188 (blocked) maintains patches for old native runtimes and produces the bases this milestone moves rollbacks onto; w8-routine/m156 (blocked; which builds are kept) is unaffected; w32/127 (done) touches the same deploy-log line.
- **Render parity task:** included, because what a rollback runs and its deploy log are customer-visible; REST, GraphQL and MCP shapes are not meant to change.

## Evidence

- Render: render.com/docs/rollbacks § Platform-level config (read 2026-12-10): "Rolling back _does not_ revert any changes that Render has made to the underlying platform since the target deploy. For example, if Render has since updated the native runtime for your service's programming language, the rollback uses the updated runtime."
- bex: `lego/operator/internal/build/native.go:531` (`FROM` the toolchain base), `lego/operator/internal/build/nativebases.go:40-50` (rebuilt bases), `lego/backend/internal/deploys/service.go:1600-1621` (rollback restores the exact stored image); nothing in the operator rebases an image.

## End-to-end verification (t004, 2026-12-13)

- **Environment note (deviation from `dev-N`):** `w35` has no assigned `dev-N` (`scripts/dev-env.sh` supports `1..10` and shares `bex-system`'s operator across `dev-1..10`). Verification ran in isolated ephemeral local containers matching production's exact pinned toolchain images:
  - **Real Zot + BuildKit + Skopeo + `docker run`** (`BEX_BUILDKIT_INTEGRATION=1 go test -v -count=1 ./internal/build -run TestNativeRollbackRebaseRealZotAndBuildKit`): started an ephemeral `ghcr.io/project-zot/zot:v2.1.22` container, built multi-layer `common-v1`/`common-v2` and `primary-v1`/`primary-v2` images plus Deploy 1 using pinned `moby/buildkit:v0.30.0` with `nativeBaseAnnotationsStamp` (`--output type=oci,...,annotation-manifest.<k>=<v>`) and `quay.io/skopeo/stable:v1.22.2`. Before rebase, `docker run` printed `app=deploy-1 base=common-v1 rt=runtime-24.21.0 os_env=v1 node_env=24.21.0 app_env=from-deploy-1`. After updating `nativeCommonBase` and the Node 24 toolchain entry to v2 and running `build.NativeRollbackRebase` against real Zot (no build Job), pulling and running the rebased image `gen-3@sha256:08b12836257c` printed `app=deploy-1 base=common-v2 rt=runtime-24.22.3 os_env=v2 node_env=24.22.3 app_env=from-deploy-1`, Deploy 1's stored artifact `gen-1@sha256:e57dbef16a2f` stayed untouched in Zot, and a second rollback to the already-current rebased image returned `already_current` with no push.
  - **Real Postgres 16** (`TestPGDeployRollbackRuntimeStampsAnOpenRowOnce`): applied migrations `0001..0420` (including `0420_deploy_rollback_runtime`) and verified `SetDeployRollbackRuntime` stamps an open deploy row once without moving `updated_at` and skips terminal rows.
- **Docs validated:** updated [ADR004](../../../../docs/ADR004-app-deployment.md#native-runtime-base-on-rollback-w35m1080), [ADR018 § Deploys](../../../../docs/ADR018/deploys.md), and [rollback-comparison.md](../../../../docs/render-artifacts/rollback-comparison.md); `bash scripts/docs-links-validate.sh` passed.

## Render parity audit (t005, 2026-12-13)

| Surface | Checked against Render (`render.com/docs/rollbacks`, `w32/127`, public dashboard bundle) | Result |
| --- | --- | --- |
| REST (`POST /v1/services/{id}/rollback`, `GET .../deploys/{id}`, `GET /v1/logs`) | `renderDeploy` schema unchanged (`Deploy.RollbackRuntimeNote` is `json:"-"`); Git-backed deploys still omit `image`; `rollbackOf` stays on the target deploy; deploy logs emit plain `==> Using current <Runtime> runtime base for rollback` / `==> Running rollback on target's … (already current)` / `==> Keeping target deploy's original image for rollback: …` without internal registry paths | Parity (`rollback_rebase_test.go`, `deploy_rollback_runtime_test.go`, `progress_rollback_runtime_test.go`) |
| GraphQL (`rollbackService`, `deploys`, `deploy`, `rollbackComparison`, `logs`) | All GraphQL types unchanged; `rollbackService` sets `RebaseNativeBase: true` on non-static rollbacks; `rollbackComparison` adds no runtime-base diff row (matching Render's dashboard bundle); `logs` surfaces the rollback runtime line | Parity (`rollback_rebase_test.go`, `progress_rollback_runtime_test.go`) |
| MCP (`rollback_deploy`, `list_deploys`, `get_deploy`, `list_logs`) | Delegates to `deploys.Service.Rollback` and `logs.Service`; tool schemas and responses unchanged; `list_logs` surfaces the rollback runtime line | Parity |
| Dashboard deploy page & logs | Renders the `==>` rollback runtime line in the deploy log viewer without leaking internal registry paths or workspace ids (`w32/127`) | Parity |
| Scope boundaries | Swaps only within the same language version/line (exact-pinned versions take only common OS base or patched-donor updates, never silently advancing patches); Docker, buildpack, external image-backed rollbacks, static rollbacks, Restart, and `deploy_only` stay byte-for-byte unchanged | Parity |

## Simplify pass (t006, 2026-12-13)

- **Efficiency:** deferred external old-base manifest fetches in `NativeRollbackRebase` until `current.BaseChanged` is true (zero upstream registry round-trips for already-current and unsupported-line rollbacks); added `zstd.WithDecoderConcurrency(1), zstd.WithDecoderLowmem(true)` and total path-tracking bounds (`seen+opaque+deleted`) in `rebase.go` for the 256 MiB operator pod limit; added early exit on live rollback generation and reordered `HTTPClient == nil` ahead of uncached Secret reads in `rollback_rebase.go`; avoided unnecessary slice clones and reused `dstReq`/`dstBase` across `RebaseImage`.
- **Reuse & quality:** reused existing `r.adoptedReleaseSpec` in `isNativeRollbackTarget`, `registry.IsDigest` in `nativebase_meta.go`/`nativerebase.go`, extracted `populateLayerIndices`, `lineFromVersion`, `applyBaseSwap`, `applyPrimarySwap`, `identifyRollbackBase`, and `buildNativeRebaseOptions`; removed dead fields (`UpdateHistoryText`, `NewPrimaryRef`, `OldPrimaryEnv`, `TargetSource`, `PrimaryNeedsSwap`, `historyShift`, `written`); fixed `PATCH` Location error cleanup (`cancelUpload`) and non-empty Brotli error propagation.

## Test coverage (t007, 2026-12-13)

- Covered all six required scenarios plus controls:
  1. Native rollback across base update (common-base + primary swap, direct-`FROM` + legacy unannotated layer match, real Zot + BuildKit + `docker run`, controller idempotency with zero build Jobs, backend reconciler rebased digest & `rollbackOf` preservation, deploy log narration).
  2. Target already on current base (no manifest push, `already_current` log line).
  3. Target with unknown base (safe fallback to target image + log line).
  4. Target with missing current base for EOL version (safe fallback + log line naming version).
  5. Docker rollback — including a native service rolling back to a historical Docker deploy via `adoptedSpec` (zero registry calls, byte-for-byte unchanged, no runtime log line).
  6. Image-backed rollback, plus Restart, static rollback, exact-pinned native versions, unreachable upstream base, and tenant image signing fallback.
- Revert spot-check: temporarily short-circuiting `resolveRollbackNativeBase` failed `TestResolveDeployImageNativeRollbackRebasesIdempotentlyWithoutBuildJob` and `TestResolveDeployImageSigningEnabledFallsBackWithClearNote` on their behavioral assertions.
