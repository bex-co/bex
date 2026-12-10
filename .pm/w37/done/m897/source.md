# 250 — MCP `get_metrics` answers a metric that does not apply with empty data, as Render's server does, instead of failing the whole call

Why: an agent that asks for several metric types at once gets only an error from bex when one of them does not apply, where Render's MCP server returns the others and an empty series for that one.

- **Render** (`render-oss/render-mcp-server@b9c331b`, the commit bex pins; `pkg/metrics/repo.go`, `pkg/metrics/tools.go`, read 2026-12-07):
  - `getHttpLatency` answers any 400 from REST with an empty series: "This API only works for paid tier accounts; it will return a 400 for Hobby tier."
  - `getBandwidthUsage` sends no resolution; the tool allows `resolution` from 30.
  - The tool description: "Metrics may be empty if the metric is not valid for the given resource."
- **bex today** (read at `51b7f26979`, re-checked at `01848fa2e4`):
  - **Latency fails the call:** Hobby latency is refused with `PLAN_FEATURE_REQUIRED` (`lego/backend/internal/metrics/service.go:662-666`), and a `dpg-`/`red-` id is refused for latency, `cpu_target`, `memory_target` and `instance_count` (`metrics/datastore.go:521`). The MCP loop (`metrics/mcp.go:384-389`) turns either into a failure of the whole call through `mcpMetricsError`.
  - **Resolution reaches bandwidth:** `mcpReadScope.forMetric` (`metrics/mcp.go:212-223`) passes `resolution` to every type, and `checkBandwidthGranularity` (`service.go:628-635`) refuses under 60 seconds, so `resolution: 30` with `bandwidth_usage` fails the call.
  - w7/m859 already answers empty `cpu_target`/`memory_target` for Free-running or ineligible services; datastores are still refused.
- **Fix shape:**
  - In the MCP loop, a refusal that only says the type does not apply (latency on Hobby or a datastore; `cpu_target`, `memory_target` or `instance_count` on a datastore) becomes `{"type": …, "data": []}`. Argument errors (an unknown type, a quantile out of range, an inverted window) still fail.
  - `forMetric` drops `resolution` for `bandwidth_usage`.
  - REST and GraphQL stay as they are: REST's 400 matches Render, as Render's own comment says.
  - `.pm/w34-routine/blocked/033.md` expects an error for plan-gated `http_latency` on an empty scope; amend its acceptance through `/pm` so the two agree.
- **Done when:**
  - On a Hobby service, `get_metrics(resolution: 30, metricTypes: [cpu_usage, http_latency, bandwidth_usage])` returns CPU, bandwidth and `{"type": "http_latency", "data": []}`.
  - On a Postgres, `[cpu_usage, cpu_target]` returns CPU and an empty target.
  - Tests pin both, and an argument error still fails the call.
- ~1h. Filed 2026-12-09 from `/pm-brainstorm more one aspect of render parity for w6` 2026-12-07 (metrics; the metrics-API agent).
