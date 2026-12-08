# w22 · m847 — Eliminate the single `spec.cancelRun` slot race so canceling a preempting manual run never orphans the active run it promised to cancel

**Worker:** worker22 **Goal:** triggering manual run `M1` while run `S` is active and then immediately canceling `M1` before the operator deletes `S` cleanly cancels both `S` and `M1` rather than clobbering the single `spec.cancelRun` slot and leaving `S` running to completion. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Extend the `AppSpec` CRD contract with bounded multi-cancellation intents alongside backwards-compatible `spec.cancelRun` and regenerate CRD manifests — **DONE** | 1h15m | — |
| [t002](done/t002.md) | Update backend `TriggerCronRun`, `cancelCronRunFetched`, `suspendCancelsCronRun`, and `cronRunsOf` to preserve unacknowledged pending cancellations without clobbering prior intents — **DONE** | 1h45m | t001 |
| [t003](done/t003.md) | Update operator `convergeCronRuntime`, `cancelRequestedCronRun`, and `manualRunSettled` to drain every pending cancellation intent without re-introducing the `w4/m114` replay bug — **DONE** | 2h | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 45m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

Total: **7 tasks, ~6h45m**.

## Definition of done

1. Backend unit tests and operator envtest prove the `Trigger(M1)`-while-`S`-active → `Cancel(M1)` sequence before any operator reconcile cancels **both** `S` and `M1`: `S`'s Job is foreground-deleted and recorded `Canceled` with its requested finish timestamp, `M1` is recorded `Canceled` and never starts, and neither run replays after subsequent cancels (preserving `w4/m114` invariants).
2. Backwards-compatibility test confirms existing CRs carrying only legacy `spec.cancelRun` behave identically during rolling upgrades.
3. `go test ./...` (`lego/types/`, `lego/backend/`), `make lint && make test` (`lego/operator/`), and CRD drift checks pass, and `docs/ADR038-cron-jobs.md` documents the multi-cancellation intent invariant.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22` (2026-12-07, item 3), filed by `/pmx them to w22`; code audit of `TriggerCronRun` (`lego/backend/internal/apps/service.go:5050-5067`), `cancelCronRunFetched` (`service.go:5248-5272`), `convergeCronRuntime` / `manualCronRunActive` / `manualRunSettled` (`lego/operator/internal/controller/app_controller.go:6278-6294,6426-6580`), and `docs/ADR018/services-lifecycle.md`.
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`), Pillar 1 (Render-compatible REST + GraphQL), Pillar 2 (Agent-readable state), and Pillar 3 (MCP server).
- **Expected outcome:** Canceling a freshly triggered manual run can never silently resurrect or orphan the prior active run it superseded.
- **Why now:** Directly affects any user or agent that triggers a replacement run and aborts it quickly (for example after realizing the wrong command or env was deployed).
- **Render parity task:** included (`t004`). Affects REST, GraphQL, and MCP `run_cron_job` (`canceledRun`) / `cancel_cron_job_run` / run-list consistency.
