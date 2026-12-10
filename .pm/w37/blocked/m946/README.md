# w37 · m946 — `select_workspace` and `get_selected_workspace` hold an MCP session's workspace, as Render's do

**Worker:** worker37 **Goal:** a Render-trained agent that selects a workspace for its session, as Render's server and its own `no workspace selected` text tell it to, keeps that workspace on whichever bex-api replica answers. **Status:** blocked (pin must carry `93a07db542`, then t004's live check on production; t001–t003 and t005–t007 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Design record: session state across bex-api replicas](done/t001.md) — **DONE** | 60m | w37/m943/t002 |
| t002 | [Issue and honor Mcp-Session-Id across replicas](done/t002.md) — **DONE** | 120m | t001 |
| t003 | [Serve select_workspace and get_selected_workspace](done/t003.md) — **DONE** | 90m | t002 |
| t004 | [Live check across two replicas on production](t004.md) | 45m | t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t008 | [Closeout](t008.md) | 15m | t007 |

## Definition of done

1. `select_workspace` and `get_selected_workspace` are served with Render's arguments and results, and `TestMCPParity*` pass with neither in `mcpKnownUpstreamOnly`.
2. In one MCP session on dev-37 with two bex-api replicas, a selected workspace is used by every call that names none, until the session expires. Amended 2026-12-10: dev-37 cannot exist (`scripts/dev-env.sh` takes N from 1 to 10, and the worker host has no kind, kubectl or helm), so the walk runs on production, which runs two bex-api replicas, as the QA user, as w37/m943's to m945's did. The expiry, 24 hours after the selection's last use, is pinned by `TestMCPSelectionSurvivesReplicasPG` (two replicas over real Postgres) rather than waited for.
3. ADR006 and ADR018 describe the session store and no longer record the tools as declined; `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** /pm-brainstorm one aspect of render parity for w37 (the MCP server's workspace and access contract), 2026-12-09, item 5. `render-oss/render-mcp-server` README and `pkg/workspace/tools.go`; `mcpKnownUpstreamOnly` (`lego/backend/internal/api/mcp_parity.go:113`); production evidence in w37/003 (was w34-routine/550).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../../docs/ADR006-bex-api.md) (one Core, three adapters; the MCP adapter tracks Render's official server) and the MCP column of [ADR018](../../../../docs/ADR018-render-parity.md).
- **Expected outcome:** agents and MCP hosts that rely on session state work against bex as they do against Render.
- **Why now:** after w37/m943, bex returns Render's `no workspace selected`, whose last sentence points at `select_workspace`; the w1/m55 removal has no sign-off in ADR018.
- **Render parity:** included (MCP).
- **Open decision (recommendation, not a user sign-off):** building the tools is `/pm-brainstorm`'s recommendation under [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and AGENTS.md's rule against parking parity work on an optional decision; the user has not signed off either way. Render's README calls session-based selection deprecated and scheduled for removal, so if the drift job later reports the tools removed upstream, remove them here too. Declining them now is a divergence that stands only with the user's sign-off recorded in `docs/ADR018/identity-workspaces-account.md`; w37/m943's text then drops its `select_workspace` sentence.

## Evidence

- **Local, 2026-12-10 (worktree at `04b39d74c5` plus this milestone):** `go test ./internal/api/ ./internal/workspaces/` and the CLI's `./internal/skills/...` pass; with `scripts/backend-test-deps.sh` up, `TestMCPSessionWorkspacePG`, `TestAccountDeletion*PG` and `TestMCPSelectionSurvivesReplicasPG` pass. The last runs two `NewServer` replicas behind a load balancer that alternates every request over one Postgres: the go-sdk client's `initialize` got an `mcp-session-<uuid>`, `list_services` with no `workspaceId` answered `no workspace selected`, `select_workspace` stored the second workspace in one row, four rounds of `list_services` and `get_selected_workspace` answered it on both replicas, a sessionless `list_services` naming the first workspace was served as before, and with the row past its expiry `list_services` answered `no workspace selected` again.
- **Decisions under ADR008 (not signed off by the user):** both tools are served, as Render still serves them; the MCP server speaks only the protocol versions before 2026-07-28, as Render's HTTP server does, so a sessionless-protocol client falls back to `initialize` and gets a session; `list_workspaces` selects a sole listed workspace and takes Render's `readOnlyHint: false`; a selection is checked as a named workspace; a sessionless request keeps being served, and `select_workspace` there answers Render's `cannot persist workspace without a session`.
