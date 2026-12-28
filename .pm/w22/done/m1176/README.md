# w22 · m1176 — The Metrics page's request and latency charts answer from Loki in under 1.5 s, and a 7-day range never times out

**Worker:** worker22 **Goal:** the service Metrics page's charts no longer wait on Loki's slowest reads, and its request and latency charts answer quickly at every range, 7 days included, for the busiest services. **Status:** done (t001, t002, t003, t006, t007 done in `e65ee82b85`; t004 and t005 done on production 2026-12-22; t008 done 2026-12-28, citing w22/m1206/t004 for point 2 and w22/132's reading, carried by w22/m1222, for point 3's CPU and memory charts)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The Metrics page's Loki-backed chart reads go unbatched, so the CPU and memory charts never wait on them — **DONE** | 30m | — |
| [t002](done/t002.md) | Without a host or path filter, request and latency reads skip JSON extraction, and the percentile reads run concurrently — **DONE** | 1h30 | — |
| [t003](done/t003.md) | Windows align to the step, the per-line time filter goes, Loki's results cache is on and its CPU limit raised — **DONE** | 1h30 | t002 |
| [t004](done/t004.md) | Production: 12-hour and 7-day reads on the busiest services, and the `metrics` p95 over 7 days — **DONE** | 45m | t001, t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~5h50m**.

## Definition of done

1. Tests: the Loki-backed chart reads are never batched with the CPU or memory reads; an unfiltered read has no JSON stage; two polls a few seconds apart send the same query; step-aligned windows give the same values as today for the same buckets.
2. On production, for the busiest request-log service: a 12-hour requests or latency read takes at most 1.5 s (before: 6.8 s), and a 7-day read at most 10 s and never times out (before: over 60 s).
3. Over 7 days after the pin, the `metrics` operation's p95 is at most 1 s (before: 2.88 s), and the CPU and memory charts render within 0.5 s of the page opening. _The CPU and memory bar was amended on 2026-12-28 by the user's decision for w22/m1222 point 1: within 0.5 s of the chart reads leaving on a hard load, and of their sections appearing on an in-app navigation. See the closing below._

## Progress (2026-12-15)

- **t001, t002, t003, t006, t007 done.**
  - **Unbatched (t001).** The request, latency and bandwidth chart reads each go in a request of their own; the Application card's CPU, memory and instance reads stay in one batch.
  - **Query shape (t002).** A count with no host or path filter and no host breakdown has no parser stage; latency extracts only `Duration`, host and path only when a filter or the breakdown needs them. The percentile reads run at once, at most four.
  - **Cacheable windows (t003).** A request read's whole step buckets are one query on the step grid that names no time, so every poll repeats it; the first bucket, and the last when the window ends off the grid, keep [w4/m175](../../../w4/done/m175/README.md)'s per-line clip in a read of their own, a step of lines each. Every point equals one clipped read's on pinned Loki. Loki's in-process results cache is on (100 MB, 12 h), its CPU limit 3 cores and memory limit 1536 MiB.
  - **Records.** ADR018's metrics row (only the edge buckets are clipped) and ADR010 § Durability & retention (the cache, the limits, the late-line window). `scripts/gitops-validate.sh` holds the cache on and bounded.
  - **t006, t007.** `/simplify` tightened two comments. Each new test fails under one of eight deliberate breaks.
- **Departures from the task text.**
  - The per-line time filter stays on the edge buckets (t003 said drop it): dropping it everywhere would count requests outside a custom window again, which w4/m175 fixed. The whole-bucket query carries none.
  - Latency keeps one JSON field (t002 said no JSON stage without a filter): the value is in `Duration`. A `pattern` parse was 13% faster but depends on Traefik's key order.
- **Expected on production.** Local Loki 3.6.7 with production's config: a 7-day read of 370,000 lines went from 4.21 s (count) and 4.36 s (p90) to 1.70 s and 1.96 s cold, a 12-hour read of 212,000 lines from 1.28 s and 1.39 s as one clipped read to 0.61 s and 0.69 s split, and with the cache a poll 5 or 30 s later answers in 0.02 to 0.04 s. Production's figures were higher (6.8 s at 12 hours): Loki ran at its 1-core limit there.
- **Restart.** Argo's sync of `loki.yaml` rolls Loki's single pod once: log reads and the request charts fail while it restarts, and the log shipper holds lines in its WAL until Loki is back. A single-binary Loki reads its config only at start.
- **For t004.** Time the reads when no other heavy query runs, and read Loki's CPU and memory: the cache adds up to 100 MB to a 615 MB 7-day peak. A cached result is kept 12 hours, so a request line reaching Loki more than 10 minutes late can be missing from a chart read before it arrived for up to 12 hours (ADR010).

## Unblock record (2026-12-16, `/loopx w22`): Loki has run the change since 2026-12-15T09:27Z, and t004's reads are timed

- **Affected:** t004 (step 1 done, step 2 waits), then t005 and t008. **Source:** verified evidence, no user decision.
- **The pin gate holds.** Pin `14b240d06635` (commit `f1b49e891e`) carries `e65ee82b85`, as did `e65ee82b85b8` (`02e4a6c9e7`, 10:00Z), the first pin to carry it.
- **When Loki took the change.** Argo applies `deploy/gitops/base/loki.yaml` from main, so the pin does not date it.
  - StatefulSet revision `loki-dbbf64986` (the new config checksum, 3 CPU and 1536 MiB limits) was created at 2026-12-15T09:25:53Z. Its pod's container started at 09:26:06Z and was Ready by 09:27:15Z (kube-state-metrics); until then the 1-core pod of 2026-12-14T07:00Z ran.
  - The pod was recreated at 12:45:14Z on the same revision, when Alertmanager, kube-state-metrics and Prometheus restarted too: no config change.
  - The running config has `cache_results: true`, an embedded results cache of 100 MB kept 12 h, and `max_cache_freshness_per_query: 10m`.
  - So the 7 days of point 3 run from 2026-12-15T09:28Z to 2026-12-22T09:28Z.
- **Method (t004 step 1).**
  - The reads are bex-api's own `NewLokiRequestMetricsSource` with the dashboard's windows: 12 h at a 300 s step and 7 days at 5,040 s (`dashboard/src/features/metrics/lib/range.ts`), and p90 latency, the Network card's default.
  - They ran from a workstation through a port-forward to production Loki, on pooled connections: each call carried about 0.18 s of round trip that bex-api, in the cluster, does not pay. Loki's own time is given beside it.
  - A **cold** read is one Loki's results cache holds nothing for: its query was made unique with `type=~"request|<nonce>"`, which selects the same streams, and Loki's stats showed no cache entry found. Loki honours no `Cache-Control: no-cache` here. The plain query's first read was cold too: nobody had read it in 12 h.
  - "Both at once" reads the requests and latency charts together, as the Network card does.
  - Timed 2026-12-16T05:50Z to 06:03Z. Loki used 0.03 cores in the 30 minutes before. The busiest and second busiest request-log services over the last day are both bex's own, with 450,000 and 118,000 request lines a day; they are named here by rank. The second busiest of the before row had about 53,000 a day, so that row compares a busier service with it.
  - The harness was a throwaway test file and is not committed. To repeat it, call `NewLokiRequestMetricsSource(<Loki URL>, client)` with `RequestMetricsRequest{Namespace, App, Metric, Quantile: 0.9, Start: now-span, End: now, Resolution: step}`, with a client whose transport records each call's time and Loki's `data.stats`.

| Service, range | Lines read | Requests alone, cold | p90 latency alone, cold | Both at once, cold (requests / latency) | Polls 5 and 30 s later | Before (one read) |
| --- | --- | --- | --- | --- | --- | --- |
| Busiest, 12 h | 281,000 | 1.04–1.56 s, 4 runs (Loki 0.81–1.11 s) | 1.07–1.16 s, 5 runs (Loki 0.89–0.98 s) | 1.74 / 1.91, 2.91 / 3.07, 1.59 / 2.07, 2.62 / 1.70 s (Loki 1.41–2.32 s) | 0.32–0.42 s | 6.8 s |
| Busiest, 7 days | 5,590,000 | 14.5, 14.0 s (Loki 14.3, 13.8 s) | 17.1, 17.0 s (Loki 16.9, 16.8 s) | 24.2 / **31.1 s** (Loki 24.0 / 30.9 s) | 0.69–0.78 s | over 60 s |
| Second busiest, 12 h | 128,000 | 0.88, 0.67 s | 0.69, 0.70 s | 1.21 / 0.87 s | 0.39–0.45 s | 1.9 s |
| Second busiest, 7 days | 1,500,000 | 5.37, 3.80 s | 4.96, 4.77 s | 6.38 / 9.25 s | 0.38–0.43 s | 20 to 22 s |

- **Against point 2.**
  - **12 hours: holds for a read alone and for every poll**, not for the page's first cold open. The busiest service's reads take at most 1.56 s alone from the workstation, the one over 1.5 s on a fresh port-forward stream, and 1.11 s in Loki (before: 6.8 s). Polls take 0.32 to 0.42 s. Opened together cold, the two reads take 1.9 to 3.1 s.
  - **7 days: does not hold for the busiest service.** Alone, its reads take 14 to 17 s (before: over 60 s), inside GraphQL's 25 s budget (`gqlExecTimeout`) but over 10 s. Opened together, the latency read took 31.1 s, past that budget and bex-api's 30 s Loki client timeout, so the latency chart's first 7-day read on that service still fails. The second busiest holds, at most 9.3 s. Polls hold at every range: the cache answers the whole buckets.
  - **Why.** The scan is CPU-bound. During the 7-day reads Loki used 2.5 to 2.65 of its 3 cores and was CFS-throttled in 34% to 48% of periods. It read about 400,000 lines a second for a count and 330,000 with `| json latency_ns="Duration"`. A read alone already uses every core, so two at once take about twice as long. Its 4-core node has 90% of its memory requested, so the limit cannot rise much. Memory peaked at 700 MiB of 1536 MiB.
  - **The item that follows** is [w22/102](../../done/102.md): the busiest service's 7-day reads, and the first cold open of both charts at 12 hours.
- **Early `metrics` reading.** From 2026-12-15T09:28Z to 2026-12-16T06:00Z: 36 calls, p50 0.018 s, p95 0.226 s, p99 0.41 s, mean 0.049 s (`bex_api_graphql_operation_duration_seconds`, every bex-api pod). This is not point 3's 7-day reading.
- **Next, from 2026-12-22T09:28Z:**
  - t004 step 2 reads the `metrics` operation's p95 and p99 over 2026-12-15T09:28Z to 2026-12-22T09:28Z against the before figures (point 3).
  - In a QA session in `bex-canary`, it also times the CPU and memory charts from the page opening.
  - Then t005 and t008. Point 2's 7-day half is named as carried by w22/102, as t004's acceptance allows.

## Reading (2026-12-22, `/loopx w22`): the `metrics` p95 holds, the CPU and memory charts do not

- **Affected:** t004 and t005 done, t008 waits. **Source:** verified evidence, no user decision.
- **The gate held.** The date gate 2026-12-22T09:28Z has passed. Pin `d5815b32e711` (commit `7c3fdbc5b3`, 2026-12-22T15:34Z) carries `e65ee82b85`.
- **What production ran.**
  - **Loki.** The 2026-12-18 rebuild started `loki-0` again at 07:57:24Z, with this milestone's configuration. Its config has `cache_results: true`, an embedded results cache of 100 MB kept 12 h and `max_cache_freshness_per_query: 10m`, and the pod runs with 3 CPU and 1536 MiB limits. The same pod has run since then.
  - **bex-api.** Every pin since 2026-12-15 carries `e65ee82b85`. From 2026-12-21T14:03Z, when its first pod started on pin `c7652b19a3c4`, bex-api has also run two later changes:
    - [w22/m1206](../../done/m1206/README.md)'s recorded request-log reads (`014133e676`). Their marker series begins at about 2026-12-21T13:47Z.
    - [w22/108](../../done/108.md)'s Render steps (`93c7306eb0`): 240 s up to 12 hours and a day at 7 days for the request charts, and 30 s up to 12 hours for the Application card.
  - **What cannot be read.** Prometheus and Loki hold nothing before 2026-12-18T07:57:57Z.

### t004 step 2: the `metrics` operation over the 7 days from 2026-12-15T09:28Z

- **Method.** The figures come from `bex_api_graphql_operation_duration_seconds{operation="metrics"}` on every bex-api pod.
  - Each bucket series' raw samples were summed exactly: a counter reset and a series born inside the window are both counted. PromQL's `increase()` would extrapolate, and it drops each new series' first sample.
  - Quantiles are interpolated inside the histogram buckets, as `histogram_quantile` does.
  - Prometheus's own `histogram_quantile(increase(…))` over the same window gives p95 0.226 s.
- **Two of the 7 days were lost in the rebuild.** Of the 7 days, 2026-12-16T06:00Z to 2026-12-18T07:58Z is gone. The rest:

| Span | Calls | p50 | p95 | p99 | Mean | Over 1 s |
| --- | --- | --- | --- | --- | --- | --- |
| 2026-12-15T09:28Z to 2026-12-16T06:00Z (read 2026-12-16, above) | 36 | 0.018 s | 0.226 s | 0.41 s | 0.049 s | — |
| 2026-12-18T07:58Z to 2026-12-21T14:03Z (this milestone alone) | 72 | 0.058 s | 0.428 s | 0.640 s | 0.107 s | 0 |
| 2026-12-21T14:03Z to 2026-12-22T09:28Z (with w22/m1206 and w22/108) | 367 | 0.041 s | 0.221 s | 0.271 s | 0.063 s | 0 |
| **2026-12-18T07:58Z to 2026-12-22T09:28Z** | **439** | **0.043 s** | **0.237 s** | **0.435 s** | **0.070 s** | **0** |
| Before (2026-12-14T00:36Z to 2026-12-15) | 34 | — | 2.88 s | 4.6 s | 0.374 s | — |

- **Point 3's p95 holds** on the 4.9 days that can be read. The readable spans give p95 0.237 s and p99 0.435 s against a target of 1 s (before: 2.88 s), and none of the 439 calls after the rebuild took more than 1 s. The p95 on the 7 days as a whole could have passed 1 s only if more than 25 calls, over 5% of all its calls, had taken longer than that in the 2.1 lost days. The judgement uses the readable part, because a whole 7-day window that ran this milestone without w22/m1206 can no longer be read.
- **Point 3's CPU and memory charts do not hold.** They draw 1.1 to 1.6 s after the page's chart sections appear, not within 0.5 s.
  - **Method.** The QA user's session opened the Metrics page of the busiest request-log service (bex's own) at the default 12-hour range, 2026-12-22 from 22:15Z to 22:30Z. A script in the page noted when each chart section's title appeared and when its chart drew points. The QA user's own workspace, `bex-canary`, could not be used: it now requires two-factor authentication, which the QA user does not have.
  - **Hard load, 5 runs:**
    - The sections appear 0.75 to 1.77 s after navigation starts.
    - Total Requests and Response Times draw 0.34 to 0.52 s after that, and CPU and Memory 1.11 to 1.59 s after it.
  - **In-app navigation from Events, 4 runs:**
    - The sections appear 0.26 to 0.60 s after the click.
    - CPU and Memory draw 1.44 to 1.83 s after the click, which is 1.18 to 1.56 s after the sections.
  - **Why.** t001 took the Loki reads out of the batch, and they now answer alone in 0.26 to 0.52 s. The CPU and memory reads still travel in one batch with Deploys, MetricsRetention, MetricsFilters, ServiceInstances, MonthToDateBandwidth and ServiceEvents: 15 members, 9 of them `Metrics` reads.
    - bex-api runs a batch's members one after another. That adds up to about 0.8 s of server time, and the batch took 1.0 to 1.7 s.
    - Render's dashboard sends each operation in its own request.
    - [w22/118](../../done/118.md) carries it. It closed on 2026-12-23 with the batch gone and the charts drawing 0.55 to 1.06 s after their sections; [w22/126](../../done/126.md) carried the rest, and was promoted to [w22/m1222](../../done/m1222/README.md) on 2026-12-23.
- **Point 2.** The 12-hour half holds for a read alone, from 2026-12-16 above. The 7-day half for the busiest service is carried by [w22/m1206](../../done/m1206/README.md), whose recorded series cover 7 days from about 2026-12-28T13:47Z. It was not timed again here: until then a 7-day read still scans most of its days in Loki.

### t005: Render parity

- **Against Render.** The comparison uses Render's public dashboard bundle, read for [metrics-page.md § Steps a service's page reads at](../../../../docs/render-artifacts/metrics-page.md#steps-a-services-page-reads-at-w22108-2026-12-21).
  - The ranges and steps now match Render's since w22/108: 240 s up to 12 hours, 1,800 s up to 2 days and a day beyond for the request charts.
  - The percentiles match: p50, p75, p90 and p99, with p90 the default.
  - This milestone moved no value. The whole step buckets are read on the step grid, and the window's own edges are clipped, as before.
  - How Render's server places a bucket on the grid, and how it computes a percentile, cannot be read without a Render account ([metrics-page.md § Request and latency reads at a week](../../../../docs/render-artifacts/metrics-page.md#request-and-latency-reads-at-a-week-w22m1206-2026-12-20)).
  - The one difference found is the batch: Render's dashboard sends each GraphQL operation in its own request (`HttpLink`, no `BatchHttpLink` in its bundle). It is filed as w22/118 with the chart timing.
- **REST, GraphQL and MCP give the same values.** On 2026-12-22, the same QA session read `GET /v1/metrics/http-requests` and `/v1/metrics/http-latency` (p90), GraphQL `metrics` and MCP `get_metrics` for the same windows. Each pair of surfaces agreed on every point, with the same units, count and seconds:

| Service, window, step | Points | REST = GraphQL = MCP |
| --- | --- | --- |
| Busiest, 1 h on the grid (21:00Z to 22:00Z), 240 s | 15 + 15 | every point, both metrics |
| Busiest, 12 h on the grid (10:00Z to 22:00Z), 240 s | 180 + 180 | every point, both metrics |
| Busiest, 12 h off the grid (10:03:17Z to 21:58:41Z), 240 s | 180 + 180 | every point, both metrics |
| Fifth busiest, 7 days, 86,400 s | 5 + 5 | every point, both metrics |

- **The values match Loki's own count.** Read straight from production Loki with `count_over_time` on the same request stream, the busiest service's 10:04Z to 10:08Z bucket has 927 lines and its 21:56Z to 22:00Z bucket 888, as all three surfaces answered. The clipped edges of the off-grid window match too: 208 lines from 10:03:17Z and 621 lines to 21:58:41Z.
- **Next (t008), from date gate 2026-12-28T14:00Z:**
  - Time the busiest service's 7-day pair with t004's method, or cite w22/m1206's t004 reading if it is on the board.
  - Time the CPU and memory charts as above, once w22/m1222 closes (w22/118 ran on production on 2026-12-23 and left 0.55 to 1.06 s).
  - Close the milestone if both hold. Otherwise park it behind what is left, with ``pin must carry `<sha>` `` naming w22/m1222's commits once they exist.

## w22/m1222 closed (2026-12-28, `/loopx w22`): the CPU and memory charts for point 3

- **For t008.** [w22/m1222](../../done/m1222/README.md) closed on 2026-12-28. It cites [w22/132's reading](../../done/132.md#reading-on-production-2026-12-28-loopx-w22-pin-af22c9386f59-both-bars-hold-on-all-10-runs): the busiest request-log service's Metrics page at 12 hours, w22/118's method, pin `af22c9386f59`, 2026-12-28 from 08:26Z to 08:30Z.
  - **Hard loads (5).** CPU and Memory drew 0.389 to 0.471 s after the chart reads left, which was 0.533 to 0.671 s after the sections appeared.
  - **In-app navigations from Events (5).** CPU and Memory drew 0.372 to 0.484 s after their sections.
  - Nothing was shed, and every answer was 200.
- **Which bar.** On 2026-12-28 the user decided that a hard load's bar is measured from the chart reads leaving, for w22/132, w22/m1223 point 3 and w22/m1222 point 1, the items that carried this point's CPU and memory charts. Under that bar point 3's CPU and memory charts hold. Measured from the sections appearing, as the 2026-12-22 reading above measured them, a hard load is 0.03 to 0.17 s over 0.5 s, while an in-app navigation holds either way.

## Closing (2026-12-28, `/loopx w22`): every point of the definition of done holds

- **Affected:** t008. **Source:** verified evidence. Point 3's bar for the CPU and memory charts is the user's 2026-12-28 decision.
- **The gate held.**
  - The date gate 2026-12-28T14:00Z had passed (read at 14:48Z).
  - Production's pin `b7bae1633e48` (commit `3a3f8c5341`, 2026-12-28T08:34Z) carries `e65ee82b85`.
  - [w22/m1206](../../done/m1206/README.md) closed in `54051a1131`, and [w22/m1222](../../done/m1222/README.md) has closed too.
- **Point 1: holds.**
  - On 2026-12-28, at `d77fb00dd5`, t007's tests passed here: `TestLokiRequestReadsPlan`, `TestLokiRequestReadPollsRepeatTheWholeBucketQuery`, `TestLokiRequestReadJoinsItsCallsSeries`, `TestLokiRequestReadFailsWithAnyCall`, `TestLokiRequestQueryFor`, the `MetricsWithQuantiles` tests and the dashboard's `metrics-cards-batching.test.tsx`.
  - `TestLokiRequestReadsMatchOneClippedReadOnLoki` needs a pinned Loki. It passed in the integration jobs of backend-test run 52293831431 on `bd25ab8c0c`, where a missing dependency fails the test instead of skipping it. `lokisource.go` and its tests have not changed since.
- **Point 2: holds.** This cites [w22/m1206/t004's reading](../../done/m1206/README.md#unblock-record-2026-12-28t1426z-loopx-w22-the-series-cover-7-days-and-the-7-day-pair-answers-within-703-s), taken on pin `b7bae1633e48` on 2026-12-28 from 14:30Z to 14:39Z. It used bex-api's recorded read path, round trip included, with Loki's results cache cold.
  - **12 hours.** The busiest request-log service's requests and p90 pair answered within 0.58 s together cold (bound: 1.5 s; before: 6.8 s).
  - **7 days.** Its pair answered within 5.73 s at the dashboard's 86,400 s step, within 7.03 s in the day's worst minute, and within 0.83 s at 5,040 s (bound: 10 s; before: over 60 s).
  - No read failed or timed out.
- **Point 3: holds.**
  - **The `metrics` p95.** Over the 4.9 days that can be read of the 7 after the pin, it is 0.237 s and the p99 0.435 s, with no call over 1 s ([the 2026-12-22 reading](#t004-step-2-the-metrics-operation-over-the-7-days-from-2026-12-15t0928z)).
  - **The bar for the CPU and memory charts.** It is the one the user set on 2026-12-28 for w22/m1222 point 1, which [that record](../../done/m1222/README.md#unblock-record-2026-12-28-unblock-w22-point-1s-hard-load-bar-is-measured-from-the-reads-leaving-and-point-3-covers-the-percentage-reads-only) applies to this point too: within 0.5 s of the chart reads leaving on a hard load, and of their sections appearing on an in-app navigation.
  - **The charts against it.** [w22/132's reading](../../done/132.md#reading-on-production-2026-12-28-loopx-w22-pin-af22c9386f59-both-bars-hold-on-all-10-runs) was taken on pin `af22c9386f59` from 08:26Z to 08:30Z. On 5 hard loads, CPU and Memory drew 0.39 to 0.47 s after the reads left. On 5 in-app navigations from Events, they drew 0.37 to 0.48 s after their sections. Nothing was shed.
  - **Not timed again on `b7bae1633e48`.** No commit between the two pins touches `dashboard/src/features/metrics`, `lego/backend/internal/metrics` or `dashboard/src/router.tsx`.
- **Verdict: closed.** t008 is done, and the milestone moves to `.pm/w22/done/m1176/`.
- **Left outside this definition of done:** [w22/150](../../150.md). Each day-step read still scans its two edge days in Loki.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnose where we need performance optimization`, 2026-12-14 (third run), item 5. From a read-only investigation of production the same day, filed by `/pm`.
- **Evidence (production, 2026-12-14T00:36Z to 2026-12-15):**
  - `metrics`: 34 calls, mean 0.374 s, p95 2.88 s, p99 4.6 s. One refresh ran 16 calls for 12 s in all.
  - Timed through bex-api's own queries on the two busiest request-log services at the default 12-hour range: 1.9 s and 6.8 s, and a repeat was no faster. At 7 days: 20 to 22 s and over 60 s, past GraphQL's 25 s limit.
  - The same count without the JSON stage and the per-line time filter took 2.8 s instead of 6.8 s.
  - Loki runs as one binary with a 1 CPU limit and its results and chunks caches off, and reached 0.96 cores during the test.
  - One refresh sends 10 `metrics` reads in one batch, run one after another, so the CPU and memory charts wait behind Loki. All percentiles make 3 Loki reads, also one after another.
- **Goal linkage:** pillar 1, [ADR008](../../../../docs/ADR008-vision.md), and [ADR010](../../../../docs/ADR010-observability.md): a service's Metrics page is how a customer sees their traffic, and at 7 days it does not answer for the busiest services.
- **Expected outcome:** the Metrics page's charts render in about a second at every range, and Loki has room for the reads it serves.
- **Why now:** the 7-day range is broken today for the services that need it most, and Loki is at its CPU limit. Sequence it after [m1131](../../done/m1131/README.md), which changes the same cards.
- **Render parity included:** chart reads change shape, and window alignment could move bucket edges; the values must stay the same on every surface.
