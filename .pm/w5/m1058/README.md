# w5 · m1058 — Public TLS SAN expansion, replica cleanup, and billing-enforced add-on shedding stay reliable

**Worker:** worker5 **Goal:** Fix public TLS SAN expansion for pooled and read-replica Postgres instances, stop orphaned read-replica `Cluster`/`Pooler` leaks and suspended public-TLS Secret deletion races, and let billing-enforced workspaces shed paid Postgres add-ons (HA, autoscale, replicas) to downgrade cleanly. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Fix `preparePublicTLS` / `publicCertificateRoots` SAN expansion verification (`database_public_tls.go`) so added pooler/replica SANs wait for re-issuance and roll PgBouncer onto the updated certificate digest | 1h30m | — |
| [t002](t002.md) | Fix replica pruning on `readReplicaStatusesStale` (`database_replicas.go`) and defer deleting `<db>-public-tls`/`-ca` while suspended replica Clusters still reference them (`database_public_tls.go`) | 1h15m | — |
| [t003](t003.md) | Allow billing-enforced workspaces to shed paid Postgres add-ons (`checkUpdateFields` in `service.go`: disable HA, disable autoscale, remove replicas, echo unchanged `diskSizeGB`) while still blocking increases/enables | 1h | — |
| [t004](t004.md) | Add operator TLS SAN-expansion/PgBouncer-rollout, replica-pruning, and suspended-TLS-cleanup tests plus backend billing-enforced shedding/downgrade-to-free tests across REST, GraphQL, and MCP | 45m | t001, t002, t003 |
| [t005](t005.md) | Render parity | 25m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

## Definition of done

- When a public Postgres database enables connection pooling or adds read replicas (expanding `Certificate.spec.dnsNames` while `liveWired == true`), `preparePublicTLS` checks every required DNS name in `publicCertificateRoots`, does not report `PublicCertificateReady=True (Issued)` or drop requeue until the live Secret contains all required SANs, and triggers a PgBouncer Pooler rollout when the TLS Secret digest changes so pooled connections serve the expanded cert.
- Removing a read replica after a failed status write (`readReplicaStatusesStale`) still prunes orphaned replica `Cluster` and `Pooler` objects; disabling `public` on a suspended Postgres database with read replicas never deletes `<db>-public-tls`/`<db>-public-ca` while any replica `Cluster` still references those Secrets.
- Under billing enforcement, `PATCH /v1/postgres/{id}` (and GraphQL/MCP/Blueprint) allows disabling `highAvailability`, disabling `diskAutoscaling`, removing read replicas (empty list or strict subset), and echoing an unchanged `diskSizeGB` (unblocking downgrades to `free`), while still returning `409 BILLING_ENFORCED` when enabling HA/autoscale/pooler, adding/renaming replicas, or increasing `diskSizeGB`.
- Backend and operator test suites and linters pass.

## Source + Goal linkage

- **Source:** w5 brainstorm round 20, item 4, verified 2026-12-12 at `origin/main@dcfaac9296` against `lego/operator/internal/controller/database_public_tls.go:157-211, 242-292, 331-345`, `lego/operator/internal/controller/database_replicas.go:284-314, 347-356, 406-411`, and `lego/backend/internal/postgres/service.go:2228-2242`. Distinct from `w4/blocked/m357` t002 (wildcard DNS-01 token).
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)) and managed Postgres operations & billing parity ([ADR009](../../../docs/ADR009-postgresql-management.md), [ADR018 § Managed Postgres](../../../docs/ADR018/managed-postgres.md)); aligns Postgres billing-enforcement shedding with `w36/m842` (`connectionPool: "none"`) and `w36/blocked/m982` (Key Value).
- **Expected outcome:** Public pooled and read-replica Postgres hostnames pass TLS verification immediately after enablement ([Render Connection Pooling](https://render.com/docs/postgresql-connection-pooling), [Render Read Replicas](https://render.com/docs/postgresql-read-replicas)), removed replicas never leak billable cluster workloads, and billing-enforced workspaces can shed paid Postgres add-ons and downgrade to `free` without deadlock.
- **Why now:** Enabling pooler/replicas on an already-public DB silently reports `Issued` while serving a cert missing the new SANs; stale replica status leaves orphaned pods billing forever; and `checkUpdateFields:2238` traps billing-enforced workspaces on paid Postgres plans even though shedding poolers was already unlocked in `w36/m842`.
- **Render parity included (`t005`):** Changes operator TLS/replica behavior and REST/GraphQL/MCP/Blueprint billing-enforcement update rules.
- **Recommendations recorded under ADR008 Render parity first (not user decisions):** Keep existing `liveWired` TLS serving active while cert-manager re-issues expanded SANs (never tear down working primary TLS while waiting), report a non-Issued/re-issuing condition until every expected SAN is present in the live Secret, and on billing-enforced updates allow strictly non-increasing/shedding transitions (disable HA, disable autoscale, remove replicas, unchanged `diskSizeGB`) while continuing to refuse any additive or paid-enabling mutation with `409 BILLING_ENFORCED`.
