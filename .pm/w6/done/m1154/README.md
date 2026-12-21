# w6 · m1154 — bex's MCP create tools take Render's `rootDir` and `healthCheckPath`, at render-mcp-server `3e2c98c`

**Worker:** worker6 **Goal:** bex's `create_web_service`, `create_static_site` and `create_cron_job` take the arguments Render's MCP server added on 2026-12-14, check them as Render does and in Render's words, and the tools pin records upstream's `main` at `3e2c98c`. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Re-capture the MCP tools pin at `3e2c98c` and record #317 and #318 — **DONE** | 20m | — |
| [t002](done/t002.md) | `rootDir` on the three create tools, trimmed and refused in Render's words when blank or absolute — **DONE** | 40m | t001 |
| [t003](done/t003.md) | `healthCheckPath` on `create_web_service`, refused in Render's words unless it starts with `/` — **DONE** | 25m | t001 |
| [t004](done/t004.md) | Record #317's repository-access hint as matched in substance, with a test per create tool — **DONE** | 25m | t001 |
| [t005](done/t005.md) | Re-read Render's `mcp-server` docs page and update its row — **DONE** | 20m | — |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

## Definition of done

- `bash scripts/render-mcp-drift.sh` exits 0, and `cd lego/backend && go test ./internal/api/ -run 'TestMCPParity|TestRenderMCP|TestScopeMatrix'` passes.
- On production, in `bex-canary`:
  - MCP `create_web_service` with `rootDir: "backend"` and `healthCheckPath: "/healthz"` creates a service (disposable) whose REST read returns `rootDir` `backend` and `healthCheckPath` `/healthz`;
  - `create_static_site` and `create_cron_job` take `rootDir` the same way;
  - `rootDir: " /backend"`, `rootDir: "  "`, `healthCheckPath: ""` and `healthCheckPath: "healthz"` are each refused with Render's sentence, and nothing is created.
- `bash scripts/render-docs-drift.sh check` no longer names `mcp-server`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-14 (Render's official clients at their 2026-12-14 releases), item 2. The user had it verified against `origin/main` `20761f1827` and filed it ("verify if they are valid, if yes, then /pm them to w6").
  - **Render:** `render-oss/render-mcp-server` after the pin's `5a70a99`:
    - #318 (`01fc094`, 2026-12-14), "Add `rootDir` and `healthCheckPath` to the service create tools". `rootDir` on all three tools is trimmed and then refused when blank or starting with `/`: "rootDir must be a subdirectory path relative to the repository root, for example 'backend'; got %q. Omit it to use the repository root". `healthCheckPath` on `create_web_service` must start with `/`, and an empty one is refused: "healthCheckPath must start with '/', for example '/healthz'; got %q. Omit it to create the service without a health check". Both are checked before the API call. The descriptions of `dockerfilePath` and `dockerContext` now say they are relative to `rootDir`.
    - #317 (`1ffa7b3`, 2026-12-14), "Name Git credentials in repository access errors". It appends a hint to API 400s saying "could not be accessed" or "invalid or unfetchable", pointing at Git Deployment Credentials in Account Settings.
    - The rest (`3e2c98c` and five more) are dependency bumps.
  - **The drift job on 2026-12-14:** `changed=[create_cron_job create_static_site create_web_service]` against `lego/backend/internal/api/openapi/render-mcp-tools.json`.
  - **Render's docs:** `render.com/docs/mcp-server` changed (hash `0da4f24a4f32` → `bce0c27e9ff9`). w1/m1124 t006 noticed this and filed nothing.
  - **bex at `20761f1827`:** the three tools (`lego/backend/internal/apps/mcp.go`) have no `rootDir` or `healthCheckPath`, although REST create takes both (`lego/backend/internal/apps/rest.go:123`, `:156`). bex's repository refusals already say how to fix them: "repository is not accessible through this workspace's GitHub connections or as public Git; connect its owner and grant repository access, or use a public repository" (`lego/backend/internal/github/service.go:1340`).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); ADR018's MCP column and its rule that a tool sharing Render's name with other arguments is Divergent (`mcpAcceptedDivergences`, `lego/backend/internal/api/mcp_parity.go`).
- **Expected outcome:** an agent that sets up a monorepo service or a health check through Render's MCP tools gets the same result on bex.
- **Why now:** the weekly `render-mcp` and `render-docs` jobs fail on 2026-12-14's upstream until this lands.
- **Render parity task included (t006):** the MCP tools change. REST and GraphQL already take both fields.

## Results (2026-12-20)

- **Most of it had shipped through [w2/m1157](../../../w2/done/m1157/README.md)** (`6e0d65c984`, 2026-12-15), filed from a parallel brainstorm the same day: the pin at `63c7760`, both arguments with Render's checks and sentences, #317's hint, the ADR018 lines and the `mcp-server` hash. t001, t004 and t005 closed on that evidence, re-checked here.
- **What was left, and is fixed here (t003):** Render reads `healthCheckPath` before `name` and the workspace, but bex judged it only once both were settled. A caller with several workspaces and none selected got the no-workspace sentence, and a call with no `name` got `required parameter not present: name`, where Render answers the `healthCheckPath` sentence. `mcpReadBeforeWorkspace` now lists it after `region`, and the SDK-refusal translator answers it ahead of `name`.
- **Tests added (t002, t008):** the order rows in `TestMCPNoWorkspaceRefusesArgumentsInRendersOrder`, and `TestMCPCreateDockerPathsResolveUnderTrimmedRootDir`.
- **Production (t006):** every definition-of-done call ran in `bex-canary` on 2026-12-21 04:13–04:15Z: the creates read back `rootDir` `backend` and `healthCheckPath` `/healthz` over REST and GraphQL, the eight refusals answered Render's sentences and created nothing, and the four disposable services were deleted and read `404`.
- **The `mcp-server` row (t005)** now names an owner for each of the page's claims.
