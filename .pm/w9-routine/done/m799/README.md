# w9-routine · m799 — MCP `list_logs`, `list_log_label_values`, and `get_metrics` parameter & refusal parity

**Worker:** worker9 **Goal:** eliminate `"internal error"` timestamp failures on `list_logs` / `list_log_label_values`, enforce explicit `limit` bounds (`1..100`) on MCP and GraphQL logs, enforce Render's float `resolution >= 30` and overflow clamping on MCP metrics (and `> 0` on GraphQL without breaking dashboard 15 s / custom-range presets), and emit Render's bare refusal sentences for unknown `metricTypes` and out-of-range `httpLatencyQuantile` on `get_metrics`. **Status:** done (2026-12-06; t001–t007 shipped in `dc6fb73c9a`, live `bex-canary` logs/metrics verification passed on production pin `4a9afa0a6266`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Replace unclassified `core.Err` timestamp parsing in `logs/mcp.go` with `core.ParseTime` (`w31/003`) — **DONE** | 25m | — |
| [t002](done/t002.md) | Enforce explicit `limit` range `1..100` on MCP `list_logs`, datastore log tools, and GraphQL `logs` (`w31/012`) — **DONE** | 35m | — |
| [t003](done/t003.md) | Share `parseResolutionSeconds` (`>= 30`, float `*float64`, overflow-clamped) across REST and MCP `get_metrics`/`get_datastore_metrics`, and reject `<= 0` on GraphQL without breaking dashboard `< 30s` presets (`w31/006`) — **DONE** | 40m | — |
| [t004](done/t004.md) | Return Render's bare refusal sentences on MCP `get_metrics` for unknown `metricTypes` and out-of-range `httpLatencyQuantile` post-authz (`w31/517`) — **DONE** | 25m | — |
| [t005](done/t005.md) | Render parity — **DONE** | 25m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, about 3h25m**.

## Definition of done

- `list_logs` and `list_log_label_values` return a non-echoing `bad request: <field> must be an RFC3339 timestamp` error (never `"internal error"`) on malformed `startTime` / `endTime`.
- MCP `list_logs`, `get_postgres_logs`, `get_key_value_logs` and GraphQL `logs` / `databaseLogs` / `keyValueLogs` reject explicit `limit < 1` or `limit > 100` with `core.ErrBadRequest`, while omitted `limit` preserves each surface's default and REST `GET /v1/logs` keeps `1..1000` for CLI paging.
- MCP `get_metrics` and `get_datastore_metrics` accept finite float `resolution` (e.g. `60.5`, matching Render's `"type": "number"` and REST), reject `< 30` / `<= 0` / `NaN` / `±Inf` with `core.ErrBadRequest`, and clamp `>= 1e9` without `time.Duration` overflow; GraphQL `metrics` rejects `<= 0` while preserving `1..29s` so dashboard `30m` (15 s) and custom-range presets keep working.
- MCP `get_metrics` returns Render's exact bare sentences (`invalid metric type: <mt>. Must be one of: …` and `invalid httpLatencyQuantile: <%.6f>. Must be between 0.0 and 1.0`) for authorized resources while still failing foreign resources on authorization first and preserving legacy aliases and REST/GraphQL messages.
- `cd lego/backend && go test ./...`, `cd lego/operator && make lint`, and post-deploy `bex-canary` probes pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9-routine` (2026-12-05), verified independently against `HEAD` `5a1dcf0bd9`, `render-oss/render-mcp-server@b9c331b4`, and `dashboard/src/features/metrics/lib/range.ts`; promotes and absorbs [w31/003](../../../w31/done/003.md), [w31/012](../../../w31/done/012.md), [w31/006](../../../w31/done/006.md), and [w31/517](../../../w31/done/517.md).
- **Goal linkage:** ADR008 § Render parity first & observability stability ([docs/ADR018/logs.md](../../../../docs/ADR018/logs.md), [docs/ADR018/metrics.md](../../../../docs/ADR018/metrics.md), [docs/ADR018/surface-pins-and-corrections.md](../../../../docs/ADR018/surface-pins-and-corrections.md)).
- **Expected outcome:** Agents querying `list_logs` and `get_metrics` get Render-accurate schemas, bounds, and actionable error messages instead of `"internal error"` retry loops or 1-second 3,600-sample Prometheus queries.
- **Why now:** Logs and metrics are the highest-frequency post-deploy debugging tools; `w8-routine/351` fixed REST resolution bounds and `w5/207`–`w5/209` fixed half of `get_metrics` refusals, leaving these four parameter-contract holes live in production.
- **Render parity:** included — touches shared Render MCP `list_logs`, `list_log_label_values`, `get_metrics`, plus GraphQL siblings.

## Unblock & Live Verification (2026-12-06)

- **Gate cleared (verified evidence):** newest deploy pin commit on `origin/main` is `d61eb8e9ab` (`chore(deploy): pin platform images to 4a9afa0a6266`), and `git merge-base --is-ancestor dc6fb73c9a 4a9afa0a6266` exited `0`. Unblocked `w9-routine/m799` and ran read-only live probes against `https://api.bex.co` in `bex-canary` (`tea-daif693dqjvc73e7as3g`) against pre-existing `hello-go` (`srv-dbkq3hdhhjfs73eiahe0`) and `qa-20261110-81b5-kv` (`red-dbpf5q5me2kc73f2l0og`) using a run-minted QA API key (zero resources created or mutated; `serverInfo` `bex 0.1.0`, `protocolVersion` `2025-06-18`).
- **Schema (`tools/list` on `/mcp`):** `list_logs.limit` advertises non-nullable `"type": "integer"`, `get_metrics.resolution` advertises non-nullable `"type": "number"`, and `get_datastore_metrics.resolution` advertises `"number"`.
- **`t001` (`w31/003`) — timestamp parsing:**
  - MCP `list_logs` and `list_log_label_values` with malformed `startTime` and `endTime` returned `isError: true`, exact `bad request: startTime must be an RFC3339 timestamp (e.g. 2026-01-02T15:04:05Z)` / `endTime`, never `"internal error"`, and never echoed the caller's sentinel strings.
  - GraphQL `logs` with malformed `startTime` / `endTime` returned the same non-echoing RFC3339 bad-request message.
- **`t002` (`w31/012`) — explicit `limit` range `1..100`:**
  - MCP `list_logs` rejected `limit: 0`, `-5`, `101`, `9999` with exact `invalid limit <n>: must be between 1 and 100`, preserved missing-resource precedence (`required parameter not present: resource` when `resource` omitted alongside `limit: 0`), and accepted omitted `limit`, `1`, and `100` (`isError: false`).
  - MCP `get_key_value_logs` and `get_postgres_logs` rejected `limit: 0`, `-5`, `101` (`bad request: limit must be an integer between 1 and 100`), while `get_key_value_logs` with omitted `limit` succeeded.
  - GraphQL `logs`, `keyValueLogs`, and `databaseLogs` rejected explicit `0`, `-5`, `101` (`logs` also `9999`) with `bad request: limit must be an integer between 1 and 100`, while omitted `limit` and `logs(limit: 100)` succeeded.
  - REST `GET /v1/logs` control accepted `limit=1000` (`200`) and rejected `limit=0` / `limit=1001` (`400`).
- **`t003` (`w31/006`) — `resolution` float `>= 30`, clamping, and GraphQL `> 0`:**
  - MCP `get_metrics` and `get_datastore_metrics` accepted `resolution: 60.5` and `1e10` (clamped without `time.Duration` overflow; `isError: false`) and rejected `0`, `-1`, `1`, `5`, `29`, `29.9` (`bad request: resolution must be a number of at least 30`).
  - GraphQL `metrics` rejected `resolution: 0` and `-1` (`bad request: resolution must be a number of at least 1`) and accepted `1`, `5`, `15`, and `30` (preserving dashboard `30m`/custom-range presets).
  - REST `GET /v1/metrics/cpu` control accepted `resolutionSeconds=60.5` (`200`) and rejected `29` (`400`).
- **`t004` (`w31/517`) — Render bare refusal sentences post-authz:**
  - MCP `get_metrics` on `hello-go` and `qa-20261110-81b5-kv` returned exact `invalid metric type: bogus_metric. Must be one of: cpu_usage, memory_usage, http_request_count, active_connections, instance_count, http_latency, cpu_limit, cpu_target, memory_limit, memory_target, bandwidth_usage` for unknown `metricTypes`, and exact `invalid httpLatencyQuantile: 1.500000. Must be between 0.0 and 1.0` / `-0.100000` on `http_latency`, `cpu_usage`, and datastore targets.
  - Foreign resource (`srv-00000000000000000000`) with unknown `metricTypes` or `httpLatencyQuantile: 1.5` failed authorization first (`NOT_FOUND: not found`) without leaking either refusal sentence.
  - Legacy aliases (`cpu`, `memory`, `http_requests`, `bandwidth`) succeeded (`isError: false`); REST `GET /v1/metrics/http-latency?quantile=1.5` (`400`, `bad request: quantile must be a number between 0 and 1`) and GraphQL `metrics(name: "BOGUS_METRIC")` (`bad request: unknown metrics name "BOGUS_METRIC"`) kept their existing messages.
- **Regression & cleanup:** `cd lego/backend && go test ./...` passed, `cd lego/operator && make lint` reported `0 issues`, run-minted QA API key was revoked (`204`), and the QA Kratos session was logged out.
