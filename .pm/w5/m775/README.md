# w5 · m775 — Suspending a cron job cancels its run in progress

**Worker:** worker5 **Goal:** suspending a cron job with a run in progress cancels that run on REST, GraphQL, MCP and the dashboard: its pod stops within seconds and the run reads canceled by the suspending user, as Render's suspend does. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Suspending a cron job with an active run records the run's cancellation with the suspending caller | 45m | — |
| [t002](t002.md) | The operator stops the active Job of a suspended cron job and records the run canceled | 45m | t001 |
| [t003](t003.md) | REST, GraphQL and MCP run lists, `cron_job_run_ended`, and the dashboard Runs page agree | 30m | t002 |
| [t004](t004.md) | Live check: suspend a cron job mid-run on dev-5 and on production | 30m | t003 |
| [t005](t005.md) | Render parity | 15m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005, t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

Total: **8 tasks, about 3h40m**.

## Definition of done

1. On production, suspending a cron job during a run removes the run's pod within seconds.
2. The run reads `canceled` with `canceledBy` the suspending user on REST, GraphQL, MCP and the dashboard Runs page, and `cron_job_run_ended` records it.
3. Suspending a cron job with no active run changes nothing else.
4. `cd lego/backend && go test ./...`, `make test` (operator) and `make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-04, item 3), verified the same day against `render-oss/render-mcp-server@e293e857` (#291, 2026-12-03): `suspend_service`'s description ("Suspending also cancels a deploy or cron job run that is in progress") and README ("Suspending cancels an in-progress deploy or cron job run"). bex: `convergeCronRuntime` (`lego/operator/internal/controller/app_controller.go:5947`, early return about :6031) pauses the schedule and leaves the active Job running for up to 12h.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a user who suspends a cron job to stop it gets it stopped, as on Render.
- **Why now:** a suspend that leaves a run going for up to 12h surprises users who suspend a runaway job, and keeps its instance running after the user asked for it to stop; the deploy half already matches (w4/m171).
- **Render parity:** included (t005): REST, GraphQL, MCP and the dashboard.
