# w9 · m797 — Shared Render MCP schema & argument-refusal parity

**Worker:** worker9 **Goal:** eliminate silent data-loss wipes and unintended deploys on explicit `null` across MCP schemas, restore Render's `approve_blueprint.manualEnvVars` schema and field-name-free refusals (reverting `#369`'s silent stripping), accept `list_services(mode: "")` as `"full"`, and answer Render's sentences for fractional `limit` on `list_blueprints` and `list_logs`. **Status:** blocked (t001–t006 done in `e8112ee476`; t007 waiting on production pin carrying `e8112ee476` for live `bex-canary` verification)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Narrow required nullable MCP properties and 35 non-required upstream Render pointer/slice properties, and tighten `mcpArgTypeMismatches` (`w31/406`, `w31/504`) — **DONE** | 45m | — |
| [t002](done/t002.md) | Revert `#369` silent stripping on `approve_blueprint.manualEnvVars`, add dedicated input schema, and map item refusals to Render's field-name-free sentences (`w31/515`, `w31/505` pt. 1) — **DONE** | 40m | t001 |
| [t003](done/t003.md) | Accept `list_services(mode: "")` as default `"full"` and return Render's sentences for fractional `limit` on `list_blueprints` and `list_logs` (`w31/505` pt. 2, `w31/511`) — **DONE** | 30m | t001 |
| [t004](done/t004.md) | Render parity — **DONE** | 25m | t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

Total: **7 tasks, about 3h15m**.

## Definition of done

- `tools/list` on `/mcp` and `/mcp/cloud-agents` advertises zero required-nullable properties (`w31/406`) and zero unexpected `"null"` type unions on pinned upstream Render arguments (`w31/504`, preserving `create_*.envVars: null` via an explicit `mcpAcceptedTypeDivergences` entry matching upstream `pkg/validate/params.go:95`), guarded by `TestMCPArgumentTypesMatchUpstream`.
- Sending explicit `null` to required replace-all MCP tools (`update_env_vars`, `update_env_group_vars`, `update_static_routes`, `update_static_headers`) fails schema validation without wiping live data, and `update_environment_variables(deploy: null)` refuses with `parameter deploy is not of expected type: bool` without triggering a deploy.
- `approve_blueprint` refuses any unsupported key in `manualEnvVars[i]` with `manualEnvVars[0] contains an unsupported field; use serviceType, serviceName, key, value` (never stripping it or echoing the supplied key), requires non-null `value` (`type: "string"`), and advertises `serviceType`'s enum (`web`, `pserv`, `worker`, `cron`, `buildSource` — omitting non-goal `workflow`).
- `list_services(mode: "")` returns the full service list (`isError: false`) while keeping `tools/list` enum `["full", "compact"]`, and fractional `limit: 1.5` on `list_blueprints` and `list_logs` returns Render's exact sentences (`limit must be an integer from 1 to 100` / `invalid limit 1.5: must be a whole number between 1 and 100`).
- `cd lego/backend && go test ./...`, `cd lego/operator && make lint`, and post-deploy live probes on `bex-canary` confirm the schemas and refusal sentences.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9` (2026-12-05), verified independently against `HEAD` `5a1dcf0bd9` and `render-oss/render-mcp-server@b9c331b45b8308b59f291b6f1188bc3708677dc9`; promotes and absorbs [w31/406](../../../w31/done/406.md), [w31/504](../../../w31/done/504.md), [w31/515](../../../w31/done/515.md), [w31/505](../../../w31/done/505.md), and [w31/511](../../../w31/done/511.md).
- **Goal linkage:** ADR008 § Render parity first & AI-native MCP surface ([docs/ADR018/surface-pins-and-corrections.md](../../../../docs/ADR018/surface-pins-and-corrections.md), [docs/ADR018/deployment-sources-iac.md](../../../../docs/ADR018/deployment-sources-iac.md), [docs/ADR018/services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md)).
- **Expected outcome:** Eliminates silent data-loss wipes on `null`, unintended deploys on `deploy: null`, silent approval of mistyped `manualEnvVars` keys, and raw go-sdk schema leakage across shared Render MCP tools.
- **Why now:** Highest blast radius in the MCP parity backlog (`null` on required collections silently wipes live service config today, and `#369` `30bdd1c20e` recently regressed `approve_blueprint.manualEnvVars`). Establishing the `mcputil` + `mcp_argument_refusal` contract first also keeps `w9/m798`–`m801` clean.
- **Render parity:** included — touches shared MCP tool schemas and argument-refusal contracts against pinned `render-oss/render-mcp-server@b9c331b4`.
- **Open recommendation (no sign-off needed under Render parity first / DO_NOT_DO):** `approve_blueprint.manualEnvVars[].serviceType` omits `"workflow"` from Render's `ManualEnvVarTargetTypeValues()` (`["web", "pserv", "worker", "cron", "workflow", "buildSource"]`) because Render Workflows are a recorded `.pm/DO_NOT_DO.md` non-goal.
