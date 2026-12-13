# w5 · m1057 — Postgres major upgrades, pooled recovery, and HA failover transitions stay consistent across operator and API

**Worker:** worker5 **Goal:** Eliminate state-machine race and split-brain defects across Postgres major version upgrades (backup prefix split-brain, suspended upgrade wedging, autoscale/storage-full clobbering), pooled PITR recovery failure stalls, HA failover pre-checks/timestamps, and recovery-failed source guards. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Fix operator major-upgrade ordering (`CurrentVersion` only after healthy primary + post-upgrade backup queued) and suppress autoscale/storage-full mutations during `DBPhaseUpgrading` / pending upgrades | 1h30m | — |
| [t002](t002.md) | Fix backend major-upgrade admission (`checkVersionUpgradeTarget`/`checkVersionUpgrade` refuse suspended DBs and pre-observation concurrent upgrades) and unblock operator `reconcilePooler` early return during recovery failure | 1h | — |
| [t003](t003.md) | Harden HA `Failover` / `triggerCNPGSwitchover` (refuse unready standby and active upgrade with `409`, preserve retryability when switchover cannot dispatch, use `time.RFC3339Nano` for `FailoverAt`/`RestartedAt`) | 1h15m | — |
| [t004](t004.md) | Refuse `Recover` and Blueprint `applyDatabase` from `recovery_failed` sources (`409`), and omit unchanged `environmentId` in Dashboard `CustomizeRecovery` (keeping backend `KeyProjectsMove` permission-first) | 1h | — |
| [t005](t005.md) | Render parity | 25m | t001, t002, t003, t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

## Definition of done

- A Postgres major version upgrade never writes `Status.CurrentVersion = observed` before the primary is healthy (`!restarting`) and `startPostUpgradeBackup` has succeeded, so `databaseBackupServerNames` never reverts to the pre-upgrade Barman prefix and the post-upgrade base backup is never silently skipped; disk autoscaling and `confirmStorageFull` neither resize nor stamp `AnnotationStorageFullSince`/`GB` while `DBPhaseUpgrading` or a pending major upgrade is active.
- Backend `Upgrade` / `Update` refuses major upgrades on suspended databases (`409`) and during the pre-observation window (`Spec.Version != Status.CurrentVersion`) (`409`); a failed PITR restore on a pooled database transitions cleanly to `recovery_failed` instead of wedging in `recovery_in_progress` inside `reconcilePooler`.
- `POST /v1/postgres/{id}/failover` (and GraphQL/MCP) refuses (`409`) when HA standby is not ready (`!Status.HighAvailabilityEnabled`) or during an upgrade (`DBPhaseUpgrading` / pending major upgrade); operator `readClusterStatus` only stamps `LastFailoverAt = Spec.FailoverAt` after `triggerCNPGSwitchover` succeeds; `FailoverAt` and `RestartedAt` use `time.RFC3339Nano` so back-to-back requests within the same second are not dropped.
- `Recover` and Blueprint `applyDatabase` refuse `recovery_failed` sources (`409`); backend `Recover` keeps its permission-first `KeyProjectsMove` guard intact (`recovery.go:470-477`), while Dashboard `CustomizeRecovery` omits `environmentId` when unchanged so non-move users can recover within the same environment.
- Backend, operator, and dashboard test suites pass.

## Source + Goal linkage

- **Source:** w5 brainstorm round 20, item 3, verified 2026-12-12 at `origin/main@dcfaac9296` against `lego/operator/internal/controller/database_controller.go:379-390, 1238-1260, 1706-1738, 1995-2000, 2073-2085, 2447-2450, 2505-2525, 2872-2882`, `lego/operator/internal/controller/database_autoscale.go:217-219`, `lego/operator/internal/controller/database_storage_full.go:172-186`, `lego/backend/internal/postgres/service.go:2442-2523`, `lego/backend/internal/postgres/lifecycle.go:150-201`, `lego/backend/internal/postgres/recovery.go:470-515`, `lego/backend/internal/apps/deploy.go:5998-6065`, `dashboard/src/features/databases/components/customize-recovery.tsx:156-159`, and `.pm/w34-routine/done/061.md`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)) and managed Postgres lifecycle safety ([ADR009](../../../docs/ADR009-postgresql-management.md)); closes transition bugs under [ADR018 § Managed Postgres](../../../docs/ADR018/managed-postgres.md) (**Upgrades**, **HA & failover**, **PITR / recovery**, **Storage autoscaling**).
- **Expected outcome:** Major version upgrades, pooled PITR recoveries, and HA failovers match Render's documented guarantees ([Render Postgres Upgrades](https://render.com/docs/postgresql-upgrades), [Render Postgres HA](https://render.com/docs/postgresql-high-availability), [Render Backups & Recovery](https://render.com/docs/postgresql-backups)) without archive split-brain, infinite `IN_PROGRESS`/`recovery_in_progress` wedges, or silently dropped failovers.
- **Why now:** Each lifecycle feature shipped with isolated guards; cross-feature interactions (upgrade + Barman/autoscale/suspend, pooler + failed recovery, failover + standby readiness/upgrade, recovery_failed + Blueprint/REST) still corrupt status or wedge instances.
- **Render parity included (`t005`):** Changes REST, GraphQL, MCP, Blueprint, Operator, and Dashboard lifecycle transition behavior.
- **Recommendations recorded under ADR008 Render parity first (not user decisions):** Keep `recovery.go:470-477`'s upfront `KeyProjectsMove` authorization check unchanged (preserving `w36/done/m839` t001 / `w34-routine/done/061`) and fix the same-environment recovery flow in Dashboard `CustomizeRecovery` by omitting unchanged `environmentId`; gate `Failover` on `Status.HighAvailabilityEnabled` (`409` while standby is not yet ready) and update existing ready-HA backend test fixtures (`ha_test.go`, `billing_enforcement_test.go`) to seed `HighAvailabilityEnabled: true` alongside a dedicated standby-not-ready refusal test.
