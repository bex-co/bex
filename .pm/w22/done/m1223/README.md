# w22 · m1223 — A Metrics page's burst of chart reads costs bex-api one List of Apps and one Kratos whoami per pod, and CPU and Memory draw within 0.5 s of their sections

**Worker:** worker22 **Goal:** the CPU and Memory charts on the busiest request-log service's Metrics page draw within 0.5 s of their sections, on a hard load and on an in-app navigation, because the page's burst of reads no longer waits in bex-api for a List of Apps and a Kratos whoami per read. **Status:** done 2026-12-28 (t001, t002, t004 and t005 done in `6738b0f15b`; t003 cites [w22/132](../../done/132.md)'s closing reading on pin `af22c9386f59` for points 3 and 4, and its own trace of 2026-12-24 for points 1 and 2)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | bex-api: a service metrics read finds its service with one List, shared with the page's other reads, on REST, GraphQL and MCP — **DONE** | 45m | — |
| [t002](done/t002.md) | bex-api: a page's burst of requests on one session waits for one Kratos whoami in flight per pod, not one each — **DONE** | 1h | — |
| [t003](done/t003.md) | Production: 5 hard loads and 5 in-app navigations with w22/118's method, traced, and no shed (timed once on 2026-12-24; times again after w22/129) — **DONE** | 45m | t001, t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t001, t002 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t001, t002 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t003, t004, t005 |

Total: **6 tasks, ~3h25m**.

## Definition of done

1. A service metrics read sends at most one List of Apps of its own, on REST, GraphQL and MCP, and the page's 12 chart reads in flight together send one. Each read still runs its own authorization check and audit row, and a service whose delete was accepted still answers as not found (t001).
2. A page's burst of requests on one Kratos session sends at most one whoami for that session at a time from each bex-api pod (t002). Alternatively, if t002 takes its configuration option, a traced burst shows each whoami answering within 10 ms. Admission, shedding, the invalid-session charge and sign-in recording are unchanged, and the revocation semantics are written down in [ADR012](../../../../docs/ADR012-auth.md).
3. On production, the busiest request-log service's Metrics page at the default 12-hour range: the CPU and Memory charts draw within 0.5 s of their chart reads leaving on 5 hard loads, and within 0.5 s of their sections appearing on 5 in-app navigations from Events (hard-load bar amended 2026-12-28 by the user's decision; see the last section), with [w22/118's method](../../done/118.md#reading-on-production-2026-12-23-loopx-w22-every-chart-read-goes-alone-and-nothing-is-shed-but-cpu-and-memory-draw-055-to-106-s-after-their-sections).
4. The page's session is not shed: `bex_api_auth_admission_sheds_total` is unchanged for every cause on every bex-api pod, and no answer during the runs is a 429 or carries `RATE_LIMITED` or `AUTH_OVERLOADED`.
5. A test pins each mechanism and fails without it.
6. Then w22/m1222/t006 times again, or cites t003's reading, for [w22/m1222](../../blocked/m1222/README.md)'s definition of done point 1.

## Progress (2026-12-23, `/loopx w22`)

- **Points 1, 2 and 5 hold in the code** ([t001](done/t001.md), [t002](done/t002.md), [t005](done/t005.md)). A service metrics read lists its service once, on REST, GraphQL and MCP, and a page's 12 GraphQL reads in flight together send one List. A pod sends Kratos at most one whoami of a session at a time: the first request's, then one shared by every request that arrived during it. No request is judged by a whoami that began before it arrived, so the revocation semantics are unchanged, and [ADR012 §8d](../../../../docs/ADR012-auth.md#8d-revocation-latency-w21085) records them. Admission, sheds, the invalid-session charge and the sign-in record count each request.
- **Points 3 and 4 wait for production** (t003). Its trace should find one List of Apps per pod for the page's burst, and at most two whoamis of the session per pod, one at a time.
- **2026-12-24:** t003's reading on pin `21240698efad` (below) found points 1, 2 and 4 holding and point 3 not met. The rate-limit transaction now queues the burst, and [w22/129](../../done/129.md) carries it.
- **2026-12-24, later:** w22/129 reached production (pin `9041f9a5e17a`) and [its reading](../../done/129.md#reading-on-production-2026-12-24-loopx-w22-pin-9041f9a5e17a-the-rate-limit-queue-is-gone-but-cpu-and-memory-still-miss-05-s-on-most-loads) timed this page with t003's method: no request waits on its rate-limit rows, nothing is shed, and point 3 still does not hold (CPU 0.47 to 0.77 s after its section on 5 hard loads and 0.40 to 0.60 s on 5 in-app navigations). Each large chart read spends 110 to 130 ms in graphql-go completing its values, and [w22/130](../../done/130.md) carries that. t003 may cite that reading for points 3 and 4 once w22/130 closes, or time again.
- **2026-12-24, evening:** w22/130 reached production (pin `5582f3d1acad`) and [its reading](../../done/130.md#reading-on-production-2026-12-24-loopx-w22-pin-5582f3d1acad-the-large-reads-complete-in-a-few-milliseconds-now-but-cpu-and-memory-still-miss-05-s-on-every-load) timed this page with t003's method: the large reads spend 5 to 44 ms in bex-api after their source answers, nothing is shed, and point 3 still does not hold (CPU 0.50 to 0.74 s after its section on 5 hard loads and 0.56 to 0.66 s on 5 in-app navigations). A percentage read of the burst spends 0.05 to 0.16 s in the cluster and 0.4 to 0.5 s between the cluster and the browser, and [w22/132](../../done/132.md) carries that. t003 may cite that note's reading once it closes, or time again.
- **2026-12-28:** w22/132 closed against the bars the user restated that day ([its reading](../../done/132.md#reading-on-production-2026-12-28-loopx-w22-pin-af22c9386f59-both-bars-hold-on-all-10-runs), pin `af22c9386f59`). On 5 hard loads CPU drew 0.39 to 0.47 s after the chart reads left and Memory 0.42 to 0.44 s; on 5 in-app navigations from Events CPU drew 0.37 to 0.48 s after its section and Memory 0.38 to 0.45 s. `bex_api_auth_admission_sheds_total` did not move on either pod, and every answer was 200. t003 may cite that reading for points 3 and 4.

## Unblock record (2026-12-24, `/loopx w22`): production runs `6738b0f15b`

- **Affected:** w22/m1223/t003. **Source:** verified finding, not a user decision.
- **The gate holds.** Pin `21240698efad` (commit `830415b5c5`, 2026-12-24T04:18Z) carries `6738b0f15b` (`git merge-base --is-ancestor`). Read from the cluster at 04:47Z:
  - bex-api's ReplicaSet on the pin's image was created at 04:24:37Z. Its two pods started at 04:24:37Z and 04:24:48Z, both Ready, and they are the Service's only endpoints. The Deployment reports 2 updated replicas and none terminating.
  - The dashboard's ReplicaSet on the pin's image was created at 04:24:36Z, and its two pods started at 04:24:36Z and 04:24:55Z.
- **What remains:** nothing outside this milestone. It leaves `blocked/`.
- **Next:** t003 times 5 hard loads and 5 in-app navigations from Events on this pin, reads the sheds before and after, and traces one hard load on both pods. Then t006 closes the milestone, or t003 files what is left and parks it behind that note.

## Reading on production (2026-12-24, `/loopx w22`, pin `21240698efad`): whoami and the List are cheap now, but the burst queues on its rate-limit rows, and CPU still draws 0.63 to 0.80 s after its section on a hard load

- **Method.** As w22/118, from 04:55Z to 05:02Z, with the same bex-api and dashboard pods throughout. The QA user (logged out afterwards) opened the busiest request-log service's Metrics page at the default 12-hour range. It is bex's own and was the busiest by request lines over the hour before. From the measuring host an unauthenticated `{ __typename }` answered in 0.27 to 0.38 s through Cloudflare's SJC edge, and 0.65 s once, each on a new connection. A script in the page used the page's clock. It noted when the CPU and Memory titles first drew, when each chart first drew its line, and each GraphQL request's metric, send time, answer time, status and body. Each hard load opened a new tab, and each in-app run loaded Events and clicked Metrics.
- **Runs.** A chart's draw and the first read's departure are in seconds after the section appeared, a read's time from its send to its answer. Bold marks a chart that missed 0.5 s.

| Run | Sections appear | First chart read leaves | CPU draws | Memory draws | CPU% answered in | MEMORY% answered in |
| --- | --- | --- | --- | --- | --- | --- |
| Hard load 1 (04:55:42Z) | 0.93 after navigation | +0.09 | **+0.70** | **+0.64** | 0.61 | 0.54 |
| Hard load 2 (04:55:48Z) | 0.78 | +0.09 | **+0.80** | **+0.55** | 0.70 | 0.45 |
| Hard load 3 (04:55:53Z) | 1.78 | +0.09 | **+0.65** | +0.48 | 0.56 | 0.39 |
| Hard load 4 (04:56:00Z) | 0.77 | +0.10 | **+0.67** | **+0.79** | 0.57 | 0.69 |
| Hard load 5 (04:56:05Z) | 1.43 | +0.09 | **+0.63** | **+0.55** | 0.54 | 0.47 |
| In-app 1 (04:56:21Z) | 0.08 after the click | −0.01 | +0.45 | +0.46 | 0.46 | 0.47 |
| In-app 2 (04:56:29Z) | 0.07 | −0.01 | +0.49 | +0.47 | 0.50 | 0.48 |
| In-app 3 (04:56:38Z) | 0.06 | −0.01 | +0.31 | +0.48 | 0.32 | 0.49 |
| In-app 4 (04:56:46Z) | 0.06 | −0.01 | +0.49 | **+0.65** | 0.50 | 0.66 |
| In-app 5 (04:56:54Z) | 0.07 | −0.01 | **+0.58** | **+0.64** | 0.59 | 0.65 |

- **What the runs show.**
  - Each chart drew within 1 ms of its percentage read's answer.
  - Against pin `c021b2d71208` (w22/m1222's reading), a hard load is unchanged: CPU 0.63 to 0.80 s after its section (before: 0.64 to 0.82 s) and Memory 0.48 to 0.79 s (0.42 to 0.78 s). In-app, CPU drew 0.31 to 0.58 s after its section (0.33 to 0.77 s) and Memory 0.46 to 0.65 s (0.48 to 0.79 s).
  - Five hard loads at 04:55Z, before the script named each read, drew CPU 0.48 to 0.74 s and Memory 0.66 to 0.79 s after their sections.
  - The page's 12 chart reads took 0.25 to 0.70 s on a hard load and 0.29 to 0.67 s in-app, the 64-byte `CPU_TARGET` 0.32 to 0.65 s. Sent alone at 05:02Z, five times each, CPU% took 0.26 to 0.33 s, MEMORY% 0.24 to 0.39 s and `CPU_TARGET` 0.24 to 0.31 s.
- **Shedding: none.** `bex_api_auth_admission_sheds_total` was 0 for all 18 series on both bex-api pods at 04:49:53Z, at 04:57:26Z and at 05:02:20Z. Every answer was 200, and none carried `RATE_LIMITED` or `AUTH_OVERLOADED`.
- **Traced.** pprof execution traces of both pods covered one hard load at 04:57:07Z, and were deleted afterwards. On it CPU drew 0.64 s and Memory 0.57 s after their sections. The page's 15 requests split 7 and 8 to the pods.
  - **bex-api's time per request:** 66 to 266 ms on one pod, and 665 ms for the batch whose `ServiceEvents` member waited 378 ms for its Postgres query. 78 to 330 ms on the other.
  - **Kratos whoami (t002 holds):** each pod sent three whoamis of the session during the burst, one at a time and none at once: the first request's, the first chart read's, and one shared by every request that arrived during that one. Each took 7 to 20 ms, and a request waited 7 to 25 ms for its whoami (before: 5 to 221 ms).
  - **The List of Apps (t001 holds, but its sharing does not come into play):** each of the 12 chart reads sent one List, 5 on one pod and 7 on the other, and none sent two. The API server answered every List of the burst in 2 to 6 ms (before: up to about 100 ms). The reads reached the List 7 to 56 ms apart, so no two shared one. The page's two batched requests sent 6 more Lists of their own, 3 to 6 ms each.
  - **The rate-limit transaction is now the largest wait:** 10 to 162 ms per request (before: 0 to 34 ms, 87 ms once). `TakeRateLimitBuckets` (`lego/backend/internal/store/ratelimit.go`) locks the caller's bucket row and then the workspace's with `SELECT … FOR UPDATE`, and holds the first for five more round trips, through its commit. Since the whoamis no longer spread the requests, the burst's transactions on both pods queue on those two rows: in the burst's 0.6 s the `FOR UPDATE` statements waited 478 ms in all on one pod and 441 ms on the other, and 111 ms at most.
  - **The two percentage reads** spent 119 and 232 ms in bex-api: 20 and 24 ms for the whoami, 36 and 105 ms in the rate-limit transaction, and 51 and 80 ms executing, of which 5 ms each waiting for the List and 26 and 55 ms in Prometheus. The client saw them answer in 0.48 and 0.55 s.
- **Verdict.**
  - Point 1: **holds.** Each service metrics read sends one List, and the test pins 12 reads in flight together sending one.
  - Point 2: **holds.** One whoami of the session at a time from each pod.
  - Point 3: **not met.** CPU drew 0.63 to 0.80 s after its section on every hard load and Memory missed on 4 of 5. In-app, CPU missed once and Memory twice.
  - Point 4: **met.**
  - Point 5: holds ([t005](done/t005.md)).
  - What is left for point 3: on a hard load the reads leave 0.09 s after the sections and a read alone takes 0.24 to 0.39 s, so a percentage read has about 0.1 s in bex-api, where it spends 0.12 to 0.23 s, most of the difference in the rate-limit queue. [w22/129](../../done/129.md) carries it. t003 times again once it ships, or cites its reading, and then t006 closes the milestone.

## Where the time goes (2026-12-23, pin `c021b2d71208`)

From [w22/128](../../done/128.md) and [w22/m1222's reading](../../blocked/m1222/README.md#reading-on-production-2026-12-23-loopx-w22-pin-c021b2d71208-nothing-is-shed-and-the-percentages-fit-but-cpu-and-memory-still-draw-033-to-082-s-after-their-sections):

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
- **Why now:** [w22/m1222](../../blocked/m1222/README.md)'s definition of done point 1 waits on it, and through it [w22/m1176](../../blocked/m1176/README.md)'s point 3.
- **Render parity omitted:** no field, value, error or shape changes on REST, GraphQL, MCP or the dashboard. Only bex-api's time in a burst changes. Render's own charts cannot be timed without a Render account ([w10/002](../../../w10/blocked/002.md)).

## Unblock record (2026-12-28, `/unblock w22`): the hard-load bar is measured from the chart reads leaving, not from the sections appearing

- **IDs:** w22/m1223 (t003, t006), with w22/132 and w22/m1222.
- **Source:** the user's decision on w22/132, [recorded there](../../done/132.md).
- **Decision:** definition of done point 3's hard-load bar is measured from the chart reads leaving. The in-app bar does not change.
- **Remaining gate:** w22/132 closes against the amended bar.
- **Next (worker):** t003 cites w22/132's closing reading, or times the page again, against the amended point 3; then t006 closes the milestone.

## Unblock record (2026-12-28, `/loopx w22`): w22/132 closed against the amended bar

- **Affected:** w22/m1223 (t003, t006). **Source:** verified finding, not a user decision.
- **The gate holds.** w22/132 closed in `0450811e20` with both restated bars met on all 10 runs ([its reading](../132.md#reading-on-production-2026-12-28-loopx-w22-pin-af22c9386f59-both-bars-hold-on-all-10-runs)). At 08:34Z its pin `af22c9386f59` (commit `75072d4762`, 2026-12-28T01:55Z) was still the newest on `origin/main`, and it carries `6738b0f15b` (t001, t002) and `112162b399` (`git merge-base --is-ancestor`).
- **What remains:** nothing. t003 cites that reading, and t006 closes the milestone.

## Closing (2026-12-28, `/loopx w22`): every point of the definition of done holds

- **Point 1: holds.** On t003's trace of 2026-12-24 (above) each of the 12 chart reads sent one List of Apps and none sent two, each answered in 2 to 6 ms. `TestGraphQLChartReadsOfOneServiceShareOneLookup`, `TestRESTAndMCPReadsOfAServiceListItOnce` and the refusal and deletion tests beside them (`lego/backend/internal/metrics/shared_lookup_test.go`) pass on `main` at `0450811e20`.
- **Point 2: holds.** On the same trace each pod sent the session's whoamis one at a time, 7 to 25 ms a request. `TestOneSessionsBurstSendsKratosOneWhoamiAtATime`, `TestASessionRevokedDuringAWhoamiIsRefusedOnTheNextRequest` and `TestASharedWhoamiCountsEachRequest` (`lego/backend/internal/api/auth_session_flight_test.go`) pass on `main`, and no commit since `6738b0f15b` changed the shared whoami or the shared List. [ADR012 §8d](../../../../docs/ADR012-auth.md#8d-revocation-latency-w21085) records the revocation semantics.
- **Point 3: holds**, against the amended hard-load bar. w22/132's reading timed the busiest request-log service's Metrics page at the default 12-hour range with w22/118's method, as the QA user, on pin `af22c9386f59` from 08:26Z to 08:30Z:
  - 5 hard loads: CPU drew 0.389 to 0.471 s after the chart reads left and Memory 0.415 to 0.438 s. Measured from the sections they drew 0.533 to 0.671 s after them; the amended bar does not count the 0.13 to 0.22 s before the reads leave.
  - 5 in-app navigations from Events: CPU drew 0.372 to 0.484 s after its section and Memory 0.375 to 0.450 s.
- **Point 4: holds.** None of the 18 series of `bex_api_auth_admission_sheds_total` moved on either bex-api pod between 08:26:11Z and 08:29:28Z. Every answer of the runs was 200, and none carried `RATE_LIMITED` or `AUTH_OVERLOADED`.
- **Point 5: holds** ([t005](done/t005.md)): each mechanism, reverted in turn, failed its test.
- **Point 6:** [w22/m1222](../../blocked/m1222/README.md)'s README records this closing, and its t006 may cite this reading for its point 1, which has the same bars.
