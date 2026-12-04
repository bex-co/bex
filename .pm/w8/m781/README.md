# w8 · m781 — An HA logical-replication publisher on PostgreSQL 13–16 keeps its slots through a failover

**Worker:** worker8 **Goal:** on PostgreSQL 13–16, an enabled publisher with a standby keeps every logical replication slot through a failover or switchover through `pg_failover_slots`, which bex's operands already carry from CloudNativePG's base, so a subscriber continues without being re-created, as it does on 17 and later. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Operator: an HA publisher on 13–16 loads `pg_failover_slots` and synchronizes its logical slots | 1h | — |
| [t002](t002.md) | Real PostgreSQL 16 and 13: slots survive a promotion as CloudNativePG configures `pg_failover_slots` | 45m | t001 |
| [t003](t003.md) | bex-api: the enable answer says 13–16 HA publishers keep their slots, and what the enable costs | 35m | t001 |
| [t004](t004.md) | Docs: ADR009 § Lifecycle, ADR092 § Consequences, the ADR018 row and the runbook | 30m | t002, t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 45m | t005, t006 |
| [t008](t008.md) | Production replay: a paid HA publisher on 16 fails over with an outside subscriber | 45m | t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, about 5h05m**.

## Definition of done

1. On a paid HA publisher on PostgreSQL 16 (disposable) in `bex-canary`, enabled through the logical-replication verb with an outside subscriber, `POST /v1/postgres/{id}/failover` in the middle of a write stream keeps the subscription's slot. The subscriber continues without being re-created and loses and duplicates no row (row count and an `md5` over every row equal on both sides).
2. The operator projects the `pg_failover_slots` settings only for an HA publisher running 13–16, and withdraws them cleanly. A tenant parameter cannot set or lift them. 17 and later keep `sync_replication_slots` exactly as before (envtest).
3. A real PostgreSQL 16 primary with a streaming standby, set up as CloudNativePG sets it up with `pg_failover_slots` preloaded, keeps a subscriber's slot through a promotion with every row exactly once. The same holds on 13, or the result on 13 is recorded.
4. The enable answer's 13–16 HA warning no longer says the slots are lost. It says what the enable costs (one restart, a held stream while the standby is down). The runbook, ADR009 § Lifecycle, ADR092 § Consequences and the ADR018 "Logical replication (lifecycle)" row say the same, and no file still claims that bex's image lacks `pg_failover_slots`.

## Source + Goal linkage

- **Source:** inbox note [w8/420](../done/420.md), moved out of w8/m92 when it closed on 2026-12-04, and promoted by `/loopx w8` the same day.
- **Triage evidence (2026-12-04, `a7d62b70bc`):**
  - **The gap holds.** `syncsLogicalSlots` (`lego/operator/internal/controller/database_publication.go:80`) turns slot synchronization on only from `appv1alpha1.LogicalSlotsCarriedMajor` (17). `failoverWarnings` (`lego/backend/internal/postgres/logical_replication.go:578`) tells an HA publisher on 13–16 that a failover loses every slot.
  - **The image is not the gap.** CloudNativePG's `standard` and `system` images install `postgresql-<major>-pg-failover-slots` on every major up to 18 (`cloudnative-pg/postgres-containers` `docker-bake.hcl`, `extensions` and `extensionsMaxMajor`). The pinned 15.20 base (`ghcr.io/cloudnative-pg/postgresql:15.20-system-bookworm@sha256:457b7cb2…`) carries `/usr/lib/postgresql/15/lib/pg_failover_slots.so` from `postgresql-15-pg-failover-slots 1.2.1-2.pgdg12+2` (read locally with `docker run` on 2026-12-04). `deploy/pg-operand/Dockerfile` builds `FROM ${BASE_IMAGE}` and deletes only TimescaleDB's TSL module. So no new operand digest is needed, and ADR092 D4's fleet-wide restart is not involved.
  - **What CloudNativePG needs (v1.30.1):**
    - Below 17, the webhook refuses `replicationSlots.highAvailability.synchronizeLogicalDecoding` unless a `pg_failover_slots.*` parameter is set (`internal/webhook/v1/cluster_webhook.go` `validateSynchronizeLogicalDecoding`). With one set, it also requires `hot_standby_feedback` and HA replication slots (`validatePgFailoverSlots`).
    - A `pg_failover_slots.*` parameter makes CloudNativePG add the library to `shared_preload_libraries` (`pkg/postgres/configuration.go` `ManagedExtensions`). It then sets `pg_failover_slots.standby_slot_names` to the standbys' HA slots (`CreatePostgresqlConfiguration`). `pg_failover_slots.primary_dsn` and `standby_slot_names` are fixed parameters.
    - `docs/src/postgresql_conf.md` § Enabling `pg_failover_slots` asks for a `pg_hba` rule per database that holds slots. The standby's worker connects to the primary as `streaming_replica` with `dbname=<the slot's database>` (`pg_failover_slots.c` `wait_for_primary_slot_catchup`). CloudNativePG's fixed rules admit `streaming_replica` only to `postgres` and `replication`.
  - **Sizing:** an operator projection with its `pg_hba` rule, a real-PostgreSQL check, the verb's warning, four documents, the closing tasks and a production replay after a pin move. That is about 5h across 9 tasks, more than one sitting.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first). Render documents failover for every paid Postgres ([render.com/docs/postgresql-high-availability](https://render.com/docs/postgresql-high-availability)), and ADR018 holds "Logical replication (lifecycle)" at ◐ because of this gap. The requirement is [ADR009 § Lifecycle](../../../docs/ADR009-postgresql-management.md#lifecycle-w34m543) (w34/m543); [ADR092 § Consequences](../../../docs/ADR092-postgres-extension-supply.md#consequences) names this item as its owner.
- **Expected outcome:** a customer publishing from an HA database on 13–16 keeps its subscribers through a failover or switchover, without re-creating each subscription and copying every table again.
- **Why now:** w8/m92 closed on 2026-12-04 without it, and this item now owns the gap. Each HA 13–16 publisher's next failover still forces a full resync, and nothing else depends on this work.
- **Render parity task included:** a failover is requested through REST, GraphQL, MCP and the dashboard, and the subscriber's experience after it is customer-facing. Render's own behavior on failover is still uncaptured ([w34/001](../../w34/blocked/001.md)).
