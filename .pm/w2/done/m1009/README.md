# w2 · m1009 — Sandbox lists check and return cursors on every surface as REST does, and Key Value's `suspended` reads a list as Postgres's does

**Worker:** worker2 **Goal:** A malformed or wrong-kind cursor is refused by MCP `list_sandbox_groups`, `list_sandbox_images` and `list_sandbox_snapshots` and GraphQL `sandboxGroups`, `sandboxImages` and `sandboxSnapshots` as REST refuses it, never answered with `[]`. Those MCP tools and `list_agent_sessions` return the cursor for the next page. `GET /v1/key-value` and `/v1/redis` read `?suspended=` as a comma or repeated list like `GET /v1/postgres`, and the list census holds bex's query extensions to that rule. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | MCP and GraphQL sandbox group, image and snapshot lists check the cursor as REST does — **DONE** | 30m | — |
| [t002](done/t002.md) | MCP list tools that take a cursor return the next one — **DONE** | 40m | t001 |
| [t003](done/t003.md) | `GET /v1/key-value` and `/v1/redis` read `suspended` as a list — **DONE** | 20m | — |
| [t004](done/t004.md) | The list census holds bex's query extensions to the arity of Render's same-named filter — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t002, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~3h40m**.

## Definition of done

1. On dev-2, `cursor=not-a-cursor` and a cursor of another id kind are refused by MCP `list_sandbox_groups`, `list_sandbox_images` and `list_sandbox_snapshots` and GraphQL `sandboxGroups`, `sandboxImages` and `sandboxSnapshots` as REST refuses them (`invalid_cursor`); none answers `[]`.
2. Those three MCP tools and `list_agent_sessions` with `limit: 1` return a `cursor`; passing it back returns the next item with no repeat, and the last page returns none.
3. `GET /v1/key-value?suspended=suspended,not_suspended` and `?suspended=suspended&suspended=not_suspended` return both kinds, as `GET /v1/postgres` does, on `/v1/key-value` and `/v1/redis`; `?suspended=bogus` stays 400.
4. With t003 reverted, `TestListOperationsConsumeAdmittedQueries` fails. `go test ./...` in `lego/backend` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-10), item 2, filed by `/pm them to w2`, reshaped at filing. Absorbs [w34-routine/104](../../../w34-routine/done/104.md), [118](../../../w34-routine/done/118.md) and [207](../../../w34-routine/done/207.md); each carries a 2026-12-10 scope note.
- **Correction at filing:** the proposal called Key Value's comma `suspended` a Render wire gap and asked the census to probe arity. Neither holds: Render's pinned `list-key-value` and `list-redis` declare no `suspended` (only `list-postgres` does: array, `form`, `explode: false`), bex admits it as an extension (`renderQueryExtensions`, `lego/backend/internal/api/render_openapi.go:239-242`, w5/060), and the census already requires `core.QueryList` for every Render-declared `explode=false` array (`list_query_contract_test.go:161-172`). t003 is bex's consistency with its sibling lists, and t004 extends the census to extensions.
- **Verified in code:** `validateListCursor` (`lego/backend/internal/sandbox/groups.go:265`) runs only from REST's `sandboxListQueryChecks` (`render_openapi.go:1380`); MCP `list_sandbox_groups` passes `in.Cursor` straight to `ListGroups` and returns `{sandboxGroups}` with no cursor (`sandbox/groups_surfaces.go:210,237`); the image, snapshot and agent-session results are the same shape.
- **Render:** the pinned OpenAPI's `list-sandbox-groups`, `list-sandbox-builds` and `list-sandbox-snapshots` take `cursor` and return each item with its `cursor`. Render's MCP server has no sandbox tools; bex's sandbox MCP tools and `list_agent_sessions` are bex's own, and agent sessions take Devin as the reference.
- **ADR018:** [List-query census](../../../../docs/ADR018/account-deletion.md) (`TestListOperationsConsumeAdmittedQueries`).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR006](../../../../docs/ADR006-bex-api.md), one Core and three adapters.
- **Expected outcome:** an agent that pages sandbox groups or sessions on MCP gets every page, and a mistyped cursor is an error rather than an empty list; Key Value's list filter reads like its siblings'.
- **Why now:** the three notes have waited unscheduled since 2026-11-26; w2/m1012's census needs every list to page and refuse alike first.
- **Render parity task:** included (t005). REST, GraphQL and MCP change; Devin is the reference for `list_agent_sessions`.
