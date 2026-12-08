# w2 · m852 — GraphQL `metrics` answers the queries Render's project Service Metrics page sends

**Worker:** worker2 **Goal:** a client that sends Render's project Service Metrics queries to bex-api's GraphQL `metrics(query:)` gets each chart's series, labelled as Render labels them, instead of a schema error or a `400`. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Capture the queries Render's ungated Service Metrics page sends | 30m | — |
| [t002](t002.md) | `MetricsQueryInput` takes `filterDocument`, and `RESOURCE_TYPE` narrows a PROJECT scope | 45m | t001 |
| [t003](t003.md) | `ACTIVE_CONNECTIONS` and `DISK_USAGE` answer per resource on GraphQL `metrics` | 1h | t001 |
| [t004](t004.md) | Each chart's aggregation and grouping as Render's page sends it | 45m | t002, t003 |
| [t005](t005.md) | ADR010 and ADR018: `metrics` is the page's read, `projectMetrics` a bex extension on the same path | 20m | t004 |
| [t006](t006.md) | Render parity | 30m | t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 45m | t006, t007 |
| [t009](t009.md) | Closeout | 15m | t008 |

## Definition of done

- Each query t001 records, sent to bex-api's GraphQL `metrics` as captured with only the ids swapped for a dev-2 project's, returns `200` with series labelled `RESOURCE` (and `INSTANCE`, `STATUS_CODE` where the page reads them). None fails with a schema error or `400 unknown metrics name`.
- On a project with a web service and a Postgres, a `RESOURCE_TYPE: POSTGRES` filter charts only the Postgres, and the same `filterDocument` scopes `metrics` and `projectMetrics` to the same resources.
- `ACTIVE_CONNECTIONS` answers for Postgres and Key Value only, and `DISK_USAGE` for every resource with a disk.
- `projectMetrics` answers as before.
- `project-observability.md` records the captured inputs, and ADR010 and ADR018's Projects row describe the shipped read.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-07; aspect: a project's Observability views, Service Metrics), item 1, filed by `/pmx them to w2`, read against `origin/main@e66ce89af2`.
  - Render removed the `project_metrics` flag gate from its dashboard bundle (`docs/render-artifacts/dashboard-operations.md`, read 2026-12-07 by w1/257), so every Render workspace now has the page.
  - Render's page (`ProjectMetrics` and `project-metrics-config` chunks, entry `index-oEQgs4-r.js`, read with no sign-in) reads each chart with the generic `metrics(query: MetricsQueryInput)`: filters `PROJECT`, `REGION`, `ENVIRONMENT`, `RESOURCE_TYPE` and a top-level `filterDocument`; names including `ACTIVE_CONNECTIONS` and `DISK_USAGE`.
  - bex: `MetricsQueryInput` has no `filterDocument` (`lego/backend/internal/metrics/graphql.go:111`); `renderMetricNames` (`:40`) lacks both names, so `:608` answers `unknown metrics name`; `scopeFromGQLFilters` (`:564`) ignores `RESOURCE_TYPE`; `checkCPUAggregation` (`aggregation.go:50`) refuses an aggregation on anything but CPU.
  - Absorbs the API half of [w1/275](../../w1/done/275.md) (filed by w1/257 after the brainstorm ran; promoted here with m853 and m854, so no w1 worker also builds it).
- **Goal linkage:** [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR018 § Deployment sources & IaC](../../../docs/ADR018/deployment-sources-iac.md), Projects & environments (grouping) row (◐); [ADR010 § Project views: Service Metrics](../../../docs/ADR010-observability.md#project-views-service-metrics-w3-routinem508-2026-11-19).
- **Expected outcome:** a client built against Render's dashboard API reads a project's metrics from bex by changing the host, and m853's page reads the same queries Render's does.
- **Why now:** the gate left on 2026-12-06/07, so this page is Render's for every workspace; m853 and m854 build on this read; every open w2 item is BLOCKED, so w2 has the capacity.
- **Decision state:** keeping `projectMetrics` as a bex extension that delegates to the same path is the brainstorm's **recommendation**, not a user decision: removing a public GraphQL field would break callers, and ADR008 asks for Render's behavior, not for removing extensions. No divergence from Render is proposed, so no sign-off is pending.
- **Render parity task:** included: GraphQL's `metrics` contract changes, and REST and MCP name the same series.
