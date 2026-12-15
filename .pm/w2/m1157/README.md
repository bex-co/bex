# w2 · m1157 — Render's MCP server of 2026-12-14: the create tools check `rootDir` and `healthCheckPath` as Render's do, and the changelog has its row

**Worker:** worker2 **Goal:** bex's MCP pin is render-mcp-server main at or after `01fc094`; `create_web_service`, `create_static_site` and `create_cron_job` refuse a blank or absolute `rootDir` and an empty or relative `healthCheckPath` in Render's words; their repository-access refusals name the fix; and Render's 2026-12-14 changelog entry has its row. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Re-capture the MCP pin at render-mcp-server main](t001.md) | 30m | — |
| t002 | [The create tools refuse `rootDir` and `healthCheckPath` as Render's server does](t002.md) | 1h | t001 |
| t003 | [A repository-access refusal on an MCP create names the fix, as Render's #317 does](t003.md) | 30m | t001 |
| t004 | [Ledger rows for Render's MCP changes and the 2026-12-14 changelog entry](t004.md) | 20m | t002, t003 |
| t005 | [Render parity](t005.md) | 30m | t004 |
| t006 | [Simplify](t006.md) | 20m | t005 |
| t007 | [Test coverage](t007.md) | 40m | t005 |
| t008 | [Closeout](t008.md) | 10m | t006, t007 |

Total: **8 tasks, ~4h**.

## Definition of done

1. `bash scripts/render-mcp-drift.sh` passes against render-mcp-server main on the day this ships.
2. Over MCP, `create_web_service` with `healthCheckPath` `""` or `"healthz"`, and any of the three create tools with `rootDir` `""`, `"   "` or `" /backend"`, are refused with Render's texts and create nothing; `rootDir: " backend "` creates a service whose `rootDir` reads `backend`.
3. A repository-access refusal from `create_web_service`, `create_static_site`, `create_cron_job` and `create_blueprint` names the branch and file check and the workspace's GitHub connection.
4. `bash scripts/render-changelog-drift.sh` passes with a row for Render's 2026-12-14 entry.
5. `go test ./...` in `lego/backend` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-14), item 2, filed by `/pm them for w2`. render-mcp-server `01fc094` (#318) and `1ffa7b3` (#317), both 2026-12-14; render.com/changelog, 2026-12-14.
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR094](../../../docs/ADR094-coding-agent-mcp.md); the MCP column of [ADR018](../../../docs/ADR018-render-parity.md), where a Superset tool's upstream arguments are the contract.
- **Expected outcome:** an agent following Render's tool descriptions gets the same refusal from bex for the same bad argument, and the retry advice it is given works on bex.
- **Why now:** #318 adds argument names, so the scheduled `render-mcp` job fails from its next run; and Render now refuses an empty `healthCheckPath` that bex silently turns into a TCP check.
- **Render parity task included** (t005): MCP changes; REST, GraphQL and the dashboard do not.
- **Not here:** the REST OpenAPI (w2/m1156); `query_render_postgres` certificate verification ([w3-routine/192](../../w3-routine/blocked/192.md)); stable egress (w21/m616).
