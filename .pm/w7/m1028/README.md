# w7 · m1028 — An awake web service with no ready instance answers Render's 502 tagged no-deploy on its direct route too

**Worker:** worker7 **Goal:** when the only instance of an awake web service routed straight to its Kubernetes Service is unready, every request gets bex's `502` + `X-Render-Routing: no-deploy` answer (w9/m789's contract), never Traefik's raw `503 no available server`, while the app's own 503s pass through unchanged. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Reproduce Traefik's `503 no available server` on the recovered mock cluster](t001.md) | 30m | w7/m1026 t004 |
| t002 | [Send a direct route with no ready endpoint to the `no-deploy` answer](t002.md) | 1h15m | t001 |
| t003 | [Route guard and mock-cluster tests](t003.md) | 45m | t002 |
| t004 | [Production replay in `bex-canary`](t004.md) | 30m | t003 |
| t005 | [Render parity](t005.md) | 30m | t004 |
| t006 | [Simplify](t006.md) | 20m | t005 |
| t007 | [Test coverage](t007.md) | 30m | t005 |
| t008 | [Closeout](t008.md) | 10m | t007 |

Total: **8 tasks, ~4h30m**.

## Definition of done

1. On production, while the only instance of an awake web service (its Ingress pointing straight at its Kubernetes Service) fails its health check, every request answers `502` tagged `X-Render-Routing: no-deploy`, with no `no available server` text and no `Retry-After`.
2. An app that answers 503 itself still reaches the client as its own 503.
3. Unchanged: suspended, maintenance and spin-up answers keep `503`; activator-routed cases stay `502` + `no-deploy` (w9/m789).
4. An operator test pins the rendered route, and a mock-cluster check pins both the no-endpoint answer and the app's own 503.

## Source + Goal linkage

- **Source:** [w8-routine/282](../../w8-routine/done/282.md) (`/qa-find-bugs-cli` sweep 7794, 2026-11-12; narrowed 2026-12-05 to this Traefik half after [w9/m789](../../w9/done/m789/README.md) shipped the activator half), promoted here 2026-12-11 by `/pm-brainstorm` "one aspect of render parity for w7". It was blocked on a cluster with the Traefik edge, which w7/m1026 restores. Rechecked on `main` at `f299f25fa3`: no change to the direct route's no-endpoint answer since.
- **Render** (read 2026-12-11): [Troubleshooting your deploy](https://render.com/docs/troubleshooting-deploys) lists "Your service's only instance is failing repeated health checks" under `502 Bad Gateway`; Render's edge tags it `x-render-routing: no-deploy` ([no-deploy-response.md](../../../docs/render-artifacts/no-deploy-response.md)).
- **Goal linkage:** ADR008 § Render parity first: the answer a client sees when a service cannot serve.
- **Expected outcome:** an unhealthy awake service reads as the app's failure, in Render's words, on every route.
- **Why now:** its only gate was a cluster with the Traefik edge (w7/m1026). It also finishes w9/m789.
- **Risk:** a status-code error-page middleware alone would rewrite an app's own 503s; t002 must tell Traefik's no-endpoint answer from the app's.
- **Render parity included:** a tenant-facing edge answer.

