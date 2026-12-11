# w36 · m981 — Key Value's MCP writes answer Render's Key Value object, and a concurrent write retries instead of answering 500

**Worker:** worker36 **Goal:** Every MCP tool that changes a Key Value answers the same Render Key Value object `get_key_value` answers, and a write that races another one retries or answers a named conflict instead of `500 internal error`, as Postgres's do since w36/m842 and m843. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Key Value's MCP mutation tools answer `renderKeyValue`, as its get and create tools do](t001.md) | 30m | — |
| t002 | [A Key Value write retries an optimistic-lock conflict instead of answering 500](t002.md) | 45m | — |
| t003 | [Live check on dev-36](t003.md) | 30m | t001, t002 |
| t004 | [Render parity](t004.md) | 20m | t003 |
| t005 | [Simplify](t005.md) | 15m | t004 |
| t006 | [Test coverage](t006.md) | 30m | t004 |
| t007 | [Closeout](t007.md) | 15m | t006 |

## Definition of done

1. On `dev-36`, `suspend_keyvalue`, `resume_keyvalue`, `enable_keyvalue_internal_auth` and `update_key_value` each answer `owner` and `options {maxmemoryPolicy, persistenceMode}`, field for field what `get_key_value` answers for the same store.
2. Two concurrent setting changes to one Key Value, made through REST, GraphQL or MCP, both land, or one answers a named conflict; neither answers `500 internal error`.
3. `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w37` (round 3: Managed Key Value), 2026-12-10, filed to w36 at the user's request, item 1, verified against `origin/main@bf34fb3ac4` the same day. Absorbs the Key Value slices of w34-routine/145 and 329. [w36/m843](../done/m843/README.md) t002 took 145's Postgres slice and [w36/m842](../done/m842/README.md) t005 took 329's; both notes' 2026-12-07 scope notes say so. Each carries a 2026-12-10 scope note.
- **Verified in code:** `suspend_keyvalue`, `enable_keyvalue_internal_auth`, `resume_keyvalue` and `update_key_value` return the flat `KeyValueView` (`lego/backend/internal/keyvalue/mcp.go:194-230`: `ownerId`, top-level `maxmemoryPolicy`/`persistenceMode`). `get_key_value` and `create_key_value` return `renderKeyValue` (`:151,163`, w4/m378), so one store changes shape between calls. `patchKeyValueLocked` (`keyvalue/service.go:1600`) and the `EnableInternalAuth` (`:936`) and `setSuspended` (`:965`) writes pass a Kubernetes `409 Conflict` up, which `core.IsPublicError` redacts to `500 "internal error"` on every surface. Postgres retries through `retryDatabaseOptimisticPatch` (`postgres/service.go:2599`).
- **Render:** Render's Key Value object (`owner`, `options`) is what Render's REST and its MCP `get_key_value` and `create_key_value` answer. bex's own mutation tools are extensions, but [ADR006](../../../docs/ADR006-bex-api.md) (one Core, three adapters) asks one shape per resource. A 500 for a routine race is not a Render answer.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first); ADR006; the Key Value row of [ADR018](../../../docs/ADR018/other-datastores-storage.md).
- **Expected outcome:** An agent that reads a Key Value after changing it sees one schema, and concurrent dashboard and API edits no longer surface `internal error`.
- **Why now:** The Postgres halves were fixed on 2026-12-07 (w36/m842, m843), so the Key Value halves are the only places left with these defects, and the Postgres fix is the template.
- **Render parity:** Included: MCP Key Value tools, and REST and GraphQL Key Value writes.
