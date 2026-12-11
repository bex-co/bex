# w37 · m945 — A call naming one workspace and a resource in another gets Render's answer, not not-found

**Worker:** worker37 **Goal:** an MCP call that names one workspace and a resource the caller can see in another is told so in Render's words, so the agent asks instead of concluding the resource does not exist. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Look up a named resource's own workspace before the tool runs](done/t001.md) — **DONE** | 60m | w37/m943/t002 |
| t002 | [Answer Render's sentence when the workspaces differ](done/t002.md) — **DONE** | 45m | t001 |
| t003 | [ADR018 row and live check on production](done/t003.md) — **DONE** | 30m | t002 |
| t004 | [Render parity](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 45m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 15m | t006 |

## Definition of done

1. On production, a member of two workspaces calling a tool with `workspaceId` of one and a `serviceId`, `postgresId`, `keyValueId`, `blueprintId` or `resourceId` of the other gets Render's "resource belongs to workspace …" sentence. Amended 2026-12-10: dev-37 cannot exist (`scripts/dev-env.sh` takes N from 1 to 10, and the worker host has no kind, kubectl or helm), so the walk runs on production as the QA user, as w37/m943's and w37/m944's did.
2. A caller who cannot view the resource still gets not-found, and a non-member of the named workspace still gets forbidden. Amended 2026-12-10 under Render parity first: Render's `Resolve` checks the resource before the named workspace, so a non-member of the named workspace who names a resource it can view in its own workspace gets the sentence instead of forbidden, which names nothing about the workspace it cannot reach (`TestMCPResourceCheckRunsBeforeTheNamedWorkspaceLookup`).
3. ADR018 records the rule and `go test ./...` passes in `lego/backend`.

## Unblock (2026-12-11, verified finding)

- **Affected:** t003, t007. **Source:** verified evidence, `/loopx w37` worker.
- **Finding:** the gate cleared by itself. The newest pin on `origin/main`, `74e0dd66cd07` (`0e35b5e5bf`), carries `80958ef674` (`git merge-base --is-ancestor 80958ef674 74e0dd66cd07` succeeds), and production's `bex-api` (2/2) runs that pin's image digest (`sha256:ba3c1c47…`). The pin also carries the later work on the same binding, w37/m946 (`93a07db542`, MCP sessions) and w37/m971 (`ba570958b9`), but not w37/008 (`9d63f655f3`, `get_metrics` naming a workspace and a `resourceId` nothing the caller can view). Since the pin, `main` has changed `mcp_workspace.go` only by w37/008, which leaves a viewable resource in another workspace on this path's sentence, so t003 checks what `main` does now for that case.
- **Next:** t003's live check on production as the QA user, then close. Nothing is needed from the user.

## Live check (t003, 2026-12-11, production pin `74e0dd66cd07`)

On `https://api.bex.co/mcp`, as the QA user's Kratos session, which reaches four workspaces (`bex`, `tian-personal`, `bex-canary` and one more), with an explicit `workspaceId` on every call and no `Mcp-Session-Id`, so no `select_workspace` selection was in play. The service is `bex-canary`'s `hello-go` (`srv-dbkq3hdhhjfs73eiahe0`).

- **Another workspace named:** `get_service` and `list_deploys` with `serviceId` `srv-dbkq3hdhhjfs73eiahe0`, and `get_metrics` with it as `resourceId` (`metricTypes: ["cpu_usage"]`), each naming `tian-personal` (`tea-da2isimlm39c739m4ofg`), answer `200` with `isError: true` and Render's `validate.WorkspaceMatches` sentence verbatim: "resource belongs to workspace tea-daif693dqjvc73e7as3g, but this tool call targets workspace tea-da2isimlm39c739m4ofg. Ask the user to confirm the intended workspace before retrying with the matching `workspaceId`".
- **The service's own workspace named:** the same three calls naming `bex-canary` (`tea-daif693dqjvc73e7as3g`) are served: the service with `ownerId` `bex-canary`, its deploys (the newest `live`), and its `cpu_usage` series.
- **`keyValueId` too:** `get_key_value` on `bex-canary`'s Key Value `qa-20261110-81b5-kv` (`red-dbpf5q5me2kc73f2l0og`) naming `tian-personal` answers the same sentence, and naming `bex-canary` is served. Neither QA workspace holds a Postgres or a Blueprint, so `postgresId` and `blueprintId` stay with `mcp_resource_workspace_test.go`; nothing was created for them.
- **Definition of done item 2:** a `srv-` id no service has (`srv-d0000000000000000000`) answers `NOT_FOUND: not found` from `get_service` naming `tian-personal` and from `list_deploys` naming `bex-canary`. Naming the placeholder workspace `tea-aaaaaaaaaaaaaaaaaaaa`, of which the QA user is no member, that id answers `cannot access workspace tea-aaaaaaaaaaaaaaaaaaaa: forbidden`, while `hello-go`'s id answers the sentence, as Render's `Resolve` orders them. `get_metrics` naming `bex-canary` and the unknown id answers `NOT_FOUND: not found` on this pin; `main` answers Render's `resource <id> was not found` there since w37/008 (`9d63f655f3`), which the pin does not carry yet.
- **Definition of done item 3:** ADR006, the ADR018 identity row and the w1/m55 pin notes record the rule since t002; `test (backend)` passed on `main` at `d1012d94a2`, which carries `80958ef674`, and the `internal/api` resource-workspace tests pass locally on `main` at `d1ec74aaa7` (the real-Postgres one skips without its database).
- The session is logged out and its jar removed. Nothing was created.

## Source + Goal linkage

- **Source:** /pm-brainstorm one aspect of render parity for w37 (the MCP server's workspace and access contract), 2026-12-09, item 3. `render-oss/render-mcp-server` `pkg/validate/workspace.go` and `pkg/workspace/tools.go` `validateResourceWorkspace`; bex's not-found (`lego/backend/internal/projects/named_workspace_test.go:33`).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../../docs/ADR006-bex-api.md) (one Core, three adapters; the MCP adapter tracks Render's official server) and the MCP column of [ADR018](../../../../docs/ADR018-render-parity.md).
- **Expected outcome:** an agent that names the wrong workspace is told to confirm with the user, instead of concluding the resource is gone and perhaps recreating it elsewhere.
- **Why now:** it shares w37/m943's code path (`mcpBindCallWorkspace`), so it lands right after it; no ledger row records the difference or a sign-off.
- **Render parity:** included (MCP).
