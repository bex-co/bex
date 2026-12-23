# w1 · m1201 — Edge Caching's last five differences from Render: cache hits leave request logs and metrics, Learn more, a restart's Last purged, no event window and the save error

**Worker:** worker1 **Goal:** Settings → Edge Caching and what it promises read and behave as Render's: a response served from the edge cache appears in neither request logs nor request metrics, so the enable dialog carries Render's whole _Note on Logs and Metrics_; the description ends with Render's "Learn more."; a Restart, which keeps the cache, never counts as a purge; Last purged reads the newest purge however old; and a failed save reads Render's sentence under the field. **Status:** done (2026-12-22)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Request logs and request metrics leave out responses served from the edge cache, as Render's do — **DONE** | 2h | — |
| [t002](done/t002.md) | The enable dialog carries Render's whole _Note on Logs and Metrics_ in eight locales — **DONE** | 30m | t001 |
| [t003](done/t003.md) | A Restart never counts for Last purged — **DONE** | 1h | — |
| [t004](done/t004.md) | Last purged reads the newest purge, deploy or enable however old, with no 720-hour window — **DONE** | 1h | t003 |
| [t005](done/t005.md) | A failed save reads Render's "Couldn't save the cache profile. Try again." under the field — **DONE** | 45m | — |
| [t006](done/t006.md) | An edge caching docs page, and the section's "Learn more." to it — **DONE** | 45m | — |
| [t007](done/t007.md) | Verify on dev-1 and on production, at 1440 and 390 px in eight locales — **DONE** | 45m | t002, t004, t005, t006 |
| [t008](done/t008.md) | Render parity — **DONE** | 30m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 45m | t008 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t009, t010 |

Total: **11 tasks, about 8h25m**.

## What Render does

Read 2026-12-14 from Render's public dashboard bundle by [w1/m1127](../m1127/README.md) t001 and recorded in [service-settings-page § Edge Caching](../../../../docs/render-artifacts/service-settings-page.md#edge-caching):

- The description ends "Learn more." to `/web-service-caching`.
- **Enable edge caching?** ends with **Note on Logs and Metrics**: "Cached responses will not reach your application server. These requests:" with "Will not appear in service logs or request metrics", "Will only be logged if they are cache misses or explicitly bypass the cache (e.g., Cache-Control: no-store)" and "May cause request volumes in logs or dashboards to appear lower".
- **Last purged** comes from `serviceEvents(serviceId, include: ["DeployStarted", "EdgeCachePurged", "EdgeCacheEnabled"], limit: 1)`, with no time window. Render's Restart opens no deploy (its feed shows a server restart), so it never reads as a purge.
- A failed save reads "Couldn't save the cache profile. Try again." under the field.

## bex today (`main` at `f331e40eae`)

- Request logs and the host/path request metrics read Traefik's access log (`deploy/gitops/base/values/traefik.values.yaml` `accessLog`, shipped by `deploy/gitops/base/log-shipper.yaml`'s `request_logs` pipeline, read by `lego/backend/internal/logs/loki.go` and `lego/backend/internal/metrics/lokisource.go`); the unfiltered request count, latency and bandwidth read Traefik's Prometheus counters (`lego/backend/internal/metrics/service.go`). Traefik sits in front of the service's edge-cache tier (`lego/operator/internal/controller/edge_cache.go`), so every request is logged and counted, hits included: walked on dev-1 on 2026-12-14, Traefik logged seven requests to a caching service and the app logged its two misses.
- So the enable dialog keeps only "Cached responses will not reach your application server." (`services.edgeCachingEnableConfirm*`, `dashboard/src/features/services/locales/*.ts`).
- `edge-caching-section.tsx` has no Learn more, because `bex.co/docs` has no edge caching page; those docs are built from the private repository `bex-co/eden-cms-v2`, and a worker pushes there only with the user's permission ([w4/730](../../../w4/done/730.md), [w4/823](../../../w4/823.md)).
- A Restart opens a deploy row (`CreateRestartDeploy`, `lego/backend/internal/deploys/service.go`) and its `deploy_started` counts in `lastPurgeOf` (`dashboard/src/features/services/lib/edge-cache-state.ts`), though the cache keeps its entries across a restart (`edgeCacheRevision`, `lego/operator/internal/controller/edge_cache.go`).
- `useEdgeCacheLastPurge` (`dashboard/src/features/services/hooks/use-edge-cache.ts`) asks for events at most `BEX_MAX_QUERY_HOURS` (720) back, so an older newest event reads "Never".
- A failed save toasts the server's refusal or bex's own sentence, as bex's other Settings rows do.

## Definition of done

1. On a caching web service, a request the edge cache answers without reaching the app (`HIT`, and a stale answer served from the cache) appears in neither the service's request logs nor its request metrics, on REST, GraphQL, MCP and the dashboard; a miss, a bypass and a revalidation still appear. Walked on production in `bex-canary` on a disposable Starter web service under the $1 rule ([w4/850](../../../w4/done/850.md)), because the shipper and Traefik settings take effect through gitops.
2. Turning caching on opens "Enable edge caching?" with Render's whole _Note on Logs and Metrics_ in all eight locales.
3. After a Restart, Last purged still reads the purge, deploy or enable before it; an event older than 720 hours still reads as itself, not "Never".
4. A refused save reads Render's sentence under the field in eight locales.
5. The description ends "Learn more." to bex's edge caching docs page, or, while the user has not allowed a push to `bex-co/eden-cms-v2`, the page text waits in a parked w1 note on that gate and ADR018's Edge caching row records the missing link as awaiting sign-off.
6. Each of the five matches Render's on dev-1 at 1440 and 390 px in eight locales, and ADR018's Edge caching row and `service-settings-page.md` drop each difference that closed.

## Source + Goal linkage

- **Source:** promoted from [w1/286](../286.md) on 2026-12-15 by `/loopx w1`, which [w1/m1127](../m1127/README.md) t005 filed on 2026-12-14 with the five differences m1127 left.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). The note's first difference offered "match Render, or sign it off"; under parity first the milestone matches Render, and keeps the sign-off only for what it cannot match.
- **Expected outcome:** a team that turns caching on reads Render's promise about logs and metrics and finds it true; Last purged is right after a restart and for a service that has not deployed in a month; the section links to its docs and reports a failed save where Render does.
- **Why now:** w1/m1127 shipped the section on 2026-12-15 and ADR018's Edge caching row lists these five as unsigned differences; the code is fresh.
- **Render parity:** included. t001 changes REST, GraphQL, MCP and dashboard request logs and metrics, t003 and t004 may change the event reads every surface shares, and t002, t005 and t006 change the dashboard.

## Unblocked 2026-12-22 (`/pm unblock`, verified evidence)

- **Affects:** t007 step 2, then t011. **Source:** the gate `pin must carry e25b2dbc00` cleared by itself; no decision was needed.
- **Evidence:** pin `d5815b32e711` descends from `e25b2dbc00` (`git merge-base --is-ancestor`), and production rolled to it at 2026-12-22T15:41Z: bex-api, the operator and the dashboard run its image digests with every replica updated and available. Both Traefik pods keep `Cf-Cache-Status` in the access log, and all 19 log shippers have the `served_from_edge_cache` rule mounted.
- **Next:** walk t007 step 2 in `bex-canary`, sending enough misses to reach both cache replicas and reporting any 504, then close with t011.
