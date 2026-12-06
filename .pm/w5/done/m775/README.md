# w5 · m775 — Suspending a cron job cancels its run in progress

**Worker:** worker5 **Goal:** suspending a cron job with a run in progress cancels that run on REST, GraphQL, MCP and the dashboard: its pod stops within seconds and the run reads canceled by the suspending user, as Render's suspend does. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Suspending a cron job with an active run records the run's cancellation with the suspending caller — **DONE** | 45m | — |
| [t002](done/t002.md) | The operator stops the active Job of a suspended cron job and records the run canceled — **DONE** | 45m | t001 |
| [t003](done/t003.md) | REST, GraphQL and MCP run lists, `cron_job_run_ended`, and the dashboard Runs page agree — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Live check: suspend a cron job mid-run on dev-5 and on production — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, about 3h40m**.

## Definition of done

1. On production, suspending a cron job during a run removes the run's pod within seconds.
2. The run reads `canceled` with `canceledBy` the suspending user on REST, GraphQL, MCP and the dashboard Runs page, and `cron_job_run_ended` records it.
3. Suspending a cron job with no active run changes nothing else.
4. `cd lego/backend && go test ./...`, `make test` (operator) and `make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-04, item 3), verified the same day against `render-oss/render-mcp-server@e293e857` (#291, 2026-12-03): `suspend_service`'s description ("Suspending also cancels a deploy or cron job run that is in progress") and README ("Suspending cancels an in-progress deploy or cron job run"). bex: `convergeCronRuntime` (`lego/operator/internal/controller/app_controller.go:5947`, early return about :6031) pauses the schedule and leaves the active Job running for up to 12h.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a user who suspends a cron job to stop it gets it stopped, as on Render.
- **Why now:** a suspend that leaves a run going for up to 12h surprises users who suspend a runaway job, and keeps its instance running after the user asked for it to stop; the deploy half already matches (w4/m171).
- **Render parity:** included (t005): REST, GraphQL, MCP and the dashboard.

## Results

**2026-12-04, shipped in `0a7b643963` (t001–t003, t005–t007).**

- **API (t001):** `apps.Service.setSuspended` (REST `POST /v1/services/{id}/suspend`, GraphQL `suspendService`, MCP `suspend_service`, the dashboard) writes `spec.cancelRun` for the cron job's pending run in the suspend's own App patch, at the suspend's time, after recording the caller as the run's canceler (`suspendCancelsCronRun`). A failed actor write is logged and costs only `canceledBy`. No run in progress, a non-cron service, or a cron job already suspended: no cancel and no actor row.
- **Operator (t002):** on a suspended cron job `convergeCronRuntime` pauses the schedule, stops the named Job as `cancelRequestedCronRun` does, and preempts every other run still active, scheduled or manual (`preemptCronRuns` / `preemptedCronRun`), recording each `canceled` before deleting its Job; the named run's record carries the cancel's `requestedAt` as `finishedAt`. A manual trigger caught inside its 10 s start hold, before its Job exists, is recorded canceled and handled (`cancelHeldManualRun`), so a platform suspension's resume does not start it. The pass requeues each second until the Pods are gone.
- **Surfaces (t003):** REST, GraphQL and MCP run reads share `ListCronRuns`/`GetCronRun` and `withCronRunActors`, `cron_job_run_ended` names the `cron_run_actors` canceler of a canceled run (`TestPGCronRunActorsNameTheEndedEventsUser`), and the dashboard Runs page already shows "Canceled by you". What disagreed was copy: the dashboard's Suspend card and confirmations said "An active run continues" (now "Suspending this cron job cancels a run in progress and pauses future scheduled runs. You can resume it at any time." in all eight languages), and `suspend_service`'s description now says a suspend "also cancels a deploy or cron job run that is in progress", as Render's does. ADR038 and the ADR018 Suspend / Resume row record it (t005), citing #291 and this milestone; the row stays ◐ until t004's production check.
- **Tests (t007):** `cron_suspend_test.go` (REST, GraphQL, service and MCP suspend cancel the live run as the caller; nothing without one; a failing actor store still cancels), `cron_suspend_cancel_envtest_test.go` (against a real API server: both active Jobs stopped in one reconcile, the named one finished at its cancel time, a finished run untouched; a platform suspension's manual run canceled and not run on resume; an idle suspend changes only the schedule), `TestASuspendStopsEveryRunInProgress` (requeue until the Pods are gone, records persisted before deletion) and `TestLegacyManualIntentWithoutEvidenceIsCanceledBySuspension` (the trigger a suspension catches is canceled, not run on resume, which the old test asserted). Each fails with its fix reverted.
- **Not run:** the dev-5 half of t004. dev-5 has no operator of its own (it reuses the shared cluster's), so checking the operator change there means replacing every workstream's operator; the envtest above drives it against a real API server, and t004's production check covers the end-to-end.

## Production check (2026-12-05, t004, pin `5d12d65a8c7e`)

Pin `5d12d65a8c7e` (`85273133c8`, carries `0a7b643963`): `bex-api` and `bex-controller-manager` ran `bex-operator@sha256:fa40ea003c1e…`, the dashboard `bex-dashboard@sha256:365770d5a777…`. Walked 11:23–11:29 UTC as the QA user (`scripts/qa-login.sh`) in `bex-canary`, with a run-minted key (`scripts/qa-mcp.py`) for REST and MCP and the QA session for the dashboard's GraphQL and Runs page, on a Starter cron job created for it over REST (disposable): `qa-20261205-m775-cron` (`srv-dc9v855hb6ps73c5a71g`, image `busybox:1.37`, schedule `0 0 1 1 *`, a command that sleeps 30 minutes). The Pod was watched with the production kubeconfig every 0.3–0.5 s.

| Run | Started by | Suspended by | Pod | Run on every surface | Verdict |
| --- | --- | --- | --- | --- | --- |
| 1 | REST `POST …/runs` (key) | REST `POST /v1/services/{id}/suspend` (key), 202 | `Terminating` at +0.9 s; removed at +31.8 s, when the 30 s grace ended: the command was a bare `sh -c "…; sleep 1800"`, which ignores SIGTERM | REST list and get: `canceled`, `finishedAt` 11:23:37.59, 0.2 s after the suspend; no `canceledBy` (an API key, w34-routine/142); `cron_job_run_ended` `status: canceled` with the key as `user`, as `suspender_added` names it | holds |
| 2 | GraphQL `runCronJob` (session), `triggeredBy` the QA user | GraphQL `suspendService` (session, the dashboard's mutation) | `Error` at +0.9 s, gone at +2.0 s (the command now traps TERM and exits) | REST list and get, GraphQL `cronJobRuns` (session and key), MCP `list_cron_job_runs` and `get_cron_job_run`: `canceled`, `finishedAt` 11:26:13.31, `canceledBy` the QA user's email; dashboard Runs page: "Canceled, Run 1 minute ago … by you ·Canceled by you", Trigger Manual, Duration 21.3s; `cron_job_run_ended` `status: canceled`, `user` the QA user (`usr-` id and email) | holds |
| 3 | MCP `run_cron_job` (key) | MCP `suspend_service` (key), `status: suspended` | gone by the first poll after the call returned, +3.8 s | MCP `get_cron_job_run`: `canceled`, `finishedAt` 11:27:58.59 | holds |

- **Idle suspend (DoD 3):** after the resume, a REST suspend with no run in progress left the three runs exactly as they were, added only `suspender_added` and `service_suspended` to the feed (no `cron_job_run_ended`), and paused the CronJob (`spec.suspend: true`); the App's `spec.cancelRun` was still the previous suspend's, unchanged.
- **Resume:** none of the three resumes (REST, MCP, REST) started a canceled run again: the runs list held three `canceled` runs to the end.
- **Grace period:** the suspend stops the Job as a manual cancel does (foreground delete, `cancelRequestedCronRun`), so a process that ignores SIGTERM runs until the Pod's 30 s grace ends. Render's docs (render.com/docs/cronjobs, read 2026-12-05) say a cancel stops the run "immediately" and name no grace; this check changes nothing there.
- **Seen beside it, already filed:** a run started or canceled with an API key names nobody (`triggeredBy`, `canceledBy`), so the dashboard reads run 1 as Trigger "Scheduled": w34-routine/142 (an API key's actions record its Hydra client id, not its creator).

**Cleanup:** the cron job was deleted (`DELETE` 204, by-id `GET` 404, no App, CronJob, Job or Pod left in the namespace), the run's key was revoked, the QA session logged out, and the state file, jar and kubeconfig were deleted.

## Decisions

- **2026-12-05, `/loopx w5` (verified evidence, no user decision):** the gate, pin must carry `0a7b643963`, holds. The newest pin on `origin/main` is `85273133c8` `chore(deploy): pin platform images to 5d12d65a8c7e`, and `git merge-base --is-ancestor 0a7b643963 5d12d65a8c7e` exits 0. Affects t004 and t008. Next: t004 suspends a cron job mid-run on production (a bex fixture workspace or a disposable cron job) and confirms the pod is gone within seconds and the run reads canceled by the user on REST, GraphQL, MCP and the dashboard, with `cron_job_run_ended` recording it; t008 closes the milestone if the definition of done holds. `suspend_service`'s description already carries Render's "Suspending also cancels a deploy or cron job run that is in progress" (`lego/backend/internal/apps/mcp.go`, from `0a7b643963`). No gate remains.
- **2026-12-05, `/loopx w5`, closed:** t004's production check held on pin `5d12d65a8c7e` (§ Production check): a suspend over REST, the dashboard's GraphQL and MCP stopped each run in progress within a second, its Pod was gone within seconds once the process honored SIGTERM, the run read `canceled` by the suspending user on REST, GraphQL, MCP and the dashboard Runs page, and `cron_job_run_ended` recorded it; a suspend with no run changed nothing else. ADR018's Suspend / Resume row and ADR038 record the check. `0a7b643963`'s CI ran `test (backend)`, `test (operator)`, `go lint` and `test (dashboard)` green (DoD 4), and t008 moved the milestone to `done/`.
