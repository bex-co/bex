# w9-routine · m797 — Shared Render MCP schema & argument-refusal parity

**Worker:** worker9 **Goal:** eliminate silent data-loss wipes and unintended deploys on explicit `null` across MCP schemas, restore Render's `approve_blueprint.manualEnvVars` schema and field-name-free refusals (reverting `#369`'s silent stripping), accept `list_services(mode: "")` as `"full"`, and answer Render's sentences for fractional `limit` on `list_blueprints` and `list_logs`. **Status:** done (2026-12-06; t001–t006 shipped in `e8112ee476`, live `bex-canary` verification passed on production pin `4a9afa0a6266`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Narrow required nullable MCP properties and 35 non-required upstream Render pointer/slice properties, and tighten `mcpArgTypeMismatches` (`w31/406`, `w31/504`) — **DONE** | 45m | — |
| [t002](done/t002.md) | Revert `#369` silent stripping on `approve_blueprint.manualEnvVars`, add dedicated input schema, and map item refusals to Render's field-name-free sentences (`w31/515`, `w31/505` pt. 1) — **DONE** | 40m | t001 |
| [t003](done/t003.md) | Accept `list_services(mode: "")` as default `"full"` and return Render's sentences for fractional `limit` on `list_blueprints` and `list_logs` (`w31/505` pt. 2, `w31/511`) — **DONE** | 30m | t001 |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

Total: **7 tasks, about 3h15m**.

## Definition of done

- `tools/list` on `/mcp` and `/mcp/cloud-agents` advertises zero required-nullable properties (`w31/406`) and zero unexpected `"null"` type unions on pinned upstream Render arguments (`w31/504`, preserving `create_*.envVars: null` via an explicit `mcpAcceptedTypeDivergences` entry matching upstream `pkg/validate/params.go:95`), guarded by `TestMCPArgumentTypesMatchUpstream`.
- Sending explicit `null` to required replace-all MCP tools (`update_env_vars`, `update_env_group_vars`, `update_static_routes`, `update_static_headers`) fails schema validation without wiping live data, and `update_environment_variables(deploy: null)` refuses with `parameter deploy is not of expected type: bool` without triggering a deploy.
- `approve_blueprint` refuses any unsupported key in `manualEnvVars[i]` with `manualEnvVars[0] contains an unsupported field; use serviceType, serviceName, key, value` (never stripping it or echoing the supplied key), requires non-null `value` (`type: "string"`), and advertises `serviceType`'s enum (`web`, `pserv`, `worker`, `cron`, `buildSource` — omitting non-goal `workflow`).
- `list_services(mode: "")` returns the full service list (`isError: false`) while keeping `tools/list` enum `["full", "compact"]`, and fractional `limit: 1.5` on `list_blueprints` and `list_logs` returns Render's exact sentences (`limit must be an integer from 1 to 100` / `invalid limit 1.5: must be a whole number between 1 and 100`).
- `cd lego/backend && go test ./...`, `cd lego/operator && make lint`, and post-deploy live probes on `bex-canary` confirm the schemas and refusal sentences.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9-routine` (2026-12-05), verified independently against `HEAD` `5a1dcf0bd9` and `render-oss/render-mcp-server@b9c331b45b8308b59f291b6f1188bc3708677dc9`; promotes and absorbs [w31/406](../../../w31/done/406.md), [w31/504](../../../w31/done/504.md), [w31/515](../../../w31/done/515.md), [w31/505](../../../w31/done/505.md), and [w31/511](../../../w31/done/511.md).
- **Goal linkage:** ADR008 § Render parity first & AI-native MCP surface ([docs/ADR018/surface-pins-and-corrections.md](../../../../docs/ADR018/surface-pins-and-corrections.md), [docs/ADR018/deployment-sources-iac.md](../../../../docs/ADR018/deployment-sources-iac.md), [docs/ADR018/services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md)).
- **Expected outcome:** Eliminates silent data-loss wipes on `null`, unintended deploys on `deploy: null`, silent approval of mistyped `manualEnvVars` keys, and raw go-sdk schema leakage across shared Render MCP tools.
- **Why now:** Highest blast radius in the MCP parity backlog (`null` on required collections silently wipes live service config today, and `#369` `30bdd1c20e` recently regressed `approve_blueprint.manualEnvVars`). Establishing the `mcputil` + `mcp_argument_refusal` contract first also keeps `w9-routine/m798`–`m801` clean.
- **Render parity:** included — touches shared MCP tool schemas and argument-refusal contracts against pinned `render-oss/render-mcp-server@b9c331b4`.
- **Open recommendation (no sign-off needed under Render parity first / DO_NOT_DO):** `approve_blueprint.manualEnvVars[].serviceType` omits `"workflow"` from Render's `ManualEnvVarTargetTypeValues()` (`["web", "pserv", "worker", "cron", "workflow", "buildSource"]`) because Render Workflows are a recorded `.pm/DO_NOT_DO.md` non-goal.

## Unblock & Live Verification Record (2026-12-06)

- **Gate cleared (verified evidence):** Production pin `4a9afa0a6266` (`d61eb8e9ab`, `chore(deploy): pin platform images to 4a9afa0a6266`) carries `e8112ee476` (`git merge-base --is-ancestor e8112ee476 4a9afa0a6266` exited `0`).
- **Live `tools/list` schema checks (`bex-canary`, run-minted QA API key on `https://api.bex.co/mcp` and `https://api.bex.co/mcp/cloud-agents`):**
  - `/mcp` (`296` tools) and `/mcp/cloud-agents` (`41` tools) advertise `0` required-nullable properties.
  - Across `161` pinned upstream Render arguments in `33` shared tools (`lego/backend/internal/api/openapi/render-mcp-tools.json`), `0` unexpected `"null"` unions remain; only the 3 accepted `create_{web_service,static_site,cron_job}.envVars` arguments retain `["null", "array"]` (verified `create_web_service(envVars: null, dryRun: true)` succeeds with `isError: false`).
  - `approve_blueprint.manualEnvVars` advertises `type: "array"`, `additionalProperties: false`, required `["serviceType", "serviceName", "key", "value"]`, non-null `value: {"type": "string"}`, and `serviceType` enum `["web", "pserv", "worker", "cron", "buildSource"]` (omitting non-goal `"workflow"`).
  - `list_services.mode` keeps `enum: ["full", "compact"]`.
- **Live refusal & behavior probes (`bex-canary`, zero pre-existing resources mutated):**
  - `update_env_vars(envVars: null)`, `update_env_group_vars(envVars: null)`, `update_static_routes(routes: null)`, and `update_static_headers(headers: null)` all failed at schema validation (`isError: true`, `the value has type "null", want "array"`).
  - `update_environment_variables(deploy: null)` refused with exact `parameter deploy is not of expected type: bool` (`isError: true`).
  - `approve_blueprint` with an unsupported key in `manualEnvVars[0]` refused with exact `manualEnvVars[0] contains an unsupported field; use serviceType, serviceName, key, value` without stripping or echoing the supplied key/value; `value: null` refused with `manualEnvVars[0].value is required and must be a string`; `serviceType: "workflow"` refused with `manualEnvVars[0].serviceType must be one of: web, pserv, worker, cron, buildSource`.
  - `list_services(mode: "")` succeeded (`isError: false`) with full `serviceDetails` payloads; `list_services(mode: "bogus")` refused with `invalid mode "bogus": must be full or compact`.
  - `list_blueprints(limit: 1.5)` refused with exact `limit must be an integer from 1 to 100`; `list_logs(limit: 1.5)` refused with exact `invalid limit 1.5: must be a whole number between 1 and 100`.
- **Regression & cleanup:** `cd lego/backend && go test ./internal/api ./internal/mcputil` passed on `HEAD`; run-minted QA API key was revoked (`204`) and the QA Kratos session was logged out.
