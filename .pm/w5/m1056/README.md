# w5 · m1056 — PITR recovery and credential rotation preserve owner table access, retire non-owner logins safely, and refresh Dashboard credentials

**Worker:** worker5 **Goal:** Make Postgres PITR recovery work seamlessly after credential rotation (no broken table permissions or invisible ghost logins), harden `deleteUser` against rotation/Secret/logical-replication races, and refresh Dashboard credentials and capability gates after rotation. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Fix `Recover` / `recoveredRetirements` and operator `managedRoles` so recovered DBs preserve acyclic table ownership access after rotation and retire all non-default source logins (`NOLOGIN`, zero ghost logins) | 1h30m | — |
| [t002](t002.md) | Harden `deleteUser` and `retireOwner` (`access.go`): enforce in-flight rotation guard (`409`), delete password Secrets only after optimistic CR tombstone commit, and refuse retiring active logical-replication roles (`409`) | 1h15m | — |
| [t003](t003.md) | Refresh Dashboard metadata, ConnectionInfo, and pooled strings after credential rotation and wire `useCapabilityGate("canCreate")` + `adminOnly("manage_credentials")` on `CredentialsSection` across all 8 locales | 1h | — |
| [t004](t004.md) | Add real-Postgres/CNPG recovery tests (rotated-user table access, `pg_dump`, ghost-login rejection), backend `deleteUser` concurrency/logical-rep tests, and Dashboard credential-rotation/capability tests | 45m | t001, t002, t003 |
| [t005](t005.md) | Render parity | 25m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

## Definition of done

- Recovering a Postgres instance that underwent ≥1 credential rotation yields a database whose default connection string reads and writes tables created by both the original owner and rotated credentials (acyclic PostgreSQL role membership at any `TargetTime` before or after rotation), succeeds on logical export, lists only the recovered database's managed credential(s), and rejects login attempts from all non-default source users (`NOLOGIN`).
- `DELETE /v1/postgres/{id}/credentials/{user}` (and `/users/{user}`, GraphQL, MCP) returns `409` while a newly rotated default credential has not converged onto `Status.SecretName` (2nd+ rotation included) or while `{user}` is an active `Spec.LogicalReplication.{PublisherRole,SubscriberRole}`, and never deletes a user's password Secret before the CR tombstone patch commits.
- Creating a new default credential in the Dashboard immediately refreshes Details' `User` row and resets revealed ConnectionInfo and pooled connection strings (requiring a fresh Reveal of the new default), and disables Add/Delete credential controls with localized tooltips for Viewers and non-Admin Developers in protected environments.
- Backend, operator, and dashboard test suites pass.

## Source + Goal linkage

- **Source:** w5 brainstorm round 20, item 2, verified 2026-12-12 at `origin/main@dcfaac9296` against `lego/backend/internal/postgres/recovery.go:609-729`, `lego/operator/internal/controller/database_controller.go:524-583, 669-680`, `lego/backend/internal/postgres/access.go:428-510`, `lego/backend/internal/postgres/logical_replication.go:628-636`, `dashboard/src/features/databases/hooks/use-access-control.ts:119-138`, `dashboard/src/features/databases/pages/database-info-page.tsx:57-60`, and `dashboard/src/features/databases/components/access-control-panel.tsx:218-275`. Distinct from `w5/blocked/m384` t003, which concerns terminating live sessions of already-retired logins.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)) and managed Postgres recovery & credential security ([ADR009](../../../docs/ADR009-postgresql-management.md)); closes behavioral defects under [ADR018 § Managed Postgres](../../../docs/ADR018/managed-postgres.md#backups--pitr--recovery) (**Backups · PITR / recovery** and **Access control · users · pooler**).
- **Expected outcome:** Customers can rotate credentials ([Render Credential Rotation](https://render.com/docs/postgresql-credentials)) and perform PITR recovery ([Render Backups & Recovery](https://render.com/docs/postgresql-backups)) without broken table permissions, invisible ghost logins, stranded rotations, wedged logical-replication teardown, or copying stale credentials from the Dashboard.
- **Why now:** Credential rotation (`w5/m265`, `w8-routine/440`–`441`) and PITR (`w7/m453`, `w6/m731`–`m732`) shipped separately; their intersection breaks owner table access and leaks active non-owner logins on every recovered rotated database.
- **Render parity included (`t005`):** Changes REST, GraphQL, MCP, Operator, and Dashboard credential and recovery behavior.
- **Recommendations recorded under ADR008 Render parity first (not user decisions):** On `Recover` of a rotated source (`src.Spec.DefaultUser != ""`), preserve `bootstrap.recovery.owner` as the create-time `owner` (so CNPG always finds it in the backup regardless of `TargetTime`), carry `src.Spec.DefaultUser` into `newDB.Spec.Users` with a newly generated password Secret and `OwnerPrivileges: true` + `DefaultUser: src.Spec.DefaultUser` (sitting cleanly atop the acyclic inheritance chain `[owner, deleted1, ...]`), and retire `owner` (if retired on `src`) plus all other non-default `src.Spec.Users` and `src.Spec.DeletedUsers` into `newDB.Spec.DeletedUsers`; verify acyclic role convergence against real CNPG/PostgreSQL.
