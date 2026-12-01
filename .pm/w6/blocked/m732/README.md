# w6 · m732 — Restore to a new database offers Render's choices: no lower plan than the source, and Copy Existing Settings

**Worker:** worker6 **Goal:** a recovery refuses a plan below the source database's on REST, GraphQL and MCP, as Render's API does, and the dashboard's restore dialog asks Render's "Copy Existing Settings?" question, where No opens Customize Recovery with a plan no lower than the source's and an environment. **Status:** blocked (t001–t003 and t005–t007 done and shipped in `10341bee7d`; t004's production check waits for a pin carrying it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record Render's restore dialog and plan floor; choose the tier order](done/t001.md) — **DONE** | 30m | — |
| t002 | [Recover refuses a plan below the source's](done/t002.md) — **DONE** | 45m | t001 |
| t003 | [The dashboard's restore sends a plan and an environment](done/t003.md) — **DONE** | 30m | — |
| t004 | [The restore dialog asks Copy Existing Settings, and No opens Customize Recovery](t004.md) | 1h15m | t002, t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t008 | [Closeout](t008.md) | 10m | t006, t007 |

## Definition of done

- REST `POST /v1/postgres/{id}/recovery`, GraphQL `recoverDatabase` and MCP `recover_postgres` answer 400 naming the lowest allowed plan for a plan below the source's, before any write; the source's plan, a higher one, or none is accepted.
- On dev-6, the Restore database dialog asks Copy Existing Settings: Yes restores with the source's plan and environment; No shows Customize Recovery, which lists only plans at or above the source's and the workspace's environments, and the recovery lands with the choice. 8 locales.
- `m68_recovery_gates_test.go` no longer expects a `basic-256mb` → `free` recovery to succeed; ADR009 and ADR018 record the floor and the dialog.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-11-30 (Managed Postgres storage and recovery, read at `767930bf76`, re-verified at `18692bcc19`), item 4, filed by `/pmx them all to w6`. The proposal merged the backend floor into this milestone, because the dialog's plan picker needs it.
- **Render** ([postgresql-backups](https://render.com/docs/postgresql-backups), read 2026-11-30): No offers "a different compute plan, Datadog API key, and/or project", then "click Customize Recovery"; the allow list is always copied. Pinned OpenAPI, `recover-postgres` `plan`: "Cannot be a lower tier plan than the original database."
- **bex today:** `Recover` accepts any catalog plan (`lego/backend/internal/postgres/recovery.go:519-531`) and a test asserts a `basic-256mb` → `free` recovery succeeds; the dashboard's dialog sends only a name and a time (`use-recovery.ts:89`), and its GraphQL operation lacks `environmentId`.
- **Recommendation, not a user decision:** order plans by monthly price (t001), since Render does not define tier.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)); ADR009's recovery section.
- **Expected outcome:** a restore can no longer land on a smaller plan than its source, and a dashboard user can choose a bigger plan or another environment as on Render.
- **Why now:** w31/313's live repro shows the API already creates `free` copies of paid databases; m731 touches the same recovery flow, so both land on one fresh understanding of it.
- **Render parity:** included — the recovery verb on REST, GraphQL and MCP, and the dashboard's restore dialog.
