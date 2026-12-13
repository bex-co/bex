# w35 · m826 — Disk snapshot restore lifecycle visibility, concurrent-restore guard, and failure/suspended recovery

**Worker:** worker35 **Goal:** Prevent concurrent disk snapshot restores from stomping each other, validate optional `instanceId` across REST/GraphQL/MCP, surface restore progress and failures across backend, GraphQL, MCP, and Dashboard (matching Render's `DiskSnapshotRestores` visibility), and ensure clean operator cleanup and suspended-service restore behavior. **Status:** done

## Tasks (in order)

| id   | title                                                                                                                                             | est | depends_on       |
| ---- | ------------------------------------------------------------------------------------------------------------------------------------------------- | --- | ---------------- |
| t001 | Guard concurrent `RestoreDiskSnapshot` calls with `409 DISK_RESTORE_IN_PROGRESS` while preserving retry on `DiskRestoreFailed` — **DONE**         | 45m | —                |
| t002 | Validate optional `instanceId` on REST `RestoreDiskSnapshot` and expose optional `instanceId` on GraphQL and MCP — **DONE**                       | 35m | t001             |
| t003 | Project disk restore lifecycle status (`pending` / `running` / `failed` / `succeeded`) across backend, GraphQL, MCP, and dashboard Disk tab — **DONE** | 55m | t001             |
| t004 | Ensure `cleanupDisk` removes lingering `dskrst-` Jobs even without `annotDiskSnapshots` and verify suspended-service restore stays at 0 replicas — **DONE** | 45m | —                |
| t005 | Render parity — **DONE**                                                                                                                          | 20m | t002, t003, t004 |
| t006 | Simplify — **DONE**                                                                                                                               | 20m | t005             |
| t007 | Test coverage — **DONE**                                                                                                                          | 30m | t005             |
| t008 | Closeout — **DONE**                                                                                                                               | 15m | t006, t007       |

## Definition of done

- Calling `RestoreDiskSnapshot` while a restore is already pending or running (`DiskRestorePending` / `DiskRestoreRunning` or matching in-flight intent) returns `409 DISK_RESTORE_IN_PROGRESS` across REST, GraphQL, and MCP, while retrying after `DiskRestoreFailed` remains allowed so customers can recover a halted 0-replica service.
- Non-empty `instanceId` passed to `RestoreDiskSnapshot` is validated against `disk.AppID` or live service instance IDs (returning `400` on bogus/foreign IDs while preserving empty/omitted default), and optional `instanceId` is exposed consistently on REST, GraphQL, and MCP.
- Disk restore lifecycle state (`pending`, `running`, `failed`, `succeeded`, with failure reason/message and requested timestamp) is projected from `App` status/spec into `diskSnapshotHealth` / GraphQL / MCP and surfaced in the Dashboard Disk tab (`SnapshotsCard`), including clear recovery guidance when a restore fails and holds the service at 0 replicas.
- Operator `cleanupDisk` deletes lingering `dskrst-` Jobs even when `annotDiskSnapshots` is absent/cleared, and operator tests prove that restoring a snapshot on a suspended service leaves replicas at `0` after `DiskRestored` and detaching a disk during `DiskRestoreFailed` cleanly removes the restore Job.
- Backend, operator, and dashboard test suites pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (Persistent Disks & Snapshots Render parity) 2026-12-06; Render dashboard reference [`docs/render-artifacts/dashboard-operations.md`](../../../../docs/render-artifacts/dashboard-operations.md) (`DiskSnapshotRestores`), Render OpenAPI `/disks/{diskId}/snapshots/restore` (`instanceId`), and `lego/operator/internal/controller/disk_backup.go`.
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) and safe, observable disaster recovery for persistent disks.
- **Expected outcome:** Customers can monitor in-flight restores, see immediately when a restore fails (holding their service at 0 replicas) and retry safely, cannot accidentally corrupt a restore via concurrent requests, and get consistent `instanceId` validation across REST, GraphQL, and MCP.
- **Why now:** Currently a failed disk restore silently leaves the service at 0 replicas with zero UI/API feedback (`disk_snapshot_health.go` ignores all restore `DiskReady` reasons), concurrent restore requests overwrite `RestoreSnapshot` mid-flight, and REST silently accepts bogus `instanceId` values.
- **Render parity task:** Included (`t005`) because this milestone changes REST, GraphQL, MCP, Operator, and Dashboard customer-facing snapshot restore behavior.

## Blocked (2026-12-07)

All implementation, parity, simplify, and test work (`t001`–`t007`) is complete and verified green:

- `lego/backend`: `go test ./internal/apps/... ./internal/api/...` passed.
- `lego/operator`: `LC_ALL=C make test lint` passed (0 lint issues across all 4 Go modules).
- `dashboard`: `yarn lint && yarn test` passed (1,028 test files / 15,309 tests).
- `bash scripts/ship-gates.sh origin/main`: passed 4 consecutive times (1 full CLI + backend real-DB + dashboard run, plus 3 backend real-DB runs after splitting at task boundaries), but every push was rejected `fetch first` because `origin/main` advanced during the 9–10 minute backend ship-gate window.

All 28 verified files are preserved cleanly in git stash `loopx/w35/m826` in `/home/tp/projects/bex-w35`. To land once `origin/main` is quiet (or under a user ruling via `/unblock w35`): pop `loopx/w35/m826`, move `blocked/m826` to `done/m826`, commit, run `ship-gates.sh`, and push.

## Unblock 2026-12-13 (`/pm unblock w35/m826`)

- **Affected IDs:** `w35/m826` (`t001`–`t008`).
- **Source:** Verified evidence — commit `d7d6e81843` (`chore(land): cache heavy ship-gate suites across clean rebases and gate before pull`) is on `main` (checked at `e0d541013c`), so heavy ship-gate suites cache their input-tree verdicts across clean rebases and `/land` gates before pulling.
- **Chosen behavior & scope:** Apply and reconcile the 28 stashed files from `loopx/w35/m826` onto current `main` (preserving `w33/m753`, `w35/m825`, and `w35/m827`, and regenerating GraphQL schema/types cleanly), re-verify Render parity (`t005`), simplify (`t006`), and test coverage (`t007`) across backend, operator, and dashboard suites, and close out `w35/m826` into `done/m826/`.
- **Remaining gates:** None.

## Closeout 2026-12-13

- **Types & Operator (`t004`):** Shared restore lifecycle reasons/annotations and `DiskRestoreRequestKey` in `lego/types/v1alpha1/diskbackup.go`. `lego/operator/internal/controller/disk_backup.go` stamps `app.bex.co/disk-restore-failed` / `app.bex.co/disk-restore-completed-at`, looks up `dskrst-` restore Jobs by name during `quiesceDiskSnapshotWriters` even when `annotDiskSnapshots` is absent without spuriously triggering S3 purge, and `disk.go` clears restore markers on detach. Added operator tests in `disk_deletion_test.go` covering restore-Job cleanup without `annotDiskSnapshots`, detach during `DiskRestoreFailed`, and suspended-service restore keeping 0 replicas after `DiskRestored`.
- **Backend (`t001`, `t002`, `t003`):** Added single-source `projectDiskRestoreStatus` in `lego/backend/internal/apps/disk_snapshot_health.go`, exposed `DiskSnapshotHealth.restore` (`DiskRestoreStatus`) in GraphQL and `restore` on MCP `list_disk_snapshots`, guarded `RestoreDiskSnapshot` with `409 DISK_RESTORE_IN_PROGRESS` inside `PatchLocked` while preserving retries after `DiskRestoreFailed` and `w33/m753` snapshot-creation timestamp recording, and validated optional `instanceId` across REST, GraphQL, and MCP against `disk.AppID` and live service instance IDs (`400` on mismatch with zero CR mutation).
- **Dashboard (`t003`, `t005`–`t007`):** Updated `disks.graphql`, `schema-types.ts`, `definitions.ts`, `useDiskSnapshotHealth` (converging poll while `pending`/`running`), `SnapshotsCard` / `RestoreStatusAlert` (in-progress banner disabling Restore buttons, destructive 0-replica failure recovery banner keeping Restore enabled, completion banner with timestamp), and all 8 service locale files. Reconciled with `w35/m825` (`services.$serviceId.disk.test.tsx`) and `w35/m827` (`disk-section.tsx`).
- **Verified:** `lego/types` (`go test ./...`), `lego/backend` (`go test ./internal/apps/... ./internal/api/...`), `lego/operator` (`LC_ALL=C make test lint`, 0 lint issues across all 4 Go modules), `dashboard` (`yarn lint`, `disk-section.test.tsx`, `use-disks.test.ts`, `datastore-metrics-range.test.tsx`, `services.$serviceId.disk.test.tsx`, `schema-validity.test.ts`, `mutation-error-toast-invariant.test.ts`, `src/i18n/`), and `scripts/ship-gates.sh origin/main`.
