# w35 · m824 — Canonical disk `mountPath` validation, `UpdateDisk` no-op & restore-intent safety, and MCP `serviceDetails.disk.id` / `registryCredential` parity

**Worker:** worker35 **Goal:** Enforce canonical POSIX `mountPath` validation across backend, CRD CEL, and dashboard; make `UpdateDisk` idempotent on no-op patches while preserving `RestoreSnapshot` across `UpdateDisk` and Blueprint sync; and share `renderServices` so MCP service tools emit `serviceDetails.disk.id` and `registryCredential` matching REST and Render's pinned MCP contract. **Status:** todo

## Tasks (in order)

| id   | title                                                                                                          | est | depends_on |
| ---- | -------------------------------------------------------------------------------------------------------------- | --- | ---------- |
| t001 | Canonicalize and harden `validateDiskMountPath`, `validateDiskName`, `DiskSpec` CRD CEL, and dashboard `diskMountPathError` | 50m | —          |
| t002 | Make empty or unchanged `UpdateDisk` an idempotent no-op with zero writes or events                            | 30m | t001       |
| t003 | Preserve `App.Spec.Disk.RestoreSnapshot` in `UpdateDisk` and Blueprint `disk` sync/plan                        | 35m | t002       |
| t004 | Share `renderServices` between `restServices` and `mcpServices` so MCP returns `serviceDetails.disk.id` and `registryCredential` | 35m | —          |
| t005 | Render parity                                                                                                  | 20m | t003, t004 |
| t006 | Simplify                                                                                                       | 20m | t005       |
| t007 | Test coverage                                                                                                  | 30m | t005       |
| t008 | Closeout                                                                                                       | 15m | t006, t007 |

## Definition of done

- `validateDiskMountPath`, `DiskSpec` CRD CEL (with regenerated `lego/operator/config/crd/bases/app.bex.co_apps.yaml`), and dashboard `diskMountPathError` all reject non-canonical mount paths containing `//`, `.` or `..` segments, `:`, or control characters, as well as any path cleaning to `/` or a reserved platform mount, while still accepting valid subdirectory mounts such as `/etc/secrets/sub` and `/var/data`; `validateDiskName` rejects control characters.
- Empty (`{}`) and unchanged `UpdateDisk` requests across REST, GraphQL, and MCP return `diskView(disk)` with zero Postgres writes, zero App CR patches (`updatedAt` unchanged), and zero `apps.UpdateDisk` / `disk_updated` audit/event rows.
- `UpdateDisk` and Blueprint `disk` sync/plan preserve `App.Spec.Disk.RestoreSnapshot` (matching `store/reconciler.go`), so renaming/remounting/growing or Blueprint-syncing a disk never cancels an in-flight restore or plans a false `update` on an unchanged Blueprint `disk:` block.
- `apps.Service.restServices` and `apps.Service.mcpServices` share one `renderServices(ctx, apps, includeOwner)` helper so all MCP service tools emit `serviceDetails.disk.id` (`dsk-…`) and `registryCredential: {id, name}` matching REST while keeping `owner` REST-only and passing `TestMCPResultConformance`.
- Backend (`go test ./internal/apps/... ./internal/api/...`), operator (`make manifests test lint`), and dashboard (`yarn lint && yarn test`) suites pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (Persistent Disks & Snapshots Render parity) 2026-12-06; absorbs `w34-routine/099`, `125`, `290`, and `497` (archived to [`w34-routine/done/099.md`](../../w34-routine/done/099.md), [`w34-routine/done/125.md`](../../w34-routine/done/125.md), [`w34-routine/done/290.md`](../../w34-routine/done/290.md), [`w34-routine/done/497.md`](../../w34-routine/done/497.md)).
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`), cross-surface API contract parity (`docs/ADR006-bex-api.md`), and persistent-volume data-integrity protection during snapshot restores.
- **Expected outcome:** Unnormalized mount paths can no longer bypass platform mount guards to strand billed disks in K8s admission; no-op disk patches stop polluting `updatedAt` and audit/event feeds; disk updates and Blueprint syncs can no longer silently cancel an active snapshot restore; MCP service responses match REST and Render's pinned MCP result contract for `serviceDetails.disk.id` and `registryCredential`.
- **Why now:** All four defects are verified live on `main` (including the `RestoreSnapshot` clobber race that reproduces `w6/089`'s data-corruption vector and the CRD/validation bypass that creates unschedulable paid disks).
- **Open recommendation (not user sign-off):** For `t002`, the brainstorm proposal recommends treating empty `{}` and unchanged `UpdateDisk` patches (including `sizeGB == currentSizeGB`) as an idempotent no-op returning `200 diskView(disk)` with zero writes/events (per `w34-routine/125` and `AGENTS.md` rule never to park parity work on an optional decision). Render's OpenAPI prose for `PATCH /v1/disks/{diskId}` says *"new size must be greater than the current size"* without an uncaptured live wire test proving whether `sizeGB == currentSizeGB` returns `400` or `200`; if future live Render capture proves `400`, tighten equal-`sizeGB` rejection as a follow-up.
- **Render parity task:** Included (`t005`) because this milestone changes REST, GraphQL, MCP, Blueprint, CRD, and Dashboard customer-facing behavior.
