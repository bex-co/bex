# w37 · m943 — An MCP call with no `workspaceId` refuses to guess among several workspaces, as Render's does

**Worker:** worker37 **Goal:** an MCP call that names no workspace runs only when the caller can reach exactly one; otherwise it gets Render's `no workspace selected` and changes nothing. **Status:** blocked (pin must carry `4332df2922`, then t004's live check on production; t001–t003, t005–t007 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record Render's workspace resolver at render-mcp-server 11c519d](done/t001.md) — **DONE** | 30m | — |
| t002 | [Refuse a no-workspace MCP call from a caller with several workspaces](done/t002.md) — **DONE** | 75m | t001 |
| t003 | [Move bex's own callers and docs off the default workspace](done/t003.md) — **DONE** | 60m | t002 |
| t004 | [Live check on production](t004.md) | 30m | t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t008 | [Closeout](t008.md) | 15m | t007 |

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
