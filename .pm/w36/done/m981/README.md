# w36 · m981 — Key Value's MCP writes answer Render's Key Value object, and a concurrent write retries instead of answering 500

**Worker:** worker36 **Goal:** Every MCP tool that changes a Key Value answers the same Render Key Value object `get_key_value` answers, and a write that races another one retries or answers a named conflict instead of `500 internal error`, as Postgres's do since w36/m842 and m843. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Key Value's MCP mutation tools answer `renderKeyValue`, as its get and create tools do](done/t001.md) — **DONE** | 30m | — |
| t002 | [A Key Value write retries an optimistic-lock conflict instead of answering 500](done/t002.md) — **DONE** | 45m | — |
| t003 | [Live check on dev-36](done/t003.md) — **DONE** | 30m | t001, t002 |
| t004 | [Render parity](done/t004.md) — **DONE** | 20m | t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 15m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 30m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 15m | t006 |

## Definition of done

1. On `dev-36`, `suspend_keyvalue`, `resume_keyvalue`, `enable_keyvalue_internal_auth` and `update_key_value` each answer `owner` and `options {maxmemoryPolicy, persistenceMode}`, field for field what `get_key_value` answers for the same store.
2. Two concurrent setting changes to one Key Value, made through REST, GraphQL or MCP, both land, or one answers a named conflict; neither answers `500 internal error`.
3. `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w37` (round 3: Managed Key Value), 2026-12-10, filed to w36 at the user's request, item 1, verified against `origin/main@bf34fb3ac4` the same day. Absorbs the Key Value slices of w34-routine/145 and 329. [w36/m843](../../done/m843/README.md) t002 took 145's Postgres slice and [w36/m842](../../done/m842/README.md) t005 took 329's; both notes' 2026-12-07 scope notes say so. Each carries a 2026-12-10 scope note.
- **Verified in code:** `suspend_keyvalue`, `enable_keyvalue_internal_auth`, `resume_keyvalue` and `update_key_value` return the flat `KeyValueView` (`lego/backend/internal/keyvalue/mcp.go:194-230`: `ownerId`, top-level `maxmemoryPolicy`/`persistenceMode`). `get_key_value` and `create_key_value` return `renderKeyValue` (`:151,163`, w4/m378), so one store changes shape between calls. `patchKeyValueLocked` (`keyvalue/service.go:1600`) and the `EnableInternalAuth` (`:936`) and `setSuspended` (`:965`) writes pass a Kubernetes `409 Conflict` up, which `core.IsPublicError` redacts to `500 "internal error"` on every surface. Postgres retries through `retryDatabaseOptimisticPatch` (`postgres/service.go:2599`).
- **Render:** Render's Key Value object (`owner`, `options`) is what Render's REST and its MCP `get_key_value` and `create_key_value` answer. bex's own mutation tools are extensions, but [ADR006](../../../../docs/ADR006-bex-api.md) (one Core, three adapters) asks one shape per resource. A 500 for a routine race is not a Render answer.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); ADR006; the Key Value row of [ADR018](../../../../docs/ADR018/other-datastores-storage.md).
- **Expected outcome:** An agent that reads a Key Value after changing it sees one schema, and concurrent dashboard and API edits no longer surface `internal error`.
- **Why now:** The Postgres halves were fixed on 2026-12-07 (w36/m842, m843), so the Key Value halves are the only places left with these defects, and the Postgres fix is the template.
- **Render parity:** Included: MCP Key Value tools, and REST and GraphQL Key Value writes.

## Outcome

- **2026-12-11:** `update_key_value` (dry run included), `suspend_keyvalue`, `resume_keyvalue` and `enable_keyvalue_internal_auth` answer `renderKeyValue` through `mcpKeyValue`, the renderer `get_key_value` and REST use. `EnableInternalAuth` and `setSuspended` send a merge patch of their one field, so a status or setting write between their read and write no longer fails them. Setting changes and the five project and environment placement writes retry a lost optimistic-lock patch on a fresh read (`patchKeyValueRetrying`, three attempts) and then answer a named `409` on REST, GraphQL and MCP. Definition of done item 3 holds: `go test ./...` passes in `lego/backend`. `TestMCPKeyValueMutationToolsAnswerGetsDetail`, `TestKeyValueLifecycleWritesLandBesideAConcurrentWrite`, `TestKeyValueOptimisticWritesRetryAConflict` and `TestKeyValueSettingConflictAnswersConflictOnEverySurface` show items 1 and 2 in-process.
- **2026-12-11, live on production (pin `d78ccf58f0d6`, which carries `99436a6519`), as the QA user in `bex-canary` with a run-minted key (revoked after the run):**
  - **Item 1 holds.** On a disposable free Key Value (`red-dce0mhabuk7s73c6gl7g`, `qa-20261211-7ba3de-kv`, disposable), `update_key_value` (`maxmemoryPolicy: noeviction`, `rndr-id 6043cae1-1e18-9881`), `suspend_keyvalue` (`68ad454b-97b9-1c2d`), `resume_keyvalue` (`3b38acb8-e36f-adda`) and `enable_keyvalue_internal_auth` (`bb6e5d1a-4089-bc1f`) each answered `owner` and `options {maxmemoryPolicy, persistenceMode}`, with no `ownerId` and no top-level settings, and equalled the following `get_key_value` (`1dce0c6b-da16-8e58`, `5221a3d8-6559-4a1c`, `686f59b2-5a9d-5b05`, `e2b78c2d-c36e-92b1`) field for field, `updatedAt` included. A dry-run `update_key_value` (`d7c7047b-9575-421e`) answered the same keys and wrote nothing.
  - **Item 2 holds.** Five rounds of a REST `PATCH /v1/key-value/{id}` rename, an MCP `update_key_value` `maxmemoryPolicy` change and a GraphQL `setKeyValueMaxmemoryPolicy` to another policy, sent at once on the same store: all 15 writes answered success (round 1: REST `23c213f7-cae4-fdba`, MCP `bf4b2fef-07c5-ba04`, GraphQL `ac279aff-4209-cf24`), none `500` or `internal error`. After each round the store read back the round's name and one of the two policies written. w34-routine/329's sequence on a second disposable free Key Value (`red-dce0nav5dvns739btms0`, `qa-20261211-7ba3de-kv2`, disposable; the workspace holds one free store): `suspend_keyvalue` (`15e858b8-8417-a7ad`), then `resume_keyvalue` (`cd3e1a83-3031-c90b`) straight into `enable_keyvalue_internal_auth` (`a8170e97-b8d3-e768`) while the store restarted (`config_restart`): both answered success, and `get_key_value` (`5a287d92-ec73-9038`) read `internalAuth: true`, `not_suspended`.
  - **Cleanup.** Both stores were deleted with REST `DELETE` (`204`), and each detail read answered `404` (`e8f3d6f6-6d95-19df`, `fb91492e-5b27-d304`).

## Unblock record (2026-12-11)

- **Affected:** w36/m981 t003, t007.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images to d78ccf58f0d6` on `origin/main` carries `99436a6519` (`git merge-base --is-ancestor 99436a6519 d78ccf58f0d6` succeeds), so the `pin must carry` gate holds.
- **Next:** t003's live check on production as the QA user in `bex-canary`, as t003 describes, then t007 closes out and closes w34-routine/145 and 329.
