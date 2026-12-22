# w35 · m823 — Protected-environment Admin enforcement, authorization ordering, and `serverActions` / dashboard gating for persistent disks

**Worker:** worker35 **Goal:** Enforce workspace-Admin protection, authz-before-fetch/validation ordering, nil-`Spec.Disk` safety, and `serverActions`-driven dashboard gating across every persistent-disk and disk-snapshot surface. **Status:** done

## Tasks (in order)

| id   | title                                                                                                           | est | depends_on |
| ---- | --------------------------------------------------------------------------------------------------------------- | --- | ---------- |
| t001 | Enforce `requireUnprotected` in `AddDisk`, `DeleteDisk`, and `RestoreDiskSnapshot` and guard nil `a.Spec.Disk` — **DONE** | 45m | —          |
| t002 | Close `authorizeDisk` missing-ID existence oracle and `GET /v1/disks` pre-authz validation — **DONE**           | 45m | —          |
| t003 | Project disk action capabilities (`serverActions`) for attach, update, delete, and snapshot restore — **DONE**  | 45m | t001       |
| t004 | Gate dashboard Disk tab controls on `serverActions` and surface protected-environment Admin hints — **DONE**    | 45m | t003       |
| t005 | Render parity — **DONE**                                                                                        | 20m | t002, t004 |
| t006 | Simplify — **DONE**                                                                                             | 20m | t005       |
| t007 | Test coverage — **DONE**                                                                                        | 30m | t005       |
| t008 | Closeout — **DONE**                                                                                             | 15m | t006, t007 |

## Definition of done

- Non-Admin Developers in a protected environment receive `403 PROTECTED_ENVIRONMENT_ADMIN_REQUIRED` (zero Postgres/CR mutations) on `AddDisk`, `DeleteDisk`, and `RestoreDiskSnapshot` across REST, GraphQL, and MCP, while workspace Admins succeed; `RestoreDiskSnapshot` never panics when `a.Spec.Disk == nil`.
- Unauthorized or unprivileged callers probing nonexistent `dsk-…` IDs receive `403 FORBIDDEN` + denied audit row (never `404`), and `GET /v1/disks` authorizes the workspace/service before parsing `createdBefore`/`createdAfter`/`updatedBefore`/`updatedAfter`.
- `apps/actioncaps.go` projects explicit disk capabilities (`attach` / `update` / `delete` / `restoreSnapshot`) reflecting workspace role + protected-environment status, and the dashboard Disk tab gates its controls from `serverActions` (matching Render's protected-environment Admin gating) with clear disabled tooltips/copy.
- Backend and dashboard test suites (`go test ./internal/apps/... ./internal/api/...`, `yarn lint && yarn test`) pass with regression tests covering protected environments, nil `Spec.Disk`, missing-ID authz, pre-authz ordering, and `serverActions` UI gating.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` (Persistent Disks & Snapshots Render parity) 2026-12-06; absorbs `w34-routine/124` (archived to [`w34-routine/done/124.md`](../../../w34-routine/done/124.md)) and the disk portions of [`w34-routine/182.md`](../../../w34-routine/done/182.md) and [`w34-routine/218.md`](../../../w34-routine/done/218.md); Render parity references [`docs/ADR032-environments.md`](../../../../docs/ADR032-environments.md), [`docs/ADR018/other-datastores-storage.md`](../../../../docs/ADR018/other-datastores-storage.md).
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) and tenant security/authorization consistency across REST, GraphQL, MCP, and Dashboard (`docs/ADR006-bex-api.md`, `docs/ADR032-environments.md`).
- **Expected outcome:** Protected-environment services cannot have persistent volumes attached, deleted, or wiped by non-Admin Developers; missing disk IDs no longer leak existence via `404`-vs-`403`; the dashboard disables restricted disk actions up front instead of failing only after click.
- **Why now:** Blocker-severity data-loss & authz bypass (`w34-routine/124`), nil-pointer panic in `RestoreDiskSnapshot`, and existence oracle (`w34-routine/218` disk slice) are live on `main` across all three API surfaces.
- **Render parity task:** Included (`t005`) because this milestone changes REST, GraphQL, MCP, and Dashboard customer-facing behavior on persistent disks.
