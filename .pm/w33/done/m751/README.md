# w33 · m751 — Populate structured failure reasons (`nonZeroExit`, `oomKilled`, `timedOutSeconds`, `newDeploy`) on `pre_deploy_ended` and pre-deploy-failed `deploy_ended` events

**Worker:** worker33 **Goal:** populate Render's structured `details.reason` object (`failure.nonZeroExit`, `failure.oomKilled`, `failure.timedOutSeconds`, `newDeploy`) on `pre_deploy_ended` and pre-deploy-failed `deploy_ended` events from already-recorded `deploys` columns across REST, GraphQL, and MCP. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Extend `PGStore.attachDeployEnds` to batch-load `pre_deploy_exit_code`, `pre_deploy_oom_killed`, `failure_reason`, and `cancel_reason` for `EventFactPreDeployEnded` and `DeployPreDeployFailed` rows — **DONE** | 1h | — |
| [t002](done/t002.md) | Implement `preDeployEndReason` in `events/service.go` and wire structured failure/cancel reasons onto `pre_deploy_ended` and pre-deploy-failed `deploy_ended` across REST, GraphQL, and MCP — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 45m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 20m | t004, t005 |

Total: **6 tasks, about 4h05m**.

## Definition of done

1. A failed `pre_deploy_ended` event (via `GET /v1/services/{id}/events`, `GET /v1/events/{eventId}`, GraphQL `serviceEvents`/`serviceEvent`, or MCP `list_events`/`get_service_event`) carries Render's `details.reason.failure` (`nonZeroExit`, `oomKilled.memoryLimit`, or `timedOutSeconds: 1800`) instead of empty `{}`; a superseded pre-deploy cancel carries `details.reason.newDeploy.id`.
2. A `deploy_ended` event whose deploy closed `pre_deploy_failed` carries the same structured `details.reason.failure` (consistent with `update_failed` deploys), while `build_failed` keeps its existing `buildFailed` reason (no conflict with `w33/m590`).
3. Legacy deploy rows recorded before migration `0332` degrade cleanly to `reason: {}` without inventing zero exit codes.
4. All backend unit/Postgres suites, OpenAPI member-schema tests, and `make lint` pass, with zero schema migrations or operator changes required.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` audit (2026-11-23) of `lego/backend/internal/events/service.go:1577-1582` (hardcoding `&EndReason{}`) and `lego/backend/internal/store/events.go:750-784` against migration `0332_deploy_pre_deploy_run.up.sql` and Render's `Pre Deploy Ended` OpenAPI schema, filed via `/pm them to w33`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) and structured failure reporting on events ([ADR018](../../../../docs/ADR018/services-lifecycle.md#L41)).
- **Expected outcome:** Webhook consumers, CI automation, and agents immediately see why a pre-deploy migration failed (exit code vs OOM vs 30-minute timeout) in the hydrated event payload without scraping build logs.
- **Why now:** `w32/m572` and `w32/091` already persist `pre_deploy_exit_code`, `pre_deploy_oom_killed`, and `DeployReasonPreDeployWindowExceeded` on `deploys`; this requires zero operator changes and zero schema migrations.
- **Render parity task included:** Populates Render's `details.reason` object on `pre_deploy_ended` and `deploy_ended` across REST, GraphQL, and MCP.
