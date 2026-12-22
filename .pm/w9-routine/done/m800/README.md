# w9-routine · m800 — MCP & cross-surface observability scoping parity

**Worker:** worker9 **Goal:** enforce Render's 50-resource `too_many_resources` cap and deduplication on unscoped MCP `get_metrics` and GraphQL `metricsPathFilterSuggestions`, fix multi-metric scoped MCP `get_metrics` on mixed-kind projects, treat global `static_site` services and image-backed Build Sources (`bds-…`) as regionless across project and named-resource queries, and respect `base.Kind` / `datastoreKindFor` in `serveDatastoreResources`' named-region checks. **Status:** done (2026-12-06; t001–t007 shipped in `c8acc7a740`, live `bex-canary` scoping verification passed on production pin `915739057174`)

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
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, about 3h25m**.

## Definition of done

- Unscoped MCP `get_metrics` deduplicates repeated `resource` IDs and rejects `> 50` resources with `too_many_resources` (preserving `errNoResourceID` / `errNoMetricTypes` first); GraphQL `metricsPathFilterSuggestions` enforces the same 50-resource `too_many_resources` cap as REST `GET /v1/metrics/filters/path`.
- Scoped MCP `get_metrics` with `["cpu_usage", "http_request_count"]`, `["cpu_usage", "active_connections"]`, or `["cpu_usage", "memory_usage"]` succeeds on a mixed-kind project (`web_service` + `static_site` + `postgres`), querying only compatible `(resource, metricType)` pairs while still rejecting unknown `metricTypes` and explicit incompatible `resourceId` calls.
- Project/environment and named-resource queries combining a `static_site` or image-backed Build Source (`bds-…`) with a `frankfurt` service succeed (`200 OK`) across MCP, REST, and GraphQL instead of returning `400 multiple_regions`, while genuine multi-region combinations (`frankfurt` + `oregon`, or git-backed `oregon` Build Source + `frankfurt` service) and unstamped regional resources (`""` → `"oregon"` in `scope_test.go`) continue to return `400 multiple_regions`.
- Multi-resource `serveDatastoreResources` endpoints authorize bare datastore CR names under `cmp.Or(base.Kind, datastoreKindFor(id))` and return `404` / `400 unknown datastore kind` / `400 active connections…` instead of `400 multiple_regions` on mismatched or invalid kinds.
- `cd lego/backend && go test ./...`, `cd lego/operator && make lint`, and post-deploy `bex-canary` probes pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9-routine` (2026-12-05), verified independently against `HEAD` `5a1dcf0bd9`; promotes and absorbs [w31/521](../../../w31/done/521.md), [w31/425](../../../w31/done/425.md), [w31/494](../../../w31/done/494.md), [w31/501](../../../w31/done/501.md), and [w31/500](../../../w31/done/500.md).
- **Goal linkage:** ADR008 § Render parity first — closes immediate regressions introduced by `w8-routine/426` (`be382a3392`) and `w8-routine/428` (`bec03282c1`) alongside `get_metrics` multi-resource scoping parity ([docs/ADR018/api-contract.md](../../../../docs/ADR018/api-contract.md), [docs/ADR018/logs.md](../../../../docs/ADR018/logs.md), [docs/ADR018/metrics.md](../../../../docs/ADR018/metrics.md)).
- **Expected outcome:** Project-level and multi-resource log/metric queries work reliably for real workspaces containing static sites, image build sources, non-`oregon` services, and datastores.
- **Why now:** `w8-routine/426` and `w8-routine/428` just landed on `main`; every workspace on `frankfurt` pairing a static site or image build source with a web service will hit `400 multiple_regions` until this ships.
- **Render parity:** included — enforces Render's `too_many_resources` and `multiple_regions` contracts consistently across MCP, REST, and GraphQL.

## Unblock & Live Verification (2026-12-06)

- **Gate cleared (verified evidence):** newest deploy pin commit on `origin/main` is `db5646ab09` (`chore(deploy): pin platform images to 915739057174`), and `git merge-base --is-ancestor c8acc7a740 915739057174` exited `0`. Unblocked `w9-routine/m800` and ran live probes against `https://api.bex.co` in `bex-canary` (`tea-daif693dqjvc73e7as3g`) using a run-minted QA API key (`serverInfo` `bex 0.1.0`, `protocolVersion` `2025-06-18`) over disposable `qa-20261206-m800-*` fixtures (frankfurt `web_service`, oregon `web_service`, global `static_site`, image-backed Build Source, git-backed `oregon` Build Source, frankfurt `key_value`, frankfurt `postgres`, and a mixed-kind project — all `(disposable)`) plus pre-existing `qa-20261110-81b5-kv` (`red-dbpf5q5me2kc73f2l0og`, `oregon`) as a read-only cross-region control.
- **`t001` (`w31/521`) — unscoped `get_metrics` dedupe & `too_many_resources` (50):**
  - MCP `get_metrics(resource: [fra_web, fra_web], metricTypes: ["cpu_usage"])` deduplicated to a single resource object (`isError: false`).
  - MCP `get_metrics` with `51` distinct resources returned `isError: true` (`too_many_resources: query covers 51 resources; at most 50 resources are allowed (limit 50) — provide resource to narrow the query`), while omitted `resource` and omitted `metricTypes` preserved `resourceId parameter error: required parameter not present: resourceId` and `metricTypes parameter error: required parameter not present: metricTypes`.
  - GraphQL `metricsPathFilterSuggestions` with `51` `serviceIDs` returned `too_many_resources`, matching REST `GET /v1/metrics/filters/path` (`400`, `"code": "too_many_resources"`).
- **`t002` (`w31/425`) — multi-metric scoped MCP `get_metrics` on mixed-kind project:**
  - `get_metrics(project, ["cpu_usage", "http_request_count"])` succeeded (`isError: false`) with exact compatible pairs only (`(web, cpu_usage)`, `(web, http_request_count)`, `(static_site, http_request_count)`, `(key_value, cpu_usage)`, `(postgres, cpu_usage)`).
  - `get_metrics(project, ["cpu_usage", "active_connections"])` succeeded (`isError: false`) with exact compatible pairs (`(web, cpu_usage)`, `(key_value, cpu_usage)`, `(key_value, active_connections)`, `(postgres, cpu_usage)`, `(postgres, active_connections)`), without failing on `web_service` or `static_site`.
  - `get_metrics(project, ["cpu_usage", "memory_usage"])` succeeded (`isError: false`) for `web_service`, `key_value`, and `postgres` while omitting `static_site`.
  - `get_metrics(project, ["cpu_usage", "bogus_metric"])` returned `isError: true` (`invalid metric type: bogus_metric. Must be one of: …`), and explicit `get_metrics(resourceId: kv_fra, metricTypes: ["cpu_usage", "http_request_count"])` refused (`bad request: metric "http_requests" is not served for Key Value …`).
- **`t003` (`w31/494`, `w31/501`) — regionless `static_site` & image-backed Build Source (`bds-…`):**
  - Project queries combining global `static_site` + `frankfurt` resources succeeded (`200 OK` / no errors / `isError: false`) across REST (`/v1/logs`, `/v1/metrics/http-requests`, `/v1/metrics/http-requests?region=frankfurt`, `/v1/metrics/http-requests?region=frankfurt&resource=<static>`, `/v1/metrics/filters/path`), GraphQL (`projectRegions` returned `["frankfurt"]`, plus `logs`, `metrics`, `metricsFilters`, `metricsPathFilterSuggestions`), and MCP (`list_logs`, `get_metrics`).
  - Named-resource queries combining `[static_site, fra_web]` and `[image_bds, fra_web]` succeeded (`200 OK` / `isError: false`) across REST (`/v1/logs`, `/v1/logs/values`, `/v1/metrics/http-requests`, `/v1/metrics/disk-usage`, `/v1/metrics/filters/path`), GraphQL (`metrics`, `metricsFilters`, `metricsPathFilterSuggestions`), and MCP (`list_logs`, `list_log_label_values`, `get_metrics`).
  - Controls all returned `400 multiple_regions` (`frankfurt, oregon`): named `[git_oregon_bds, fra_web]` on REST (`/v1/logs`, `/v1/logs/values`) and MCP (`list_logs`), named `[static_site, ore_web, fra_web]` on REST (`/v1/logs`, `/v1/metrics/http-requests`), and adding `ore_web` to the project flipped `projectRegions` to `["frankfurt", "oregon"]` and `/v1/logs?project` to `400 multiple_regions` while `/v1/logs?project&region=frankfurt` returned `200`.
- **`t004` (`w31/500`) — `serveDatastoreResources` `base.Kind` & `datastoreKindFor`:**
  - `GET /v1/metrics/disk?kind=database` and `?kind=keyvalue` with `[ore_web, fra_web]` returned `404` (`NOT_FOUND`), never `400 multiple_regions`.
  - `GET /v1/metrics/disk?kind=bogus` with `[ore_web, fra_web]` returned `400` (`bad request: unknown datastore kind "bogus"`), never `400 multiple_regions`.
  - `GET /v1/metrics/active-connections` with `[ore_web, fra_web]` returned `400` (`bad request: active connections need a Postgres (dpg-) or Key Value (red-) resource, …`), never `400 multiple_regions`.
  - Same-region datastores (`[pg_fra, kv_fra]`, both `frankfurt`) returned `200` on `/v1/metrics/disk-usage` and `/v1/metrics/active-connections`, while cross-region Key Value (`[kv_fra, red-dbpf5q5me2kc73f2l0og]`) returned `400 multiple_regions` (`frankfurt, oregon`). (Bare legacy CR names without `dpg-`/`red-` prefixes are pinned by `TestDatastoreNamedRegionChecksRespectKindAndBareNames`.)
- **Regression & cleanup:** `cd lego/backend && go test ./...` passed, `cd lego/operator && make lint` reported `0 issues`, every disposable fixture (`1` project, `2` build sources, `3` services, `1` key-value, `1` postgres) was deleted (`204`) and verified `404` on `GET`, the run-minted QA API key was revoked (`204`), and the QA Kratos session was logged out (`ok logged-out`).
