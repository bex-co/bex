# w7 · m906 — Logical replication slot metrics: active, lag and retained WAL, as on Render

**Worker:** worker7 **Goal:** REST `GET /v1/metrics/postgres-replication-slot-active`, `-lag` and `-retained-wal` answer as Render's public API documents them, with GraphQL and MCP serving the same series, so a client that falls behind shows before bex's WAL cap invalidates its slot. **Status:** done

## Tasks (in order)

| id   | title | est | depends_on |
| ---- | ----- | --- | ---------- |
| [t001](done/t001.md) | Contract and sources for the three slot metrics — **DONE** | 45m | w7/m905/t001 |
| [t002](done/t002.md) | Operator: a custom exporter query for slot lag on every tenant Postgres — **DONE** | 75m | t001 |
| [t003](done/t003.md) | Scrape, sources, and REST, GraphQL and MCP for the slot metrics — **DONE** | 75m | t002 |
| [t004](done/t004.md) | Live check: a stopped client, a growing lag, an invalidated slot — **DONE** | 60m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t007 |

## Definition of done

1. REST answers the three operations with Render's parameters, one series per logical replication slot labeled `slotName`, unit `unitless` for active (`1` while a client is connected, `0` otherwise) and `bytes` for lag and retained WAL. Temporary and physical slots are excluded. The query omits all standby copies while the server is in recovery. A promoted primary can report the tenant's slot once that slot can serve a client. A Postgres with no logical slots answers an empty list. More than one `resource` answers 400 naming Render's one-ID rule.
2. Lag is the WAL the slot's client has not confirmed (from `confirmed_flush_lsn`); retained WAL is the WAL the slot keeps on disk (from `restart_lsn`). An invalidated slot keeps reporting lag and has no retained-WAL values, as Render documents.
3. GraphQL (`DATABASE_REPLICATION_SLOT_LAG`, `DATABASE_REPLICATION_SLOT_RETAINED_WAL`, Render's dashboard names) and MCP `get_datastore_metrics` return the same series as REST; slot activity is REST and MCP only, as Render's dashboard has no value for it.
4. On a dev-7 Pro Postgres with logical replication enabled, and on production in `bex-canary`: stopping the client drops active to 0 while lag and retained WAL grow; resuming brings them down; exceeding `max_slot_wal_keep_size` invalidates the slot and its retained-WAL series ends while lag stays.
5. `docs/ADR018/metrics.md`, `docs/ADR018/managed-postgres.md` (Logical replication (lifecycle)), `docs/render-artifacts/metrics-page.md` and `docs/ADR010-observability.md` describe the metrics; the three operations are gone from `renderOperationOmissions`.

## Implementation and live verification

The code landed in `cd8d159c5a`. One CloudNativePG query reports all three gauges from the same WAL position. Its primary-only filter also protects direct SQL reads during a failover. On PostgreSQL 17 a synced slot kept the same catalog flag after promotion and after a client consumed it. The query answered empty on the standby and reported the tenant slot on the writable server.

An isolated PostgreSQL 17 fixture read 1 for activity. After disconnect, lag and retained WAL grew to 5,626,384 bytes. After reconnect, lag fell to 2,608 bytes and retained WAL to 2,784. PostgreSQL then invalidated the slot at its test WAL cap. Lag still read 89,843,144 bytes and retained WAL became unavailable. PostgreSQL 16 showed the same sequence. Mutations prove the SQL check detects physical and temporary slots and the metrics tests detect loss of the retained-WAL gap, the slot label and the single-ID rule. The operator test also catches a change that adopts an unowned ConfigMap.

Production pin `f1bb378f3af3` served the three slot gauges for disposable `bex-canary` database `dpg-dcdf2qptffis73eah3ag`. Its publisher retained WAL under the configured 2 GiB cap. The client used a logical `pgoutput` slot on the writable primary.

| Phase | UTC | Active | Lag bytes | Retained WAL bytes |
| --- | --- | ---: | ---: | ---: |
| Connected | 2026-12-10T18:40:21Z | 1 | 0 | 56 |
| Client stopped | 2026-12-10T18:41:31Z | 0 | 9,458,768 | 9,458,824 |
| Client resumed | 2026-12-10T18:42:37Z | 1 | 0 | 92,032 |
| Slot invalidated | 2026-12-10T18:50:08Z | 0 | 2,170,671,008 | Series ended |

The managed database refused a temporary cap change through `ALTER SYSTEM`. The invalidation check used the configured cap and advanced the disposable instance's WAL by 2,170,670,864 bytes. SQL reported `wal_status=lost`. Windows covering earlier samples still returned their retained-WAL history. A window after invalidation returned no retained-WAL series. The lag and retained-WAL queries agreed across REST, GraphQL and MCP on ten points for each series before invalidation. The fixture was deleted at 2026-12-10T18:51:18Z.

At 2026-12-10T18:11:32+00:00, the production scrape had zero series for all three slot gauges and 135,942 head series across all jobs. At 2026-12-10T18:41:13+00:00, each slot gauge had one series, and the aggregate head count was 150,114. The dev-7 check was parked while both workers reported `Unknown`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w7` (2026-12-09, item 2), filed by `/pmx them all to w7` after a validity check against `origin/main@b1ad143f65`.
  - At filing, Render's public OpenAPI (`https://api-docs.render.com/openapi/render-public-api-1.json`, last-modified 2026-12-10T02:09:39Z) has 275 operations; bex's pin (`lego/backend/internal/api/openapi/render-public-api-1.json`) has 267. `bash scripts/render-schema-drift.sh` exits 1 naming the 8 added operations, 7 of them `GET /metrics/postgres-*`, which the pinned Render CLI v2.43.0's generated client also sends.
  - Render's descriptions: active is "whether a client is connected to each logical replication slot"; lag is "the bytes of write-ahead log (WAL) that each logical replication slot's client has not yet confirmed"; retained WAL is "the bytes of WAL each logical replication slot keeps on disk". "A slot that Postgres has invalidated … keeps reporting lag but holds no disk … Such a slot has no values in `/metrics/postgres-replication-slot-retained-wal`." "Temporary slots … are not included. Query one Postgres ID at a time."
  - CloudNativePG v1.30.1's default `pg_replication_slots` query (non-temporary slots, physical ones included) emits `active` and `pg_wal_lsn_diff` from `restart_lsn`, which the `cnpg-tenant-db` keep list already keeps (`cnpg_pg_replication_.*`, `deploy/gitops/base/prometheus.yaml:1007`). It has no `confirmed_flush_lsn`, so lag needs a custom query; bex had no custom exporter queries at filing (`lego/operator/internal/controller/database_controller.go:613` `cnpgClusterSpec`).
  - bex caps a logical-replication database's retained WAL at a fifth of its disk (`max_slot_wal_keep_size`, `w34-routine/m541` t005), so a stalled client's slot is invalidated with no signal today.
  - Render's dashboard draws Replication Slot Lag and Replication Slot Retained WAL behind its `more_postgres_metrics` flag; the charts are `w7/m908`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); [ADR018 § Managed Postgres](../../../../docs/ADR018/managed-postgres.md) logical replication rows; [ADR018 § Metrics](../../../../docs/ADR018/metrics.md).
- **Expected outcome:** a CDC user sees a slot falling behind and the disk it holds, on Render's endpoints, before the cap invalidates it.
- **Why now:** logical replication shipped (`w34-routine/m541`–`m543`) with a WAL cap that invalidates slots silently; Render published these metrics on 2026-12-10; t002's custom-query mechanism is also what `w7/m907` and `w7/m908` need.
- **Decision state:** the multi-ID refusal shape is the proposal's recommendation, unverified against Render (as in `w7/m905`).
- **Render parity task:** included (`t005`): new REST, GraphQL and MCP surface.

## 2026-12-11 — resumed after w7/m1026

All three local Machines are Ready. The dev-7 verification inventory passed. Resume t004 with a disposable database.

The dev-7 check used the current reconciler's monitoring ConfigMap and Cluster projection. The shared local controller reverted the new query reference on the disposable Pro database w7-slot-probe, so we applied the captured monitoring field to w7-slot-live, an isolated CloudNativePG copy of its Pro spec. This tests hot reload and the real exporter independently of the older shared controller. Neither primary nor the three dev-7-auth databases changed pod start time.

On 2026-12-12 UTC the writable PostgreSQL 17 primary exported the following for pgoutput slot w7slot. The client read publication w7pub. Its 2 GiB cap reflects the Pro plan's 10 GiB minimum disk.

| UTC | Client | Active | Lag bytes | Retained WAL bytes |
| --- | --- | ---: | ---: | ---: |
| 07:46:07 | Streaming | 1 | 0 | 56 |
| 07:47:18 | Stopped, 8000 inserts | 0 | 8737936 | 8737992 |
| 07:47:51 | Resumed | 1 | 6280 | 122528 |
| 07:48:17 | Stopped, 132 WAL switches and checkpoint, lost | 0 | 2204017448 | -1 (omitted by PromQL) |

Both disposable clusters, pods, monitoring ConfigMap and PVCs were gone by 07:48:33 UTC. The backend Postgres gauge tests and the operator Database monitoring envtest passed. The production observations above cover the API series and deployed operator.

Reviewed the December 10 Render operation and dashboard evidence in docs/render-artifacts/metrics-page.md against the shared gauge source, REST, GraphQL and MCP. Active is unitless and REST/MCP only. Lag and retained WAL use bytes across all three. Slot labels, empty responses, and the invalidation gap agree. The repeated-ID refusal follows the one-ID description. Render's live response for that input remains unverified. No additional drift found. Dashboard charts are tracked by w7/m908.
