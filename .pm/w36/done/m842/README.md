# w36 · m842 — Managed Postgres CRUD idempotency, default-disk & stale pooler/replica projection, dry-run fidelity, and billing-enforcement parity

**Worker:** worker36 **Goal:** Make Managed Postgres read-modify-write updates, dry-run previews, pooler/replica views, billing gates, and concurrent CR writes truthful and idempotent across REST, GraphQL, MCP, and Blueprints. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                                                                                                 | est   | depends_on             |
| ---- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ----- | ---------------------- |
| t001 | Fix default-disk (`spec.storageGB == 0`) echo idempotency and no-op `updatePostgres` short-circuit so unchanged patches never mutate CRs, flip `config_restart`, emit bogus events, or cause Blueprint diffs — **DONE** | 50m   | —                      |
| t002 | Gate `readReplicaViews` and `PostgresConnectionInfo` on `d.Spec.Pooler` and `d.Spec.ReadReplicas` so disabled poolers and removed read replicas never leak stale hosts or connection strings — **DONE**                 | 30m   | —                      |
| t003 | Enforce `RequireBillingMutation` on `CreateExport`, `Failover`, and `patch.Pooler` (`connectionPool: "pgbouncer"`) in `checkUpdateFields` — **DONE**                                                                  | 35m   | —                      |
| t004 | Fix Postgres `dryRun: true` previews: stamp preview `CreationTimestamp` and guard zero timestamps in `FreeExpiresAt`, preview requested `version` in `UpdatePostgresDryRun`, and isolate `DryRunAll` patches — **DONE** | 55m   | t001                   |
| t005 | Wrap optimistic-lock Postgres CR mutations (`CreateExport`, `createUser`, `deleteUser`, `retireOwner`, `writeLogicalReplication`, placement writes) in bounded conflict retry / typed `409 Conflict` — **DONE**        | 1h05m | —                      |
| t006 | Render parity — **DONE**                                                                                                                                                                                              | 25m   | t002, t003, t004, t005 |
| t007 | Simplify — **DONE**                                                                                                                                                                                                   | 20m   | t006                   |
| t008 | Test coverage — **DONE**                                                                                                                                                                                              | 35m   | t006, t007             |
| t009 | Closeout — **DONE**                                                                                                                                                                                                   | 15m   | t008                   |

## Definition of done

- Echoing a default-sized database's read-back `diskSizeGB` or sending an empty `{}` / no-op `PATCH`/`update_postgres` performs zero CR patch, preserves `status: "available"` and `updatedAt`, emits no `postgres_disk_size_changed` event, and plans as a Blueprint no-op.
- Setting `connectionPool: "none"` or removing read replicas immediately clears pooled/removed-replica hosts and connection strings from views and `connection-info` across REST, GraphQL, and MCP.
- Billing-enforced workspaces (`409 BILLING_ENFORCED`) are refused on `CreateExport`, `Failover`, and enabling `connectionPool: "pgbouncer"`.
- Free Postgres `dryRun: true` creates return `createdAt == now` and `expiresAt == now + 30d` (never `2026-11-26T00:00:00Z`), `FreeExpiresAt` returns `(time.Time{}, false)` on a zero `CreationTimestamp`, `UpdatePostgresDryRun` previews requested `version` upgrades, and dry-run patches never leak `status: "config_restart"` or a bumped `updatedAt`.
- Concurrent Kubernetes `409 Conflict` responses on Postgres CR mutations retry cleanly and map exhausted conflicts to typed `409`, never `500 internal error`.
- `cd lego/backend && go test ./internal/postgres/... ./internal/core/... ./internal/apps/...` and `cd lego/operator && make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (Managed Postgres Render parity) 2026-12-07; absorbs [`w34-routine/200`](../../../w34-routine/done/200.md), [`325`](../../../w34-routine/done/325.md), [`352`](../../../w34-routine/done/352.md), [`355`](../../../w34-routine/done/355.md), [`384`](../../../w34-routine/done/384.md), [`413`](../../../w34-routine/done/413.md), [`474`](../../../w34-routine/done/474.md), and the Postgres slices of [`w34-routine/102`](../../../w34-routine/done/102.md), [`326`](../../../w34-routine/done/326.md), and [`329`](../../../w34-routine/329.md).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)), Terraform/Blueprint read-modify-write compatibility ([ADR009](../../../../docs/ADR009-postgresql-management.md)), and billing enforcement ([ADR030](../../../../docs/ADR030-pricing.md)).
- **Expected outcome:** Read-modify-write clients (Terraform, Render CLI, MCP agents, Blueprints) see truthful, idempotent Postgres state, accurate dry-run previews, enforced billing gates, and conflict-resilient writes.
- **Why now:** `413` breaks standard read-modify-write echoes and Blueprint plans on every default-sized Postgres, `200`/`474` drifts further into the past every day (`2026-11-26`), and `352`/`355` let delinquent workspaces spin up billable PgBouncer Deployments and `pg_dump` Jobs.
- **Render parity task:** Included (`t006`) because this milestone changes REST, GraphQL, MCP, and Blueprint Managed Postgres CRUD and dry-run contracts.
