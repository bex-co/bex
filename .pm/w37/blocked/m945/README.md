# w37 · m945 — A call naming one workspace and a resource in another gets Render's answer, not not-found

**Worker:** worker37 **Goal:** an MCP call that names one workspace and a resource the caller can see in another is told so in Render's words, so the agent asks instead of concluding the resource does not exist. **Status:** blocked (pin must carry `80958ef674`, then t003's live check on production; t001, t002, t004–t006 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Look up a named resource's own workspace before the tool runs](done/t001.md) — **DONE** | 60m | w37/m943/t002 |
| t002 | [Answer Render's sentence when the workspaces differ](done/t002.md) — **DONE** | 45m | t001 |
| t003 | [ADR018 row and live check on production](t003.md) | 30m | t002 |
| t004 | [Render parity](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 45m | t004 |
| t007 | [Closeout](t007.md) | 15m | t006 |

## Definition of done

1. On production, a member of two workspaces calling a tool with `workspaceId` of one and a `serviceId`, `postgresId`, `keyValueId`, `blueprintId` or `resourceId` of the other gets Render's "resource belongs to workspace …" sentence. Amended 2026-12-10: dev-37 cannot exist (`scripts/dev-env.sh` takes N from 1 to 10, and the worker host has no kind, kubectl or helm), so the walk runs on production as the QA user, as w37/m943's and w37/m944's did.
2. A caller who cannot view the resource still gets not-found, and a non-member of the named workspace still gets forbidden. Amended 2026-12-10 under Render parity first: Render's `Resolve` checks the resource before the named workspace, so a non-member of the named workspace who names a resource it can view in its own workspace gets the sentence instead of forbidden, which names nothing about the workspace it cannot reach (`TestMCPResourceCheckRunsBeforeTheNamedWorkspaceLookup`).
3. ADR018 records the rule and `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** /pm-brainstorm one aspect of render parity for w37 (the MCP server's workspace and access contract), 2026-12-09, item 3. `render-oss/render-mcp-server` `pkg/validate/workspace.go` and `pkg/workspace/tools.go` `validateResourceWorkspace`; bex's not-found (`lego/backend/internal/projects/named_workspace_test.go:33`).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../../docs/ADR006-bex-api.md) (one Core, three adapters; the MCP adapter tracks Render's official server) and the MCP column of [ADR018](../../../../docs/ADR018-render-parity.md).
- **Expected outcome:** an agent that names the wrong workspace is told to confirm with the user, instead of concluding the resource is gone and perhaps recreating it elsewhere.
- **Why now:** it shares w37/m943's code path (`mcpBindCallWorkspace`), so it lands right after it; no ledger row records the difference or a sign-off.
- **Render parity:** included (MCP).
