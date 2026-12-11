# w37 · m971 — With no workspace selected, an MCP call's invalid argument is refused in Render's order

**Worker:** worker37 **Goal:** A caller with several workspaces who names no `workspaceId` reads, for a call with an invalid argument, what Render's handler answers first. That is the argument's refusal where Render reads the argument before the workspace, and the `no workspace selected` sentence where Render reads the workspace first, worded as each Render handler words it. A valid call still reads the sentence, and nothing runs. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Refuse after the arguments Render reads before the workspace](done/t001.md) — **DONE** | 1h30m | — |
| t002 | [Run the handler checks Render makes before it reads the workspace](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [Word the refusal as Render's `get_metrics` and `update_blueprint` do](done/t003.md) — **DONE** | 20m | t001 |
| t004 | [Render parity](done/t004.md) — **DONE** | 30m | t002, t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 30m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 10m | t006 |

Total: **7 tasks, ~4h30m**.

## Definition of done

1. For each of the 22 tools in the table below, consider a call from a two-workspace caller with no `workspaceId` and no session selection. An invalid argument Render reads before the workspace gets Render's refusal of that argument, whether bex checks it in the input schema or in the handler. An invalid argument Render reads after the workspace, or does not read at all, gets the sentence. `lego/backend/internal/api/mcp_sole_workspace_test.go` pins each tool, with one case of each kind where the tool has both.
2. A valid call to each of them still reads the sentence, worded as Render's handler words it (t003), and its handler never runs.
3. `list_logs`, `list_key_value`, `list_postgres_instances`, the seven workspace-free tools, the caller-scoped tools and every bex-only tool keep today's order.
4. `go test ./...` in `lego/backend` and `make lint` pass, and ADR018's paragraph on the sole-workspace rule says what is matched.

## Source + Goal linkage

- **Source:** promoted from inbox note [w37/007](../007.md), a Render parity follow-up of w37/m943 t005, 2026-12-10.
- **Findings at promotion** (`render-oss/render-mcp-server@11c519d`, read 2026-12-10):
  - **Where Render's sentence comes from.** `Resolve` (`pkg/workspace/tools.go`) only binds a sole workspace (`withSoleWorkspace`). It never refuses. Each handler reads the workspace through `session.GetWorkspace`, either directly, through `validate.WorkspaceMatches` or through a repo call, and answers `config.ErrNoWorkspace` at that point. Everything the handler checked before that point is refused first.
  - **What each shared workspace-scoped tool reads before the workspace,** in Render's order. Paths are under `pkg/`.

    | Tool | Read before the workspace | Read after it | Where |
    | --- | --- | --- | --- |
    | `list_services` | `includePreviews`, `type` (and its values), `mode` (and its values) | — | `service/tools.go:78-104`, `repo.go:50` |
    | `list_projects` | `cursor` | — | `project/tools.go:74`, `:113` |
    | `create_web_service` | `runtime`; `buildCommand` and `startCommand` (native), or `dockerfilePath`, `dockerContext`, `dockerCommand` (docker); `plan` (`validate.ServicePlan`); `region`; `name` | `repo`, `branch`, `autoDeploy`, `envVars` | `service/tools.go:276-313`, `:404-440` |
    | `create_cron_job` | as `create_web_service`, plus `schedule` (`validate.CronSchedule`) before `plan` | `repo`, `branch`, `autoDeploy`, `envVars` | `service/tools.go:667-713`, `:404-440` |
    | `create_static_site` | `buildCommand`, `publishPath`, `name` | `repo`, `branch`, `autoDeploy`, `envVars` | `service/tools.go:529-551`, `:404-440` |
    | `run_cron_job` | `serviceId`, `cancelActiveRun` | the service lookup, then the workspace | `service/tools.go:880-891`, `repo.go:251`, `:335` |
    | `cancel_cron_job_run` | `serviceId` | the service lookup, then the workspace | `service/tools.go:925-930`, `repo.go:321` |
    | `suspend_service`, `resume_service` | `serviceId`: blank answers "serviceId is empty. …", and a `dpg-` or `red-` id answers `rejectDatastoreID`'s sentence | the service lookup, then the workspace | `service/tools.go:1024-1036`, `repo.go:473`, `:549`, `:586` |
    | `list_environment_variables` | `serviceId`: blank, then `dpg-` or `red-` | the service lookup, then the workspace | `service/tools.go:1074-1085`, `repo.go:102` |
    | `update_environment_variables` | `serviceId`, `envVars` (absent answers "Environment variables are required"), `replace`, `deploy` | the variables' list when `replace` is not true, then the service lookup, then the workspace | `service/tools.go:1154-1193`, `repo.go:144` |
    | `trigger_deploy` | `serviceId`, `clearCache` | the service lookup, then the workspace | `deploy/tools.go:167-177`, `repo.go:66` |
    | `create_key_value` | `name` | `plan`, `region`, `maxmemoryPolicy`, `persistenceMode` | `keyvalue/tools.go:130-171` |
    | `create_postgres` | `name` | `plan`, `region`, `version`, `diskSizeGb` | `postgres/tools.go:138-185` |
    | `list_log_label_values` | `label` | `resource` and every filter | `logs/tools.go:349-363` |
    | `get_metrics` | every argument: `resourceId`, `metricTypes` and each value in it, `startTime` and `endTime` (RFC 3339), `resolution`, `cpuUsageAggregationMethod`, `aggregateHttpRequestCountsBy`, `httpLatencyQuantile` (0 to 1), `httpHost`, `httpPath` | — | `metrics/tools.go:117-228`, `repo.go:79` |
    | `list_blueprints` | `limit` (a whole number from 1 to 100), `cursor` | — | `blueprint/tools.go:98-114`, `repo.go:33` |
    | `create_blueprint` | `repoUrl` (`parseRepoURL`), `name`, `branch`, `path` (none blank), `autoSync`, `existingResources` | — | `blueprint/tools.go:437-529` |
    | `get_blueprint`, `plan_blueprint` | `blueprintId` (must start with `exs-`, `id.go`) | the Blueprint lookup, then the workspace | `blueprint/tools.go:155`, `:286`, `repo.go:106` |
    | `update_blueprint` | `blueprintId`, `name`, `branch`, `path` (none blank), `autoSync`, and "Provide at least one of name, branch, path, or autoSync." | the Blueprint lookup, then the workspace | `blueprint/update.go:26-63`, `tools.go:207` |
    | `approve_blueprint` | `blueprintId`, `manualEnvVars` (every entry check) | the Blueprint lookup, then the workspace | `blueprint/approve.go:21-80`, `tools.go:350` |

    Three tools read nothing first, and keep bex's order: `list_logs` reads the workspace on its first line (`logs/tools.go:133`), and `list_key_value` and `list_postgres_instances` take no arguments. Render's Workflows tools are out of scope: bex does not register them (`mcpWorkflowsNonGoal`, `lego/backend/internal/api/mcp_parity.go`).

  - **Two handlers wrap the sentence.** `get_metrics` answers `failed to get metrics: failed to get workspace: <sentence>` (`metrics/tools.go:228-230` around `repo.go:79-82`). `update_blueprint` answers `The Blueprint could not be retrieved: <sentence>. This call did not update it or start planning.` (`blueprint/tools.go:207-209`). Every other tool answers the bare sentence.
  - **bex today.** `mcpBindCallWorkspace` (`lego/backend/internal/api/mcp_workspace.go`) answers `errNoWorkspace` before it calls `next`. So the SDK's schema check, `mcpArgumentRefusal`'s Render sentences (`mcp_argument_refusal.go`) and the handler's own checks never run. The middleware order is in `buildMCPServerFor` (`server.go`): the workspace gate wraps `mcpArgumentRefusal`, which wraps `mcpNormalizeRenderArguments` and the SDK. `mcputil.AddTool`'s wrapper (`internal/mcputil/mcputil.go`) is the last code before a handler.
  - **bex's own checks for arguments Render reads first live in handlers.**
    - `mcputil.ServiceID`, `envVarKeysServiceID` (`internal/secrets/mcp.go`) and `suspensionServiceID` (`internal/apps/mcp_suspension.go`). Note that `parseSuspensionServiceID` authorizes the caller before it refuses an id.
    - `errNoRuntime` in the creates' `createRequest` (`internal/apps/mcp.go`).
    - `errNoMetricTypes` and the metric type check (`internal/metrics/mcp.go`).
    - `list_blueprints`' limit (`internal/apps/blueprint.go`).
    - `create_blueprint`'s `repoUrl`, the `exs-` check and `update_blueprint`'s "Provide at least one …" (`internal/apps/blueprint_onboarding.go`).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), and the sole-workspace paragraph in [ADR018 surface pins](../../../../docs/ADR018/surface-pins-and-corrections.md), which names this order as the one difference left.
- **Expected outcome:** an agent written against Render's MCP server sends a bad argument with no workspace selected. On bex it reads the refusal Render would give, and where Render has it fix the argument first, it does that before choosing a workspace.
- **Why now:** w37/m943 put the sole-workspace rule ahead of every argument check. This milestone is that rule's parity follow-up.
- **Render parity task:** included (t004). The change is on the MCP surface only: REST and GraphQL name `ownerId`, have no session, and are unchanged (w6/m18).
- **Out of scope (t004 files them unless an item already covers them):**
  - Render's by-id tools look the resource up before they read the workspace: `run_cron_job`, `cancel_cron_job_run`, `suspend_service`, `resume_service`, `list_environment_variables`, `update_environment_variables`, `trigger_deploy`, `get_blueprint`, `plan_blueprint`, `approve_blueprint` and `update_blueprint`. So a nonexistent id gets the lookup's error first on Render, where bex answers the sentence.
  - bex has no sentence for Render's `invalid schedule expression "…": … (expected 5 fields: minute hour day-of-month month day-of-week)` (`validate.CronSchedule`). No match was found at promotion. Check whether `create_cron_job` with a named workspace answers it.
