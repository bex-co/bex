# w35 · m826 — Disk snapshot restore lifecycle visibility, concurrent-restore guard, and failure/suspended recovery

**Worker:** worker35 **Goal:** Prevent concurrent disk snapshot restores from stomping each other, validate optional `instanceId` across REST/GraphQL/MCP, surface restore progress and failures across backend, GraphQL, MCP, and Dashboard (matching Render's `DiskSnapshotRestores` visibility), and ensure clean operator cleanup and suspended-service restore behavior. **Status:** blocked

## Tasks (in order)

| id   | title                                                                                                           | est | depends_on       |
| ---- | --------------------------------------------------------------------------------------------------------------- | --- | ---------------- |
| t001 | Guard concurrent `RestoreDiskSnapshot` calls with `409 DISK_RESTORE_IN_PROGRESS` while preserving retry on `DiskRestoreFailed` | 45m | —                |
| t002 | Validate optional `instanceId` on REST `RestoreDiskSnapshot` and expose optional `instanceId` on GraphQL and MCP | 35m | t001             |
| t003 | Project disk restore lifecycle status (`pending` / `running` / `failed` / `succeeded`) across backend, GraphQL, MCP, and dashboard Disk tab | 55m | t001             |
| t004 | Ensure `cleanupDisk` removes lingering `dskrst-` Jobs even without `annotDiskSnapshots` and verify suspended-service restore stays at 0 replicas | 45m | —                |
| t005 | Render parity                                                                                                   | 20m | t002, t003, t004 |
| t006 | Simplify                                                                                                        | 20m | t005             |
| t007 | Test coverage                                                                                                   | 30m | t005             |
| t008 | Closeout                                                                                                        | 15m | t006, t007       |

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
