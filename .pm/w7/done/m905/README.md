# w7 · m905 — Database size and transaction ID exhaustion metrics, as Render's API serves them

**Worker:** worker7 **Goal:** REST `GET /v1/metrics/postgres-database-size`, `/postgres-transaction-id-exhaustion` and `/postgres-transaction-id-exhaustion-limit` answer as Render's public API documents them, with GraphQL and MCP serving the same series, after one drift round re-pins Render's 2026-12-10 OpenAPI. **Status:** done

## Tasks (in order)

| id   | title | est | depends_on |
| ---- | ----- | --- | ---------- |
| [t001](done/t001.md) | Drift round: re-pin Render's OpenAPI and give every added or changed operation an owner — **DONE** | 75m | — |
| [t002](done/t002.md) | Keep database size, transaction ID age and `autovacuum_freeze_max_age` for tenant Postgres pods in Prometheus — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Sources: per-database size, transaction ID exhaustion and its limit — **DONE** | 75m | t002 |
| [t004](done/t004.md) | REST, GraphQL and MCP serve the three metrics as Render's API does — **DONE** | 60m | t003 |
| [t005](done/t005.md) | Live check on dev-7, then on production in `bex-canary` — **DONE** | 45m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t008 |

## Landing and live verification

The code and re-pin landed in `6262a8f0c7`. The 275-operation contract and the 69-value webhook vocabulary match Render’s public pin. The new metrics use the same underlying reads on REST, GraphQL, and MCP. The test suite uses real Postgres, OpenFGA, OpenBao, and Loki dependencies.

An isolated PostgreSQL 17 fixture started with an oldest age of 10 and exhaustion of 0%. After consuming 22,000,000 transaction IDs, the age was 22,000,010 and exhaustion was 1%. After `VACUUM FREEZE` on the connectable databases, both read 0. The default threshold was 200,000,000, or 10%. The Prometheus test exercises the same transition through the production expression. A second isolated fixture grew from 7,689,907 to 14,546,611 bytes after inserting 100,000 rows. Its included databases were app and reporting.

Production image pin `f1bb378f3af3` rolled out on December 10. In `bex-canary`, disposable fixture `dpg-dcdetsfte4pc73e1nki0` reported 7,984,819 bytes for its only user database at 2026-12-10T18:29:47Z. After an insert of 60,000 rows it reported 19,855,027 bytes at 2026-12-10T18:34:10Z. PostgreSQL's oldest unfrozen transaction age advanced from 30 to 22,000,034 after 22 million transaction IDs. The API read 0%, then 1%, then 0% after `VACUUM FREEZE` at 2026-12-10T18:34:58Z. The limit was 10% in each read. The fixture was deleted and its Kubernetes resource disappeared at 2026-12-10T18:36:20Z.

REST, GraphQL and MCP agreed on eleven 30-second points for each of the three operations. Size reported only the user database with its `databaseName` and `resource` labels in bytes. Exhaustion and its limit were unlabeled `unitless` series. The Render OpenAPI operations still match the pinned operations. The post-pin gauge counts and total head count are recorded in [w7/m427](../m427/README.md#postgres-gauge-measurements-2026-12-10).

The dev-7 primary and read replica reached Ready during the first retry. Docker storage interrupted the scrape, and the database was deleted. The first attempt left a disposable workspace and identity pending cleanup while both workers had stale kubelet endpoints.

## Definition of done

1. `lego/backend/internal/api/openapi/render-public-api-1.json` is Render's 2026-12-10 spec (275 operations), `renderOpenAPISHA256` matches it, and every added or changed operation is served, refused by name, or listed in `renderOperationOmissions` with an owner. `bash scripts/render-schema-drift.sh` no longer reports REST operation, operation-schema or webhook-enum drift for this round.
2. On production, for a `bex-canary` Postgres, REST answers the three operations with Render's parameters (`startTime`, `endTime`, `resolutionSeconds` ≥ 30, `resource`), labels (`resource` and `databaseName` for size; none for exhaustion and its limit) and units (`bytes`, `unitless`). Size leaves out `postgres`, `template0` and `template1`. Exhaustion is a whole-number percent of 2 billion transaction IDs for the database with the oldest unfrozen ID. The limit reads 10 with the default `autovacuum_freeze_max_age` of 200,000,000.
3. GraphQL (`DATABASE_SIZE`, `DATABASE_TRANSACTION_EXHAUSTION`, `DATABASE_TRANSACTION_EXHAUSTION_LIMIT`, the names in Render's dashboard bundle) and MCP `get_datastore_metrics` return the same series for the same query. A Key Value or service id is refused by name.
4. The live check saw size grow with inserted data, exhaustion rise after transaction IDs were consumed and fall after `VACUUM FREEZE`. The head-series growth is recorded.
5. `docs/ADR018/metrics.md`, `docs/render-artifacts/metrics-page.md` and `docs/ADR010-observability.md` describe the metrics and their sources; the three operations are gone from `renderOperationOmissions`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w7` (2026-12-09, item 1), filed by `/pmx them all to w7` after a validity check against `origin/main@b1ad143f65`.
  - Render's public OpenAPI (`https://api-docs.render.com/openapi/render-public-api-1.json`, last-modified 2026-12-10T02:09:39Z) has 275 operations; bex's pin (`lego/backend/internal/api/openapi/render-public-api-1.json`) has 267. `bash scripts/render-schema-drift.sh` exits 1 naming the 8 added operations, 7 of them `GET /metrics/postgres-*`, which the pinned Render CLI v2.43.0's generated client also sends.
  - The added operations: `get-postgres-database-size`, `get-postgres-load`, `get-postgres-replication-slot-active`, `-lag`, `-retained-wal`, `get-postgres-transaction-id-exhaustion`, `-limit`, and `link-services-to-build-source` (`POST /build-sources/{buildSourceId}/services`). Changed inside their schemas: `GET /events/{eventId}` (`workflow_version_ended` details), `GET /metrics/replication-lag` (one series per read replica, labeled `host` with the replica's ID), the two audit-log lists, `GET /sandboxes/{sandboxId}/execs/{execId}`, `POST /sandboxes` and `POST /sandboxes/{sandboxId}/runs/{operation}/token` (`session`).
  - bex today: no route for any of them (`lego/backend/internal/metrics/rest.go:55-101`). CloudNativePG v1.30.1's default exporter queries already produce `cnpg_pg_database_size_bytes`, `cnpg_pg_database_xid_age` (query `pg_database`, `WHERE datallowconn`) and `cnpg_pg_settings_setting` (query `pg_settings`), but the `cnpg-tenant-db` keep list (`deploy/gitops/base/prometheus.yaml:1007`) drops them.
  - Render's dashboard draws Database Size (`DATABASE_SIZE` with `DATABASE_INDEXES_SIZE`) and Transaction Exhaustion (with `DATABASE_TRANSACTION_EXHAUSTION_LIMIT` as its "Forced vacuum" line) behind its `more_postgres_metrics` flag; the charts are `w7/m908`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); [ADR018 § Metrics](../../../../docs/ADR018/metrics.md) Extended metrics row; the lineage of `w7/m430` (Render's database graphs) and `w7/m427` (metrics retention by plan).
- **Expected outcome:** a tenant, an agent or Render's own CLI can read how much of a database's disk is data and how close it is to transaction ID wraparound, on the same endpoints as on Render.
- **Why now:** Render published these on 2026-12-10, the weekly `render-schema-drift` job now fails on them, and the pinned CLI already sends them. t001's re-pin also unblocks `w7/m906`, `w7/m907` and `w7/099`.
- **Decision state:** Render documents "Query one Postgres ID at a time" for exhaustion and its limit but not what it answers to several. bex refuses more than one with a 400 naming the rule: the proposal's recommendation, unverified against Render.
- **Render parity task:** included (`t006`): new REST, GraphQL and MCP surface.

## 2026-12-12 — resumed after w7/m1026

The workers and dev-7 authentication endpoints are ready. The interrupted fixture was identified by its previous run log and test email prefix. Its workspace and identity were deleted.

On 2026-12-12 UTC a fresh disposable dev-7 Postgres and its managed read replica were requested at 08:03:59. At 08:05:19 both exporters served size, XID age and only the permitted setting through an isolated Prometheus using the repository's tenant metric filters. At 08:05:54 REST, GraphQL and MCP agreed on each resource, including labels, bytes, zero initial exhaustion and the 10 percent limit. REST accepted two resources for size, rejected two for either exhaustion metric and refused a 29-second resolution. After 100000 inserts the app database grew from 7984819 to 15333043 bytes. The new reporting database had its own series.

After 22 million transactions REST reported 1 percent at 08:08:15. A scrape timeout after VACUUM FREEZE interrupted the final API comparison. SQL and all four exporter ages were zero, and the restored Prometheus expression returned 0 at 08:10:37. Production's full REST transition is recorded above. Authentication timed out during teardown. The disposable identity was deleted via Kratos, the scoped database and workspace directly. No fixture pods, claims or clusters remained at 08:11:00. Earlier attempts selected a transient init pod and used an incomplete bearer. Both were cleaned up.

The current contract agrees with the saved dashboard names, REST and MCP units and labels. The dev-7 comparison used the actual gauge sources for both resources. The December 12 drift run matched all 275 operations and 69 webhook values. It exited 1 for the later Postgres minorVersion response field on five non-metrics operations, tracked in w7/103. Platform metrics tests passed for local and production scrape rules.
