# w9 · m801 — Shared Render MCP lifecycle, env-var, cron-run, and Blueprint by-ID handler parity

**Worker:** worker9 **Goal:** enforce authz-first single-fetch execution on `suspend_service` / `resume_service` / `list_blueprints` / `list_environment_variables` (blocking `bds-…` under `KeyServicesEnv` and matching Render-format `dpg-`/`red-` prefixes), wire `update_environment_variables`' queued-deploy sentence and trimmed `lastWins` keys, align `run_cron_job` / `cancel_cron_job_run` with Render's `getCronJob` non-cron & suspended refusals, and add `exs-` trimming/prefix validation on Blueprint by-ID tools plus whitespace resource trimming and unknown-property redaction. **Status:** blocked (t001–t007 done in `1be62176c3`; t008 waiting on production pin carrying `1be62176c3` for live `bex-canary` verification)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Make `suspend_service` / `resume_service` single-fetch and authz-first, authorize `list_blueprints` before `limit`, isolate `list_environment_variables` from `bds-…` authz-first, and accept Render-format `dpg-`/`red-` prefixes (`w31/485`, `w31/499`, `w31/510` pt. 1) — **DONE** | 45m | — |
| [t002](done/t002.md) | Return `d.ID, nil, nil` from `secretsSvc.RebuildService` when `DeployQueued` for Render's queued-deploy sentence, and trim `v.Key` in `secrets.lastWins` (`w31/032`, `w31/398`) — **DONE** | 35m | — |
| [t003](done/t003.md) | Align MCP `run_cron_job` and `cancel_cron_job_run` with Render's `getCronJob` non-cron type guidance and bare suspended-cron refusal post-authz (`w31/519`) — **DONE** | 35m | — |
| [t004](done/t004.md) | Add `parseMCPBlueprintID` trimming and `exs-` prefix refusal on Blueprint by-ID tools, trim whitespace `resourceId`/`resource` in metrics/logs, and redact `unexpected additional properties [...]` on non-Render tools (`w31/516`, `w31/510` pts. 2–3) — **DONE** | 35m | — |
| [t005](done/t005.md) | Render parity — **DONE** | 25m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, about 3h50m**.

## Definition of done

- Viewers (`RelCanView` only) and Developers on protected environments receive `403` (with denied audit rows) from MCP `suspend_service` and `resume_service` regardless of current suspension state, with zero GitHub `pushDeliveryMethod` round-trips; `list_blueprints` authorizes before `limit` checks; `list_environment_variables` checks `RelCanViewSensitive` first and refuses `bds-…`; and Render-format `dpg-`/`red-` IDs (with `w–z` or short suffixes) answer Render's datastore-not-a-service sentence.
- `update_environment_variables` behind an in-flight deploy returns Render's queued-deploy sentence while REST/GraphQL/dashboard `PatchEnvironment` still receives `d.ID`; padded duplicate keys (`" FOO "` + `"FOO"`) collapse last-wins cleanly.
- `run_cron_job` and `cancel_cron_job_run` on existing non-cron services or suspended cron jobs answer Render's exact bare guidance sentences (never `NOT_FOUND` on an existing web service), while nonexistent/foreign IDs keep returning `NOT_FOUND` and REST/GraphQL keep their existing errors.
- `get_blueprint`, `plan_blueprint`, `approve_blueprint`, and `update_blueprint` trim padded `" exs-… "` / `" blp-… "` IDs and answer `blueprintId must be a Blueprint ID starting with exs-` on `exe-…` or blank IDs; whitespace-only `resourceId`/`resource` on `get_metrics`/`list_logs` returns Render's required-resource sentence; `redactArgumentValue` redacts `unexpected additional properties [...]` on non-Render tools.
- `cd lego/backend && go test ./...`, `cd lego/operator && make lint`, and post-deploy `bex-canary` probes pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9` (2026-12-05), verified independently against `HEAD` `5a1dcf0bd9` and `render-oss/render-mcp-server@b9c331b4`; promotes and absorbs [w31/485](../../../w31/done/485.md), [w31/499](../../../w31/done/499.md), [w31/510](../../../w31/done/510.md), [w31/032](../../../w31/done/032.md), [w31/398](../../../w31/done/398.md), [w31/519](../../../w31/done/519.md), and [w31/516](../../../w31/done/516.md).
- **Goal linkage:** ADR008 § Render parity first & tenant authorization consistency ([docs/ADR018/services-lifecycle.md](../../../../docs/ADR018/services-lifecycle.md), [docs/ADR018/environment-config.md](../../../../docs/ADR018/environment-config.md), [docs/ADR018/deployment-sources-iac.md](../../../../docs/ADR018/deployment-sources-iac.md), [docs/ADR018/surface-pins-and-corrections.md](../../../../docs/ADR018/surface-pins-and-corrections.md)).
- **Expected outcome:** Every shared Render MCP mutation and lookup tool enforces authorization consistently with REST/GraphQL and answers Render's exact guidance sentences on misuse, queued deploys, and ID format errors.
- **Why now:** `w5/m774` (`2203eb4b47`) and `w5/205` (`fa576f61c5`) just landed `suspend_service`, `resume_service`, `list_blueprints`, and `list_environment_variables`; closing their authz-ordering and handler parity gaps now prevents Viewer/protected-env bypasses and `services_env`-to-`bds-` leakage from settling into production.
- **Render parity:** included — touches 11 shared Render MCP tools plus shared error redaction.
