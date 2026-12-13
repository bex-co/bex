# w22 · m1089 — bex-api stops being CPU-throttled: a limit sized to its bursts, pprof on loopback, and the replica that spends 2.4× the CPU explained

**Worker:** worker22 **Goal:** bex-api answers every route at the speed its unthrottled replica already shows, because its CPU limit no longer clips its bursts, and the background work that makes one replica spend more than twice the other's CPU is named. **Status:** blocked (t001, t002, t005, t006 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | bex-api's CPU limit fits its bursts: `limits.cpu` 200m → 1, a request that covers what it uses — **DONE** | 30m | — |
| [t002](done/t002.md) | bex-api serves pprof on its pod's loopback, as the operator does, and the throttling alert says how to reach it — **DONE** | 40m | — |
| [t003](t003.md) | Profile the replica that spends 2.4× its sibling's CPU at the same request rate, and name what it runs | 45m | t002 |
| [t004](t004.md) | Production before and after: throttling, same-route latency on both replicas, and the App projection pass | 45m | t001 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t003, t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t003, t004 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~3h35m**.

## Definition of done

1. On production, over the 24 hours after the deploy that carries t001, each bex-api replica's `api` container is throttled in at most 5% of its CFS periods. Before: the steady-state per-replica 5-minute ratio had a median of 11.7% and a p90 of 60% over the 7 days to 2026-12-13, and one replica read 84% over the last 3 hours.
2. `BexPlatformContainerCPUThrottled` does not fire for a bex-api pod in the 7 days after that deploy. It fired for 9 bex-api pods in the 7 days to 2026-12-13.
3. The same routes answer alike on both replicas, at or below what the unthrottled replica answered before: means of at most 0.07 s for `/v1/agent-session-model-credentials` and at most 0.015 s for `GET /metrics`, and a p95 of at most 0.5 s for `/v1/agent-session-credentials`.
4. The App projection pass (`bex_controlplane_reconcile_pass_seconds`) averages at most 1 s on each replica. Before: 2.7 s on the throttled replica and 0.85 s on the other.
5. bex-api's pprof listens on loopback only, and a test fails if it binds anywhere else. The t003 profile names what the busier replica spends its CPU on, and any fix beyond the limit has its own board item.
6. The before and after table is in this README.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnoze where we need performance optimization`, 2026-12-12, item 1. It was verified on production on 2026-12-13 and filed by `/pm` to w22.
  - **Limit:** `limits.cpu: 200m` has stood since bex-api's first commit (`lego/operator/config/api/deployment.yaml:797`). `d56ade4bf3` (w4/671) raised the memory limit and left the CPU limit alone.
  - **Steady-state throttling:** sampled per replica, excluding each pod's first 15 minutes so startup bursts do not count. Over 7 days, 27% of 5-minute samples were at or above 25% throttling, and 13.5% were at or above 50%.
  - **Same-window comparison (last 3 hours):** two replicas of the same ReplicaSet, one 84% throttled and the other 13%, at the same request rate (0.34 and 0.33 req/s).
    - The throttled replica answered `/v1/agent-session-model-credentials` in a mean of 0.119 s against 0.069 s.
    - It answered `/v1/agent-session-credentials` at a p95 of 0.849 s against 0.489 s.
    - It answered `GET /metrics` in a mean of 0.120 s against 0.012 s.
    - Its projection pass averaged 2.7 s against 0.85 s.
  - **Unexplained CPU:** the throttled replica used 0.083 cores and the other 0.035 at the same request rate. bex-api has no leader election, and both replicas run every background loop and the projection pass, so something on that pod is spending the difference. bex-api serves no pprof, so nobody can see what.
- **Goal linkage:** pillars 1 and 3 ([ADR008](../../../../docs/ADR008-vision.md)): every REST, GraphQL and MCP answer and every dashboard read passes through bex-api.
- **Expected outcome:** the tail latency of every route falls to what the unthrottled replica already answers. Every later measurement of a bex-api change is free of throttling noise.
- **Why now:** w21/m421 fixed the same starvation in the operator and added `BexPlatformContainerCPUThrottled`. That alert has fired for bex-api for a week and nothing acted on it. This is the cheapest change with the widest effect, and it goes first so that [m1090](../../m1090/README.md)'s before and after numbers are not throttling noise.
- **Render parity omitted:** this changes only the platform deployment, a debug listener and an alert. No REST, GraphQL, MCP or dashboard field, semantic or error shape changes.
- **Considered and not filed (2026-12-13):**
  - **Namespace-scoped App lookups:** cluster-wide label-selected Lists cost no more than namespaced ones on production's apiserver (median 0.58 s against 0.56 s from a client, almost all round trip). `ListByTenant` stays cluster-wide on purpose (`lego/backend/internal/core/purge.go:40-46`). `outboundIps` on `server` added no measurable time.
  - **A separate projection-pass scaling milestone:** at 39 Apps, the unthrottled replica's pass averages 0.85 s, well inside w5/m369's 10 s bound. Point 4 above covers it.

## Parked (2026-12-13)

- **Shipped in `a0c8b6849a`:** `limits.cpu` 200m → 1 and `requests.cpu` 10m → 100m (t001); bex-api's pprof on `127.0.0.1:6060`, refused at startup on any other address, and the alert's description (t002); `/simplify` (t005) and the tests (t006).
- **The limit is live; pprof is not yet.** Argo's `bex-operator` app tracks `main`, so the new limit rolled out at 2026-12-13T22:37Z, and both replicas run on the platform pool (t001). The pprof listener is in the image, which production runs once the pin carries `a0c8b6849a`.
- **Gate:** pin must carry `a0c8b6849a`, and date gate: 2026-12-14T23:00Z (24 hours after the rollout, as t004 waits). Then:
  1. t003: take a 60 s CPU profile from each replica at the same time (`kubectl -n bex-system port-forward pod/<bex-api> 6060`, then `go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=60`) and name what the busier one runs.
  2. t004: write the before and after table from the 24 hours after the rollout, excluding each pod's first 15 minutes (the pin's rollout restarts them again).
  3. Park again until 2026-12-20T23:00Z for definition of done point 2, seven days without `BexPlatformContainerCPUThrottled` for a bex-api pod, then t007.
