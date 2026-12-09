# w6 · m868 — Outbound bandwidth is split by traffic type on every Metrics page, services and datastores alike, as on Render

**Worker:** worker6 **Goal:** a service's Outbound Bandwidth chart and its "Usage this month" show Render's traffic types, and a Postgres or Key Value Metrics page has Render's Network Metrics card, read from the egress source billing already meters. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [GraphQL bandwidth reads split by traffic type, and month-to-date per type](done/t001.md) — **DONE** | 1h | — |
| t002 | [The service Metrics page draws Outbound Bandwidth by traffic type](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [Postgres and Key Value bandwidth reads come from the egress source billing meters](done/t003.md) — **DONE** | 1h15m | — |
| t004 | [Postgres and Key Value Metrics pages carry Render's Network Metrics card](done/t004.md) — **DONE** | 1h | t002, t003 |
| t005 | [ADR018's metrics rows and the metrics-page capture say what bex draws](done/t005.md) — **DONE** | 15m | t004 |
| t006 | [Render parity](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 20m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 45m | t006 |
| t009 | [Closeout](done/t009.md) — **DONE** | 10m | t007, t008 |

## Definition of done

- **Services, on production:** a disposable web service in `bex-canary` (deleted afterwards) that both answers visitors and calls out to the internet shows at least two named lines on Outbound Bandwidth, with Render's traffic-type names. Their sum over the range equals what REST `GET /v1/metrics/bandwidth` returns for it, to rounding.
- **Usage this month** lists each traffic type under the total, and the figures add up to it.
- **Datastores, on production:** a disposable Postgres and Key Value in `bex-canary` each show a Network Metrics card with Outbound Bandwidth. The Postgres's month-to-date figure equals the usage page's figure for it.
- **Tests** pin the per-type shape on GraphQL and the dashboard, and a datastore read against the usage meter.
- **Records:** `docs/ADR018/metrics.md` says what bex draws, without the "a datastore has no HTTP route" reason.

## Source + Goal linkage

- **Source:** `/pm-brainstorm more one aspect of render parity for w6` 2026-12-07 (metrics), item 1. Four research agents covered the metrics API, the service Metrics page, datastore metrics, and metric semantics and retention; the orchestrator re-checked each file:line. Re-verified against `origin/main` at `01848fa2e4` on 2026-12-09: w2/m852–m854 (the project Service Metrics page) do not touch the per-service chart or datastore bandwidth.
- **Render:**
  - [service-metrics](https://render.com/docs/service-metrics) (read 2026-12-07): Outbound bandwidth applies to "All service types"; "This graph displays up to four categories of outbound bandwidth": HTTP Responses, WebSocket Responses, Service-Initiated, Service-Initiated (Private Link). [outbound-bandwidth](https://render.com/docs/outbound-bandwidth): "The Outbound Bandwidth graph displays the service's usage broken out by traffic type".
  - Render's public dashboard bundle, read without sign-in at the proposal: `ServiceMetrics-XqeFNSWJ.js` and `service-metrics-utils-C6LwJnIc.js` (2026-12-01 build; the current `ServiceMetrics-CY67cAKI.js` returned 404), `DatabaseMetrics-CY9Xv813.js` and the entry `index-oEQgs4-r.js`. `bash scripts/render-dashboard-ops.sh list` locates the current chunks. The service chart draws one line per `TRAFFIC_SOURCE` with those names, and "Usage this month" lists the four figures under the total. Both datastore Metrics pages draw a "Network Metrics" card with "Outbound Bandwidth" and a month-to-date figure.
- **bex today:**
  - `dashboard/src/features/metrics/components/network-metrics-card.tsx:270-274` draws one total line; `:533` prints only "{amount} used this month"; `hooks/use-month-to-date-bandwidth.ts:32` reads only `egressBandwidthMB`.
  - GraphQL `ENRICHED_BANDWIDTH` maps to the plain total (`lego/backend/internal/metrics/graphql.go:51`), although per-source reads exist (`bandwidth_sources.go`, REST `/v1/metrics/bandwidth-sources`). w8-routine/414 noted "the dashboard has no bandwidth-sources view"; nothing filed it.
  - `isDatastoreMetric` (`metrics/datastore.go:229-239`) has no bandwidth, so a `dpg-`/`red-` read is refused, while billing meters exactly that traffic (`lego/backend/internal/usage/service.go:1850`, `egressquery.Datastore`). `docs/ADR018/metrics.md`'s Extended metrics row gives "a datastore has no HTTP route" as the reason, which Render's docs contradict; there is no user sign-off.
  - Line numbers were read at `51b7f26979` and re-checked at `01848fa2e4`; re-find them with `grep` before editing.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); closes the per-type half of ADR018's Core metrics row.
- **Expected outcome:** a user can tell whether billed egress is responses to visitors or the service's own outbound calls, and sees a datastore's egress over time.
- **Why now:** bandwidth is billed, and service-initiated traffic is what gets Free services suspended (w5/m777). The per-source data is already served on REST, so most of the work is wiring it to GraphQL, the dashboard and datastores.
- **Left to the worker, reported under `decisions:`:** whether REST `/v1/metrics/bandwidth` answers a `dpg-`/`red-` id (Render's spec documents `resource` there as "Service ID").
- **Render parity included:** GraphQL, the dashboard, and possibly REST/MCP change.

## Parked 2026-12-09

t001–t008 shipped in `0d02430e1d`. The Definition of done is checked on production (services and datastores created in bex's `bex-canary` fixture workspace and deleted afterwards, as the QA user), so the milestone waits for a production pin that carries `0d02430e1d`; `/loopx` resumes it then and t009 walks it.

## Unblocked 2026-12-09

- **Affected:** w6/m868 t009.
- **Source:** verified evidence. The newest deploy pin on `origin/main` (`4d0e491208`, `chore(deploy): pin platform images to 64966eb927d6`) carries `0d02430e1d`: `git merge-base --is-ancestor 0d02430e1d 64966eb927d6` holds.
- **Remaining gates:** none.
- **Next:** t009 checks the Definition of done on production as the QA user in bex's `bex-canary` fixture workspace, with a disposable web service, Postgres and Key Value deleted afterwards, then closes the milestone.

## Closeout evidence (2026-12-09)

Checked on production pin `64966eb927d6`, which carries `0d02430e1d`, as the QA user in bex's `bex-canary` fixture workspace: the dashboard at 1440 px, and REST and GraphQL with a run-minted API key, revoked afterwards. All three resources were created for the check and deleted afterwards.

- **Services.** Web service `qa-20261209-m868-web` (`srv-dcco9c5hltsc73842va0`; Starter, Oregon; a `python:3.12-alpine` image that serves 512 KiB on `/big` and POSTs 1 MiB to `speed.cloudflare.com/__up` every 20 s), fetched from outside every ~6 s for ~15 minutes.
  - Outbound Bandwidth drew three named lines, HTTP Responses, Service-Initiated and WebSocket Responses (the tooltip, in Render's order). HTTP and Service-Initiated carried the traffic.
  - The chart's own read (`ENRICHED_BANDWIDTH`, 16:28:43.674Z–16:58:43.674Z, 60 s) summed to 116,935,371.18 bytes over its three series. REST `GET /v1/metrics/bandwidth` for the same window answered 116,935,371.18 bytes.
  - Over 16:40–16:58Z, GraphQL `ENRICHED_BANDWIDTH` (http 55,525,703 + websocket 0 + nat 56,777,256), `BANDWIDTH` and REST each read 112,302,959 bytes.
- **Usage this month** read 107 MiB, with HTTP Responses 56 MiB, Websocket Responses 0 B, Service-Initiated 51 MiB and Service-Initiated (Private Link) 0 B under it. `monthToDateBandwidth` answered 55.50 + 0 + 51.28 + 0 = 106.78 MiB, its total.
- **Datastores.** Postgres `qa-20261209-m868-pg` (`dpg-dcco9cduleqs73959200`) and Key Value `qa-20261209-m868-kv` (`red-dcco9cluleqs73959210`), both Free in Oregon. About 10 MiB was read back through the Postgres's public proxy with `psql` and about 5 MiB through the Key Value's with `redis-cli`.
  - Both Metrics pages showed a Network Metrics card with Outbound Bandwidth and Usage this month: 10 MiB on the Postgres and 5 MiB on the Key Value, all Service-Initiated.
  - The Postgres's `monthToDateBandwidth` read 10.162 MiB (0.00992 GB). After the 17:51Z rollup metered 16:00–17:00Z, the billing page's Charges listed its Bandwidth as 0.00992 GB (`usage` `egress_bytes` quantity `0.00992`).
- **Tests:** `lego/backend/internal/metrics/traffic_source_test.go` (the per-type split on GraphQL, a datastore on every surface, `TestDatastoreBandwidthIsTheMeteredEgressOnPrometheus` against the usage meter) and the dashboard's `network-metrics-card`, `datastore-metrics-panel` and `use-metrics` tests.
- **Records:** `docs/ADR018/metrics.md` describes what bex draws and no longer gives "a datastore has no HTTP route" as a reason.
