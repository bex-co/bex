# w37 · m1114 — A Postgres's selected event shows Render's trigger, duration, reason and restore details

**Worker:** worker37 **Goal:** a Postgres's Metrics timeline shows Render's details for HA changes, backups, PITR checkpoints and restores — who triggered an HA change or backup, how long a backup or checkpoint ran, why it failed, and which database and target time a restore came from — because bex records each observable detail and exposes it on GraphQL `ServiceEvent.details`. **Status:** done

## Tasks (in order)

| id   | title                                                                                    | est   | depends_on       |
| ---- | ---------------------------------------------------------------------------------------- | ----- | ---------------- |
| t001 | [Record Render's HA trigger, backup runtime/reason and restore details in metrics-page.md](done/t001.md) — **DONE** | 30m   | —                |
| t002 | [Record and expose HA change and backup triggers](done/t002.md) — **DONE**                 | 1h    | t001             |
| t003 | [Project export start time and structured failure reason in the operator](done/t003.md) — **DONE** | 1h30m | t001             |
| t004 | [Persist and expose backup and PITR checkpoint duration and failure reason](done/t004.md) — **DONE** | 1h30m | t002, t003       |
| t005 | [Record and expose a restore's source database and target time](done/t005.md) — **DONE**   | 1h    | t001             |
| t006 | [Show HA trigger, backup trigger/duration/reason and restore details in Postgres Metrics](done/t006.md) — **DONE** | 1h30m | t002, t004, t005 |
| t007 | [Render parity](done/t007.md) — **DONE**                                                   | 30m   | t006             |
| t008 | [Simplify](done/t008.md) — **DONE**                                                        | 20m   | t007             |
| t009 | [Test coverage](done/t009.md) — **DONE**                                                   | 30m   | t007             |
| t010 | [Closeout](done/t010.md) — **DONE**                                                        | 10m   | t008, t009       |

Total: **10 tasks, ~7h40m**.

## Definition of done

1. `docs/render-artifacts/metrics-page.md` § Postgres events picker, timeline and selection records Render's exact fragments, details rows, duration/time/link formatting and REST schema absence for HA change triggers, backup/PITR checkpoint trigger/duration/reason and restore source/target time, plus what bex records and cannot observe, with chunk and identifier citations.
2. `postgres_ha_status_changed` exposes the person who changed HA (`user` / trigger); `postgres_backup_started`, `postgres_backup_completed` and `postgres_backup_failed` expose the person who started the export (via the export's starter record joined at read time; pre-migration exports carry none).
3. Logical exports project `StartedAt` even when an export Job finishes before an intermediate Running poll and project a closed failure code on `DatabaseExportStatus` (`DeadlineExceeded` → `TIMED_OUT`; no `RETRIES_EXHAUSTED` while `BackoffLimit` is 0); `postgres_backup_completed`, `postgres_backup_failed`, `postgres_pitr_checkpoint_completed` and `postgres_pitr_checkpoint_failed` persist and expose whole-second `runtimeInSeconds` when start and completion times are observed (`completedAt > startedAt`) and closed failure reason where observable.
4. `postgres_restore_succeeded` persists and exposes `sourceDatabaseId` (from `Database.spec.recovery.sourceDatabase`) and `targetTime` (RFC3339 from `Database.spec.recovery.targetTime`, null/omitted when restoring to latest).
5. Postgres Metrics (`DatabaseEvents` query + `databaseEventDetails`) renders each detail in Render's words across all eight locales — Trigger `"Changed by you"` / `"Changed by <avatar> <email>"` / `"bex"` (system), Trigger `"Started by you"` / `"Started by <avatar> <email>"`, Duration via `formatDuration`, Reason `"Failed on every retry"` / `"Timed out"`, Source database inline link to `/databases/$databaseId` (`target="_blank"`) and Restored to via `formatDateTimeWithZone`.
6. Operator, real-PG store, events and `datastore-metrics-panel.test.tsx` tests pin each detail; `make test` and `make lint` in `lego/operator`, `go test ./...` in `lego/backend`, and `yarn lint && yarn test` in `dashboard` pass.

## Source + Goal linkage

- **Source:** promoted from inbox note [w37/030](../030.md), a Render parity follow-up of [w37/m1007](../m1007/README.md) t005, 2026-12-11.
- **Findings at promotion** (`main` at `380315a02e`, 2026-12-14; Render's public dashboard bundle crawled the same day, entry `index-CyDLP_q0.js`, 504 chunks):
  - **Render's GraphQL fragments (`deploy-DuqaG330.js`).** `allDatabaseEvents` (`De`) spreads:
    - `databaseHAStatusChangedFields on DatabaseHAStatusChanged { message trigger { system user { id email avatarDownload { url } } } }` (`fe`);
    - `databaseBackupTriggerFields on DatabaseBackupTrigger { user { id email avatarDownload { url } } }` (`ve`);
    - `databaseRuntimeFields on DatabaseEvent` (`ye`): `DatabaseBackupStarted { trigger { ... } }`, `DatabaseBackupCompleted { runtimeInSeconds trigger { ... } }`, `DatabaseBackupFailed { runtimeInSeconds reason trigger { ... } }`, `DatabasePitrCheckpointCompleted { runtimeInSeconds }`, `DatabasePitrCheckpointFailed { runtimeInSeconds reason }` (note: PITR checkpoints select no `trigger`);
    - `databaseRestoreSucceededFields on DatabaseRestoreSucceeded { sourceDatabaseId targetTime }` (`Te`).
  - **Render's details renderer (`events-loaded-tracking-DaWwvMeO.js`, `Se`, `Q`, `be`, `xe`, `ye`).**
    - `DatabaseHAStatusChanged`: `Trigger` is `Q({verb: "Changed", triggerUser: e, user: viewer})` (`"Changed by you"` when `e.email === viewer?.email`, else `"Changed by <avatar> <email>"`) when `trigger.user` exists, else `"Render"` when `trigger.system` is truthy.
    - `DatabaseBackupStarted`, `DatabaseBackupCompleted`, `DatabaseBackupFailed`, `DatabasePitrCheckpointCompleted`, `DatabasePitrCheckpointFailed`: in order, `Trigger` (`Q({verb: "Started", ...})`) if `trigger.user` exists, `Duration` (`Y(runtimeInSeconds * 1000)` in `utils-Buch3xkY.js`) if `runtimeInSeconds > 0`, and `Reason` (`be[reason]` where `be = { RETRIES_EXHAUSTED: "Failed on every retry", TIMED_OUT: "Timed out" }`) if `reason` is in `be`.
    - `DatabaseRestoreSucceeded`: `Source database` as an inline `target="_blank"` link to `Ge(sourceDatabaseId)` (`/d/<id>` in `urls-O-llJq7E.js`, text = `sourceDatabaseId`), and `Restored to` as `z(targetTime, true)` (`LL [at] LT z` in `AuthContext-Dek91avl.js`) when `ye(targetTime)` is a valid date with year > 1.
  - **Render's REST API (`lego/backend/internal/api/openapi/render-public-api-1.json`) and MCP (`render-mcp-tools.json`).** Neither declares any of these database event detail schemas; Render's dashboard reads them over GraphQL.
  - **bex today (`380315a02e`).**
    - **HA change trigger:** `events/service.go:1867-1868` only copies `r.HighAvailabilityEnabled` on `TypePostgresHAStatusChanged` and drops `r.Caller`. Every HA change in bex is an explicit user write (`postgres.SetHighAvailability`; `checkHighAvailabilityPatch` in `postgres/tiers.go` refuses incompatible plan changes rather than auto-disabling HA).
    - **Backup triggers:** `postgres/recovery.go:1004` records `core.DatabaseBackupStarted` (`postgres.CreateExport`) without persisting `exportID`, and `events/service.go` has no `TypePostgresBackupStarted` case in `view`'s audit switch, leaving `ev.Details.User` nil. Observed `postgres_backup_completed` / `postgres_backup_failed` facts (`exportFacts` in `store/datastore_lifecycle_facts.go`) carry `backup_name = exp-...` with no link back to the starting caller.
    - **Backup/export & PITR checkpoint duration and failure reason:** `DatabaseExportStatus` (`lego/types/v1alpha1/database_types.go:810-846`) already has `StartedAt` and `CompletedAt`, but `reconcileExportJob` (`lego/operator/internal/controller/database_exports.go:228-252`) returns early on `exportJobFailure` / `exportJobComplete` before stamping `status.StartedAt` from `job.Status.StartTime`; `exportJob` runs with `BackoffLimit: 0` and `ActiveDeadlineSeconds: 2h`, and `exportJobFailure` collapses `condition.Reason` (`DeadlineExceeded`) into free-text `FailureReason`. `DatabaseLastBackupStatus` and `ObservedDatastoreState` already carry `LastBackupStartedAt` and `LastBackupAt` from CNPG `Backup` status, yet `backupFacts` and `exportFacts` neither compute nor store `runtime_seconds` or a backup failure reason on `datastore_event_facts`.
    - **Restore source & target time:** `Database.Spec.Recovery` (`lego/types/v1alpha1/database_types.go:762-779`) already carries `SourceDatabase` (`dpg-...`) and `TargetTime` (RFC3339 or empty for latest), yet `observedDatabaseStateFor` (`store/datastore_observations.go:177-179`) sets only `obs.Recovering = true` and `restoreFacts` (`store/datastore_lifecycle_facts.go:414-439`) records neither.
    - **Dashboard:** `DatabaseEvents` (`dashboard/src/features/databases/api/databases.graphql`) selects none of these fields, and `databaseEventDetails` (`dashboard/src/features/metrics/components/database-event-details.tsx`) handles none of those seven event types. Shared helpers `byMember`, `formatDuration` (`common/lib/format/format-duration.ts`) and `formatDateTimeWithZone` (`common/lib/format/format-instant.ts`) already exist.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the [ADR018 Metrics rows](../../../../docs/ADR018/metrics.md#metrics).
- **Expected outcome:** clicking an HA change, backup, PITR checkpoint or restore event on Postgres Metrics shows Render's Trigger, Duration, Reason, Source database link and Restored to time instead of an empty details panel.
- **Why now:** w37/m1007, m1013 and m1014 shipped Postgres Metrics' timeline, suspend/resume events and four title/placement details; these are the remaining selected-event details Render's `Se` renders that bex emits.
- **Render parity task:** included (t007). The change adds fields to `ServiceEvent.details` (GraphQL and, if projected via `toRenderEvent`, REST by id / MCP) and updates the Postgres Metrics dashboard UI.
- **Out of scope:** Render's maintenance events (signed-off non-goal, `w37/016` / `.pm/DO_NOT_DO.md`); parameter-overrides diff (bex has no parameter overrides, `w2/066` D2=A); backfilling pre-migration events.

## Closeout

Closed 2026-12-14. Every item in the definition of done holds on the shipped tree:

1. `docs/render-artifacts/metrics-page.md` § Postgres events picker, timeline and selection records Render's exact fragments (`deploy-DuqaG330.js` `fe`/`ve`/`ye`/`Te`), details renderer (`events-loaded-tracking-DaWwvMeO.js` `Se`/`Q`/`be`/`xe`/`ye`), duration/time/link helpers (`utils-Buch3xkY.js` `Y`, `AuthContext-Dek91avl.js` `z`, `urls-O-llJq7E.js` `Ge`), REST/MCP schema absence, and bex observability findings (CNPG v1.30.1 `BackupStatus`, zero-backoff export Jobs, explicit-only HA writes).
2. `postgres_ha_status_changed` exposes `user` (API-key creator preserved via `AuditVerbHasServiceEventActor`) and defensive `system`; `postgres_backup_started` persists `audit_events.export_id` (migration 0422) and exposes `user`, and `postgres_backup_{completed,failed}` join `backup_name = export_id` to recover their starter (pre-migration exports omit `user`; PITR checkpoints carry none).
3. `DatabaseExportStatus` projects `StartedAt` from `job.Status.StartTime` even on single-pass completion/failure and projects closed `FailureCode` (`timed_out` for `DeadlineExceeded`; `retries_exhausted` only when `BackoffLimit > 0`); `postgres_backup_{completed,failed}` and `postgres_pitr_checkpoint_{completed,failed}` persist whole-second `runtime_seconds` (`completedAt > startedAt`) and closed `reason_code` (`timed_out` / `retries_exhausted`, migration 0423), projecting `runtimeInSeconds` and `backupFailureReason` (`TIMED_OUT` / `RETRIES_EXHAUSTED`; failed PITR checkpoints omit `backupFailureReason`).
4. `postgres_restore_succeeded` persists `source_database_id` and optional `recovery_target_time` from `Database.Spec.Recovery` (migration 0424) and projects `sourceDatabaseId` and RFC3339 `targetTime` (omitted/null on restore to latest; `postgres_restore_failed` omits both).
5. `DatabaseEvents` selects all five new `ServiceEventDetails` fields and `databaseEventDetails` renders all seven event types in Render's words, order, `formatDuration`, `LocalDateTimeWithZone` (year > 1 guard), and new-tab `/databases/<id>` link across all eight locales (plus `services.eventsReason.retries_exhausted` across all eight locales).
6. `docs/ADR018/metrics.md` records the evidence and kept differences; `make test` and `make lint` in `lego/operator/`, `go test ./...` (including real-Postgres tests) in `lego/backend/`, `yarn lint && yarn test` in `dashboard/`, `python3 scripts/pm-board-validate.py`, and `bash scripts/docs-links-validate.sh` all pass.
