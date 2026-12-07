# w3-routine · m820 — A suspend of a resumed sandbox always suspends: eliminate the OpenSandbox pause/resume generation race

**Worker:** worker3 **Goal:** Every accepted suspend of a previously resumed sandbox (whether from REST, GraphQL, MCP, the CLI, the dashboard, or the idle sweeper) reliably transitions to `suspending` within 2 s and reaches `suspended`, never getting silently swallowed while leaving the sandbox running and metered. **Status:** done (2026-12-07; t001 in `09c9ed47af`, production-verified on pin `ed5c0c6e3a15`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Fix the OpenSandbox controller pause/resume generation race with a carried patch and envtest regression — **DONE** | 45m | — |
| [t002](done/t002.md) | Audit bex-api suspend write ordering, idle-sweeper path, and `SUSPENDED` lifecycle event accuracy — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Production verification: 20 exec+suspend rounds and 5 dashboard row-menu suspends of a resumed sandbox — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Update ADR042 D5 / ADR104 D2, ADR018 (`render-operation-omissions.md`) and `docs/cli-compatibility-checklist.md` — **DONE** | 25m | t003 |
| [t005](done/t005.md) | Render parity — sandbox suspend across REST, GraphQL, MCP, CLI, SDKs and dashboard — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 25m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~3h50m**.

## Definition of done

1. **Automated regression test fails pre-fix and passes post-fix:** an envtest controller test proves that on a running (`Succeed`) resumed sandbox (`spec.pause: false`), a spec write (e.g. `spec.expireTime` renewal) followed immediately by `spec.pause: true` reliably reaches `Paused` without entering spurious `Resuming` or acknowledging the pause generation away (and if backend write ordering changes as well, a backend test pins the write order and failure recovery).
2. **Lifecycle event accuracy settled:** a `SUSPENDED` lifecycle event is recorded only for a sandbox that actually suspends, or ADR042 D5 / ADR104 D2 explains why the 202-time write stays once the controller cannot swallow an accepted pause.
3. **Production verification:** after production's pin carries the fix, on one disposable sandbox in `bex-canary` (plan `1c-2g`, terminated afterwards):
   - 20 consecutive rounds of "`exec` a command on the suspended sandbox, then `POST /v1/sandboxes/{id}/suspend` as soon as it returns" each read `suspending` within 2 s and reach `suspended`, and
   - 5 suspends from the dashboard's row menu of a resumed sandbox each read `suspending` within 2 s and reach `suspended`.
4. **Docs and parity ledgers in sync:** ADR042 D5 or ADR104 D2 records the mechanism; the "Suspend from the dashboard" row of `docs/ADR018/render-operation-omissions.md` drops its sentence about `w3-routine/194`; and the SDK v1.11.0 `suspend` row of `docs/cli-compatibility-checklist.md` drops its `w3-routine/194` caveat.

## What triage found (2026-12-07, `/loopx w3-routine`, at `54836e35c2`)

- **Premise holds:**
  - `lego/backend/internal/sandbox/lifetime.go:204-222` (`beforeSuspend`) still writes `PatchMetadata` and `RenewExpiration` (`spec.expireTime`) right before `lego/backend/internal/sandbox/service.go:2088` sends `Client.Suspend` (`spec.pause: true`), and `service.go:2125` still emits `SUSPENDED` unconditionally on 202.
  - `deploy/opensandbox/controller.Dockerfile` (pinned at `e95681e791b33b3893033940cbeaa5ab192bf21b`) and its three carried patches (`controller-snapshot-job-namespace.patch`, `controller-terminal-pod-status.patch`, `controller-fast-pause.patch`) do not alter upstream `dispatchPauseResume` treating `spec.pause: false` on a `Succeed` sandbox as `handleResume`, nor `ackPauseWithPhase` acknowledging `latest.Generation` instead of the handled generation.
  - `docs/ADR018/render-operation-omissions.md:36` and `docs/cli-compatibility-checklist.md:499` still carry the `w3-routine/194` caveat.
- **Additional production confirmations since filing (2026-12-04):**
  - `w3-routine/m761` (2026-12-05) hit the lost suspend once on a sandbox resumed 56 s earlier (`spec.pause: true`, `pauseObservedGeneration == generation`, phase `Succeed`, Pod running).
  - `w8-routine/m783` (2026-12-05) confirmed the idle sweeper hits the exact same race: two consecutive post-resume idle sweeps were lost (recording spurious `Suspended` events while the sandbox stayed `running`) before the next sweep succeeded.
- **Why promoted:** `w3-routine/194` explicitly estimates ~3h across multiple tasks (controller patch + envtest + backend audit/tests + production rollout and 20+5 verification rounds + ADR/ledger updates), exceeding the ~1h inbox-note limit (8 tasks, ~3h50m).

## Progress (2026-12-07, `/loopx w3-routine`)

- **t001 (DONE, landed in `09c9ed47af`):** Added carried patch `deploy/opensandbox/patches/controller-pause-generation-race.patch`, wired into `deploy/opensandbox/controller.Dockerfile` (`-pause-gen-race` commitID suffix) and `.github/workflows/opensandbox-controller-test.yml`.
  - `dispatchPauseResume` now dispatches `handleResume` on `spec.pause: false` only when `bs.Status.Phase == Paused` (deferring non-pause spec writes on `Succeed`/`Pending`/`""`/`Failed` to `persistRuntimeView`), and does not restart `handlePause` on `Paused`/`Failed` sandboxes (still running `finalizeBackgroundPause` under `FreezeFirstPause`).
  - `ackPauseWithPhase` and `ackPauseGeneration` now acknowledge `bs.Generation` (never advancing past the handled generation to a refetched `latest.Generation`).
  - Regression tests (`batchsandbox_pause_generation_race_test.go`, including unit race/interleaving tests and a 10-round real envtest `spec.expireTime` + immediate `spec.pause: true` test) failed against the unpatched controller (reproducing `currentPhase: Succeed, generation: 38, pauseObservedGen: 38, pause: true`) and passed under the full upstream `go test -v ./cmd/image-committer/...` and `make test` suite.
- **t002 (audited & gated — stashed in `loopx/w3-routine/m820`):** Audited `lego/backend/internal/sandbox/lifetime.go`, `service.go`, `idle.go`, `events.go`, and `inventory.go`. Zero runtime code changes were needed (the production fix is wholly in `09c9ed47af`).
  - Write ordering (`PatchMetadata` → `RenewExpiration` [skipped for `timeoutSeconds: 0`] → `Client.Suspend` → `afterSuspend`/`clearSlotLease`/`Meter.Observe`/`recordLifecycle`) stays as-is: keeping expiry renewal before pause ensures a failed renewal never leaves a paused sandbox under its old short runtime timeout, and t001 eliminates the controller race on the `spec.expireTime` write.
  - Failure recovery: if `RenewExpiration` or `Client.Suspend` (500 or 409) fails on either explicit or idle-sweeper suspend, `afterSuspend` and `recordLifecycle` do not run (no 30-day `sandbox_records.expires_at`, no `SUSPENDED` event), and `lifetimeDeadline` ignores `bex.co/suspended-at` while `StatusRunning` so `ReconcileWorkspaceInventory` still reaps at `resumedAt + timeout`.
  - `SUSPENDED` lifecycle event accuracy (for t004 ADR042 D5 / ADR104 D2): keep 202-acceptance recording (`service.go`, `idle.go`, documented in `events.go`) because `bex-api` has no BatchSandbox informer, only the verb handler / idle sweeper knows the Render trigger (`DASHBOARD`/`API`/`CLI`/`SDK`/`IDLE_TIMEOUT`), it matches `RESUMING`/`TERMINATED`, and with `controller-pause-generation-race.patch` + `controller-fast-pause.patch` an accepted 202 pause can no longer be silently swallowed back to `Running`.
  - Comments (`events.go`, `lifetime.go`) and tests (`idle_test.go`, `suspend_audit_test.go`) passed `go test ./...`, `make lint`, and 7 consecutive `bash scripts/ship-gates.sh origin/main` runs cleanly, but every push was rejected `fetch first` while `origin/main` advanced during the ~9.5-minute real-DB backend suite; preserved in git stash `loopx/w3-routine/m820` in `/Volumes/nvme4tbfish/projects/bex3` to pop and land when resumed alongside t003–t008.
- **Unblocked (2026-12-07, `/loopx w3-routine`):** Verified gate cleared — newest deploy pin commit `0f194fa69a` (`chore(deploy): pin platform images to ed5c0c6e3a15 [skip ci]`) carries t001 (`git merge-base --is-ancestor 09c9ed47af ed5c0c6e3a15` exited 0), and live production `opensandbox-controller-manager` pods are running `ghcr.io/bex-co/opensandbox-controller:v0.2.0-bex-snapjobns-terminalpod@sha256:909e590d9668c261e227d22b4c5cc2e92d54a7d6d024851331a78f794dfcf63d` alongside `bex-api` `ghcr.io/bex-co/bex-operator@sha256:1e96bd128d1c189e248fad798103d7b0468019c5790249c359256fe151ae1ef6`.
- **t002 (DONE):** Popped stash `loopx/w3-routine/m820` (`events.go`, `lifetime.go`, `idle_test.go`, `suspend_audit_test.go`), re-verified `go test ./internal/sandbox/...` and `make lint` (`0 issues.` across all 4 modules).
- **t003 (DONE, 2026-12-07 10:53–10:58 UTC, production pin `ed5c0c6e3a15` / `0f194fa69a`):** Verified on one disposable `1c-2g` sandbox `sbx-dcb90b6itvac73f9fq40` (`qa-20261207-m820-jr5g`, default `timeoutSeconds=86400`, `idleTimeoutSeconds=900`, `(disposable)`) in `bex-canary` (`tea-daif693dqjvc73e7as3g`, group `sbg-dbpugr7bq3ic73c0acmg`):
  - **20/20 REST `exec` + immediate `POST /v1/sandboxes/{id}/suspend` rounds:** every round answered `202` in `351–534 ms`, read `suspending` within `218–316 ms` (`585–772 ms` total including POST, all ≤ 2 s), and reached `suspended` in `1.83–3.29 s` (zero lost suspends).
  - **Running-command spot-check (`sleep 60`):** resumed in `7.80 s`, suspended while `sleep 60` was actively running (`202` in `431 ms`, `suspending` in `261 ms`, `suspended` in `3.18 s`, exec stream exited with `exit_code: 137`).
  - **5/5 dashboard row-menu suspends** (`https://dashboard.bex.co/sandbox-groups/sbg-dbpugr7bq3ic73c0acmg`, row menu → Suspend sandbox → Suspend 1 sandbox): every round read `suspending` in `250–379 ms` and reached `suspended` in `2.70–2.86 s` (zero lost suspends).
  - **Controller logs & `sandboxEvents`:** `opensandbox-controller-manager` logs for `tea-daif693dqjvc73e7as3g-sandbox` across the window recorded **0** spurious `Dispatch: handleResume` on `currentPhase: "Succeed"`, **0** `"treating resume as complete"`, and clean `"Dispatch: no pause intent, deferring ACK to status patch"` (`currentPhase: "Succeed"`, `pause: false`) lines on expiry renewals. GraphQL `sandboxEvents` recorded exactly 27 `SUSPENDED` lifecycle events (`22 API` + `5 DASHBOARD`), matching all 27 actual suspensions 1:1.
  - **Cleanup:** terminated `sbx-dcb90b6itvac73f9fq40` (`204`, post-check `GET` returned `200 status=terminated`) and revoked the QA session (`scripts/qa-login.sh --logout` → `ok logged-out`).
- **t004 (DONE):** Recorded the pause/resume generation-race fix, backend write ordering / 202-time `SUSPENDED` lifecycle event decision, and production verification results in `docs/ADR042-sandbox-cluster-substrate.md` (§ D5) and `docs/ADR104-sandbox-render-parity.md` (§ D2), and removed the resolved `w3-routine/194` caveats from `docs/ADR018/render-operation-omissions.md` and `docs/cli-compatibility-checklist.md` (preserving open sibling notes `w34-routine/421` and `w3-routine/185`). `bash scripts/docs-links-validate.sh` exited 0.
- **t005 (DONE):** Audited REST (`POST /v1/sandboxes/{id}/suspend`), GraphQL (`suspendSandbox`), MCP (`suspend_sandbox`), CLI (`bex sandboxes suspend [--wait]`), SDKs (`TestTheSDKSuspendRequest`), and the dashboard (selection bar, row menu, drawer): all share `sandbox.Service.Suspend` → `lifecycle` with idempotent 202 on `suspending`/`suspended`, `409 sandbox_not_running` on non-running states, and `404` on unknown/cross-workspace sandboxes; `TestPinnedSandboxSuspend*` (`lego/cli`) and `TestPinnedCLISuspendReadsBexAnswers`/`TestSuspendLifecycleStatusesMatchRender` (`lego/backend`) pass.
- **t006 (DONE):** Reviewed the carried controller patch and backend diff through `/simplify`'s reuse, quality, and efficiency lenses; both are minimal and clean with no redundant abstractions or hot-path bloat.
- **t007 (DONE):** Confirmed full coverage across `batchsandbox_pause_generation_race_test.go` (`opensandbox-controller-test.yml` green on `main`) and `suspend_audit_test.go` (`go test ./internal/sandbox/...` and `make lint` green with 0 issues).
- **t008 (DONE):** All DoD criteria verified; archived to `.pm/w3-routine/done/m820/` with inbound links rewritten.

## Source + Goal linkage

- **Source:** inbox note [w3-routine/194](../194.md), filed by `w3-routine/m749` on 2026-12-04 from its production walk (pin `04a6aac342e2`) and promoted 2026-12-07 by `/loopx w3-routine`.
- **Goal linkage:** Render Sandboxes parity ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR042 § D5](../../../../docs/ADR042-sandbox-cluster-substrate.md), [ADR104 § D2](../../../../docs/ADR104-sandbox-render-parity.md)) and billing accuracy (preventing silent metering of sandboxes the caller explicitly suspended).
- **Expected outcome:** Suspending a resumed sandbox through any surface (REST, GraphQL, MCP, CLI, SDKs, dashboard, or idle sweeper) reliably suspends it and stops compute metering instead of failing silently ~50% of the time.
- **Why now:** Every resume leaves `spec.pause: false` on the BatchSandbox, so any subsequent explicit or idle suspend loses the race roughly half the time in production — confirmed independently by `w3-routine/m749` (3/5 lost), `w3-routine/m761`, and `w8-routine/m783` (2/2 idle sweeps lost).
- **Render parity task included:** sandbox suspend is a tenant-facing lifecycle verb shared across REST, GraphQL, MCP, CLI, SDKs, and the dashboard.
