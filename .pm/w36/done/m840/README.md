# w36 · m840 — Managed Postgres PITR recovery, `recovery_failed` & storage-full state machine, backup-generation, and upgrade-safety parity

**Worker:** worker36 **Goal:** Harden Managed Postgres recovery, terminal failure state handling, storage-full readiness reporting, backup-generation filtering, and plan-alias / Blueprint upgrade safety across backend and operator. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                                                                                                          | est | depends_on             |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | --- | ---------------------- |
| t001 | Refuse lifecycle/config mutations on `recovery_failed` databases (`409 POSTGRES_RECOVERY_FAILED`), preserve `recovery_failed` over `spec.suspended` in `pgView`, and short-circuit `DatabaseReconciler.Reconcile` — **DONE**   | 55m | —                      |
| t002 | Close the remaining `DBPhaseFailed` fallthrough in `requireQueryable` and wire `storageFullDownStatus` into `requirePublishable` — **DONE**                                                                                    | 30m | t001                   |
| t003 | Harden `postgres.Service.Recover`: reject mismatched major `version`, create via `CreateResource` (`WORKSPACE_RESOURCE_LIMIT` + `postgres_created` event/webhook), and add `"pg_failover_slots."` prefix — **DONE**            | 55m | —                      |
| t004 | Filter `postgres.Service.listBackups` by active archive generation (`inBackupGeneration`) so `RecoveryInfo` never leaks retired pre-upgrade backups — **DONE**                                                                 | 35m | —                      |
| t005 | Canonicalize `planRequiresUpgradeBackup` via `tiers.Postgres.CanonicalID` and pin `DefaultPostgresVersion` / `Status.CurrentVersion` fallback in Blueprint `planStackDatabase` and `generateDatabaseEntry` — **DONE**          | 50m | —                      |
| t006 | Render parity — **DONE**                                                                                                                                                                                                       | 25m | t002, t003, t004, t005 |
| t007 | Simplify — **DONE**                                                                                                                                                                                                            | 20m | t006                   |
| t008 | Test coverage — **DONE**                                                                                                                                                                                                       | 35m | t006, t007             |
| t009 | Closeout — **DONE**                                                                                                                                                                                                            | 15m | t008                   |

## Definition of done

- `Suspend`, `Resume`, `UpdatePostgres`/`DryRun`, `SetPlan`/`DryRun`, `Failover`, `CreateExport`, `CreateUser`, and `CreateCredential` return `409 POSTGRES_RECOVERY_FAILED` on a `recovery_failed` database (while `GetPostgres` and `DeletePostgres` still succeed); `pgView` never masks `recovery_failed` as `suspended`; and `DatabaseReconciler` preserves `DBPhaseFailed` / `ReasonRecoveryFailed` without provisioning PVCs, Poolers, read replicas, or export Jobs.
- `requireQueryable` returns `503 unavailable` for never-provisioned `DBPhaseFailed` databases, and `requirePublishable` reports storage-full unavailability truthfully rather than `"config_restart"`.
- `Recover` rejects a caller-supplied `version` differing from `currentPostgresVersion(src)` with `400`, routes creation through `CreateResource` (returning `400 WORKSPACE_RESOURCE_LIMIT` and emitting Render's `postgres_created` event/webhook), and strips `pg_failover_slots.*` via `operatorManagedParameterPrefixes`.
- `RecoveryInfo` lists only CNPG `Backup` CRs belonging to the active `d.Status.BackupServerName` archive generation.
- Render plan aliases (`basic_256mb`, `0.1c-256mb`, `pro_4gb`, etc.) trigger `409 POSTGRES_UPGRADE_BACKUP_REQUIRED` identically to canonical plan IDs; Blueprint-created unversioned Postgres CRs record `DefaultPostgresVersion` (`"18"`), and `generate_blueprint` falls back to `Status.CurrentVersion` for legacy unversioned CRs.
- `cd lego/backend && go test ./internal/postgres/... ./internal/apps/...` and `cd lego/operator && make test lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (Managed Postgres Render parity) 2026-12-07; absorbs [`w34-routine/283`](../../../w34-routine/done/283.md), [`298`](../../../w34-routine/done/298.md) (still-live `planStackDatabase` / `generateDatabaseEntry` slice after `w8-routine/422`), [`313`](../../../w34-routine/done/313.md), [`363`](../../../w34-routine/done/363.md), [`365`](../../../w34-routine/done/365.md) (still-live `DBPhaseFailed` slice), [`369`](../../../w34-routine/done/369.md), [`375`](../../../w34-routine/done/375.md) (still-live `requirePublishable` slice), [`381`](../../../w34-routine/done/381.md), and [`492`](../../../w34-routine/done/492.md).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) and Managed Postgres recovery, upgrade, and storage reliability ([ADR009](../../../../docs/ADR009-postgresql-management.md)).
- **Expected outcome:** Stops dead restores from mutating or provisioning billable sub-resources, prevents unbootable cross-major recoveries, hides retired pre-upgrade backups, enforces upgrade backup checks across all Render plan aliases, and emits `postgres_created` on recoveries.
- **Why now:** Every item was verified live on `origin/main` (`3c3d96bc3d`) and causes broken recovery/upgrade states, phantom backup windows, or unwanted sub-resource billing on failed restores.
- **Render parity task:** Included (`t006`) because this milestone changes REST, GraphQL, MCP, Blueprint, and operator Managed Postgres lifecycle contracts.
