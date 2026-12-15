# w2 · m1157 — Render's MCP server of 2026-12-14: the create tools check `rootDir` and `healthCheckPath` as Render's do, and the changelog has its row

**Worker:** worker2 **Goal:** bex's MCP pin is render-mcp-server main at or after `01fc094`; `create_web_service`, `create_static_site` and `create_cron_job` refuse a blank or absolute `rootDir` and an empty or relative `healthCheckPath` in Render's words; their repository-access refusals name the fix; and Render's 2026-12-14 changelog entry has its row. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Re-capture the MCP pin at render-mcp-server main](done/t001.md) — **DONE** | 30m | — |
| t002 | [The create tools refuse `rootDir` and `healthCheckPath` as Render's server does](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [A repository-access refusal on an MCP create names the fix, as Render's #317 does](done/t003.md) — **DONE** | 30m | t001 |
| t004 | [Ledger rows for Render's MCP changes and the 2026-12-14 changelog entry](done/t004.md) — **DONE** | 20m | t002, t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 40m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~4h**.

## Definition of done

1. `bash scripts/render-mcp-drift.sh` passes against render-mcp-server main on the day this ships.
2. Over MCP, `create_web_service` with `healthCheckPath` `""` or `"healthz"`, and any of the three create tools with `rootDir` `""`, `"   "` or `" /backend"`, are refused with Render's texts and create nothing; `rootDir: " backend "` creates a service whose `rootDir` reads `backend`.
3. A repository-access refusal from `create_web_service`, `create_static_site`, `create_cron_job` and `create_blueprint` names the branch and file check and the workspace's GitHub connection.
4. `bash scripts/render-changelog-drift.sh` passes with a row for Render's 2026-12-14 entry.
5. `go test ./...` in `lego/backend` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-14), item 2, filed by `/pm them for w2`. render-mcp-server `01fc094` (#318) and `1ffa7b3` (#317), both 2026-12-14; render.com/changelog, 2026-12-14.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR094](../../../../docs/ADR094-coding-agent-mcp.md); the MCP column of [ADR018](../../../../docs/ADR018-render-parity.md), where a Superset tool's upstream arguments are the contract.
- **Expected outcome:** an agent following Render's tool descriptions gets the same refusal from bex for the same bad argument, and the retry advice it is given works on bex.
- **Why now:** #318 adds argument names, so the scheduled `render-mcp` job fails from its next run; and Render now refuses an empty `healthCheckPath` that bex silently turns into a TCP check.
- **Render parity task included** (t005): MCP changes; REST, GraphQL and the dashboard do not.
- **Not here:** the REST OpenAPI (w2/m1156); `query_render_postgres` certificate verification ([w3-routine/192](../../../w3-routine/blocked/192.md)); stable egress (w21/m616).

## Results (2026-12-15)

- **Pin:** `render-mcp-tools.json` and `render-mcp-results.json` re-captured at render-mcp-server `63c7760` (2026-12-15), 58 tools; `bash scripts/render-mcp-drift.sh` passes. Both hashes updated.
- **Render comparison (`pkg/service/tools.go`, `01fc094`):** `rootDir` is trimmed and refused when empty or starting with `/`, in Render's sentence; `healthCheckPath` present and not starting with `/` (`""` included) is refused in Render's sentence. Covered over MCP by `TestMCPCreateToolsRefuseRootDirAsRenderDoes` and `TestMCPCreateWebServiceRefusesHealthCheckPathAsRenderDoes` (`lego/backend/internal/apps/mcp_create_rootdir_healthcheck_test.go`). Order: `healthCheckPath` before the workspace as Render reads it, so it runs ahead of a call naming none; `rootDir` after authorization, like every argument Render reads after the workspace.
- **Render comparison (`pkg/client/client.go`, `1ffa7b3`):** the four create tools append the repository-access advice, naming the workspace's GitHub connection and the bex GitHub app instead of Git Deployment Credentials (`#GIT-WORKSPACE-OWNED`); `TestMCPServiceCreatesNameTheFixForARepositoryTheWorkspaceCannotRead` and `TestMCPCreateBlueprintNamesTheFixForARepositoryBranchOrFileItCannotRead`.
- **Ledger:** the 2026-12-14 changelog row already existed (partial, pointing at the Read-only SQL query row and w21/m616) and `bash scripts/render-changelog-drift.sh` passes; `docs/ADR018/surface-pins-and-corrections.md` has the lines for #317, #318 and the dependency bumps; the `mcp-server` row of `docs/render-artifacts/docs-pages.md` is re-read and re-hashed.
- **Not driven on dev-2:** the walk over `/mcp` on a dev stack was replaced by the in-process MCP tests above, which drive the real tool registration. REST and GraphQL creates are unchanged (their own suites, and `TestCreateWireFieldsReachTheRequest`, pass). `render-docs-drift.sh` still reports six other changed pages (Workflows and `postgresql-upgrading`), outside this milestone.
