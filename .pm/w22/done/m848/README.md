# w22 · m848 — Record and emit `reason.oomKilled.memoryLimit` on OOM-killed `cron_job_run_ended` events, closing the unsigned ADR038 divergence

**Worker:** worker22 **Goal:** an OOM-killed cron run captures its container's actual memory limit at kill time, persists it on `service_event_facts`, and emits a non-empty, accurate `reason.oomKilled.memoryLimit` across REST, GraphQL, MCP, and webhook hydration, retiring the unsigned divergence in `docs/ADR038-cron-jobs.md:145`. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Add optional `memoryLimit` to `appv1alpha1.CronRun` (plus CRD regen) and populate it in `cronPodFailure` from the failed `app` container's actual memory limit — **DONE** | 1h15m | — |
| [t002](done/t002.md) | Persist recorded `memory_limit` on `service_event_facts` (additive migration + `reconciler.go` projection from `CronRun.MemoryLimit`) so later plan changes never rewrite historical OOM events — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Wire `memory_limit` into `events.Service` (`cron_job_run_ended` across REST, `GET /v1/events/{eventId}` webhook hydration, MCP, and GraphQL) and retire the divergence note in `ADR038` and `ADR018` — **DONE** | 2h | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 45m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

Total: **7 tasks, ~6h30m**.

## Definition of done

1. When a cron job Pod is OOM-killed, `status.runs[].memoryLimit` records the container's memory limit, `service_event_facts` persists it, and `cron_job_run_ended` returns a non-empty, accurate `reason.oomKilled.memoryLimit` identically across REST (`GET /v1/services/{id}/events`), `GET /v1/events/{eventId}` webhook hydration, MCP (`list_service_events`), and GraphQL — staying accurate even after the cron job is subsequently resized to a different plan.
2. Older pre-migration `cron_job_run_ended` OOM rows still decode cleanly without crashing (keeping `""` where no limit was recorded).
3. `docs/ADR038-cron-jobs.md:145` no longer lists empty `oomKilled.memoryLimit` as an open divergence, `docs/ADR018/services-lifecycle.md` is updated, and `go test ./...` (`lego/types/`, `lego/backend/`) + `make lint && make test` (`lego/operator/`) pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22` (2026-12-07, item 4), filed by `/pmx them to w22`; unresolved divergence in `docs/ADR038-cron-jobs.md:145` and code audit of `cronPodFailure` (`lego/operator/internal/controller/cron_run_failure.go:59-77`), `reconciler.go:798-809`, `events/service.go:730-766`, and `docs/ADR018/services-lifecycle.md`.
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`), Pillar 1 (Render-compatible REST + GraphQL), and Pillar 3 (MCP server).
- **Expected outcome:** Tenants and agents diagnosing OOM cron runs immediately see which memory tier was exhausted rather than an empty string.
- **Why now:** Parallel event milestones `w33/m590` (`build_ended`) and `w33/m751` (`pre_deploy_ended`) already close the other OOM `memoryLimit` gaps; this closes the last unsigned cron OOM divergence.
- **Render parity task:** included (`t004`). Affects REST, GraphQL, MCP, and webhook event hydration payloads.
