# w9 · m799 — MCP `list_logs`, `list_log_label_values`, and `get_metrics` parameter & refusal parity

**Worker:** worker9 **Goal:** eliminate `"internal error"` timestamp failures on `list_logs` / `list_log_label_values`, enforce explicit `limit` bounds (`1..100`) on MCP and GraphQL logs, enforce Render's float `resolution >= 30` and overflow clamping on MCP metrics (and `> 0` on GraphQL without breaking dashboard 15 s / custom-range presets), and emit Render's bare refusal sentences for unknown `metricTypes` and out-of-range `httpLatencyQuantile` on `get_metrics`. **Status:** blocked (t001–t007 done in `dc6fb73c9a`; t008 waiting on production pin carrying `dc6fb73c9a` for live `bex-canary` verification)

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
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, about 3h25m**.

## Definition of done

- `list_logs` and `list_log_label_values` return a non-echoing `bad request: <field> must be an RFC3339 timestamp` error (never `"internal error"`) on malformed `startTime` / `endTime`.
- MCP `list_logs`, `get_postgres_logs`, `get_key_value_logs` and GraphQL `logs` / `databaseLogs` / `keyValueLogs` reject explicit `limit < 1` or `limit > 100` with `core.ErrBadRequest`, while omitted `limit` preserves each surface's default and REST `GET /v1/logs` keeps `1..1000` for CLI paging.
- MCP `get_metrics` and `get_datastore_metrics` accept finite float `resolution` (e.g. `60.5`, matching Render's `"type": "number"` and REST), reject `< 30` / `<= 0` / `NaN` / `±Inf` with `core.ErrBadRequest`, and clamp `>= 1e9` without `time.Duration` overflow; GraphQL `metrics` rejects `<= 0` while preserving `1..29s` so dashboard `30m` (15 s) and custom-range presets keep working.
- MCP `get_metrics` returns Render's exact bare sentences (`invalid metric type: <mt>. Must be one of: …` and `invalid httpLatencyQuantile: <%.6f>. Must be between 0.0 and 1.0`) for authorized resources while still failing foreign resources on authorization first and preserving legacy aliases and REST/GraphQL messages.
- `cd lego/backend && go test ./...`, `cd lego/operator && make lint`, and post-deploy `bex-canary` probes pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9` (2026-12-05), verified independently against `HEAD` `5a1dcf0bd9`, `render-oss/render-mcp-server@b9c331b4`, and `dashboard/src/features/metrics/lib/range.ts`; promotes and absorbs [w31/003](../../../w31/done/003.md), [w31/012](../../../w31/done/012.md), [w31/006](../../../w31/done/006.md), and [w31/517](../../../w31/done/517.md).
- **Goal linkage:** ADR008 § Render parity first & observability stability ([docs/ADR018/logs.md](../../../../docs/ADR018/logs.md), [docs/ADR018/metrics.md](../../../../docs/ADR018/metrics.md), [docs/ADR018/surface-pins-and-corrections.md](../../../../docs/ADR018/surface-pins-and-corrections.md)).
- **Expected outcome:** Agents querying `list_logs` and `get_metrics` get Render-accurate schemas, bounds, and actionable error messages instead of `"internal error"` retry loops or 1-second 3,600-sample Prometheus queries.
- **Why now:** Logs and metrics are the highest-frequency post-deploy debugging tools; `w8/351` fixed REST resolution bounds and `w5/207`–`w5/209` fixed half of `get_metrics` refusals, leaving these four parameter-contract holes live in production.
- **Render parity:** included — touches shared Render MCP `list_logs`, `list_log_label_values`, `get_metrics`, plus GraphQL siblings.
