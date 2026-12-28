# w22 · m1222 — A service's CPU and memory charts draw within 0.5 s of their Metrics sections, on a hard load and on an in-app navigation

**Worker:** worker22 **Goal:** the CPU and memory charts on a service's Metrics page draw within 0.5 s of their sections appearing, from a host about 0.26 s from bex-api, where they draw 0.55 to 1.06 s after them. **Status:** done (2026-12-28: every task done, and every point of the definition of done holds; see the closing)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Confirm the extra round trip a chart answer over about 10 KB costs, and choose how the four heavy reads fit under it — **DONE** | 45m | — |
| [t002](done/t002.md) | bex-api: a 12-hour CPU, memory or percentage read at 30 s answers under t001's bound, on REST, GraphQL and MCP alike — **DONE** | 1h30 | t001 |
| [t003](done/t003.md) | bex-api: a percentage read sends its usage and limit queries to Prometheus at once — **DONE** | 30m | — |
| [t004](done/t004.md) | bex-api: a metrics read finds its service without a cluster-wide List of Apps on every read — **DONE** | 1h30 | — |
| [t005](done/t005.md) | Dashboard: on an in-app navigation, the chart reads leave with the click, not after the pending skeleton's minimum hold — **DONE** | 1h30 | — |
| [t006](done/t006.md) | Production: 5 hard loads and 5 in-app navigations with w22/118's method, and no shed (timed once on 2026-12-23; times again after w22/m1223) — **DONE** | 45m | t002, t003, t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 40m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, ~8h05m**.

## Definition of done

1. On production, the busiest request-log service's Metrics page at the default 12-hour range: the CPU and Memory charts draw within 0.5 s of their chart reads leaving on 5 hard loads, and within 0.5 s of their sections appearing on 5 in-app navigations from Events. _Hard-load bar amended 2026-12-28 by the user's decision; see the last section._
   - The method is [w22/118's](../118.md#reading-on-production-2026-12-23-loopx-w22-every-chart-read-goes-alone-and-nothing-is-shed-but-cpu-and-memory-draw-055-to-106-s-after-their-sections): the QA user, from a host about 0.26 s from bex-api through Cloudflare, with a script in the page.
   - A section appears when its title first draws, the pending skeleton's title included, as w22/118 counted it.
2. The page's session is not shed: `bex_api_auth_admission_sheds_total` is unchanged for every cause on every bex-api pod, and no answer during the runs is a 429 or carries `RATE_LIMITED` or `AUTH_OVERLOADED`.
3. A 12-hour CPU percentage or memory percentage read at 30 s answers within t001's bound once gzipped (narrowed 2026-12-28 by the user's decision: the absolute CPU and memory reads keep full precision; see the last section), for the busiest request-log service. REST, GraphQL and MCP still agree on every point of it.
4. A test pins each mechanism and fails without it:
   - the answer's bound (t002);
   - a percentage read's two Prometheus queries in flight together (t003);
   - no cluster-wide List of Apps per read, with authorization still judged on every read (t004);
   - an in-app navigation's chart reads sent before the real Metrics card mounts (t005).
5. Then [w22/m1176](../../blocked/m1176/README.md)'s definition of done point 3 holds for the CPU and memory charts.

## Where the time goes (2026-12-23, `/loopx w22`, pin `e3d8daead8cf`)

Measured from the host w22/118 used, about 0.2 to 0.3 s from bex-api: Cloudflare's LAX edge, then the Hetzner load balancer in Falkenstein. The QA user's session was logged out afterwards. The service is named by rank; it is bex's own.

- **The skeleton's minimum hold (in-app navigation, 4 runs).**
  - The Metrics route's pending skeleton (`ServiceMetricsSkeleton`, `dashboard/src/common/components/route-skeletons.tsx`) draws the Memory and CPU section titles. It appears 0.25 to 0.27 s after the click, or 0.62 s on the run that fetched the route's code.
  - The router holds a pending component for at least 150 ms (`defaultPendingMs: 150`, `defaultPendingMinMs: 150`, `dashboard/src/router.tsx`). The real card replaces the skeleton 0.17 s later, and the chart reads leave as it mounts, 0.40 to 0.43 s after the click.
  - That is w22/118's constant 0.16 s between the sections and the first chart read.
  - CPU and Memory drew 0.73 to 0.82 s after the skeleton's titles. The CPU percentage and memory percentage reads took 0.57 to 0.66 s.
- **Hard load, 1 run.** The chart reads left 0.07 s after the sections, as w22/118 found. CPU drew 0.62 s after its section, and the CPU percentage read took 0.55 s.
- **The size of an answer (one read at a time, 5 each, HTTP/2 through Cloudflare).**

| Read | Gzipped answer | Time |
| --- | --- | --- |
| Unauthenticated `{ __typename }` | — | 0.20 to 0.32 s |
| `CPU_TARGET` | 82 B | 0.22 to 0.37 s |
| `CPU` at 300 s | 2.3 KB | 0.25 to 0.28 s |
| `CPU` at 120 s | 5.0 KB | 0.25 to 0.30 s |
| `INSTANCES` at 30 s (1,440 points) | 4.5 KB | 0.30 to 0.41 s |
| `CPU` at 60 s | 9.5 KB | 0.27 to 0.31 s |
| `MEMORY` at 30 s | 12.7 KB | 0.46 to 0.75 s |
| `MEMORY` percentage at 30 s | 17.0 KB | 0.49 to 0.53 s |
| `CPU` at 30 s | 18.6 KB | 0.43 to 0.49 s |
| `CPU` percentage at 30 s | 19.2 KB | 0.48 to 0.64 s |

- **What the table suggests (not yet proven; t001).**
  - An answer over about 10 KB gzipped costs about 0.15 to 0.2 s more, whatever its point count: `INSTANCES` has as many points as `CPU` and answers 0.15 s sooner.
  - That is about one round trip between Falkenstein and LAX: what TCP's initial window of 10 segments would cost on a connection that has been idle.
  - The Hetzner load balancer is a TCP proxy (PROXY protocol, `deploy/gitops/overlays/prod/values/traefik.values.yaml`), so its TCP stack, not bex's, sends the answer to Cloudflare.
- **The heavy answers.**
  - The CPU percentage answer is 127 KB of JSON and 20.6 KB gzipped at bex-api's level (19.6 KB at level 9). It holds 8 series, the service's instances over the 12 hours, with 1,457 points.
  - Its values carry 16 or 17 significant digits (`38.67655313639079`). Rounded to 6 significant digits it gzips to 11.5 KB, and to 4 digits 9.4 KB. Dropping `__typename` from each point saves 0.4 KB.
- **bex-api's own time.** Execution traces were taken with pprof on both replicas (`BEX_PPROF_ADDR`, w22/m1089) from 15:30Z to 15:35Z. Tracing slows the process.
  - **One read at a time.** The handler takes 36 to 141 ms. Before the query runs, Kratos whoami takes 3 to 8 ms and the session's rate-limit transaction 4 to 36 ms. A heavy read's GraphQL execution takes 54 to 61 ms:
    - 22 to 32 ms is CPU completing the answer in graphql-go;
    - 13 to 19 ms is Prometheus, whose own execution is 11 to 18 ms for usage and 2 ms for limits (`stats=all`);
    - 11 to 14 ms is a cluster-wide List of Apps by the `srv-` id label, sent to the API server on every read (`resolveAuthorizedApp`, `lego/backend/internal/core/base.go`, through the uncached client of `lego/backend/cmd/api/main.go`), for one of 39 Apps.
  - **The page's 12 chart reads at once.**
    - The List of Apps took 4 to 163 ms, and 55 to 163 ms at the burst's peak.
    - Prometheus took 13 to 110 ms.
    - Waiting for the session's rate-limit row lock took 20 to 45 ms (`lockOrInitRateLimitBucket`, `lego/backend/internal/store/ratelimit.go`).
    - Kratos whoami took 17 to 21 ms.
    - The graphql-go CPU shares one core (`limits.cpu: 1`).
  - **A percentage read waits for its usage query, then sends its limit query** (`resourceMetricRange` and `percentageDenominators`, `lego/backend/internal/metrics/service.go`).
  - **The 12 reads at once from the Node client** (5 bursts): CPU percentage 0.47 to 0.67 s, memory percentage 0.54 to 0.67 s, `CPU_TARGET` 0.23 to 0.60 s.
- **Not tasked here.** The rate-limit row lock, the graphql-go CPU and the whoami are left out. If the target still misses after t002 to t005, t006 files the one that remains as its own item, with these figures.
- **Render.** No Render account is available ([w10/002](../../../w10/blocked/002.md)), so Render's own charts were not timed. t007 records what can be read without one.

## What was built (2026-12-23, `/loopx w22`)

- **t001, the bound.** An answer up to about 9.7 KB gzipped took one round trip from the measuring host, and every answer from 11.7 KB on took one more, 0.17 to 0.2 s. Inside the cluster no size cost more. The bound is 9.5 KB gzipped at bex-api's level. The levers and their sizes are in [ADR010](../../../../docs/ADR010-observability.md#a-chart-answers-size-and-a-percentages-precision-w22m1222-2026-12-23) and [t001](done/t001.md).
- **t002, half of it.** A CPU or memory percentage carries 3 significant digits on REST, GraphQL and MCP, and its 12-hour answer at 30 s is about 8 KB. CPU and memory themselves fit only below the precision Render's own clients decode, so they keep every digit until the user decides (t002).
- **t003.** A percentage read sends its usage and limit queries to Prometheus at once.
- **t004.** The chart reads of one service in flight together find it with one List of Apps.
- **t005.** The first in-app navigation after a page load waited for a `whoami` of its own, 0.23 to 0.58 s, before the route resolved, and that drew and held the skeleton. The browser's session memo now starts with the server's answer. Inside that memo's minute the chart reads left 0.01 s after the click, with no skeleton.

## Unblock record (2026-12-23, `/loopx w22`): production runs `4dd61dfe6e`

- **Affected:** w22/m1222/t006. **Source:** verified finding, not a user decision.
- **The pin half of the gate holds.** Pin `c021b2d71208` (commit `f367d6a6a3`, 2026-12-23T21:44Z) carries `4dd61dfe6e` (`git merge-base --is-ancestor`). Read from the cluster at 22:07Z:
  - bex-api's ReplicaSet on the pin's image was created at 21:50:21Z. Both its pods were Ready, started at 21:50:21Z and 21:50:33Z, and they are the only serving endpoints of the Service. The previous release's two pods were terminating and out of the endpoints.
  - The dashboard's ReplicaSet on the pin's image was created at 21:49:57Z, and its two pods started at 21:49:57Z and 21:50:15Z.
- **What remains:** the user's decision on CPU and memory values (t002), unchanged. The milestone stays in `blocked/`.
- **Next:** t006 times 5 hard loads and 5 in-app navigations from Events on this pin, reads the sheds before and after, and marks definition of done points 1 to 3.

## Reading on production (2026-12-23, `/loopx w22`, pin `c021b2d71208`): nothing is shed and the percentages fit, but CPU and Memory still draw 0.33 to 0.82 s after their sections

- **Method.** As w22/118, from 22:11Z to 22:19Z. The QA user (logged out afterwards) opened the busiest request-log service's Metrics page at the default 12-hour range. It is bex's own, still the busiest by request lines over the last hour, and ran one instance over the 12 hours. From the measuring host an unauthenticated `{ __typename }` answered in 0.25 to 0.32 s through Cloudflare's SJC edge, each on a new connection. A script in the page used the page's clock. It noted when the CPU and Memory titles first drew (the skeleton's included), when each chart first drew its line, and each GraphQL request's operation, send time, answer time, status and body.
- **Runs.** A chart's draw and the first read's departure are in seconds after the section appeared, a read's time from its send to its answer. Bold marks a chart that missed 0.5 s.

| Run | Sections appear | First chart read leaves | CPU draws | Memory draws | CPU% answered in | MEMORY% answered in |
| --- | --- | --- | --- | --- | --- | --- |
| Hard load 1 (22:11:05Z) | 1.03 after navigation | +0.05 | **+0.78** | **+0.78** | 0.69 | 0.68 |
| Hard load 2 (22:11:40Z) | 0.90 | +0.05 | **+0.66** | **+0.63** | 0.61 | 0.58 |
| Hard load 3 (22:11:57Z) | 1.83 | +0.04 | **+0.77** | **+0.75** | 0.72 | 0.71 |
| Hard load 4 (22:12:05Z) | 1.60 | +0.05 | **+0.82** | **+0.63** | 0.76 | 0.58 |
| Hard load 5 (22:12:13Z) | 2.00 | +0.05 | **+0.64** | +0.42 | 0.59 | 0.37 |
| In-app 1 (22:12:40Z) | 0.06 after the click | −0.01 (0.04 after the click) | +0.33 | **+0.51** | 0.34 | 0.52 |
| In-app 2 (22:12:49Z) | 0.04 | −0.01 (0.03) | **+0.59** | +0.48 | 0.60 | 0.49 |
| In-app 3 (22:12:58Z) | 0.04 | −0.01 (0.03) | **+0.66** | **+0.66** | 0.67 | 0.67 |
| In-app 4 (22:13:08Z) | 0.04 | −0.02 (0.03) | **+0.77** | **+0.79** | 0.77 | 0.80 |
| In-app 5 (22:13:17Z) | 0.04 | −0.01 (0.03) | +0.41 | **+0.57** | 0.42 | 0.57 |

- **What changed since w22/118.**
  - On an in-app navigation no skeleton drew, and the chart reads left 0.026 to 0.046 s after the click, before the sections appeared (t005's production check). CPU and Memory drew 0.39 to 0.84 s after the click (before: 0.85 to 1.13 s).
  - On a hard load the reads leave 0.04 to 0.05 s after the sections, as before. CPU drew 0.64 to 0.82 s after its section and Memory 0.42 to 0.78 s (before: 0.55 to 1.06 and 0.58 to 0.88 s).
  - Each chart drew when its percentage read answered, or up to 0.05 s after. On in-app run 1 CPU drew 0.27 s before its CPU read answered, so the charts do not wait for the CPU and memory reads.
- **Every read of the burst is slow, whatever its size.** The page sends 12 chart reads and 2 or 3 other requests at once. Each took 0.28 to 0.82 s on a hard load and 0.33 to 0.87 s in-app, the 64-byte `CPU_TARGET` included (0.28 to 0.69 s). One read alone takes about 0.25 to 0.3 s from this host.
- **The answers' size (point 3), 22:13Z, gzipped as Cloudflare delivered them:**
  - CPU: 125.5 KB of JSON, **18.0 KB** gzipped, over the 9.5 KB bound. A lone read took 0.61 to 0.63 s against 0.29 to 0.35 s for the three others, on new connections.
  - Memory: 112.8 KB, 9.3 KB. It fits only because one instance ran in the window: with t001's eight it was 13.2 KB.
  - CPU percentage: 103.9 KB, 8.0 KB. Memory percentage: 103.1 KB, 5.1 KB.
  - Each holds one series of 1,441 points.
- **Shedding: none.** `bex_api_auth_admission_sheds_total` was 0 for every cause on both serving bex-api pods at 22:08Z and at 22:19Z. Every answer was 200, and none carried `RATE_LIMITED` or `AUTH_OVERLOADED`. The previous release's two pods were terminating, out of the Service's endpoints, and served nothing.
- **Where the burst's time goes.** Execution traces were taken with pprof on both pods during one hard load (22:14:47Z) and one in-app navigation (22:18:41Z), and deleted afterwards. The page's 15 requests split 7 or 8 to a pod. Tracing slows the process, and the client saw the same times as without it.
  - **bex-api's time per request:** 43 to 661 ms in the burst. Most requests outside it took 6 to 90 ms.
  - **Kratos whoami:** 5 to 221 ms per request in the burst (median 68 ms over 29), 3 to 7 ms alone. bex-api waits for Kratos's answer, not for its own admission gate. Each read sends one.
  - **The List of Apps:** in the hard load's burst the two pods sent 7 and 6 Lists, one after another. The API server answered each in 3 to 6 ms or in about 100 ms, and a request waited up to 229 ms for them (332 ms in-app). t004's single flight shares a List only among reads at that step at the same instant, and the whoamis spread the reads' arrival there over 0.1 to 0.2 s.
  - **The rate-limit transaction** (`TakeRateLimitBuckets`): 0 to 34 ms per request, 87 ms once.
  - **CPU:** at most 76 ms of a request ran on a CPU, and it waited at most 23 ms for one. The graphql-go CPU is not the cost now.
- **Verdict.**
  - Point 1: **not met.** CPU drew 0.64 to 0.82 s after its section on every hard load and 0.33 to 0.77 s in-app; Memory 0.42 to 0.79 s.
  - Point 2: **met.**
  - Point 3: **met for both percentages and, at one instance, for memory; not for CPU** (18.0 KB). That waits on the user's decision in t002. REST, GraphQL and MCP were not compared here: t007 repeats that comparison.
  - What is left for point 1 is bex-api's time in the burst, mostly the per-read whoami and the List of Apps. It is filed as [w22/128](../128.md), promoted to [w22/m1223](../m1223/README.md), and t006 times again once production carries it.

## w22/m1223's reading (2026-12-24, `/loopx w22`, pin `21240698efad`): point 1 is still not met

- **For t006.** w22/m1223/t003 timed this page with w22/118's method on the pin that carries w22/m1223's changes ([its reading](../m1223/README.md#reading-on-production-2026-12-24-loopx-w22-pin-21240698efad-whoami-and-the-list-are-cheap-now-but-the-burst-queues-on-its-rate-limit-rows-and-cpu-still-draws-063-to-080-s-after-its-section-on-a-hard-load)). t006 may cite it for points 1 and 2.
  - Point 1: **not met.** On 5 hard loads CPU drew 0.63 to 0.80 s after its section and Memory 0.48 to 0.79 s. On 5 in-app navigations from Events CPU drew 0.31 to 0.58 s and Memory 0.46 to 0.65 s. Each chart drew when its percentage read answered.
  - Point 2: **met.** `bex_api_auth_admission_sheds_total` stayed 0 for every cause on both pods, and every answer was 200.
- **What changed in bex-api.** A request of the burst now waits 7 to 25 ms for its Kratos whoami and 2 to 6 ms for its List of Apps. The rate-limit transaction's two row locks now queue the burst instead, 10 to 162 ms a request. [w22/129](../129.md) carries that, and w22/m1223 is parked behind it. On 2026-12-24 w22/129 removed that queue on production, but CPU still drew 0.47 to 0.77 s after its section on a hard load, [w22/130](../130.md) then cut the large reads' completion to a few milliseconds, but CPU still drew 0.50 to 0.74 s after its section, and [w22/132](../132.md) carries what is left.
- t006 stays open, and so does the user's decision on CPU and memory values (t002).

## Source + Goal linkage

- **Source:** promoted from [w22/126](../126.md) on 2026-12-23. w22/126 was found by [w22/118](../118.md), which left the charts 0.55 to 1.06 s after their sections.
- **Goal linkage:** pillar 1, [ADR008](../../../../docs/ADR008-vision.md), and [ADR010](../../../../docs/ADR010-observability.md). The Metrics page is where a customer sees an instance's CPU and memory, and these two charts draw last.
- **Expected outcome:** the CPU and memory charts draw with the rest of the page, about 0.3 s sooner on a hard load and 0.4 s sooner on an in-app navigation. Every reader of those series also gets a smaller answer: REST and MCP as well as the dashboard.
- **Why now:** [w22/m1176](../../blocked/m1176/README.md)'s definition of done point 3 waits on it. The work touches both bex-api and the dashboard, which is why the note was promoted.
  - t004 changes how a metrics read finds its service. [w22/m1218](../m1218/README.md) moves every metrics read onto one flow, so t004 makes its change in whichever flow is on `main`.
- **Render parity included:** t002 may change the values REST, GraphQL and MCP answer, and t005 changes when the dashboard reads. t007 checks the three surfaces against each other and against what Render publishes.

## Unblock record (2026-12-28, `/unblock w22`): point 1's hard-load bar is measured from the reads leaving, and point 3 covers the percentage reads only

- **IDs:** w22/m1222 (t002, t006), with w22/132, w22/m1223 and w22/m1176 point 3.
- **Source:** the user's decisions. Point 1 follows w22/132's [record](../132.md). Point 3 takes the recommended choice of the gate.
- **Decision, point 1:** the hard-load bar is measured from the chart reads leaving. The in-app bar does not change.
- **Decision, point 3:** point 3 covers the 12-hour CPU percentage and memory percentage reads at 30 s, which the CPU and Memory charts draw from: 8.0 and 5.1 KB gzipped, under t001's bound. The absolute CPU and memory reads keep their full precision on REST, GraphQL and MCP, as Render's own clients read them (a `float32`, about 7 digits), so no ADR018 divergence is needed.
- **Not taken:** 4 significant digits on the absolute reads (9.4 and 9.2 KB), a divergence that would have needed a signed-off ADR018 row.
- **Remaining gate:** w22/m1223 closes.
- **Next (worker):** t002 records point 3 against the narrowed text, which the shipped 3-significant-digit percentages meet, and is marked done. t006 then times again or cites w22/m1223's reading against the amended point 1. Then come t007 onward.

## w22/m1223 closed (2026-12-28, `/loopx w22`): point 1's amended bars hold on pin `af22c9386f59`

- **For t006.** w22/m1223 closed on 2026-12-28 ([its closing](../m1223/README.md#closing-2026-12-28-loopx-w22-every-point-of-the-definition-of-done-holds)). Its t003 cites [w22/132's reading](../132.md#reading-on-production-2026-12-28-loopx-w22-pin-af22c9386f59-both-bars-hold-on-all-10-runs), which timed this page with w22/118's method on pin `af22c9386f59` from 08:26Z to 08:30Z. t006 may cite it for points 1 and 2.
  - Point 1, as amended on 2026-12-28: **met.** On 5 hard loads CPU drew 0.389 to 0.471 s after the chart reads left and Memory 0.415 to 0.438 s. On 5 in-app navigations from Events CPU drew 0.372 to 0.484 s after its section and Memory 0.375 to 0.450 s.
  - Point 2: **met.** No series of `bex_api_auth_admission_sheds_total` moved on either bex-api pod, and every answer was 200, none carrying `RATE_LIMITED` or `AUTH_OVERLOADED`.
- **Remaining gate:** none outside this milestone. Next, t002 records point 3 under the user's 2026-12-28 decision, then t006, then t007 onward.
- **Verified 2026-12-28 (`/loopx w22`, `/pm unblock`).** `origin/main` carries w22/m1223's close (`a05644c0dc`), and pin `af22c9386f59` carries `df10545dc0`, `4dd61dfe6e` and `6738b0f15b` (`git merge-base --is-ancestor`). Nothing outside the milestone gates it, so it returns to the open tree.

## Points 1 to 3 (2026-12-28, `/loopx w22`): t002 and t006 done

- **Point 3, as narrowed on 2026-12-28: met.** The 12-hour CPU percentage and memory percentage reads at 30 s carry 3 significant digits on REST, GraphQL and MCP (`roundPercent`, `df10545dc0`). On production on 2026-12-23 they answered 8.0 and 5.1 KB gzipped for the busiest request-log service, under t001's 9.5 KB. At 8 instances `TestTwelveHourPercentageAnswersFitOneRoundTrip` measures 8.5 and 7.6 KB, and it passes on `main` at `a05644c0dc`. The absolute CPU and memory reads keep every digit, as the user decided. t007 compares REST, GraphQL and MCP on every point.
- **Point 1, as amended on 2026-12-28: met.** t006 cites w22/132's reading on pin `af22c9386f59`, from 08:26Z to 08:30Z with w22/118's method. On 5 hard loads CPU drew 0.389 to 0.471 s after the chart reads left and Memory 0.415 to 0.438 s. On 5 in-app navigations from Events CPU drew 0.372 to 0.484 s after its section and Memory 0.375 to 0.450 s.
- **Point 2: met,** by the same reading. No series of `bex_api_auth_admission_sheds_total` moved on either bex-api pod, and every answer was 200, none carrying `RATE_LIMITED` or `AUTH_OVERLOADED`.

## Render parity (t007, 2026-12-28, `/loopx w22`, pin `b7bae1633e48`): REST, GraphQL and MCP agree on every point, and the percentages fit

- **Method.** Production ran pin `b7bae1633e48`: both bex-api pods ran its digest from 08:41Z. The busiest request-log service is bex's own, still the busiest by Loki `count_over_time` on the request stream over the hour before (about 15,800 lines, against at most 4,400 for any other service). From 08:46Z to 08:47Z one read-only key (services and monitoring, read), minted through the QA user's session as `qa-20261228-w22m1222-parity` and revoked afterwards (it answers 401), read the same windows on REST (`GET /v1/metrics/cpu` and `/memory`, `percentage=true` for the percentages), GraphQL (the dashboard's `Metrics` document) and MCP (`get_metrics`, `cpu_usage` and `memory_usage` in one call). Each series was matched by its instance and compared point by point: timestamp, value and unit. The QA user's session was logged out afterwards.

| Window, step | Series | Points per read | CPU, MEMORY, CPU %, MEMORY %: REST = GraphQL = MCP |
| --- | --- | --- | --- |
| 1 h on the grid (07:00Z to 08:00Z), 30 s | 1 | 121 | every point of all four |
| 12 h on the grid (2026-12-27T20:00Z to 08:00Z), 30 s | 1 | 1,441 | every point of all four |
| 12 h off the grid (2026-12-27T20:03:17Z to 07:58:41Z), 30 s | 1 | 1,431 | every point of all four |
| 7 days to 08:00Z, 600 s | 16 | 1,024 | every point of all four |

- **Precision.** Every percentage value carries at most 3 significant digits on all three surfaces. CPU values carry up to 17 and memory up to 10 (whole bytes), as the user decided on 2026-12-28.
- **Sizes (point 3), 12 hours at 30 s, as the dashboard reads them** (Apollo's `__typename` included), gzipped as Cloudflare delivered them: CPU percentage 103.9 KB of JSON and **7.9 KB** gzipped, memory percentage 103.8 KB and **6.4 KB**, both under t001's 9.5 KB. Each answered in 0.28 to 0.38 s. The absolute reads, at full precision, were 18.0 and 11.6 KB, and CPU's took 0.48 to 0.50 s.
- **Against Render.**
  - Render's OpenAPI (`lego/backend/internal/api/openapi/render-public-api-1.json`) gives `/metrics/cpu` and `/metrics/memory` no percentage parameter, and types a value as a `number` with no precision. Render's own clients decode it as a `float32` (render-oss/cli and render-mcp-server, t001). Render's dashboard divides usage by limit in the browser ([metrics-page.md § Corrected by w5/m90](../../../../docs/render-artifacts/metrics-page.md#corrected-by-w5m90-2026-09-08)). So the percentage read and its 3 digits are bex's extension, and every value Render's reads answer keeps its full precision. No `docs/ADR018/` row changes, as the user's 2026-12-28 decision says.
  - The one thing a customer could see: the dashboard prints a percentage to one decimal place after bex-api's rounding. A value from 1 to 10 a hair under a half tenth can print a tenth higher, and a value of 100 or more loses its tenth (100.4 prints 100.0). Neither came up here: over the 7 days this service's CPU percentage ran from 0.75 to 62.3 and its memory percentage from 9.09 to 70. [ADR010](../../../../docs/ADR010-observability.md#a-chart-answers-size-and-a-percentages-precision-w22m1222-2026-12-23) records it. It is not filed: the user took the shipped 3 digits on 2026-12-28.
- **The dashboard's in-app reads.** t005 changed only the browser's session memo (`dashboard/src/common/server-fn/session.ts`, `root-component.tsx`). The `Metrics` document, `useMetrics`' variables and the card's reads are those of before: since `df10545dc0` only w22/132's `112162b399` changed the card, holding the absolute reads until the percentage reads answer, and `5f63164171` changed a comment in `use-metrics.ts`. Each operation still goes in a request of its own, as Render's dashboard sends it.

## Closing (2026-12-28, `/loopx w22`): every point of the definition of done holds

- **Point 1, as amended on 2026-12-28: met.** On pin `af22c9386f59` ([w22/132's reading](../132.md#reading-on-production-2026-12-28-loopx-w22-pin-af22c9386f59-both-bars-hold-on-all-10-runs), w22/118's method), CPU and Memory drew 0.389 to 0.471 s after the chart reads left on 5 hard loads, and 0.372 to 0.484 s after their sections on 5 in-app navigations from Events (t006).
- **Point 2: met.** No shed on either bex-api pod in that reading, and every answer 200 (t006).
- **Point 3, as narrowed on 2026-12-28: met.** On pin `b7bae1633e48` the 12-hour CPU percentage and memory percentage answers at 30 s were 7.9 and 6.4 KB gzipped as the dashboard reads them, under t001's 9.5 KB, and REST, GraphQL and MCP agreed on every point of four windows (t007). The absolute reads keep every digit.
- **Point 4: met.** Each mechanism's test fails with the mechanism reverted (t009): `TestTwelveHourPercentageAnswersFitOneRoundTrip` and `TestPercentagesCarryThreeDigitsAndCPUKeepsEvery`; `TestPercentageReadSendsUsageAndLimitTogether` and its datastore twin; `TestChartReadsOfOneServiceShareOneLookup`, with `TestSharedLookupStillRefusesAndHidesDeletion` for authorization on every read; and the dashboard's `primeSessionCache` tests, by which the first in-app navigation's chart reads leave with the click, before a pending skeleton could hold the real card back.
- **Point 5: met under the bar the user restated on 2026-12-28.** [w22/m1176's README](../../blocked/m1176/README.md#w22m1222-closed-2026-12-28-loopx-w22-the-cpu-and-memory-charts-for-point-3) records these figures for its point 3, and its t008 checks that point itself. Measured from the sections appearing, as w22/m1176 measured on 2026-12-22, a hard load's charts drew 0.53 to 0.67 s after them.

