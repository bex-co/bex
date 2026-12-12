# w7 · m907 — Postgres load by wait event, as Render's `/metrics/postgres-load` serves it

**Worker:** worker7 **Goal:** REST `GET /v1/metrics/postgres-load` and MCP answer the average number of active sessions per step by wait event, as Render's public API documents it. **Status:** done

## Tasks (in order)

| id   | title | est | depends_on |
| ---- | ----- | --- | ---------- |
| [t001](done/t001.md) | Sampling design for active sessions by wait event — **DONE** | 45m | w7/m906/t002 |
| [t002](done/t002.md) | The load query in bex's exporter queries, and its scrape — **DONE** | 60m | t001 |
| [t003](done/t003.md) | Source, REST and MCP for Postgres load — **DONE** | 60m | t002 |
| [t004](done/t004.md) | Live check: CPU, a lock wait, and an idle database — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t007 |

## Implementation and live checks

The implementation reached main in `e1694a6d51`. The exact landing gate passed with the pinned PostgreSQL 17 image, real OpenFGA, OpenBao and Loki, and the normal CLI suite. Host storage recovered before the replay. The disposable Postgres data and compilation files used RAM-backed storage during verification.

The query samples at 30 seconds from a 25-second CNPG cache. bex uses `CPU` for both labels on a session running without a wait event. A missing wait group contributes zero for a successful observation. A missed scrape contributes no observation. The final partial bucket is included. Render's exact sampling interval, second CPU label, and response to multiple IDs are unverified.

The exact SQL in an isolated PostgreSQL 17 fixture saw six CPU sessions across two databases and one `Lock` / `relation` waiter. An idle database and one with only platform and tagged Insights sessions emitted just the observation marker. The SQL took 0.116 ms on that fixture under load. The dedicated scrape fetches the full exporter endpoint and retains only the load gauge.

## Production verification

Pin `f1bb378f3af3` served the load read for disposable `bex-canary` fixture `dpg-dcdf9kmdlups73fvpcrg`. Two running SQL clients returned `CPU` / `CPU` at 2. A relation lock that permitted monitoring reads returned `Lock` / `relation` at 1. The idle observations had a scrape marker, and the endpoint returned an empty series before and after the workload. REST and MCP agreed on eleven points covering CPU and the lock wait. The fixture was deleted at 2026-12-10T19:09:30Z.

In the tenant load job, production went from 0 load series before the pin to 8 series across 7 healthy targets at 2026-12-10T18:58:35+00:00. Scrapes averaged 1.61 seconds and fetched 507.9 samples, retaining 1.14 after relabeling. Prometheus's total head count across all jobs went from 135,942 to 158,303. The fixture's exporter had a `25s` query cache. Six idle reads spanned 34 seconds, with hits rising from 2 to 5 before the counter reset on a refresh. The last-update timestamp advanced by 29 seconds. Raw responses were 47,008–47,011 bytes.

An `ACCESS EXCLUSIVE` table lock on the disposable fixture exposed a separate issue. `pg_indexes_size` waited on that lock inside the CloudNativePG exporter, and Prometheus briefly marked the whole scrape down. [w7/100](../100.md) bounded the index query's lock wait and verified load stayed available under the same lock on production pin `6cd8f5d7e37c`. The managed dev-7 walk was parked while both workers reported `Unknown`.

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

## 2026-12-11 — resumed after w7/m1026

All three local Machines are Ready. The dev-7 verification inventory passed. Resume t004 on disposable fixtures.

On 2026-12-12 UTC dev-7 used the isolated setup from w7/m906. The current reconciler generated the monitoring ConfigMap on a new disposable Pro w7-slot-probe. Its projected monitoring field ran on a separate CloudNativePG copy w7-slot-live to avoid the shared controller reverting it. The PostgreSQL 17 exporter returned only the empty observation marker at 07:50:47. Two tenant pgbench clients ran for 121 seconds (8428 transactions, none failed). The exporter reported CPU / CPU at 2 at 07:51:24. At 07:51:55 it counted the same two clients, one Lock / relation waiter inserting into a table held in SHARE mode, and one Timeout / PgSleep holder. At 07:53:16 only the empty marker remained. Both fixtures and their volumes were gone by 07:53:29.

The Postgres load and gauge tests passed. Mutating the primary selector failed the window and observation tests. Counting the marker as a wait group failed the observation test.

The saved Render OpenAPI and dashboard comparison in docs/render-artifacts/metrics-page.md matches REST postgres-load and MCP database_load on unitless values grouped by waitEventType and waitEvent. The shared source excludes the marker, counts only observed samples, and restricts primary reads to non-recovery samples. No dashboard or GraphQL load value was present. The sampling cadence, CPU label and multi-ID response caveats above remain. No additional drift found.
