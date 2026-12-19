# w7 · m1027 — A slow request that wakes a free web service is held through the spin-up and served, as on Render

**Worker:** worker7 **Goal:** a non-browser request that wakes a spun-down Free web service gets the app's own answer however long the app takes (up to w8-routine/329's 100-minute bound), never the activator's `502 {"error":"bad gateway"}` 12–33 seconds after the wake. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Reproduce on production and name the hop that cuts the held request](done/t001.md) — **DONE** | 1h | — |
| t002 | [Fix the writer or hop so a held request survives the wake](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [A regression test at that hop](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [Production: five slow wake requests all answer 200](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t007 |

Total: **8 tasks, ~5h15m**.

## Definition of done

1. Five fresh production runs of [w8-routine/330](../../../w8-routine/done/330.md)'s method (a disposable free whoami web service in `bex-canary`, hibernated, then one `curl -sS -m 400 -D - https://<svc>.onbex.co/?wait=130s`) all answer 200 with whoami's echo; a 10 s and a 60 s wait answer 200 too.
2. Unchanged: a browser still gets the loading page; suspended, maintenance and first-deploy answers are as before; w8-routine/178's 90 s wake bound and w8-routine/329's 100-minute response-header bound hold.
3. A regression test at the hop t001 names fails before t002's fix and passes after.
4. `docs/ADR018/services-lifecycle.md` records the evidence.

## Source + Goal linkage

- **Source:** [w8-routine/330](../../../w8-routine/done/330.md) (`/qa-find-bugs-cli` sweep 1298, 2026-11-14; major), promoted here 2026-12-11 by `/pm-brainstorm` "one aspect of render parity for w7". It was blocked on production activator and operator logs plus the App's Service, EndpointSlice and Ingress history (the w8-routine/287 gate), or a mock-cluster reproduction. Production read access works from w7's checkout: on 2026-12-11 `scripts/ops/fetch-app-kubeconfig.sh` succeeded and `kubectl auth can-i get apps.app.bex.co -A` answered yes.
- **Still open on `main` at `f299f25fa3`:** no change to the wake path since the note except w6/m485 (`b0bd8c550c`, 2026-11-18). That gave the activator a drain on its own SIGTERM so a release no longer drops a held request, which Traefik had answered with 502. Here, the activator itself answered (`x-render-routing: no-server`, the proxy `ErrorHandler` in `lego/operator/cmd/activator/hold.go`) with no release during the runs, so it is a different cut.
- **Render** (read 2026-12-11): [render.com/docs/free](https://render.com/docs/free), "A Free web service spins back up whenever it next receives an HTTP request or new WebSocket connection. This process takes about one minute." and "Render displays a loading page to connecting browsers while a service is spinning up"; Render's dashboard notice for free instances, "can delay requests by 50 seconds or more" (w8-routine/178).
- **Goal linkage:** ADR008 § Render parity first, on the free tier's cold path, which every Free web service hits; webhooks, bots and API clients lose the request today.
- **Expected outcome:** a slow first request after idle is served as on Render.
- **Why now:** a major bug in 4 of 5 runs whose gate has cleared.
- **Render parity included:** a tenant-facing edge answer; t005 checks it against Render and that the events surfaces are unchanged.


## Findings, 2026-12-12 UTC

Production pin `a4603109f310`, three disposable Free whoami services in `bex-canary`. The five 130 s requests began after REST reported hibernation. Continuous Kubernetes watches captured every change, including resource versions and field managers. The activator log records the wake but drops the upstream error. Traefik and Hubble supplied the response and TCP evidence.

| Hibernated | Woken | Activator connected to | HTTP | Total seconds |
| --- | --- | --- | --- | --- |
| 08:42:47 | 08:43:14 | replacement | 200 | 143.10 |
| 08:43:45 | 08:44:16 | replacement | 200 | 144.20 |
| 08:58:46 | 08:59:07 | terminating pod | 502 | 51.80 |
| 08:59:45 | 09:00:05 | replacement | 200 | 143.15 |
| 08:59:58 | 09:00:20 | replacement | 200 | 143.63 |

The Service stayed at resource version 209927470 throughout the failure. At 08:58:45 the EndpointSlice controller marked the previous pod terminating, serving and unready. At 08:59:07 it marked the replacement ready and the operator restored the Ingress. At 08:59:07.794 the activator's SYN and request went to the old pod via the Service. At 08:59:45.946 that pod sent FIN as its 60 s preStop ended, 39 s after readiness. Traefik recorded 502 and curl received `x-render-routing: no-server`. A successful Service dial can still select the draining backend during propagation. No replay is safe once a webhook body has arrived.

The activator now shares a ready, non-terminating EndpointSlice target across the waiters. It resolves the published port by name and checks the address again before retrying a failed dial. It needs list access to EndpointSlices. No change to Service, Ingress or event writers. REST, GraphQL and MCP agreed on event ids, types and timestamps for all five pairs. All three deletions returned 404 on follow-up GET.

**Local checks.** On dev-7 an isolated build of the holder used an in-memory App with real Deployment, Service, EndpointSlice and whoami pods. The old pod was serving and terminating while the new one was ready. The new pod answered 200 after the full 130 s. A trial missing the image's serving network looked for tcp-10000 and timed out against tcp-80. A control with no pod replacement also passed. The operator suite, lint and focused race tests cover the final code.

- `TestHeldRequestBypassesDrainingPod` got 504 on the old Service dial and 200 with the ready endpoint. It also rejects a slice with only unready or terminating pods.
- `TestSlowWakeSurvivesRouteHandoff` sends one slow POST over a real connection. Removing the write deadline reset produced EOF. The default hold and response limits remain 90 s and 100 minutes.
- Existing activator tests cover the timeout, concurrent wake, browser, upgrade, maintenance, suspend and first deploy. Dashboard event checks passed (81 tests). The simplify pass shares resolution across waiters and routes static and app targets through one proxy.

**Production replay, 2026-12-12 UTC.**

Production pin `09b9f37289bc` carries `c5c2435003` (verified by ancestry on 2026-12-12). The activator runs the pinned digest and can list EndpointSlices in the canary workspace.

Nine independent Free whoami services in `bex-canary` hibernated at 11:18 UTC. Each received one wake request. The five 130 s waits returned 200 with the original GET echoed in 144.24, 143.18, 142.77, 142.59 and 143.12 s. The 10 and 60 s waits did the same in 23.15 and 73.16 s. HTML got the Application loading page with 503 and `hibernate-pending-wake`. A WebSocket connected and echoed the probe. The Node client lingered after requesting close and was stopped after cleanup. This verifies the wake and echo only.

After event propagation, REST, GraphQL and MCP matched on event IDs, types and timestamps for all nine sleep/wake pairs. The dashboard consumes those GraphQL events (81 tests above). All nine deletes by ID returned 404 on follow-up GET. The observed wake behavior matches Render's [Free service contract](https://render.com/docs/free).
