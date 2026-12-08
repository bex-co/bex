# w22 · m845 — Refuse triggering a cron run before the cron job's first release has served, across REST, GraphQL, MCP, `actioncaps`, and the dashboard

**Worker:** worker22 **Goal:** triggering a manual cron run before the cron job has a serving release is refused with a named `409` conflict across REST, GraphQL, and MCP instead of stranding a phantom `pending` run or firing an unsolicited run on first deploy, and `actioncaps` + the dashboard disable Trigger Run with Render's *"No successful build detected. View Deploys."* across repo, Build-Source, and unserved image cron jobs. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Add a shared served-release guard in `TriggerCronRun` (refusing unserved repo, Build-Source, and image cron jobs with a named `409` conflict across REST, GraphQL, and MCP) — **DONE** | 1h30m | — |
| [t002](done/t002.md) | Project the unserved-release precondition on `ActionCronRunNow` in `actioncaps.go` and guard `cronRunsOf` against synthesizing phantom pending runs for pre-existing unserved CRs — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Harden `holdPendingCronArtifact` / `convergeCronRuntime` in the operator so a pre-existing stale `spec.runAt` stamped before first release cannot fire an unsolicited run when the first deploy completes — **DONE** | 1h15m | t001 |
| [t004](done/t004.md) | Wire `cron-header-actions.tsx` to honor the server `cron_run_now` unserved precondition (covering repo, Build-Source, and unserved image cron jobs) with Render's *"No successful build detected. View Deploys."* tooltip and update `cron-dashboard.md` / `ADR018` — **DONE** | 1h30m | t002 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~7h**.

## Definition of done

1. Calling `POST /v1/cron-jobs/{id}/runs`, GraphQL `runCronJob`, or MCP `run_cron_job` on a cron job that has never had a release go live (repo, Build Source, or image) returns a named `409` conflict without mutating `spec.runAt`, and `GET .../runs` reports no phantom `pending` run.
2. When that cron job's first deploy later goes live, no unsolicited manual run executes (including for an App CR that already carried a stale `spec.runAt` prior to upgrade).
3. `ActionCapabilities` reports the unserved precondition on `cron_run_now`, and the dashboard disables **Trigger Run** with Render's *"No successful build detected. View Deploys."* tooltip for repo, Build-Source, and unserved image cron jobs alike.
4. `make lint && make test` (`lego/operator/`), `go test ./...` (`lego/backend/`), and `yarn lint && yarn test` (`dashboard/`) pass, and `docs/ADR018/services-lifecycle.md` and `docs/render-artifacts/cron-dashboard.md` reflect the behavior.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22` (2026-12-07, item 1), filed by `/pmx them to w22`; code audit of `TriggerCronRun` (`lego/backend/internal/apps/service.go:5007-5070`), `cronRunsOf` (`service.go:1620-1632`), `ActionCronRunNow` (`actioncaps.go:233-238`), `holdPendingCronArtifact` (`lego/operator/internal/controller/app_controller.go:8963-8966`), and `cron-header-actions.tsx:51` against `docs/render-artifacts/cron-dashboard.md:72` and `docs/ADR018/services-lifecycle.md`.
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`), Pillar 1 (Render-compatible REST + GraphQL), Pillar 2 (Agent-readable state), and Pillar 3 (MCP server).
- **Expected outcome:** Eliminates phantom stuck `pending` cron runs, false `409 CRON_RUN_ACTIVE` deadlocks, and unsolicited delayed executions after first build.
- **Why now:** Any user or agent calling `create_cron_job` followed by `run_cron_job` before the first build finishes hits this immediately and corrupts the cron job's run state until a manual cancel.
- **Render parity task:** included (`t005`). Touches REST, GraphQL, MCP, `actioncaps`, and the dashboard Trigger Run control.
