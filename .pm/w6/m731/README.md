# w6 · m731 — A recovering Postgres reads `recovery_in_progress`, and a failed recovery reads `recovery_failed`

**Worker:** worker6 **Goal:** a point-in-time recovery's new database reads Render's statuses — `recovery_in_progress` while it restores, then `creating`, then `available` — and a restore that fails reads `recovery_failed` with a reason instead of `creating` forever, on REST, GraphQL, MCP and the dashboard. **Status:** todo (t001–t003 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The operator tells a restore from a first create, and a failed restore from a slow one](done/t001.md) — **DONE** | 1h30m | — |
| t002 | [`dbStatus` reads `recovery_in_progress`, `creating`, `available` or `recovery_failed`](done/t002.md) — **DONE** | 45m | t001 |
| t003 | [The dashboard shows both statuses](done/t003.md) — **DONE** | 1h | t002 |
| t004 | [Live check: a PITR walks the three statuses, and a failing restore reads `recovery_failed`](t004.md) | 45m | t003 |
| t005 | [Render parity](t005.md) | 30m | t004 |
| t006 | [Simplify](t006.md) | 20m | t005 |
| t007 | [Test coverage](t007.md) | 45m | t005 |
| t008 | [Closeout](t008.md) | 10m | t006, t007 |

## Definition of done

- A point-in-time recovery (REST `POST /v1/postgres/{id}/recovery`, GraphQL `recoverDatabase`, MCP `recover_postgres`) reads `recovery_in_progress` while it restores, then `creating`, then `available`, on REST, GraphQL, MCP and the dashboard (dev-6 if its stack has a backup store, else production in a disposable QA workspace).
- A recovery whose restore fails reads `recovery_failed` with a reason within t001's bound, and can be deleted; it never stays `creating`.
- Status filters accept both values; ADR009 and ADR018 record the behavior.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-11-30 (Managed Postgres storage and recovery, read at `767930bf76`, re-verified at `18692bcc19`), item 3, filed by `/pmx them all to w6`.
- **Render** ([postgresql-backups](https://render.com/docs/postgresql-backups), read 2026-11-30): "the recovery instance's status will advance from Recovery In Progress to Creating and then to Available when it's ready to accept connections." The page says nothing of a failed recovery; Render's pinned `databaseStatus` enum carries `recovery_failed`.
- **bex today:** a recovery reads `creating` from start to finish (`core.DatastoreNotReadyStatus`); the only recovery failure the operator names is "no backup store", which reads `unavailable` (`database_controller.go:1209`); a restore that fails inside CloudNativePG is not detected, so the database reads `creating` forever. Neither value appears in `lego/` or `dashboard/src` outside the pinned OpenAPI copy.
- **Related:** [w31/313](../../w31/313.md) refuses a mismatched major version at request time; this milestone covers every failure a request cannot foresee.
- **Recommendation, not a user decision:** the bounded wait before `recovery_failed` (t001), since Render does not say when it gives up.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); ADR009's backup and recovery section.
- **Expected outcome:** an owner watching a restore sees it progress, and a broken restore says so instead of spinning.
- **Why now:** w31/313's live repro already produced a recovery stuck in `creating`; any other restore failure does the same today.
- **Render parity:** included — `status` on REST, GraphQL and MCP, and the dashboard's status badges.
