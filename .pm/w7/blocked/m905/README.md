# w7 · m905 — Database size and transaction ID exhaustion metrics, as Render's API serves them

**Worker:** worker7 **Goal:** REST `GET /v1/metrics/postgres-database-size`, `/postgres-transaction-id-exhaustion` and `/postgres-transaction-id-exhaustion-limit` answer as Render's public API documents them, with GraphQL and MCP serving the same series, after one drift round re-pins Render's 2026-12-10 OpenAPI. **Status:** blocked

## Tasks (in order)

| id   | title | est | depends_on |
| ---- | ----- | --- | ---------- |
| t001 | Drift round: re-pin Render's OpenAPI and give every added or changed operation an owner | 75m | — |
| t002 | Keep database size, transaction ID age and `autovacuum_freeze_max_age` for tenant Postgres pods in Prometheus | 45m | t001 |
| t003 | Sources: per-database size, transaction ID exhaustion and its limit | 75m | t002 |
| t004 | REST, GraphQL and MCP serve the three metrics as Render's API does | 60m | t003 |
| t005 | Live check on dev-7, then on production in `bex-canary` | 45m | t004 |
| t006 | Render parity | 30m | t005 |
| t007 | Simplify | 20m | t006 |
| t008 | Test coverage | 45m | t006 |
| t009 | Closeout | 15m | t008 |

## Blocked on the landing and live checks

On 2026-12-10, the candidate re-pinned the 275-operation OpenAPI and served database size and both transaction ID metrics. The CLI, GitOps, pinned REST response schemas, full API, webhooks and metrics packages, mutation spot-checks, and all 16,178 dashboard tests passed. The required backend suite could not start its real dependencies when the Docker socket dropped during a host disk outage. The candidate is preserved locally on `loopx/w7/m905-candidate` at `945127cf6c`, with implementation `06b94d8281` and API inventory checks `86292feb9e`.

The disposable dev-7 primary and replica reached Ready before the connection dropped during the scrape. The database was deleted. The disposable workspace and identity cleanup still need dev-7 authentication to recover. The local Kubernetes host endpoint was refreshed after Docker restarted. The dev-7 database pods still time out reaching the in-cluster Kubernetes API, including after one scoped pod recreation. A real series comparison, size growth and the live exhaustion trend remain to be observed.

Production baseline at **2026-12-10T06:43:17Z** was 133,394 Prometheus head series and zero series for the three new gauge names in the tenant scrape job. After the implementation lands, verify the new series count after GitOps sync and repeat the canary reads once the image carries the code. Promtool already verifies the integer percentage rising and falling across the threshold. The live integer change still needs a controlled fixture.

The next worker needs host disk space for the backend suite and healthy dev-7 authentication and networking for the live checks. The schema and webhook evidence is in the candidate. Recheck any concurrent upstream re-pin before replaying it.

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
