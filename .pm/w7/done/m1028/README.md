# w7 · m1028 — An awake web service with no ready instance answers Render's 502 tagged no-deploy on its direct route too

**Worker:** worker7 **Goal:** when the only instance of an awake web service routed straight to its Kubernetes Service is unready, every request gets bex's `502` + `X-Render-Routing: no-deploy` answer (w9-routine/m789's contract), never Traefik's raw `503 no available server`, while the app's own 503s pass through unchanged. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Reproduce Traefik's `503 no available server` on the recovered mock cluster](done/t001.md) — **DONE** | 30m | w7/m1026 t004 |
| t002 | [Send a direct route with no ready endpoint to the `no-deploy` answer](done/t002.md) — **DONE** | 1h15m | t001 |
| t003 | [Route guard and mock-cluster tests](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [Production replay in `bex-canary`](done/t004.md) — **DONE** | 30m | t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t007 |

Total: **8 tasks, ~4h30m**.

## Definition of done

1. On production, while the only instance of an awake web service (its Ingress pointing straight at its Kubernetes Service) fails its health check, every request answers `502` tagged `X-Render-Routing: no-deploy`, with no `no available server` text and no `Retry-After`.
2. An app that answers 503 itself still reaches the client as its own 503.
3. Unchanged: suspended, maintenance and spin-up answers keep `503`; activator-routed cases stay `502` + `no-deploy` (w9-routine/m789).
4. An operator test pins the rendered route, and a mock-cluster check pins both the no-endpoint answer and the app's own 503.

## Source + Goal linkage

- **Source:** [w8-routine/282](../../../w8-routine/done/282.md) (`/qa-find-bugs-cli` sweep 7794, 2026-11-12; narrowed 2026-12-05 to this Traefik half after [w9-routine/m789](../../../w9-routine/done/m789/README.md) shipped the activator half), promoted here 2026-12-11 by `/pm-brainstorm` "one aspect of render parity for w7". It was blocked on a cluster with the Traefik edge, which w7/m1026 restores. Rechecked on `main` at `f299f25fa3`: no change to the direct route's no-endpoint answer since.
- **Render** (read 2026-12-11): [Troubleshooting your deploy](https://render.com/docs/troubleshooting-deploys) lists "Your service's only instance is failing repeated health checks" under `502 Bad Gateway`; Render's edge tags it `x-render-routing: no-deploy` ([no-deploy-response.md](../../../../docs/render-artifacts/no-deploy-response.md)).
- **Goal linkage:** ADR008 § Render parity first: the answer a client sees when a service cannot serve.
- **Expected outcome:** an unhealthy awake service reads as the app's failure, in Render's words, on every route.
- **Why now:** its only gate was a cluster with the Traefik edge (w7/m1026). It also finishes w9-routine/m789.
- **Risk:** a status-code error-page middleware alone would rewrite an app's own 503s; t002 must tell Traefik's no-endpoint answer from the app's.
- **Render parity included:** a tenant-facing edge answer.


## Findings, 2026-12-12

Before the change the shared mock Traefik routed an awake dev-7 Ingress directly to its Service on 8080. The instance returned 200 on /health and deliberately answered 503 with `no available server` on /. Failing the probe withdrew the only ready endpoint. The same route returned HTTP 503, `Content-Type: text/plain; charset=utf-8`, `X-Content-Type-Options: nosniff`, no routing tag and the same body. Status and body cannot distinguish these cases.

The [pinned load balancer](https://github.com/traefik/traefik/blob/v3.7.17/pkg/server/service/loadbalancer/wrr/wrr.go#L161-L168) writes the empty-pool response before contacting a server. On a direct route the existing last middleware uses Go's first upstream response byte to distinguish a proxied 503. Only a local 503 becomes the activator's no-deploy answer. This adds no retry or response buffering. The initial implementation disabled the rule on activator, cache and maintenance routes. REST, GraphQL, MCP and dashboard events and status readers are unchanged.

- `TestOriginServerMiddlewareIsWebServiceOnly` failed before the route flag, passed with it, and now verifies continuity on the activator route.
- `bash scripts/mock-edge-no-deploy.sh 7` ran the pinned Traefik with the local plugin and an isolated Ingress class in dev-7. With the old plugin it failed on the raw 503. With the fix it passed the app's identical 503, five consecutive tagged 502s with no Retry-After, and the app's 503 again after recovery. The test uses the class annotation so the probe can disable cluster-wide discovery.
- `TestNoDeployOnlyWithoutAnUpstreamResponse` covers a real proxied 503 with Retry-After, an indirect 503, POST and HEAD. The plugin passed compiled race tests and Yaegi. The pinned Docker integration covered streams, compression and upgrade. Existing activator tests cover suspension, maintenance and wake. The simplify pass reused the existing writer and avoided body matching.

**Production replay, 2026-12-12 UTC.**

Production pin `09b9f37289bc` carries `070d31752d` (verified by ancestry on 2026-12-12). The pinned operator is live and Traefik mounts bex-client-ip-headers-plugin-d5h4ht5t98.

A disposable Free Node service served an intentional 503 with the same body as Traefik and no nosniff header. Its health endpoint failed on demand for 70 s. At 11:27:14 the first request after endpoint withdrawal leaked Traefik’s 503 (nosniff), followed by seven tagged 502s. On a repeat, the direct route had zero ready endpoints at 11:29:04, the middleware lost noDeploy, two raw 503s escaped at :05 and :06, and the activator then returned 47 tagged 502s. The app's own 503 passed before and after. REST, GraphQL and MCP agreed on both server_failed and server_available pairs.

The first deploy gave 502 no-deploy. A disposable Starter in the billing-excluded canary workspace showed the untagged default maintenance 503, 200 after disabling it, then 503 suspend-by-user. Both fixtures returned 404 after deletion. The m1027 HTML wake on this pin gave 503 hibernate-pending-wake.

**Follow-up.** `784d6e143f` keeps noDeploy enabled as the Ingress switches between the Service and activator. The updated operator test failed before the change and passed after it. In dev-7 the pinned Traefik preserved a stand-in upstream's 503 with the fallback on, then returned 502 on switching back to the empty Service and passed the app's 503 after recovery.

Production pin `0b0f9c8a8d77` carries `784d6e143f` (verified by ancestry on 2026-12-12).

At 16:56 UTC the controller manager and both activator replicas were ready on the pinned digest. Two disposable Node services in `bex-canary` deliberately served 503 with the same body as Traefik. A POST failed each health endpoint for 70 s. Both clients timed out during the first run alongside Kubernetes TLS timeouts. We discarded that partial run and repeated both after recovery.

From 16:58:24 through 16:59:56 UTC the complete 80-request runs gave:

| Route | 502 no-deploy | App 503 | Raw 503 |
| --- | ---: | ---: | ---: |
| Starter, direct throughout (25 zero-ready samples) | 48 | 32 | 0 |
| Free, direct to activator and back (40 activator samples) | 55 | 25 | 0 |

Each 502 had the Bad Gateway body and no Retry-After. The app's own 503 passed unchanged before and after. All 110 middleware observations had noDeploy enabled. First deploy returned 502 no-deploy, default maintenance returned untagged 503, suspension returned 503 suspend-by-user and a hibernated Free service returned the HTML 503 hibernate-pending-wake. REST, GraphQL and MCP agreed on event identities and timestamps for both failure/recovery histories and the sleep/wake pair. The dashboard consumes the same GraphQL events. All three disposable services returned 404 after deletion. The cases agree with [Render](https://render.com/docs/troubleshooting-deploys) and ADR007's routing table.
