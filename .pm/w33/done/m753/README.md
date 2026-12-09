# w33 · m753 — Populate `disk_snapshot_restored` `snapshotCreatedAt` and `instanceId` across REST, GraphQL, MCP, and webhook hydration

**Worker:** worker33 **Goal:** record the restored snapshot's creation timestamp on `apps.RestoreDiskSnapshot` audit rows and emit Render's `snapshotCreatedAt` and `instanceId` fields on `disk_snapshot_restored` events across REST, GraphQL, MCP, and `GET /v1/events/{eventId}`. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Carry `SnapshotCreatedAt` in `snapshotticket.Claims` (with object-name fallback), persist `disk_snapshot_created_at` on `audit_events`, and record it in `apps.Service.RestoreDiskSnapshot` — **DONE** | 1h | — |
| [t002](done/t002.md) | Project `snapshotCreatedAt` (RFC3339) and `instanceId` (`ev.ServiceID`) on `disk_snapshot_restored` across REST, GraphQL (`ServiceEventDetails`), and MCP — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 45m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 20m | t004, t005 |

Total: **6 tasks, about 3h35m**.

## Definition of done

1. Restoring a disk snapshot via REST (`POST /v1/disks/{diskId}/snapshots/restore`), GraphQL (`restoreDiskSnapshot`), or MCP (`restore_disk_snapshot`) persists the snapshot's UTC creation timestamp on the `apps.RestoreDiskSnapshot` audit row, working with both newly minted tickets and previously issued 24-hour tickets via object-name fallback.
2. `disk_snapshot_restored` events on `GET /v1/services/{id}/events`, `GET /v1/events/{eventId}` (webhook hydration), GraphQL `serviceEvents`/`serviceEvent`, and MCP `list_events`/`get_service_event` include `snapshotCreatedAt` (RFC3339) and `instanceId` (`ev.ServiceID`, matching `ListDiskSnapshots` and Render's documented single-disk convention) alongside `diskId` and `triggeredByUser`, validating against Render's OpenAPI `Disk Snapshot Restored` schema.
3. Historical rows recorded before the migration omit `snapshotCreatedAt` cleanly rather than synthesizing a zero timestamp.
4. `cd lego/backend && go test ./...` and `make lint` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` audit (2026-11-23) of `lego/backend/internal/apps/disk_snapshots.go:244` and `lego/backend/internal/events/rest.go:509-510` against Render's `Disk Snapshot Restored` OpenAPI schema, filed via `/pm them to w33`.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) and persistent-disk auditability ([ADR082](../../../../docs/ADR082-persistent-disks.md)).
- **Expected outcome:** Irreversible disk restores carry full provenance (which snapshot timestamp was restored and which service/instance received it) in both activity feeds and hydrated webhooks.
- **Why now:** Pure `lego/backend/` change — `ListDiskSnapshots` already computes `snapshotCreatedAt(obj)` and `InstanceID: disk.AppID`, and `RestoreDiskSnapshot` already receives the verified signed ticket.
- **Render parity task included:** Populates two Render OpenAPI fields on `disk_snapshot_restored` across REST, GraphQL, and MCP.
