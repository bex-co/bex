# w27 · m1134 — Month-to-date bandwidth and the Outbound Bandwidth chart read each completed hour from Prometheus once

**Worker:** worker27 **Goal:** a service's month-to-date bandwidth and its Outbound Bandwidth chart answer in about a second instead of 2–9 s, because each completed hour's bytes and health verdict are read from Prometheus once and cached, and a read's sources run concurrently. The figures do not change. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Completed hours' billed bytes are read from Prometheus once per hour — **DONE** | 1h | — |
| [t002](done/t002.md) | The health check reads each completed hour once, with a one-scrape overlap at hour boundaries — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | A bandwidth read queries its sources concurrently — **DONE** | 30m | — |
| [t004](done/t004.md) | Production: identical figures and timing before and after — **DONE** | 45m | t001, t002, t003, w27/002 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

Total: **7 tasks, ~4h35m**.

## Definition of done

1. For a fixed instant, `MonthToDateBandwidth` and the Outbound Bandwidth chart return the same bytes and the same degraded sources as before (tests with a fake Prometheus, and t004 on 3 first-party services).
2. Two month-to-date reads within one hour send the completed-hours query, and each completed hour's health terms, to Prometheus at most once per replica; an hour is cached only once it ended at least 30 s earlier (tests).
3. Per-hour health combined over a window equals `egressquery.Health` over that window on a replay fixture for the HTTP, WebSocket and direct sources, or ADR023 documents the difference for `degraded_sources` and a test pins it.
4. One bandwidth read's sources run concurrently (bounded at 3); answers and errors match the serial path (tests).
5. On production, for the `bex` workspace's busiest web service: `monthToDateBandwidth` answers in under 1 s of server time (before: 9 queries in series, about 9 s in-cluster) and a 30-day Outbound Bandwidth chart in under 2 s. GraphQL `monthToDateBandwidth` p95 over 48 hours is under 0.5 s (before: p50 1.75 s, p95 2.4 s).
6. `internal/usage`'s strict billing gate (`queryEgressSourcesEvidence`) is unchanged.

## Triage (2026-12-20): valid, with three corrections

Checked on `89635b41e9`: the serial loops, the month-long completed-hours subquery and the window-wide health checks are all still there, and bandwidth has no request-log source, so these reads do reach Prometheus.

- **Dependency:** t004 waits for [w27/002](../../done/002.md), which carries on [w27/m1133](../../done/m1133/README.md)'s CPU task.
- **t002 covers a web service's three sources only.** A Postgres's or Key Value's proxy is judged by `targetHealth`, one pod at a time with drained and new-pod terms over the whole window (w6/155). That does not split by hour, and no measurement shows it slow: such a read has one source.
- **The 2026-12-14 baseline is from before the 2026-12-18 production rebuild.** t004 takes a new one before its pin. It needs the `HCLOUD_TOKEN` issued after the rebuild, and a 30-day chart needs 30 days of history: if the rebuilt Prometheus started empty, time the longest window it holds and say so.

## Unblocked, figures compared and reads timed, parked again (2026-12-21)

**Source:** verified evidence. The pin `0d34442c686a` (`c7f5635c2a`) is the commit t001–t003 shipped in. The last bex-api pod of the older image was last scraped at 07:16:39Z, and both replicas have run the new one alone since 07:17Z. Production can be read, and [w27/002](../../done/002.md) is closed. What is left of definition of done 5 is the GraphQL p95, which needs 48 hours.

**Every timing below ran on an AMD EPYC Rome node.** `prometheus-server` had 2 cores there, did not restart, and was throttled in 2 of 6,806 CFS periods. A Skylake node takes about twice as long (w27/002).

**The rebuilt Prometheus holds 2.99 days**, from 2026-12-18T07:57:57Z. So a month to date and a 30-day chart are timed as the API asks for them, but they hold three days of samples.

**Figures (definition of done 1): the same.** The services are the `bex` workspace's three with the most bandwidth: `beancount-forum` (the busiest, three hosts), `beancount-cms-v2` and `agentmarketcap-1`.

- `TestReaderOnRecordedHours` passed at 2026-12-21T07:50Z and 2026-12-20T13:20Z: 90 reads with the same bytes and the same verdict. Its month, 7-day and 30-day windows all start before the history, so both ways call every source of them unhealthy. The test now also reads the last day and all of the history, where 21 of 36 verdicts are healthy.
- A one-off run over eight windows inside the history, 6 hours to all of it, compared the footer's read and the chart's verdict with the old queries: 72 of 72 the same, 60 healthy and 12 not. No difference of the kind ADR023 documents came up.
- `BEX_TEST_EGRESS_AT` must be in the past. At a later instant the hour in progress still grows between the two reads, and the test reports a difference that is not one.

**Time (definition of done 5), the busiest service.** Prometheus's own `execTotalTime`, added up along the path a read waits for: every query in series before, the slowest source now. Medians of 5, each read alone.

| Read | Before | First read of a replica | Every later read |
| --- | --- | --- | --- |
| Month to date | 0.468 s (9 queries) | 0.444 s | 0.005 s |
| 30-day chart | 0.431 s (6 queries) | 0.336 s | 0.170 s |

Through `https://api.bex.co/graphql` as the QA user, one call at a time, from `bex_api_graphql_operation_duration_seconds` on the pod that answered:

| Operation | First call of each replica | Later calls | Target |
| --- | --- | --- | --- |
| `monthToDateBandwidth` | 0.487 s and 0.466 s | median 0.035 s, 0.022 to 0.046 s (7) | under 1 s |
| `metrics`, the page's 30-day chart | 0.315 s and 0.218 s, the month already read | median 0.260 s, 0.198 to 0.355 s (7) | under 2 s |

Both are inside their targets on the longest window there is.

**What a full window will cost is not measured.** The same reads at instants with one, two and three days of history before them:

| Read | 1 day | 2 days | 3 days |
| --- | --- | --- | --- |
| Month to date, later | 0.008 s | 0.007 s | 0.005 s |
| Month to date, first | 0.089 s | 0.201 s | 0.421 s |
| 30-day chart, later | 0.062 s | 0.101 s | 0.174 s |

- A later month-to-date read does not grow, which is what the milestone set out to do.
- The chart does: its health is kept, but its range query still reads every sample in the window. At the third day's rate, 30 days come to about 2.2 s here and twice that on Skylake, past the 2 s target. [w27/004](../../blocked/004.md) keeps its ended hours too.
- A replica's first read of a service grows as well, once after each bex-api restart.

**GraphQL p95 so far.** Before the rollout, on this short history: 17 calls, p50 0.24 s, p95 1.2 s, 16 of them within 0.5 s. Since it, the only calls are this session's 19 (07:57Z to 07:59Z, none over 0.5 s).

**Gate:** date gate 2026-12-23T08:05Z. The 48 hours run from 2026-12-21T08:02Z, after this session's own calls and with no other call left out. Then:

1. Take the `monthToDateBandwidth` p95 of 2026-12-21T08:02Z to 2026-12-23T08:02Z: for each series (`pod`, `outcome`, `le`), its highest value in the window less its value at the start, summed over the pods. The two replicas stood at 11 and 8 calls at 08:02Z.
2. Record the number of calls beside it. This operation had 17 calls in the three days before the rollout, and under 20 the p95 is close to the slowest call. If it is 0.5 s or more, check whether the slow calls are first reads after a restart before calling the target missed.
3. t007.

## Closed on production (2026-12-23)

**Source:** verified evidence. The date gate has passed, and production has carried `0d34442c68` for the whole window (its pin is now `93e023a28f2b`). Nothing is left to decide or wait for, so t004 and t007 close.

**GraphQL p95 (definition of done 5): 0.42 s, against a target of 0.5 s.** `bex_api_graphql_operation_duration_seconds{operation="monthToDateBandwidth"}`, 2026-12-21T08:02Z to 2026-12-23T08:02Z, each series' highest value less its value at the start, summed over the 13 pods that answered:

| Up to | 0.025 s | 0.05 s | 0.1 s | 0.25 s | 0.5 s |
| --- | --- | --- | --- | --- | --- |
| Calls, of 82 | 26 | 35 | 40 | 69 | 82 |

- The p50 is 0.11 s, and no call took over 0.5 s.
- Three of the 82 are `unavailable`, at 2026-12-22T22:14Z and 22:15Z, and took under 0.2 ms each. bex-api logged `context canceled` for GraphQL calls in the same minutes, so these are most likely a page left while it loaded. Without them the p95 is still 0.42 s.
- The two replicas were replaced six times in the window, so it holds far more first reads than two days without a deploy would.

**Every other line, checked again on `HEAD` and production:**

| Line | Evidence |
| --- | --- |
| 1, same figures | `TestReaderOnRecordedHours` on `beancount-forum`, `beancount-cms-v2` and `agentmarketcap-1`, at 2026-12-23T11:29Z and 2026-12-22T03:49Z: all 90 source reads gave the old queries' bytes and verdict, 13 of them healthy (Traefik rolled twice on 2026-12-22, which marks a window degraded both ways). `TestChartOnRecordedHours`: every point of nine charts the same |
| 2, each hour once | `TestReaderAsksForEachEndedHourOnce` and `TestReaderKeepsAnHourOnlyOnceItSettled` pass |
| 3, per-hour health | `TestReaderMatchesTheWholeWindowOnPrometheus` passes in Prometheus 3.13.5's own engine; ADR023 records the one difference, and `TestReaderMissesAResetAcrossALongGapAtAnHourBoundary` pins it |
| 4, sources at once | `TestMonthToDateReadsItsSourcesAtOnce` and `TestABandwidthReadFailsAsItsFirstFailedSource` pass |
| 5, busiest service | Month to date: 0.71 s of Prometheus time on a replica's first read and 0.009 s later (under 1 s). 30-day chart: 0.64 s and 0.005 s (under 2 s), with w27/004's change live |
| 6, billing | `queryEgressSourcesEvidence` last changed on 2026-11-17, before this milestone |

**What this does not show.** Prometheus holds 5.2 days since its rebuild, not 30, so no read here covers a full window. A later read does not grow with the history, but a replica's first one does, by about 0.15 s a day for the busiest service. At that rate it passes 1 s within days and nears 4.5 s for a 31-day month, and the p95 may pass 0.5 s with it. [w27/008](../../008.md) owns that.

## Source + Goal linkage

- **Source:** `/pm-brainstorm analyze performance optimizations for telemetry`, 2026-12-14, item 2; verified on production the same day with bex-api's exact PromQL (generated by `egressquery.App`, `Health`, `CompletedHoursIncrease` and `ExactDelta`) and filed by `/pm` to w27.
- **Evidence (production, 2026-12-14, through a port-forward that adds about 0.7 s per query):**
  - The `bex` workspace's busiest web service, one month-to-date read: HTTP health 3.3 s (5.6 M samples), HTTP completed hours 6.1 s, HTTP current-hour delta 0.8 s, then the WebSocket and direct sources' three queries each (0.7–1.6 s): 15.6 s in all, about 9 s in-cluster, all in series.
  - A 30-day Outbound Bandwidth chart runs three window-wide health checks first (4.2 s with 10.2 M samples, 1.5 s, 2.8 s), in series, before its range query.
  - GraphQL `monthToDateBandwidth` p50 1.75 s and p95 2.4 s (23 hours); REST `/v1/metrics/bandwidth` 2 of 25 calls in 5–10 s over 14 days. The footer polls every 60 s and the chart every 25 s while open.
  - ADR023 already makes each completed hour's term fixed once the hour has ended (w4/468, w6/m455), so caching it is exact.
- **Goal linkage:** pillars 1 and 3 ([ADR008](../../../../docs/ADR008-vision.md)); bandwidth is the customer-facing view of the same egress meters billing reads ([ADR023](../../../../docs/ADR023-usage-metering.md)).
- **Expected outcome:** the Metrics page's bandwidth footer and chart answer in about a second, and a poll stops re-reading the month.
- **Why now:** it is the slowest read Prometheus serves a customer, it grows each day of the month, and the fix needs no recording rules because the hours are already fixed by design.
- **Render parity omitted:** no field, semantics or error shape changes on REST, GraphQL, MCP or the dashboard; the figures are identical.
