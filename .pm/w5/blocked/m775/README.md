# w5 · m775 — Suspending a cron job cancels its run in progress

**Worker:** worker5 **Goal:** suspending a cron job with a run in progress cancels that run on REST, GraphQL, MCP and the dashboard: its pod stops within seconds and the run reads canceled by the suspending user, as Render's suspend does. **Status:** blocked (pin must carry `0a7b643963`, then t004's production check and t008; t001–t003 and t005–t007 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Suspending a cron job with an active run records the run's cancellation with the suspending caller — **DONE** | 45m | — |
| [t002](done/t002.md) | The operator stops the active Job of a suspended cron job and records the run canceled — **DONE** | 45m | t001 |
| [t003](done/t003.md) | REST, GraphQL and MCP run lists, `cron_job_run_ended`, and the dashboard Runs page agree — **DONE** | 30m | t002 |
| [t004](t004.md) | Live check: suspend a cron job mid-run on dev-5 and on production | 30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005, t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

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

