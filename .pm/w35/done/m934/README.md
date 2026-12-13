# w35 · m934 — Cron run duration and billing start when the command starts

**Worker:** worker35 **Goal:** a cron run's billed time and displayed duration count from when its command starts, not from when bex began finding a node and pulling the image **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Operator: record when a run's container actually started — **DONE** | 60m | — |
| [t002](done/t002.md) | Persist the container start and project run start and duration from it — **DONE** | 60m | t001 |
| [t003](done/t003.md) | Meter cron run time from the container start — **DONE** | 60m | t002 |
| [t004](done/t004.md) | Record the basis in ADR030, ADR038 and the ledger — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t006, t007 |

## Definition of done

- A 1-minute run that waited about 3 minutes for a node bills and displays about 1 minute on every surface.
- A run whose container never started bills 0.
- Historical runs read as before.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w35` 2026-12-10 (the aspect: cron jobs, as Render's [cronjobs](https://render.com/docs/cronjobs) and [deploying-an-image](https://render.com/docs/deploying-an-image) pages, the pinned OpenAPI, render-mcp-server, the render-oss CLI and Terraform provider, and Render's public dashboard bundle `index-C1TLYQNg.js` show; three read-only research agents, every `file:line` and quote re-checked by hand at `origin/main` `79f93f9ba4`; verified non-duplicate with `scripts/pm-search.py` and `git grep` over `.pm` and `docs/ADR018`), filed by `/pmx them all to w35`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); cron jobs are a Render hosting primitive ([ADR038](../../../../docs/ADR038-cron-jobs.md); ledger row [ADR018 § Services & lifecycle: Cron job](../../../../docs/ADR018/services-lifecycle.md)).
- **Open decision:** Render does not document exactly where its cron billing clock starts. "Actively running your workload" read as the container start is the proposal's recommendation under Render parity first, not a user decision; the user may sign off or choose otherwise in the ADR018 cron row.
- **Expected outcome:** customers are billed and shown only the time their command actually runs.
- **Why now:** the larger plans' pool scales from zero, so their runs routinely pay for node provisioning and a cold image pull; item 1 relies on a pull-failed run billing nothing.
- **Render parity task:** included, because this milestone changes customer-facing REST, GraphQL, MCP or dashboard behavior.

## Evidence

- Render: "You are only billed for compute when these services are actively running your workload" (render.com/pricing FAQ, cron jobs); "Billing is prorated by the second, based on active running time during a given month" ([cronjobs](https://render.com/docs/cronjobs), read 2026-12-10).
- bex: see t001–t003 Context.

## Render parity audit (t005, 2026-12-13)

| Surface | Checked against Render (pinned OpenAPI `cronJobRun`, `render.com/docs/cronjobs`, `render.com/pricing` FAQ, `docs/render-artifacts/cron-dashboard.md`) | Result |
| --- | --- | --- |
| REST `GET /v1/cron-jobs/{id}/runs`, `GET /v1/cron-jobs/{id}/runs/{runId}` | Pinned OpenAPI `cronJobRun` requires only `[id, status]`; `startedAt` and `finishedAt` are optional (`date-time`). A run waiting for a node/pull returns `status: "pending"` with `startedAt` omitted; once its app container starts, `startedAt` is the container's `running.startedAt`/`terminated.startedAt`; a run whose container never started (`ImagePullFailed`, canceled while waiting, `DeadlineExceeded` while unschedulable) omits `startedAt`; historical pre-`w35/m934` runs fall back to Job `startTime` | Parity (`TestCronRunContainerStartAcrossSurfaces` OpenAPI-validated, `TestPGCronRunContainerStartedAtRoundTripAndFallback`) |
| GraphQL `cronJobRuns`, `cronJobRun`, `service.runs` | Same `startedAt` / `finishedAt` / `status` semantics as REST (null `startedAt` while waiting or never started; container start once running/finished; historical fallback) | Parity (`TestCronRunContainerStartAcrossSurfaces`) |
| MCP `list_cron_job_runs`, `get_cron_job_run` | Same `renderCronJobRun` wire object as REST (`startedAt` omitted while waiting or never started; container start once running/finished; historical fallback) | Parity (`TestCronRunContainerStartAcrossSurfaces`) |
| Dashboard Runs list (`cron-runs-section.tsx`, `status.ts`) | Matches Render's Runs view: waiting run shows `In progress`, `—` duration, and `Cancel` button enabled; completed 1-minute run that waited 3 minutes displays `1m`; pull-failed run displays `Run failed` and `—` duration with no start-age timestamp | Parity (`cron-runs-section.test.tsx`) |
| Cron usage metering & estimates (`queryCronRunSeconds`, REST `GET /v1/usage`, GraphQL `usage`, MCP `get_usage`) | Render states "You are only billed for compute when these services are actively running your workload" (`render.com/pricing` FAQ) and "Billing is prorated by the second, based on active running time during a given month" (`render.com/docs/cronjobs`). A run that waited 3m and ran 1m bills 60s across REST, GraphQL and MCP; a pull-failed, waiting, or canceled-before-container-start run bills 0; runs crossing an hour clip from container start; historical pre-`w35/m934` runs fall back to Job start. Exact clock start is not documented by Render, so container start is recorded as bex's recommendation (not a user decision) in `docs/ADR030-pricing.md`, `docs/ADR038-cron-jobs.md`, and `docs/ADR018/services-lifecycle.md` | Parity (`TestCronInstanceSecondsMetersFromContainerStart`, `TestCronContainerStartEstimateMatchesAcrossRESTGraphQLAndMCP`, `TestPGCronRunContainerStartedAtRoundTripAndFallback`) |
