# w2 · m912 — Logical replication slots' active, lag and retained WAL answer on Render's REST paths

**Worker:** worker2 **Goal:** Render's `GET /metrics/postgres-replication-slot-active`, `/metrics/postgres-replication-slot-lag` and `/metrics/postgres-replication-slot-retained-wal` answer on bex per logical slot, as Render documents them, so a tenant running change data capture sees a slot fall behind before it fills the disk. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | The operator gives every tenant CNPG Cluster bex's custom exporter queries, starting with per-slot confirmed lag | 60m | — |
| [t002](t002.md) | Keep the slot series in Prometheus, logical slots only, primary only | 30m | t001 |
| [t003](t003.md) | Three datastore metric ids labeled `slotName` | 60m | t002 |
| [t004](t004.md) | Mount Render's three REST paths, one Postgres ID at a time; GraphQL and MCP; drop their omissions | 45m | t003, w2/m910/t001 |
| [t005](t005.md) | Prove it on `dev-2` with a real logical client, an idle slot and an invalidated slot | 45m | t004 |
| [t006](t006.md) | Render parity | 30m | t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, ~5h30m**.

## Definition of done

1. On `dev-2`, with a logical slot fed to `pg_recvlogical`: `slot-active` reads 1 while the client is connected and 0 after it stops; `slot-lag` and `slot-retained-wal` grow while writes continue with the client stopped. Each answers one series per slot, labeled `slotName`.
2. After the slot is invalidated (a small `max_slot_wal_keep_size`), `slot-retained-wal` has no new values for it and `slot-lag` keeps reporting.
3. A temporary slot and CNPG's HA physical slots (`_cnpg_*`) never appear. A request naming two Postgres IDs answers 400.
4. Adding the custom queries restarted no tenant Postgres instance (instance Pod start times unchanged on dev-2).
5. The three operation IDs are out of `renderOperationOmissions`, and `go test ./...` in `lego/backend`, `make test` in `lego/operator` and `bash scripts/gitops-validate.sh` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-09, item 3), filed by `/pmx them all to w2`. Evidence: Render's live OpenAPI (`https://api-docs.render.com/openapi/render-public-api-1.json`, re-fetched 2026-12-09: sha256 `909eb0a01beb…`, 275 operations) against bex's round-10 pin (`lego/backend/internal/api/openapi/render-public-api-1.json`, sha256 `8965bb50…`, 267 operations), and `bash scripts/render-schema-drift.sh` run on `origin/main@b1ad143f65` the same evening. Render's descriptions:
  - Each operation answers per logical slot, labeled `slotName`, and leaves out temporary slots. Each says "Query one Postgres ID at a time".
  - Lag is "the bytes of write-ahead log (WAL) that each logical replication slot's client has not yet confirmed", and an invalidated slot "keeps reporting lag but holds no disk … has no values in `/metrics/postgres-replication-slot-retained-wal`".
  - Active is `1` while a client is connected.
  - render-oss/cli v2.43.0, bex's CLI pin, already sends all three.
- **Board state:** [w2/m910](../done/m910/README.md) t001 pins the operations as omissions owned here. Logical replication shipped to tenants in w34-routine/m541–m543. CNPG's default `pg_replication_slots` query gives `cnpg_pg_replication_slots_active` and `cnpg_pg_replication_slots_pg_wal_lsn_diff` (WAL behind `restart_lsn`, which is what a slot retains), and the keep-list's `cnpg_pg_replication_.*` already stores them. No default series measures `confirmed_flush_lsn`, so lag needs a custom query. `lego/operator/internal/controller/database_controller.go` sets no `spec.monitoring` today.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); ADR006; [ADR009](../../../docs/ADR009-postgresql-management.md) (managed Postgres); ADR018 [Metrics](../../../docs/ADR018/metrics.md).
- **Expected outcome:** a tenant whose CDC consumer stalls sees the slot's lag and retained WAL climb before the disk fills.
- **Why now:** logical replication is new to tenants, and a stalled slot is the classic way it fills a Postgres disk. t001's custom-query mechanism is also what [w2/m913](../m913/README.md) (Postgres load) builds on.
- **Risk:** if changing `spec.monitoring` rolls instances, t001 must apply it without a restart (CNPG reloads custom query ConfigMaps at runtime, which the task confirms) or defer it to each Cluster's next planned restart, and say which.
- **Render parity task:** included (t006). REST, GraphQL and MCP change.
