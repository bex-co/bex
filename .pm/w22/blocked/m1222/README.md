# w22 · m1222 — A service's CPU and memory charts draw within 0.5 s of their Metrics sections, on a hard load and on an in-app navigation

**Worker:** worker22 **Goal:** the CPU and memory charts on a service's Metrics page draw within 0.5 s of their sections appearing, from a host about 0.26 s from bex-api, where they draw 0.55 to 1.06 s after them. **Status:** blocked (t001, t003, t004 and t005 done in `df10545dc0` and `4dd61dfe6e`; t002 half built and waiting on the user's decision about CPU and memory values; t006 waits for a pin carrying `4dd61dfe6e`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Confirm the extra round trip a chart answer over about 10 KB costs, and choose how the four heavy reads fit under it — **DONE** | 45m | — |
| [t002](t002.md) | bex-api: a 12-hour CPU, memory or percentage read at 30 s answers under t001's bound, on REST, GraphQL and MCP alike | 1h30 | t001 |
| [t003](done/t003.md) | bex-api: a percentage read sends its usage and limit queries to Prometheus at once — **DONE** | 30m | — |
| [t004](done/t004.md) | bex-api: a metrics read finds its service without a cluster-wide List of Apps on every read — **DONE** | 1h30 | — |
| [t005](done/t005.md) | Dashboard: on an in-app navigation, the chart reads leave with the click, not after the pending skeleton's minimum hold — **DONE** | 1h30 | — |
| [t006](t006.md) | Production: 5 hard loads and 5 in-app navigations with w22/118's method, and no shed | 45m | t002, t003, t004, t005 |
| [t007](t007.md) | Render parity | 30m | t006 |
| [t008](t008.md) | Simplify | 15m | t007 |
| [t009](t009.md) | Test coverage | 40m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

Total: **10 tasks, ~8h05m**.

## Definition of done

1. On production, the busiest request-log service's Metrics page at the default 12-hour range: the CPU and Memory charts draw within 0.5 s of their sections appearing, on 5 hard loads and on 5 in-app navigations from Events.
   - The method is [w22/118's](../../done/118.md#reading-on-production-2026-12-23-loopx-w22-every-chart-read-goes-alone-and-nothing-is-shed-but-cpu-and-memory-draw-055-to-106-s-after-their-sections): the QA user, from a host about 0.26 s from bex-api through Cloudflare, with a script in the page.
   - A section appears when its title first draws, the pending skeleton's title included, as w22/118 counted it.
2. The page's session is not shed: `bex_api_auth_admission_sheds_total` is unchanged for every cause on every bex-api pod, and no answer during the runs is a 429 or carries `RATE_LIMITED` or `AUTH_OVERLOADED`.
3. A 12-hour CPU, memory, CPU percentage or memory percentage read at 30 s answers within t001's bound once gzipped, for the busiest request-log service. REST, GraphQL and MCP still agree on every point of it.
4. A test pins each mechanism and fails without it:
   - the answer's bound (t002);
   - a percentage read's two Prometheus queries in flight together (t003);
   - no cluster-wide List of Apps per read, with authorization still judged on every read (t004);
   - an in-app navigation's chart reads sent before the real Metrics card mounts (t005).
5. Then [w22/m1176](../m1176/README.md)'s definition of done point 3 holds for the CPU and memory charts.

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

## Source + Goal linkage

- **Source:** promoted from [w22/126](../../done/126.md) on 2026-12-23. w22/126 was found by [w22/118](../../done/118.md), which left the charts 0.55 to 1.06 s after their sections.
- **Goal linkage:** pillar 1, [ADR008](../../../../docs/ADR008-vision.md), and [ADR010](../../../../docs/ADR010-observability.md). The Metrics page is where a customer sees an instance's CPU and memory, and these two charts draw last.
- **Expected outcome:** the CPU and memory charts draw with the rest of the page, about 0.3 s sooner on a hard load and 0.4 s sooner on an in-app navigation. Every reader of those series also gets a smaller answer: REST and MCP as well as the dashboard.
- **Why now:** [w22/m1176](../m1176/README.md)'s definition of done point 3 waits on it. The work touches both bex-api and the dashboard, which is why the note was promoted.
  - t004 changes how a metrics read finds its service. [w22/m1218](../../m1218/README.md) moves every metrics read onto one flow, so t004 makes its change in whichever flow is on `main`.
- **Render parity included:** t002 may change the values REST, GraphQL and MCP answer, and t005 changes when the dashboard reads. t007 checks the three surfaces against each other and against what Render publishes.
