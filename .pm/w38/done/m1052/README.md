# w38 · m1052 — Emit Render's structured `details.reason` (`FailureReason`) on `job_run_ended` across operator, events, webhooks, GraphQL, MCP, and dashboard

**Worker:** worker38 **Goal:** populate Render's structured `FailureReason` (`nonZeroExit`, `oomKilled { memoryLimit }`, `evicted`, `evictionReason`, `timedOutSeconds: 2592000`) on failed `job_run_ended` events from `AppJob.Status` through `service_event_facts` to REST, webhook hydration, GraphQL, MCP, and the dashboard Events tab. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Capture container `MemoryLimit` (and eviction detail) on `AppJob.Status` in `lego/types/v1alpha1` and `observeAppJob`/`appJobFailure`](done/t001.md) — **DONE** | 45m | — |
| t002 | [Populate `ServiceEventFact.{ReasonCode,ExitCode,MemoryLimit}` (and eviction detail) for failed jobs in `jobs.Service.recordJobRunEnded`](done/t002.md) — **DONE** | 45m | t001 |
| t003 | [Project structured `details.reason` (`FailureReason`, with 30-day `AppJobDeadlineSeconds` timeout) on `TypeJobRunEnded` across `events/{service,rest,graphql}.go` and webhook hydration](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [Surface `job_run_ended` failure reasons in dashboard Events (`event-reason.ts`, `services.$serviceId.events.tsx`) across all 8 locales](done/t004.md) — **DONE** | 45m | t003 |
| t005 | [Render parity — verify `job_run_ended` `details.reason` against Render's pinned OpenAPI `Job Run Ended` schema across REST, webhooks, GraphQL, MCP, and dashboard](done/t005.md) — **DONE** | 25m | t001, t002, t003, t004 |
| t006 | [Simplify — run `/simplify` over changed operator, jobs, events, and dashboard code](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage — verify failure-reason variants fail pre-fix and pass operator, backend, and dashboard suites](done/t007.md) — **DONE** | 25m | t006 |
| t008 | [Closeout — verify DoD, move tasks and milestone to `done/`, rewrite inbound links](done/t008.md) — **DONE** | 15m | t007 |

## Definition of done

- A failed one-off job ending by non-zero exit, OOM kill, eviction, or 30-day deadline emits a `job_run_ended` event whose REST `details.reason` conforms to Render's pinned `Job Run Ended` OpenAPI schema (`nonZeroExit`, `oomKilled.memoryLimit`, `evicted`/`evictionReason`, `timedOutSeconds: 2592000`) on `GET /v1/services/{id}/events`, `GET /v1/events/{eventId}` (webhook hydration), and MCP `list_events`; `cron_job_run_ended` keeps `timedOutSeconds: 43200`.
- GraphQL `ServiceEventDetails` exposes `reasonCode`, `exitCode`, `memoryLimit`, and `evictionReason` for `job_run_ended`, and the dashboard Events tab displays the localized failure reason in all 8 locales.
- `TestRenderEventDetailsMatchTheirMember` validates failed `job_run_ended` variants against Render's pinned schema; `cd lego/operator && make test`, `cd lego/backend && go test ./internal/jobs/... ./internal/events/... ./internal/api/...`, and `cd dashboard && yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w38` (2026-12-12, item 2), verified at `origin/main` `dcfaac9296` against pinned Render OpenAPI `Job Run Ended` (`GET /events/{eventId}` `oneOf[23]`) and sibling cron/pre-deploy parity (`w22/m848`, `w33/m751`).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) — closes **One-off jobs (run a command)** ([services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md#L62)) and **Service events / activity feed** ([services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md#L56)) event-detail parity.
- **Expected outcome:** API, webhook, Slack, MCP, and dashboard consumers see why a one-off job failed (exit code, OOM memory limit, eviction, or 30-day timeout) in Render's exact `FailureReason` shape.
- **Why now:** `w6/m1035` is wiring Render's Slack-only one-off job failure alerts now; populating structured `FailureReason` on `job_run_ended` closes the remaining gap in Render's `Job Run Ended` contract while the event schema is fresh.
- **Render parity closing task:** Included (`t005`) because this milestone changes customer-facing REST, webhook-hydration, GraphQL, MCP, and dashboard event payloads.
