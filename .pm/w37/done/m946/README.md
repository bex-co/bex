# w37 · m946 — `select_workspace` and `get_selected_workspace` hold an MCP session's workspace, as Render's do

**Worker:** worker37 **Goal:** a Render-trained agent that selects a workspace for its session, as Render's server and its own `no workspace selected` text tell it to, keeps that workspace on whichever bex-api replica answers. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Design record: session state across bex-api replicas](done/t001.md) — **DONE** | 60m | w37/m943/t002 |
| t002 | [Issue and honor Mcp-Session-Id across replicas](done/t002.md) — **DONE** | 120m | t001 |
| t003 | [Serve select_workspace and get_selected_workspace](done/t003.md) — **DONE** | 90m | t002 |
| t004 | [Live check across two replicas on production](done/t004.md) — **DONE** | 45m | t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 15m | t007 |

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

## Unblock (2026-12-11, verified finding)

- **Affected:** t004, t008. **Source:** verified evidence, `/loopx w37` worker.
- **Finding:** the gate cleared by itself. The newest pin on `origin/main`, `74e0dd66cd07` (`0e35b5e5bf`), carries `93a07db542` (`git merge-base --is-ancestor 93a07db542 74e0dd66cd07` succeeds), and both of production's `bex-api` pods (2/2) run that pin's image digest (`sha256:ba3c1c47…`). The pin also carries w37/m971 (`ba570958b9`), not w37/008 (`9d63f655f3`); since the pin, `main` has changed `mcp_session.go` not at all and `mcp_workspace.go` only by w37/008, which touches `get_metrics` naming a workspace, not the session path.
- **Next:** t004's live check on production as the QA user, then close. Nothing is needed from the user.

## Live check (t004, 2026-12-11, production pin `74e0dd66cd07`)

On `https://api.bex.co/mcp`, as the QA user's Kratos session (four workspaces, so a call naming none has no sole workspace to fall back on), protocol `2025-06-18`. The client kept the `Mcp-Session-Id` that `initialize` answered and sent it on every later request; the session's first calls shared one kept-alive HTTPS connection, the reconnect opened another. The walk ran twice (10:02Z and 10:06Z) with the same answers. For the second, each `bex-api` pod's `bex_api_mcp_tool_duration_seconds_count` (read through `kubectl port-forward` to `:8091/metrics` before and after) rose by exactly the walk's calls, which places them on both replicas.

- **One session:** `initialize` answered `200` with `Mcp-Session-Id: mcp-session-e1c88c19-b3be-4c8e-9698-1d57c99dbdfb` (`mcp-session-<uuid>`). With it, `list_services` and `get_selected_workspace` with no `workspaceId` answered Render's `no workspace selected …` sentence with `isError: true`. `select_workspace` with `ownerID` `bex-canary` (`tea-daif693dqjvc73e7as3g`) answered `Workspace tea-daif693dqjvc73e7as3g selected`. Then six `list_services` with no `workspaceId` each listed `bex-canary`'s three services (`hello-go` first, every `ownerId` `tea-daif693dqjvc73e7as3g`), and `get_selected_workspace` answered `The currently selected workspace is: tea-daif693dqjvc73e7as3g`.
- **Across both replicas:** pod `…-dprnm` served `select_workspace` and pod `…-twrhl` did not, yet `…-twrhl` served seven of the ten selected `list_services` and two of the six `get_selected_workspace` answers naming `bex-canary` (`…-dprnm` the other three and four). The selection one replica wrote is the one the other read.
- **Reconnect:** on a new connection, with the same id and no `initialize`, four rounds of `list_services` and `get_selected_workspace` answered the same services and `The currently selected workspace is: tea-daif693dqjvc73e7as3g`.
- **New session:** a second `initialize` answered a different id (`mcp-session-90d261b9-…`); in it `list_services` and `get_selected_workspace` answered `no workspace selected …` with `isError: true`, while the first id on the same connection still answered its selection.
- **Malformed id:** a `tools/call` carrying `Mcp-Session-Id: abc` answered `404` `Invalid session ID`.
- **Definition of done items 1 and 3:** `select_workspace` and `get_selected_workspace` are absent from `mcpKnownUpstreamOnly` (`lego/backend/internal/api/mcp_parity.go`), whose comment records their return; ADR006 (`Selected, on MCP`) and `docs/ADR018/surface-pins-and-corrections.md` (`MCP session selection`) describe the session store. `test (backend)` passed on `main` at `cd55505aa0`, which carries `93a07db542`, and `TestMCPParity*` with the session and selection tests pass locally on `main` at `b681a3cc9b` (the real-Postgres `TestMCPSelectionSurvivesReplicasPG` skips without its database; it passed on 2026-12-10 with `scripts/backend-test-deps.sh`, as recorded under Evidence).
- Nothing was created: each walk's selection is a session row that lapses 24 hours after its last use. The QA session is logged out and its jar removed.
