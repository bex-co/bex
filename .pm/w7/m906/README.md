# w7 · m906 — Logical replication slot metrics: active, lag and retained WAL, as on Render

**Worker:** worker7 **Goal:** REST `GET /v1/metrics/postgres-replication-slot-active`, `-lag` and `-retained-wal` answer as Render's public API documents them, with GraphQL and MCP serving the same series, so a client that falls behind shows before bex's WAL cap invalidates its slot. **Status:** todo

## Tasks (in order)

| id   | title | est | depends_on |
| ---- | ----- | --- | ---------- |
| t001 | Contract and sources for the three slot metrics | 45m | w7/m905/t001 |
| t002 | Operator: a custom exporter query for slot lag on every tenant Postgres | 75m | t001 |
| t003 | Scrape, sources, and REST, GraphQL and MCP for the slot metrics | 75m | t002 |
| t004 | Live check: a stopped client, a growing lag, an invalidated slot | 60m | t003 |
| t005 | Render parity | 30m | t004 |
| t006 | Simplify | 20m | t005 |
| t007 | Test coverage | 45m | t005 |
| t008 | Closeout | 15m | t007 |

## Definition of done

1. REST answers the three operations with Render's parameters, one series per logical replication slot labeled `slotName`, unit `unitless` for active (`1` while a client is connected, `0` otherwise) and `bytes` for lag and retained WAL. Temporary slots and slots bex itself manages (physical HA slots, synced standby slots) never appear. A Postgres with no logical slots answers an empty list. More than one `resource` answers 400 naming Render's one-ID rule.
2. Lag is the WAL the slot's client has not confirmed (from `confirmed_flush_lsn`); retained WAL is the WAL the slot keeps on disk (from `restart_lsn`). An invalidated slot keeps reporting lag and has no retained-WAL values, as Render documents.
3. GraphQL (`DATABASE_REPLICATION_SLOT_LAG`, `DATABASE_REPLICATION_SLOT_RETAINED_WAL`, Render's dashboard names) and MCP `get_datastore_metrics` return the same series as REST; slot activity is REST and MCP only, as Render's dashboard has no value for it.
4. On a dev-7 Pro Postgres with logical replication enabled, and on production in `bex-canary`: stopping the client drops active to 0 while lag and retained WAL grow; resuming brings them down; exceeding `max_slot_wal_keep_size` invalidates the slot and its retained-WAL series ends while lag stays.
5. `docs/ADR018/metrics.md`, `docs/ADR018/managed-postgres.md` (Logical replication (lifecycle)), `docs/render-artifacts/metrics-page.md` and `docs/ADR010-observability.md` describe the metrics; the three operations are gone from `renderOperationOmissions`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w7` (2026-12-09, item 2), filed by `/pmx them all to w7` after a validity check against `origin/main@b1ad143f65`.
  - Render's public OpenAPI (`https://api-docs.render.com/openapi/render-public-api-1.json`, last-modified 2026-12-10T02:09:39Z) has 275 operations; bex's pin (`lego/backend/internal/api/openapi/render-public-api-1.json`) has 267. `bash scripts/render-schema-drift.sh` exits 1 naming the 8 added operations, 7 of them `GET /metrics/postgres-*`, which the pinned Render CLI v2.43.0's generated client also sends.
  - Render's descriptions: active is "whether a client is connected to each logical replication slot"; lag is "the bytes of write-ahead log (WAL) that each logical replication slot's client has not yet confirmed"; retained WAL is "the bytes of WAL each logical replication slot keeps on disk". "A slot that Postgres has invalidated … keeps reporting lag but holds no disk … Such a slot has no values in `/metrics/postgres-replication-slot-retained-wal`." "Temporary slots … are not included. Query one Postgres ID at a time."
  - CloudNativePG v1.30.1's default `pg_replication_slots` query (non-temporary slots, physical ones included) emits `active` and `pg_wal_lsn_diff` from `restart_lsn`, which the `cnpg-tenant-db` keep list already keeps (`cnpg_pg_replication_.*`, `deploy/gitops/base/prometheus.yaml:1007`). It has no `confirmed_flush_lsn`, so lag needs a custom query; bex sets no custom exporter queries today (`lego/operator/internal/controller/database_controller.go:613` `cnpgClusterSpec`).
  - bex caps a logical-replication database's retained WAL at a fifth of its disk (`max_slot_wal_keep_size`, `w34-routine/m541` t005), so a stalled client's slot is invalidated with no signal today.
  - Render's dashboard draws Replication Slot Lag and Replication Slot Retained WAL behind its `more_postgres_metrics` flag; the charts are `w7/m908`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); [ADR018 § Managed Postgres](../../../docs/ADR018/managed-postgres.md) logical replication rows; [ADR018 § Metrics](../../../docs/ADR018/metrics.md).
- **Expected outcome:** a CDC user sees a slot falling behind and the disk it holds, on Render's endpoints, before the cap invalidates it.
- **Why now:** logical replication shipped (`w34-routine/m541`–`m543`) with a WAL cap that invalidates slots silently; Render published these metrics on 2026-12-10; t002's custom-query mechanism is also what `w7/m907` and `w7/m908` need.
- **Decision state:** the multi-ID refusal shape is the proposal's recommendation, unverified against Render (as in `w7/m905`).
- **Render parity task:** included (`t005`): new REST, GraphQL and MCP surface.
