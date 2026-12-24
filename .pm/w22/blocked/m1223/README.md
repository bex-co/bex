# w22 · m1223 — A Metrics page's burst of chart reads costs bex-api one List of Apps and one Kratos whoami per pod, and CPU and Memory draw within 0.5 s of their sections

**Worker:** worker22 **Goal:** the CPU and Memory charts on the busiest request-log service's Metrics page draw within 0.5 s of their sections, on a hard load and on an in-app navigation, because the page's burst of reads no longer waits in bex-api for a List of Apps and a Kratos whoami per read. **Status:** blocked (t001, t002, t004, t005 done; t003 waits for a production pin carrying `6738b0f15b`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | bex-api: a service metrics read finds its service with one List, shared with the page's other reads, on REST, GraphQL and MCP — **DONE** | 45m | — |
| [t002](done/t002.md) | bex-api: a page's burst of requests on one session waits for one Kratos whoami in flight per pod, not one each — **DONE** | 1h | — |
| [t003](t003.md) | Production: 5 hard loads and 5 in-app navigations with w22/118's method, traced, and no shed | 45m | t001, t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t001, t002 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t001, t002 |
| [t006](t006.md) | Closeout | 10m | t003, t004, t005 |

Total: **6 tasks, ~3h25m**.

## Definition of done

1. A service metrics read sends at most one List of Apps of its own, on REST, GraphQL and MCP, and the page's 12 chart reads in flight together send one. Each read still runs its own authorization check and audit row, and a service whose delete was accepted still answers as not found (t001).
2. A page's burst of requests on one Kratos session sends at most one whoami for that session at a time from each bex-api pod (t002). Alternatively, if t002 takes its configuration option, a traced burst shows each whoami answering within 10 ms. Admission, shedding, the invalid-session charge and sign-in recording are unchanged, and the revocation semantics are written down in [ADR012](../../../../docs/ADR012-auth.md).
3. On production, the busiest request-log service's Metrics page at the default 12-hour range: the CPU and Memory charts draw within 0.5 s of their sections appearing, on 5 hard loads and on 5 in-app navigations from Events, with [w22/118's method](../../done/118.md#reading-on-production-2026-12-23-loopx-w22-every-chart-read-goes-alone-and-nothing-is-shed-but-cpu-and-memory-draw-055-to-106-s-after-their-sections).
4. The page's session is not shed: `bex_api_auth_admission_sheds_total` is unchanged for every cause on every bex-api pod, and no answer during the runs is a 429 or carries `RATE_LIMITED` or `AUTH_OVERLOADED`.
5. A test pins each mechanism and fails without it.
6. Then w22/m1222/t006 times again, or cites t003's reading, for [w22/m1222](../m1222/README.md)'s definition of done point 1.

## Progress (2026-12-23, `/loopx w22`)

- **Points 1, 2 and 5 hold in the code** ([t001](done/t001.md), [t002](done/t002.md), [t005](done/t005.md)). A service metrics read lists its service once, on REST, GraphQL and MCP, and a page's 12 GraphQL reads in flight together send one List. A pod sends Kratos at most one whoami of a session at a time: the first request's, then one shared by every request that arrived during it. No request is judged by a whoami that began before it arrived, so the revocation semantics are unchanged, and [ADR012 §8d](../../../../docs/ADR012-auth.md#8d-revocation-latency-w21085) records them. Admission, sheds, the invalid-session charge and the sign-in record count each request.
- **Points 3 and 4 wait for production** (t003). Its trace should find one List of Apps per pod for the page's burst, and at most two whoamis of the session per pod, one at a time.

## Where the time goes (2026-12-23, pin `c021b2d71208`)

From [w22/128](../../done/128.md) and [w22/m1222's reading](../m1222/README.md#reading-on-production-2026-12-23-loopx-w22-pin-c021b2d71208-nothing-is-shed-and-the-percentages-fit-but-cpu-and-memory-still-draw-033-to-082-s-after-their-sections):

- **The page.** CPU drew 0.64 to 0.82 s after its section on 5 hard loads and 0.33 to 0.77 s on 5 in-app navigations. Memory drew 0.42 to 0.79 s after its section. Each chart draws when its percentage read answers. Every read of the page's burst took 0.28 to 0.87 s, the 64-byte `CPU_TARGET` included. One read alone takes about 0.25 to 0.3 s from the measuring host. Nothing was shed.
- **bex-api's time per request in the burst:** 43 to 661 ms. Most requests outside the burst took 6 to 90 ms. The page's 15 requests split 7 or 8 to each pod.
- **Kratos whoami:** 5 to 221 ms per request in the burst (median 68 ms over 29), against 3 to 7 ms alone. bex-api waits for Kratos's answer, not for its own admission gate. Each pod sends 7 or 8 whoamis for one session at once.
- **The List of Apps:** the API server answered each List in 3 to 6 ms or in about 100 ms. A request waited up to 229 ms for its Lists (332 ms on the in-app run). The whoamis spread the reads' arrival at the List over 0.1 to 0.2 s, so w22/m1222/t004's single flight rarely finds a List already in flight to join.
- **Smaller:** the rate-limit transaction (`TakeRateLimitBuckets`, `lego/backend/internal/store/ratelimit.go`) took 0 to 34 ms per request, and 87 ms once. At most 76 ms of a request ran on a CPU.

## Triage findings (2026-12-23, `/loopx w22`, `main` at `2fd39f672b`)

- **Every service metrics read sends two Lists of Apps, and only the second is shared.**
  - `openMetricRead` first runs the read's `named` hook, which for a service is `namedResources` (`lego/backend/internal/metrics/project.go`). It calls `authorizeProjectResource`, then `AuthorizeApp`, on a context without `core.WithAppLookups`, so that List is the read's own.
  - The read then reaches `Service.metrics` (`service.go`), whose `AuthorizeApp` lists again through w22/m1222/t004's single flight.
  - A scratch test that drove the GraphQL `metrics` field as the dashboard's `Metrics` query sends it counted 2 Lists by `bex.co/app-id` for one CPU read. REST (`rest.go`, the service metrics route) and MCP (`mcp.go`, `get_metrics`) take the same `named: s.namedResources`.
  - w22/m1222/t004's `TestChartReadsOfOneServiceShareOneLookup` (`shared_lookup_test.go`) drives `Service.Metrics` directly, so it never meets the first List.
- **Every session request sends its own whoami.**
  - The gate calls `oryAuth.whoami` once per request that carries a session (`lego/backend/internal/api/auth.go`). Nothing shares a whoami between requests that carry the same credential.
  - The bearer path already does share: identical bearers share one Hydra introspection (`oryAuth.group`). `authadmission.go`'s header records that singleflight coalesces only identical tokens.
- **No client-side throttle.** controller-runtime v0.25.3's `GetConfigOrDie` disables client-go's rate limiter (`QPS = -1`), so the List's 100 ms answers come from the API server's side, not from bex-api.

## Source + Goal linkage

- **Source:** promoted from [w22/128](../../done/128.md) on 2026-12-23. That note was filed by w22/m1222/t006, which timed pin `c021b2d71208` and found point 1 unmet.
- **Goal linkage:** pillar 1, [ADR008](../../../../docs/ADR008-vision.md), and [ADR010](../../../../docs/ADR010-observability.md). The Metrics page is where a customer sees an instance's CPU and memory, and these two charts draw last.
- **Expected outcome:** each chart read of the page's burst costs bex-api about what a read alone costs, so CPU and Memory draw within 0.5 s of their sections. Every surface's metrics read, REST and MCP included, sends one List of Apps fewer.
- **Why now:** [w22/m1222](../m1222/README.md)'s definition of done point 1 waits on it, and through it [w22/m1176](../m1176/README.md)'s point 3.
- **Render parity omitted:** no field, value, error or shape changes on REST, GraphQL, MCP or the dashboard. Only bex-api's time in a burst changes. Render's own charts cannot be timed without a Render account ([w10/002](../../../w10/blocked/002.md)).
