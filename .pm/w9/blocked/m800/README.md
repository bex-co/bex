# w9 · m800 — MCP & cross-surface observability scoping parity

**Worker:** worker9 **Goal:** enforce Render's 50-resource `too_many_resources` cap and deduplication on unscoped MCP `get_metrics` and GraphQL `metricsPathFilterSuggestions`, fix multi-metric scoped MCP `get_metrics` on mixed-kind projects, treat global `static_site` services and image-backed Build Sources (`bds-…`) as regionless across project and named-resource queries, and respect `base.Kind` / `datastoreKindFor` in `serveDatastoreResources`' named-region checks. **Status:** blocked (t001–t007 done in `c8acc7a740`; t008 waiting on production pin carrying `c8acc7a740` for live `bex-canary` verification)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Route unscoped MCP `get_metrics` and GraphQL `metricsPathFilterSuggestions` through `resolveMetricScope` for `too_many_resources` (50) and deduplication (`w31/521`) — **DONE** | 30m | — |
| [t002](done/t002.md) | Compute a union resource-type `keep` predicate for multi-metric scoped MCP `get_metrics` and skip inapplicable `(resource, metricType)` pairs (`w31/425`) — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Treat global `static_site` services and image-backed Build Sources (`bds-…`) as regionless without overloading `""` in `savedsearch` (`w31/494`, `w31/501`) — **DONE** | 35m | — |
| [t004](done/t004.md) | Respect `base.Kind` and `datastoreKindFor` in `serveDatastoreResources`' named-region checks (`w31/500`) — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 25m | t002, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, about 3h25m**.

## Definition of done

- Unscoped MCP `get_metrics` deduplicates repeated `resource` IDs and rejects `> 50` resources with `too_many_resources` (preserving `errNoResourceID` / `errNoMetricTypes` first); GraphQL `metricsPathFilterSuggestions` enforces the same 50-resource `too_many_resources` cap as REST `GET /v1/metrics/filters/path`.
- Scoped MCP `get_metrics` with `["cpu_usage", "http_request_count"]`, `["cpu_usage", "active_connections"]`, or `["cpu_usage", "memory_usage"]` succeeds on a mixed-kind project (`web_service` + `static_site` + `postgres`), querying only compatible `(resource, metricType)` pairs while still rejecting unknown `metricTypes` and explicit incompatible `resourceId` calls.
- Project/environment and named-resource queries combining a `static_site` or image-backed Build Source (`bds-…`) with a `frankfurt` service succeed (`200 OK`) across MCP, REST, and GraphQL instead of returning `400 multiple_regions`, while genuine multi-region combinations (`frankfurt` + `oregon`, or git-backed `oregon` Build Source + `frankfurt` service) and unstamped regional resources (`""` → `"oregon"` in `scope_test.go`) continue to return `400 multiple_regions`.
- Multi-resource `serveDatastoreResources` endpoints authorize bare datastore CR names under `cmp.Or(base.Kind, datastoreKindFor(id))` and return `404` / `400 unknown datastore kind` / `400 active connections…` instead of `400 multiple_regions` on mismatched or invalid kinds.
- `cd lego/backend && go test ./...`, `cd lego/operator && make lint`, and post-deploy `bex-canary` probes pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9` (2026-12-05), verified independently against `HEAD` `5a1dcf0bd9`; promotes and absorbs [w31/521](../../../w31/done/521.md), [w31/425](../../../w31/done/425.md), [w31/494](../../../w31/done/494.md), [w31/501](../../../w31/done/501.md), and [w31/500](../../../w31/done/500.md).
- **Goal linkage:** ADR008 § Render parity first — closes immediate regressions introduced by `w8/426` (`be382a3392`) and `w8/428` (`bec03282c1`) alongside `get_metrics` multi-resource scoping parity ([docs/ADR018/api-contract.md](../../../../docs/ADR018/api-contract.md), [docs/ADR018/logs.md](../../../../docs/ADR018/logs.md), [docs/ADR018/metrics.md](../../../../docs/ADR018/metrics.md)).
- **Expected outcome:** Project-level and multi-resource log/metric queries work reliably for real workspaces containing static sites, image build sources, non-`oregon` services, and datastores.
- **Why now:** `w8/426` and `w8/428` just landed on `main`; every workspace on `frankfurt` pairing a static site or image build source with a web service will hit `400 multiple_regions` until this ships.
- **Render parity:** included — enforces Render's `too_many_resources` and `multiple_regions` contracts consistently across MCP, REST, and GraphQL.
