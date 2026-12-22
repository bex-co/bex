# w6 · m869 — Every metric the plan retains can be read back: long bandwidth windows, windows past 720 hours, and a removed domain's traffic

**Worker:** worker6 **Goal:** a client reads its whole plan window of metrics on REST, GraphQL and MCP, as Render's retention table promises, and a host's past traffic stays in the charts after its custom domain is removed or the onbex.co subdomain is disabled. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A bandwidth read picks its step server-side, so a 14- or 30-day window answers](done/t001.md) — **DONE** | 1h | — |
| t002 | [A window longer than BEX_MAX_QUERY_HOURS is clamped to the plan window, not refused](done/t002.md) — **DONE** | 1h | — |
| t003 | [A removed custom domain's or disabled subdomain's traffic stays in the service's metrics](done/t003.md) — **DONE** | 3h | — |
| t004 | [ADR018's metrics rows say what bex serves](done/t004.md) — **DONE** | 15m | t001, t002, t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 45m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t006, t007 |

## Definition of done

- **Long bandwidth reads:** REST `GET /v1/metrics/bandwidth` over 14 days for a Pro-workspace service, and over 30 days for a Scale one, answers 200.
- **Windows past 720 hours:** on a Scale workspace, `startTime=now-30d` with no `endTime` answers 200 on REST, GraphQL and MCP. On Hobby, `now-60d` answers 200 with points from the last 7 days only. An inverted window is still refused.
- **Removed hosts, on production:** a disposable web service in `bex-canary` (deleted afterwards) takes traffic on its onbex.co address, then its subdomain is disabled. The earlier hour still shows that traffic on the Metrics page and REST, and its month-to-date bandwidth equals the usage page's figure.
- **Tests** pin each behaviour.

## Parked 2026-12-09

t001–t007 shipped in `d3d7945fb2`. The Definition of done is checked on production (a web service created in bex's `bex-canary` fixture workspace as the QA user and deleted afterwards), so the milestone waits for a production pin that carries `d3d7945fb2`; `/loopx` resumes it then and t008 walks it:

1. REST `GET /v1/metrics/bandwidth` over 14 days on a Pro workspace's service and over 30 days on a Scale one answers 200 (the step is 2 and 4 minutes).
2. On a Scale workspace, `startTime=now-30d` with no `endTime` answers 200 on REST, GraphQL and MCP; on Hobby, `now-60d` answers 200 with points from the last 7 days only; an inverted window is a 400.
3. The disposable web service takes traffic on its onbex.co address, and the subdomain is disabled only after the usage meter has rolled up that hour (the meter reads each hour with the names it resolves then, w6/258): the earlier hour still shows the traffic on the Metrics page and REST, and its month-to-date bandwidth equals the usage page's figure.

## Unblocked 2026-12-10

- **Affected:** w6/m869 t008.
- **Source:** verified evidence. The newest deploy pin on `origin/main` (`8e2218f0c1`, `chore(deploy): pin platform images to 9ef8575b234c`) carries `d3d7945fb2`: `git merge-base --is-ancestor d3d7945fb2 9ef8575b234c` holds.
- **Remaining gates:** none.
- **Next:** t008 checks the Definition of done on production as the QA user, with a disposable web service in bex's `bex-canary` fixture workspace deleted afterwards, then closes the milestone.

## Closeout evidence (2026-12-10)

Checked on production pin `9ef8575b234c`, which carries `d3d7945fb2`, as the QA user, 03:10–04:27Z, with run-minted API keys revoked afterwards: an all-permissions key in `bex-canary` and read-only keys (services and monitoring) in the `bex` (Scale) and `tian-personal` (Hobby) fixture workspaces. The dashboard was read at 1440 px.

- **Long bandwidth reads.** REST `GET /v1/metrics/bandwidth` with no step, on the Scale fixture service `srv-d9bkcspg9s7c73d0n8ug`: 14 days answered 200 with 10,081 points 2 minutes apart, 30 days 200 with 10,800 points 4 minutes apart. The Hobby fixture service `srv-da40m1qii7bs73drbqlg` answered 200 to both, at the same steps, with points from the last 7 days only. The QA user belongs to no Pro workspace (as w9-routine/m389 found). The step follows the requested window before the plan floor, so a Pro workspace reads 14 days the same way, and `TestBandwidthPicksItsStepServerSide`'s "REST 14 days on Pro" case pins it.
- **Windows past 720 hours.** On the Scale fixture, `startTime=now-30d` with no `endTime` answered 200 on REST (`/v1/metrics/cpu` at `resolutionSeconds=3600`, `/v1/metrics/bandwidth` with no step), GraphQL (`metrics`, `CPU` at 3600 and `BANDWIDTH`) and MCP (`get_metrics`, `cpu_usage` at 3600 and `bandwidth_usage`). The three returned the same seven CPU series with the same point counts (the oldest from 2026-11-13, where the store's history begins), and each bandwidth read had 10,800 points. On the Hobby fixture, `now-60d` answered 200 on all three, and the first point was 2026-12-03T04:14Z, the first hourly step after the 7-day floor, with nothing older. An inverted window answered 400 `startTime must be before endTime` on REST (CPU on Scale, bandwidth on Hobby), and GraphQL and MCP returned the same error.
- **Removed hosts.** Web service `qa-20261209-m869-web` (`srv-dcd1gk9ivvnc73bhgivg`, disposable; Free, Oregon; a `python:3.12-alpine` image serving 512 KiB on `/big`) in `bex-canary`. It was fetched 143 times on its onbex.co address, 03:11–03:27Z.
  - Before the disable: the Metrics page's own `ENRICHED_BANDWIDTH` read (03:00–03:45Z, 60 s) summed to 72,700,345 bytes of HTTP Responses, and REST `/v1/metrics/bandwidth` for 03:00–04:00Z read the same. `monthToDateBandwidth` read 71.5 MiB.
  - The meter's 04:21Z pass metered 03:00–04:00Z: `GET /v1/usage` listed `egress_bytes` 74,973,184 (71.5 MiB) for the service.
  - Disabling the subdomain requires a verified custom domain (`checkSubdomainPolicy`), so the run added `qa-20261209-m869.49-12-20-236.sslip.io` (an sslip.io name resolving to the edge, as w7/m429 did). It verified at once. At 04:23:34Z the dashboard's Settings switch disabled the platform subdomain, and the onbex.co address answered 404 on every check over the next minute.
  - After the disable: the Metrics page, on the same custom range, drew the 03:12–03:27Z traffic, and its read summed to 72,700,345 bytes again. REST for 03:00–04:00Z also read 72,700,345 bytes, and `bandwidth-sources` read 69.33 MiB of `http` for that hour.
  - Month to date read 71.51 MiB (Usage this month "72 MiB"): the metered hour, plus a few KiB that the custom domain served at 04:24–04:26Z while its certificate was issued, an hour the meter had not reached yet. The billing page's Charges listed the service's Bandwidth as 0.0698 GB, the same figure as month to date at that precision (71.51 MiB is 0.0698 GB).
- **Tests:** `lego/backend/internal/metrics/long_window_test.go` (the step and the clamp, on every surface), the router-history tests named in [t003](done/t003.md) (`TestAppRouterNamesHistoryPG` against real Postgres), and the apps hooks in `internal/apps/router_history_test.go`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm more one aspect of render parity for w6` 2026-12-07 (metrics), item 2 (the metric-semantics agent; the orchestrator re-checked `checkWindow`'s order and the point budget). Re-verified against `origin/main` at `01848fa2e4` on 2026-12-09.
- **Render:**
  - [service-metrics](https://render.com/docs/service-metrics) (read 2026-12-07): retention "Hobby 7 days, Pro 14 days, Scale / Enterprise 30 days"; Outbound Bandwidth "resolution is fixed at one data point per hour".
  - The pinned spec (`lego/backend/internal/api/openapi/render-public-api-1.json`) gives `/metrics/bandwidth` no `resolutionSeconds`, says `bandwidth-sources` "Returns hourly data points", and documents no range limit.
  - Render never says a domain change rewrites a service's history; bandwidth belongs to the service. This half is inferred, and the bill disagreeing with the chart is a defect either way.
- **bex today:**
  - The step defaults to one minute (`metrics/service.go:80,222`) and a read is capped at 11,000 points (`:566`), so a bandwidth window past about 7.6 days answers 400 "raise resolutionSeconds", which `get-bandwidth` refuses (`api/render_openapi.go`, the pinned spec declares no such parameter).
  - `Metrics` runs `checkWindow` (`metrics/service.go:649`, also `:1649`, `:2047`; `core/pagination.go:218-236`, `BEX_MAX_QUERY_HOURS` default 720 in `cmd/api/config.go:865`) before the retention clamp (`metrics/retention.go:67`), so `now-30d` with no end always exceeds 720 hours by the time the server reads its clock. Log reads clamp instead (w8-routine/374).
  - Traefik router names carry the host (`core/traefik.go`, `TraefikRouterNamesForIngress`), and `Base.TraefikRouterNames` (`:64`) reads only the App's current Ingress. Bandwidth, `bandwidth-sources`, month-to-date (`metrics/service.go`, `MonthToDateBandwidth`) and the request/latency fallback select only those routers; with none left, `egressquery/query.go:67-81` drops WebSocket bytes too. `usage_egress_identities` keeps only the latest identity, while usage rows keep billing the bytes.
  - Line numbers were read at `51b7f26979` and re-checked at `01848fa2e4`; re-find them with `grep` before editing.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), and w7/m427's per-plan retention, which this makes readable.
- **Expected outcome:** the retention each plan sells can be read in full, and removing a domain no longer makes the charts disagree with the bill.
- **Why now:** w7/m427 closed on production with plan windows of 14 and 30 days that REST cannot read; a chart that drops billed bytes reads as a billing error.
- **Left to the worker, reported under `decisions:`:** t001's step (Render's one hour, or the finest step within the point budget) and its answer for a window shorter than one step; t003's storage for router history.
- **Render parity included:** REST, GraphQL, MCP and the dashboard read these.
