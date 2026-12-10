# w2 · m911 — Postgres database size, transaction ID exhaustion and its limit answer on Render's REST paths

**Worker:** worker2 **Goal:** Render's `GET /metrics/postgres-database-size`, `/metrics/postgres-transaction-id-exhaustion` and `/metrics/postgres-transaction-id-exhaustion-limit` answer on bex as Render documents them, with GraphQL and MCP reading the same metric ids. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Keep CNPG's database size, transaction ID age and `autovacuum_freeze_max_age` series in Prometheus | 30m | — |
| [t002](t002.md) | Three datastore metric ids and their PromQL | 60m | t001 |
| [t003](t003.md) | Mount Render's three REST paths, refuse a second Postgres ID where Render does, drop their omissions | 40m | t002, w2/m910/t001 |
| [t004](t004.md) | GraphQL `datastoreMetrics` and MCP `get_datastore_metrics` answer the three metrics | 30m | t003 |
| [t005](t005.md) | Render parity | 30m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t007 |

Total: **8 tasks, ~4h10m**.

## Definition of done

1. On `dev-2`, a Postgres with two user databases answers `GET /v1/metrics/postgres-database-size?resource=<dpg-id>` with one `bytes` series per user database, labeled `resource` and `databaseName`, and none for `postgres`, `template0` or `template1`.
2. `GET /v1/metrics/postgres-transaction-id-exhaustion` answers one unlabeled `unitless` series of whole numbers between 0 and 107, and `…-exhaustion-limit` answers 10 for Postgres's default `autovacuum_freeze_max_age` of 200 million; both refuse a request naming two Postgres IDs with 400.
3. A read replica's ID answers that replica's values; an HA database's ID answers its primary's.
4. GraphQL `datastoreMetrics` and MCP `get_datastore_metrics` return the same series for the same metric ids.
5. The three operation IDs are out of `renderOperationOmissions`, and `go test ./...` in `lego/backend` and `bash scripts/gitops-validate.sh` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-09, item 2), filed by `/pmx them all to w2`. Evidence: Render's live OpenAPI (`https://api-docs.render.com/openapi/render-public-api-1.json`, re-fetched 2026-12-09: sha256 `909eb0a01beb…`, 275 operations) against bex's round-10 pin (`lego/backend/internal/api/openapi/render-public-api-1.json`, sha256 `8965bb50…`, 267 operations), and `bash scripts/render-schema-drift.sh` run on `origin/main@b1ad143f65` the same evening. Render's descriptions:
  - database size: "one time series per database, labeled `resource` (the Postgres ID) and `databaseName`. The `postgres`, `template0` and `template1` databases are not included".
  - exhaustion: "the age of the oldest unfrozen transaction ID … as a whole-number percentage of 2 billion … Postgres stops accepting writes at about 107 … one time series with no labels … Query one Postgres ID at a time".
  - limit: "`autovacuum_freeze_max_age`, on the same scale".
  - render-oss/cli v2.43.0, bex's CLI pin, already sends all three.
- **Board state:** [w2/m910](../done/m910/README.md) t001 pins the operations and lists them as omissions owned here. CNPG 1.30.1's default exporter already produces `cnpg_pg_database_size_bytes`, `cnpg_pg_database_xid_age` and `cnpg_pg_settings_setting`. The keep-list of Prometheus job `cnpg-tenant-db` drops them (`deploy/gitops/base/prometheus.yaml`, ~lines 974–1014).
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); ADR006, one Core and three adapters; ADR018 [Metrics](../../../docs/ADR018/metrics.md) "Extended metrics".
- **Expected outcome:** a Render client or script that watches database growth or wraparound risk works against bex unchanged.
- **Why now:** this is the cheapest of the four Postgres metric milestones, because the series exist and only the keep-list drops them. Transaction ID wraparound stops writes, so tenants need the warning before they need the chart.
- **Decision state:** Render says "whole-number percentage" but not how it rounds. This proposal recommends rounding to the nearest integer, pinned in a test. It is the parity-sufficient reading, not a user decision; the parity task re-checks Render's answer if a Render workspace is available.
- **Render parity task:** included (t005). REST, GraphQL and MCP change. No evidence of a Render dashboard chart for these was found at filing, so the parity task checks Render's docs and dashboard bundle before any chart is filed.
