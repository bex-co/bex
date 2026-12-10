# w37 · m944 — `query_render_postgres` honors the database's IP allowlist, as Render's does

**Worker:** worker37 **Goal:** MCP `query_render_postgres` refuses a database its owner closed to external connections, and names the addresses an allowlist misses, in Render's words. **Status:** blocked (pin must carry `7416104012`, then t004's live check on production; t001–t003, t005–t007 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Record Render's allowlist behaviour for query_render_postgres](done/t001.md) — **DONE** | 30m | — |
| t002 | [Refuse a database whose allowlist is empty](done/t002.md) — **DONE** | 60m | t001 |
| t003 | [Name the egress addresses the allowlist misses](done/t003.md) — **DONE** | 75m | t002 |
| t004 | [Live check on production](t004.md) | 30m | t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t008 | [Closeout](t008.md) | 15m | t007 |

## Definition of done

1. On production, `query_render_postgres` on a private database (served `ipAllowList: []`) answers Render's refusal and runs no SQL; on a database whose allowlist holds `0.0.0.0/0` it answers rows. Amended 2026-12-10: dev-37 cannot exist (`scripts/dev-env.sh` takes N from 1 to 10, and the worker host has no kind, kubectl or helm), so the walk runs on production, as w37/m943's does; the same three answers already pass against a real PostgreSQL (`TestMCPQueryAllowlistIntegration`).
2. With `BEX_MCP_EGRESS_IPS` set, an allowlist that misses a listed address is refused with Render's connection-failure text naming the missing blocks; a malformed value stops startup.
3. The ADR018 Read-only SQL query row records Render's behaviour at `ac41a6c` and any residual with its trigger; `go test ./...` passes in `lego/backend`.

## Source + Goal linkage

- **Source:** /pm-brainstorm one aspect of render parity for w37 (the MCP server's workspace and access contract), 2026-12-09, item 2. `render-oss/render-mcp-server` #301 (`ac41a6c`, 2026-12-08): `pkg/postgres/egress.go`, `pkg/postgres/tools.go`; bex's internal connection (`lego/backend/internal/postgres/query.go:143`).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../../docs/ADR006-bex-api.md) (one Core, three adapters; the MCP adapter tracks Render's official server) and the MCP column of [ADR018](../../../../docs/ADR018-render-parity.md); `query_render_postgres` is one of Render's tools that bex serves under its own name.
- **Expected outcome:** an agent cannot read a database through bex's MCP that its owner closed to external connections, as on Render, and is told what to allow when it needs to.
- **Why now:** Render changed this tool on 2026-12-08, unseen by the `render-mcp` drift job (red since 2026-12-09, w6/251, and it compares only tool arguments). Today bex bypasses the allowlist, which the owner set expecting Render's behaviour.
- **Render parity:** included (MCP).
- **Behaviour change:** MCP queries on private databases start failing. Keeping bex's current behaviour would be a divergence that stands only with the user's sign-off recorded in `docs/ADR018/managed-postgres.md`.
