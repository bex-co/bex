# w6 · m1165 — A REST list refuses a cursor it never issued as Render's does: `invalid cursor: "<v>"`

**Worker:** worker6 **Goal:** every list answers a `cursor` it could not have issued as Render's does: 400 `invalid cursor: "<v>"`, judged where Render judges it, and a cursor another list issued with that Render list's own answer. GraphQL and MCP refuse the same value in the same sentence, and every cursor bex issues keeps paging. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Every REST list issues an opaque cursor, and the gate refuses one no list issued with `invalid cursor: "<v>"`, in Render's order — **DONE** | 2h30m | — |
| [t002](done/t002.md) | A cursor another list issued answers as Render's list answers it, and another parent's cursor pages from its position — **DONE** | 2h | t001 |
| [t003](done/t003.md) | GraphQL and MCP refuse a cursor their list never issued in REST's sentence — **DONE** | 1h30m | t001 |
| [t004](done/t004.md) | The sandbox lists answer Render's cursor sentences — **DONE** | 45m | t001 |
| [t005](done/t005.md) | Render parity — **DONE** | 45m | t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, about 8h45m**.

## Definition of done

- Every pinned list operation that declares `cursor` and that bex serves has one recorded answer (t001's table), and a test fails on one that has none.
- Through the composed server, each of those lists outside the sandbox family answers a cursor no bex list issued with 400 `invalid cursor: "<v>"`. That covers junk (`zzz`, `!!not-a-cursor`), a bare id, an env var's key, a domain name, and a cursor bex issued with one character changed or cut short. The value is repeated only when it is made of `core.IDCharacters` ([ADR006](../../../../docs/ADR006-bex-api.md) § A refusal names the field), and the sentence is `invalid cursor` otherwise. A blank `?cursor=` is absent, and only the first `cursor` counts.
- The cursor is judged after an undeclared parameter and a time filter that does not parse, and before an enum filter, `ownerId`, `limit` and the lookup of the list's parent, as the read below gives.
- A cursor bex issued for another list answers with t002's recorded answer for the list it is sent to: `not found`, the named `not found: <kind>: <id>`, `[]` or `invalid cursor`. A cursor a service's deploys or events issued for another service pages from its position.
- GraphQL and MCP answer a value none of their lists issues with REST's sentence. The census `TestListFiltersMeanTheSameOnEverySurface` refuses its `cursor malformed` case on every surface.
- The sandbox and execution lists answer `invalid cursor: "<v>"` with no code, and `invalid cursor` for another list's cursor. The sandbox group, build and snapshot lists answer `invalid cursor "<v>"` with `code: invalid_cursor`.
- Every cursor bex issues still pages on REST, through the pinned Render CLI and `bex` among others, and on GraphQL and MCP, where the dashboard, the mobile app and agents read them.
- A test through the composed server pins each answer and fails with its change reverted.
- [ADR018 api-contract.md](../../../../docs/ADR018/api-contract.md) records the read and the rule in a row of its own. The sandbox lists' row in [render-operation-omissions.md](../../../../docs/ADR018/render-operation-omissions.md) no longer lists the malformed cursor as open.

## Render's answers, as the promoting worker read them

Read 2026-12-24, live and read-only, with the reference account's Render CLI login (`api.render.com/v1`). The account's own ids and names are left out.

- **Render's cursor.** Each row's `cursor` is base64url text, 32 characters on services and owners. It decodes to 24 bytes: eight that Render checks, then sixteen that name the row, which a cross-list 404 below repeats as the row's id. A cursor with one of the eight flipped or the sixteen changed is refused, so a client cannot make one up.
- **Malformed, on every list.** `cursor=zzz` answers 400 `invalid cursor: "zzz"` on 35 lists outside the sandbox family. They are services, Postgres, Key Value, `/redis`, env groups, projects, environments, owners, blueprints, disks, registry credentials, webhooks, notification overrides, the log stream list, and an owner's and an organization's audit logs. Then a service's deploys, events, env vars, secret files, custom domains and jobs, and a static site's headers and routes. Then build sources and a build source's builds and env vars, a blueprint's syncs, a webhook's events, workflows, workflow versions, tasks, task runs, flows and flow runs. On `/services` the same sentence answers:
  - `YWJj` (`abc` in base64), `!!not-a-cursor`, ` zzz`, `"q"`, `✓`, `a\nb`, and 300 `a`s;
  - a bare service id;
  - a real cursor with one checked byte flipped, cut short by a byte, or with its last character changed;
  - the standard base64 spelling (`+`, `/`) of a cursor that holds `-` or `_`.

  Render repeats the value between plain quotes, unescaped (`invalid cursor: ""q""`). A cursor with `=` padding added still pages. A cursor with one byte flipped is refused on services, Postgres, projects, owners, the audit logs, deploys and events: the seven lists that held a row to take one from.

- **Blank and repeated.** `?cursor=` is absent (the first page). Only the first value counts: `cursor=&cursor=zzz` answers the first page, and `cursor=zzz&cursor=` the refusal.
- **Order.** On services, deploys, events and the audit logs, an undeclared parameter (`invalid filter parameter: bogus is not a valid field`) and a time filter that does not parse (`createdBefore=yesterday`, `startTime=yesterday`) are judged before the cursor. These come after it:
  - an enum filter (`type=bogus`, a deploy's `status=bogus`);
  - `ownerId=tea-bogus`;
  - `limit` (`0`, `101` or `abc`, in either order);
  - the parent's lookup: a missing service's deploys, a missing owner's audit logs, a missing blueprint's syncs, a missing webhook's events, a missing build source's builds and env vars, and a missing project's environments.
- **A cursor another list issued.** An owner row's cursor was sent to each list, and a service row's cursor to `/owners`. Render's answer depends on the list:
  - 404 `not found`: services, registry credentials, a service's deploys, env vars and secret files, and build sources.
  - 404 naming the id the cursor carries: env groups `not found: env group: <id>`, owners `not found: owner not found: <id>`, custom domains `not found: custom domain: <id>`, and jobs `not found: job: <id>`.
  - 200 `[]`: Postgres, Key Value, `/redis`, projects, blueprints, disks, webhooks, notification overrides, the log stream list, a service's events, workflows, tasks and task runs.
  - 400 `invalid cursor`, without the value: a static site's headers and routes.
  - 500 `internal server error`: an owner's audit logs and workflow versions.
- **Another parent's cursor on the same list.** A second web service's deploy cursor sent to the first's deploys, and its event cursor sent to the first's events, each answer 200 with a page of 20.
- **The sandbox family.**
  - `/sandboxes` and a sandbox's `/execs` (asked of a missing sandbox, judged first) answer `invalid cursor: "<v>"` with no code. `/sandboxes` answers an owner's cursor `invalid cursor`, without the value.
  - The group list and a group's `/builds` and `/snapshots` answer `invalid cursor "<v>"` with `code: invalid_cursor`, for `zzz`, `!!x`, an owner's cursor and a bare group id alike.
- **MCP.** None of the 58 tools in Render's pinned MCP server takes a `cursor` (`lego/backend/internal/api/openapi/render-mcp-tools.json`), so every MCP tool that takes one is bex's own and answers REST's sentence (ADR006 § MCP argument refusals).

## bex today

- Most lists' cursor is the row's id (`core.Page`, `lego/backend/internal/core/pagination.go`, and the store's keyset reads). An id, or any string, that names no row reads as the empty tail.
- A service's and a build source's env vars and secret files use the key or the file name as the cursor (`lego/backend/internal/secrets/rest.go`), and a service's custom domains the domain name (`lego/backend/internal/apps/domains.go`). `zzz` is a cursor bex issues on those lists.
- A service's events, the webhook list and a webhook's events carry a keyset (`core.EncodeKeysetCursor`). They refuse a cursor that does not decode with `malformed cursor` (`core.DecodeKeysetCursor`, `lego/backend/internal/core/cursor.go`).
- The sandbox group, build and snapshot lists refuse a cursor that is not an id of their kind with `invalid_cursor` and `cursor is not one this list issued; they look like <prefix>-…` (`sandbox.checkListCursor`). The snapshot list refuses a well-formed one that names no snapshot. The sandbox and execution lists page from any cursor.
- The census records `cursor malformed` as admitted (`filterCases`, `lego/backend/internal/api/list_filter_census_test.go`).

## Source + Goal linkage

- **Source:** inbox note [w6/376](../376.md), filed by the w6/361 worker on 2026-12-23. `/loopx w6` promoted it on 2026-12-24 after the read above. Render refuses every cursor it did not issue, a bare id included, and answers another list's cursor list by list. bex's cursors are ids, keys, names and keysets, three of them refused in their own words and the rest paged from. Matching Render takes an opaque cursor on about 35 REST lists, the cross-list answers, their GraphQL and MCP twins and the sandbox family's sentences: more than one task.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). bex-api's REST surface is Render's API ([ADR006](../../../../docs/ADR006-bex-api.md)). A client that pages with a stale or foreign cursor reads a refusal on Render and an empty or wrong page on bex, which looks like the end of the list.
- **Expected outcome:** a client written against Render's API (the Render CLI, an SDK, Terraform, a script) gets the same answer from bex for a cursor bex never issued as from Render. The cursors bex issues keep paging on every surface.
- **Why now:** w6/361 and w6/m1164 put `limit` in Render's words and left the cursor, which Render judges before the limit, as the last refusal of a list's paging that bex does not match. Render parity is included because the change touches REST, GraphQL and MCP. The dashboard and the mobile app only echo the cursors they are given, which t005 checks.
