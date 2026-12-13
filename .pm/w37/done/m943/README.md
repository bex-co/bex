# w37 · m943 — An MCP call with no `workspaceId` refuses to guess among several workspaces, as Render's does

**Worker:** worker37 **Goal:** an MCP call that names no workspace runs only when the caller can reach exactly one; otherwise it gets Render's `no workspace selected` and changes nothing. **Status:** done (t001–t003, t005–t007 on 2026-12-10; t004's live check on production pin `74e0dd66cd07` on 2026-12-11)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record Render's workspace resolver at render-mcp-server 11c519d](done/t001.md) — **DONE** | 30m | — |
| t002 | [Refuse a no-workspace MCP call from a caller with several workspaces](done/t002.md) — **DONE** | 75m | t001 |
| t003 | [Move bex's own callers and docs off the default workspace](done/t003.md) — **DONE** | 60m | t002 |
| t004 | [Live check on production](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 15m | t007 |

## Definition of done

1. On production, an OAuth or session MCP caller with two workspaces calling `list_services` (and any other workspace-scoped tool Render's server refuses) with no `workspaceId` gets Render's `ErrNoWorkspace` text verbatim and nothing runs; naming `workspaceId` is served. Two amendments, 2026-12-10. dev-37 cannot exist (`scripts/dev-env.sh` takes N from 1 to 10, and the worker host has no kind, kubectl or helm), so the walk runs on production. Render's seven tools that never read the workspace run without one, as on Render ([t001](done/t001.md)).
2. A caller with one workspace (every API key) is served with or without `workspaceId`, and the sole workspace is never stored.
3. ADR006, the ADR018 identity row, the MCP pin notes and the skills pack describe this rule, and `go test ./...` passes in `lego/backend` and `lego/cli`.

## Source + Goal linkage

- **Source:** /pm-brainstorm one aspect of render parity for w37 (the MCP server's workspace and access contract), 2026-12-09, item 1. `render-oss/render-mcp-server` #285 (`2824801`) and `pkg/config/config.go:21`; bex's `resolveWorkspace` (`lego/backend/internal/core/base.go:897`).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../../docs/ADR006-bex-api.md) (one Core, three adapters; the MCP adapter tracks Render's official server) and the MCP column of [ADR018](../../../../docs/ADR018-render-parity.md).
- **Expected outcome:** an agent connected over OAuth to a multi-workspace account asks which workspace to use, as Render's server makes it, instead of acting in the oldest one.
- **Why now:** Render made the sole-workspace fallback unconditional on 2026-12-07 and kept the refusal for several workspaces; the `render-mcp` drift job has been red since 2026-12-09 (w6/251) and compares only tool arguments, so it would not see this anyway. w4/m629 is making Claude Code, Codex and Cursor connect over OAuth, which are exactly the multi-workspace callers this affects. The ledger calls it "Matched" and has no sign-off for the difference.
- **Render parity:** included (MCP; REST and GraphQL unchanged by design).
- **Sequence:** before w37/m945, w37/003 and w37/m946, which change the same `mcpBindCallWorkspace`; Render's text names `select_workspace`, which w37/m946 serves (if the user instead signs off that divergence, drop that sentence and record why in ADR018).

## Unblock (2026-12-11, verified finding)

- **Affected:** t004, t008. **Source:** verified evidence, `/loopx w37` worker.
- **Finding:** the gate cleared by itself. The newest pin on `origin/main`, `74e0dd66cd07` (`0e35b5e5bf`), carries `4332df2922` (`git merge-base --is-ancestor 4332df2922 74e0dd66cd07` succeeds), and production's `bex-api` (2/2) runs that pin's image digest. The pin also carries the later work on the same binding (w37/m945 `80958ef674`, w37/m946 `93a07db542`, w37/m971 `ba570958b9`, w37/003 `66f903ed4c`), and `main` has not changed the no-workspace rule since, so t004 checks what `main` does now. w37/008 (`9d63f655f3`, `get_metrics` naming a workspace) is not yet in the pin and is not on this path.
- **Next:** t004's live check on production as the QA user, then close. Nothing is needed from the user.

## Live check (t004, 2026-12-11, production pin `74e0dd66cd07`)

On `https://api.bex.co`, as the QA user's Kratos session (it reaches four workspaces: `bex`, `tian-personal`, `bex-canary` and one more) and as an API key bound to `bex-canary`, minted for the run and revoked (`204`) afterwards. No MCP session (`Mcp-Session-Id`) was sent, so no `select_workspace` selection was in play.

- **Session, no `workspaceId`:** `list_services` answers `200` with `isError: true` and Render's sentence, byte-equal to `ErrNoWorkspace` in `render-mcp-server` `pkg/config/config.go` at `11c519d` and at upstream `main` `cec23e4` (2026-12-10). So do `list_postgres_instances`, `list_key_value`, `list_env_groups`, `list_projects` and `get_selected_workspace`, and `list_agent_sessions` on `/mcp/cloud-agents`.
- **Nothing runs:** `create_env_group` named `qa-20261211-m943-6e6bd5` with no `workspaceId` answers the sentence, and REST `/v1/env-groups` holds no group of that name in any of the four workspaces.
- **Session, each `workspaceId` named:** `list_services` is served in `bex` (13 services), `tian-personal` (1) and `bex-canary`, each listing only services whose `ownerId` is the named workspace. `list_agent_sessions` naming `bex-canary` on `/mcp/cloud-agents` is served.
- **Render's workspace-free tools, no `workspaceId`:** `get_service`, `list_deploys` and `list_events` on `bex-canary`'s `hello-go` (`srv-dbkq3hdhhjfs73eiahe0`) are served, and `get_service` reads back `ownerId` `tea-daif693dqjvc73e7as3g`. `list_workspaces` is served (4).
- **One-workspace key:** `list_services` with no `workspaceId` lists the same 3 `bex-canary` services as naming it and as REST `/v1/services` with the key. `list_postgres_instances` with none is served (`No Postgres instances found`), `list_workspaces` lists 1, and `list_agent_sessions` on `/mcp/cloud-agents` is served with and without `workspaceId`.
- **Not seen from outside:** that the sole workspace is never stored. A key's calls cannot show it on production; `TestMCPServesASoleWorkspaceCaller` and the api package's sole-workspace tests pin it ([t007](done/t007.md)).
- **Definition of done item 3:** ADR006, the ADR018 identity row, the MCP pin notes and the skills pack carry the rule since t001 and t003, and `test (backend)` and `test (bex CLI)` passed on `main` at `b68890cc17`.
- **Upstream since `11c519d`:** #292 (`394b927`) infers the workspace from a named resource for read-only tools behind `resource-workspace`; that is [w37/023](../../done/023.md).
- The key is revoked and the session logged out. Nothing else was created.
