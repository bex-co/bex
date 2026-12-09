# w2 · m852 — GraphQL `metrics` answers the queries Render's project Service Metrics page sends

**Worker:** worker2 **Goal:** a client that sends Render's project Service Metrics queries to bex-api's GraphQL `metrics(query:)` gets each chart's series, labelled as Render labels them, instead of a schema error or a `400`. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Capture the queries Render's ungated Service Metrics page sends — **DONE** | 30m | — |
| [t002](done/t002.md) | `MetricsQueryInput` takes `filterDocument`, and `RESOURCE_TYPE` narrows a PROJECT scope — **DONE** | 45m | t001 |
| [t003](done/t003.md) | `ACTIVE_CONNECTIONS` and `DISK_USAGE` answer per resource on GraphQL `metrics` — **DONE** | 1h | t001 |
| [t004](done/t004.md) | Each chart's aggregation and grouping as Render's page sends it — **DONE** | 45m | t002, t003 |
| [t005](done/t005.md) | ADR010 and ADR018: `metrics` is the page's read, `projectMetrics` a bex extension on the same path — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t008 |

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
  - Absorbs the API half of [w1/275](../../../w1/done/275.md) (filed by w1/257 after the brainstorm ran; promoted here with m853 and m854, so no w1 worker also builds it).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR018 § Deployment sources & IaC](../../../../docs/ADR018/deployment-sources-iac.md), Projects & environments (grouping) row (◐); [ADR010 § Project views: Service Metrics](../../../../docs/ADR010-observability.md#project-views-service-metrics-w3-routinem508-2026-11-19).
- **Expected outcome:** a client built against Render's dashboard API reads a project's metrics from bex by changing the host, and m853's page reads the same queries Render's does.
- **Why now:** the gate left on 2026-12-06/07, so this page is Render's for every workspace; m853 and m854 build on this read; every open w2 item is BLOCKED, so w2 has the capacity.
- **Decision state:** keeping `projectMetrics` as a bex extension that delegates to the same path is the brainstorm's **recommendation**, not a user decision: removing a public GraphQL field would break callers, and ADR008 asks for Render's behavior, not for removing extensions. No divergence from Render is proposed, so no sign-off is pending.
- **Render parity task:** included: GraphQL's `metrics` contract changes, and REST and MCP name the same series.

## Closeout evidence (2026-12-08)

- **t001.** [project-observability.md § Queries](../../../../docs/render-artifacts/project-observability.md#queries-read-2026-12-08-w2m852) records the document, the filters, the `filterDocument`, the window and each of the 13 charts' input, from `ProjectMetrics-Bb5ZL441.js`, `project-metrics-config-B9dSc5PE.js`, `metrics-nvF-N9iM.js` and `git-CJzHfYPX.js` (entry `index-oEQgs4-r.js`, read with no sign-in). Two findings the brainstorm had not seen: `metrics` answers `MetricsResult {series}`, not a list, so every Render query was a schema error on bex; and Render's Resource Type values are `server`, `cron_job`, `postgres`, `redis`, which bex's document validator refused.
- **Shipped** (`lego/backend/internal/metrics/graphql.go`, `select.go`, `project.go`; `internal/savedsearch/document.go`, `scope.go`): `metrics` returns `MetricsResult`; `filterDocument` and `RESOURCE_TYPE` narrow a PROJECT or ENVIRONMENT scope through `savedsearch.Document.Scope` (`ScopeRequest.Narrow`), with named 400s for an unknown type, a contradiction and a missing scope; `ACTIVE_CONNECTIONS` and `DISK_USAGE`; `aggregationMethod` as Render's dashboard reads it (`NONE`, `MIN`, `AVG`, `MAX`, `SUM`, `QUANTILE`); `aggregateBy` without `RESOURCE` adds status codes, methods or hosts up across a scoped read; a sub-minute `BANDWIDTH` step reads at 60 s on GraphQL. The dashboard's `Metrics` query reads `series` (codegen regenerated), and the schema golden is updated.
- **DoD, live on dev-2** (disposable workspace, a project with an image-backed web service and a free Postgres, deleted afterwards): Render's document with the 13 inputs as captured, ids swapped, all answered `200` with no schema error and no `unknown metrics name`. Memory and CPU under None answered series labelled `RESOURCE` and `INSTANCE`, CPU under Average one per resource labelled `RESOURCE`, Outbound Bandwidth at the page's 30 s step a series labelled `RESOURCE`, Postgres Memory, CPU and Disk Usage a series each labelled `RESOURCE` and `INSTANCE`. Response Times answered the Hobby plan refusal, which Render's page never sends on that plan. Request counts, Postgres connections and Key Value charts were empty: dev-N ships no request lines, its Prometheus has no CNPG exporter scrape, and the project had no Key Value. `RESOURCE_TYPE: postgres`, and a `filterDocument` keeping Postgres, each charted the Postgres alone, and `projectMetrics` with the same document charted the Postgres alone.
- **DoD, in tests** (`internal/metrics/project_page_test.go`): `TestRenderProjectMetricsPageQueries` sends Render's document verbatim with every chart's variables over a web service, a cron job, a static site, a private service, a Postgres and a Key Value; `TestMetricsResourceTypeAndFilterDocumentScope` pins both spellings, the same document scoping `metrics` and `projectMetrics` alike, and each refusal; `TestActiveConnectionsAndDiskUsageByKind` and `TestProjectConnectionsAndDiskAgreeAcrossSurfaces` pin the kinds per name on GraphQL, REST and MCP; `TestGraphQLAggregationMethodIsRendersDashboards`, `TestMetricsAnswersRendersMetricsResult`, `TestPageBandwidthReadsAtTheMinimumStep`; `TestResourceTypeSpellings` and `TestResolveScopeNarrow` in `internal/savedsearch`. `projectMetrics`' tests pass unchanged.
- **Mutation spot-checks** (each flipped, the named test failed, then restored): the narrowing predicate keeping everything (`TestMetricsResourceTypeAndFilterDocumentScope`); no environment contradiction (same); no resource-type contradiction (same); `RESOURCE_TYPE` allowed without a scope (same); `aggregationMethod` reducing nothing (`TestRenderProjectMetricsPageQueries`, `TestGraphQLAggregationMethodIsRendersDashboards`); no cross-resource status-code sum (`TestRenderProjectMetricsPageQueries`); `ACTIVE_CONNECTIONS` read as an App metric (same); no kind filter on the scope (same); no bandwidth step clamp (`TestPageBandwidthReadsAtTheMinimumStep`, `TestBandwidthMinimumOnGraphQLAndMCP`); Render's spellings unknown (`TestResourceTypeSpellings`, `TestScopeSelectsWhatAViewReads`); `Narrow` ignored (`TestResolveScopeNarrow`). One mutation was equivalent: answering a nil series slice, which graphql-go serializes as `[]` too.
- **Render parity (t006).** GraphQL, REST and MCP read the same kinds for project-scoped active connections (Postgres and Key Value) and disk usage (every resource with a disk; MCP has no disk type, as Render's MCP). Drift filed: [w2/087](../../done/087.md) (`extensions.errorCode`) and [w2/088](../../done/088.md) (bex's dashboard writes `SERVICE`… where Render writes `server`…).
- **Simplify (t007).** `/simplify` folded a duplicate `SUM` constant into `replicaAggregateSum`, moved `sumByLabel` beside `sumSeries` and reused it for `projectMetrics`' status-code grouping, and shared `savedsearch.CanonicalResourceTypes` between `Document.Scope` and the contradiction check.
- **Checks.** `go test ./...` in `lego/backend`, `make lint` from `lego/operator`, `yarn lint` and `yarn test` in `dashboard/`, `bash scripts/docs-links-validate.sh`.

