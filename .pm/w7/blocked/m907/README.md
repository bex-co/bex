# w7 · m907 — Postgres load by wait event, as Render's `/metrics/postgres-load` serves it

**Worker:** worker7 **Goal:** REST `GET /v1/metrics/postgres-load` and MCP answer the average number of active sessions per step by wait event, as Render's public API documents it. **Status:** blocked

## Tasks (in order)

| id   | title | est | depends_on |
| ---- | ----- | --- | ---------- |
| t001 | Sampling design for active sessions by wait event | 45m | w7/m906/t002 |
| t002 | The load query in bex's exporter queries, and its scrape | 60m | t001 |
| t003 | Source, REST and MCP for Postgres load | 60m | t002 |
| t004 | Live check: CPU, a lock wait, and an idle database | 45m | t003 |
| t005 | Render parity | 30m | t004 |
| t006 | Simplify | 20m | t005 |
| t007 | Test coverage | 45m | t005 |
| t008 | Closeout | 15m | t007 |

## Landing and live checks

On 2026-12-10, the local candidate `loopx/w7/m907-candidate` at `c50c889b01` implemented the REST and MCP load series. Exact SQL on PostgreSQL 17 saw six CPU sessions across two databases and one `Lock` / `relation` waiter. It produced only the observation marker when idle and while platform sessions were active. Promtool and focused backend tests covered missed scrapes, idle windows, HA and read replicas, a final partial bucket, and REST and MCP agreement. Operator controllers passed in the full run. The proxy package passed on its own after a disk write failure and byte comparison failure in the full run. GitOps validation and operator lint passed.

The backend landing suite lost Postgres, OpenFGA and OpenBao when OrbStack stopped on both attempts. Host free space fell below 200 MiB during the retry. Docker restarted and the failed run's own containers and temporary build files were removed. The full backend suite still needs a host that can keep its dependencies running. Replay the candidate against current main and run the landing gates with real dependencies before pushing it.

The candidate samples at 30 seconds from a 25-second CNPG cache and uses `CPU` for both labels when the backend is running without a wait event. Render's exact sampling interval, second CPU label, and multi-ID error are unverified. The live dev-7 check needs working worker networking and authentication. After landing, verify the managed series, scrape cost and head-series growth on the production pin that carries the feature.

## Definition of done

1. REST `GET /v1/metrics/postgres-load` answers with Render's parameters one series per wait event, labeled `waitEventType` and `waitEvent` with Postgres's names (a session running and not waiting counted as `CPU`), unit `unitless`, the value being the average number of active sessions over each step. Sessions in all the instance's databases are added together; bex's own exporter and instance-manager sessions are not counted.
2. An idle database answers no series. For an HA database only the primary is counted; a read replica's id answers that replica's load. More than one `resource` answers 400 naming Render's one-ID rule.
3. MCP `get_datastore_metrics` returns the same series. GraphQL has no load value, because Render's dashboard bundle (read 2026-12-09) has no load metric; ADR018 records why.
4. On dev-7 and on production in `bex-canary`: pgbench shows a `CPU` series; a deliberate lock wait shows `Lock` / `relation`; an idle database shows nothing.
5. `docs/ADR018/metrics.md`, `docs/render-artifacts/metrics-page.md` and `docs/ADR010-observability.md` describe the metric and its sampling; the operation is gone from `renderOperationOmissions`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w7` (2026-12-09, item 3), filed by `/pmx them all to w7` after a validity check against `origin/main@b1ad143f65`.
  - Render's public OpenAPI (`https://api-docs.render.com/openapi/render-public-api-1.json`, last-modified 2026-12-10T02:09:39Z) has 275 operations; bex's pin (`lego/backend/internal/api/openapi/render-public-api-1.json`) has 267. `bash scripts/render-schema-drift.sh` exits 1 naming the 8 added operations, 7 of them `GET /metrics/postgres-*`, which the pinned Render CLI v2.43.0's generated client also sends.
  - Render: "the average number of active sessions on a Postgres database over each step, by what each session was waiting on. A session that is running and not waiting counts as `CPU` … one time series per wait event, labeled `waitEventType` and `waitEvent` … Sessions in all of the instance's databases are added together. An idle database returns no series. For a high availability database, only the primary is counted; pass a read replica's ID to get that replica's load. Query one Postgres ID at a time."
  - bex has wait events only in the point-in-time Insights processes list (`lego/backend/internal/postgres/insights.go:420`), no history.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); [ADR018 § Metrics](../../../../docs/ADR018/metrics.md).
- **Expected outcome:** a tenant tells a queuing database from one waiting on locks or disk, over time, on Render's endpoint.
- **Why now:** the last of Render's seven new Postgres operations; it reuses `w7/m906`'s exporter-query mechanism.
- **Decision state:** Render does not publish its sampling rate or the exact `waitEvent` label of a non-waiting session; t001 records bex's choice as the proposal's recommendation (`CPU` for both labels unless evidence shows otherwise). The multi-ID refusal is as in `w7/m905`.
- **Render parity task:** included (`t005`): new REST and MCP surface.
