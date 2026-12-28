# w22 · m1206 — The busiest service's 7-day request and latency charts answer within 10 s opened together cold, and its 12-hour pair within 1.5 s

**Worker:** worker22 **Goal:** a service's Network card answers its first, cold read at every range without Loki scanning the whole window. The busiest request-log service's 7-day requests and p90 latency charts both answer within 10 s when read together cold, where the latency read took 31.1 s, past GraphQL's 25 s. Its 12-hour pair answers within 1.5 s, where it took 1.9 to 3.1 s. **Status:** done (t001, t002, t003, t006 and t007 done in `014133e676`; t005, t004 and t008 done 2026-12-28, production-verified on pin `b7bae1633e48` once the recorded series covered 7 days)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Answer the Render parity question and choose the mechanism — per-minute counts and latency buckets recorded from the request log, or a warmed results cache — **DONE** | 1h15m | — |
| [t002](done/t002.md) | Record each service's per-minute request count and latency buckets from the request log in bex-api, with a marker that tells a missed minute from a quiet one — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | bex-api reads an unfiltered request or latency chart from the recorded series where they cover its window, and from Loki for the rest — **DONE** | 2h | t002 |
| [t004](done/t004.md) | Production — the busiest service's 12-hour and 7-day pairs read together cold, and the recorded values against Loki's — **DONE** | 45m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~7h05m**.

## Definition of done

1. A test pins the mechanism t001 chooses and fails with it removed. For recorded series, the tests also pin that:
   - a covered unfiltered read sends Loki no whole-bucket query, only its two clipped edge reads of a step of lines each (amended by t001's decision: a recorded minute cannot be cut at the window's edge);
   - a bucket before the series begin, or one with a minute the marker lacks, is read from Loki, never as zero;
   - a host or path filter and the host breakdown still read Loki;
   - counts equal Loki's `count_over_time` on the same lines bucket for bucket, on pinned Loki.
2. On production, timed with [m1176 t004's method](../../blocked/m1176/README.md#unblock-record-2026-12-16-loopx-w22-loki-has-run-the-change-since-2026-12-15t0927z-and-t004s-reads-are-timed) through bex-api's own read path with Loki's results cache cold:
   - the busiest request-log service's 7-day requests and p90 latency reads each answer within 10 s when read together;
   - its 12-hour pair each answer within 1.5 s when read together.
3. The values do not move. Over the same 7 days on production:
   - each request-count bucket equals Loki's count of the same lines;
   - each p90 bucket is within the bound t001 sets against `quantile_over_time` on the same lines, or is identical if t001 keeps the raw quantile.
4. REST `GET /v1/metrics/http-requests` and `/v1/metrics/http-latency`, GraphQL `metrics`, MCP `get_metrics` and the dashboard's Network card answer the same read with the same shape (t005).

## Design question (t001 settles it)

- **The Render parity question: what does Render's own Metrics page do for a 7-day range?**
  - The resolution its Total Requests and Response Times queries send at 7 days, and at 14 and 30.
  - Whether its latency percentiles are exact or derived from histogram buckets.
  - Known on 2026-12-16:
    - [render.com/docs/service-metrics](https://render.com/docs/service-metrics) names p50, p75, p90 and p99 but no resolution and no method. It says nothing about a free instance's spin-up.
    - Render's range items carry a request resolution (`ut()` in `service-metrics-utils-*.js`).
    - Its Outbound Bandwidth reads at 10 minutes up to 7 days and an hour past that ([metrics-page.md § Free service Metrics page](../../../../docs/render-artifacts/metrics-page.md#free-service-metrics-page-w4m728-2026-12-01)).
    - bex's 7-day step is 5,040 s (`dashboard/src/features/metrics/lib/range.ts`).
- **Option A, recorded series (the leaning):**
  - **What it is.** Loki's ruler, inside the single binary, evaluates recording rules every minute over every `type="request"` stream: lines per namespace, app, status and method, lines per latency bucket, and a per-minute marker. It remote-writes them to Prometheus, whose production retention is 30 days (`deploy/gitops/overlays/prod/kustomization.yaml`), so 14- and 30-day ranges are covered too once the series fill.
  - **Exact counts.** Each minute's count is exact, so a bucket's sum is exact wherever every minute was recorded. Traefik's counter read through `increase()` is not ([w4/m119](../../../w4/done/m119/README.md)), and neither is a counter in the log shipper, which misses the first line of a new series the same way. The lines are the request log's, so a Free service's cold-start wake is in them ([w4/605](../../../w4/done/605.md)).
  - **Percentiles.** Every percentile, All included, reads one bucket series. All becomes one Prometheus read where it is four Loki scans today. A percentile from buckets is interpolated inside its bucket: t001 picks the boundaries and measures the error against `quantile_over_time`.
  - **Costs.**
    - A minute the ruler misses (a Loki restart, a line later than the evaluation delay) must be read from Loki, never counted as zero.
    - A write path into Prometheus that only Loki should use. Tenants cannot reach `monitoring` today (`deny-tenant-ingress`, `deploy/gitops/base/network-policies.yaml`), but `bex-system` can.
    - Host and path filters and the host breakdown stay on Loki: those are unbounded line fields ([ADR010 § Log labels](../../../../docs/ADR010-observability.md#log-labels-and-the-cardinality-budget)).
    - The series fill forward from the day they start, so a 7-day read is served whole only 7 days later.
- **Option B, a warmed cache.** One runner reads the default reads (requests and p90, 12 hours and 7 days) for the busiest services every few minutes, so a first open computes only the newest minutes.
  - It is smaller.
  - It serves only the reads it warms: every other percentile, All, a status filter, and 14 and 30 days stay cold.
  - Its work grows with services times reads, and a Loki restart empties the 100 MB cache.
- **Not options.**
  - More CPU for Loki. Its 4-core node has 90% of its memory requested, and one read alone already uses its 3 cores.
  - Traefik's Prometheus histogram for unfiltered latency: it misses a Free service's cold-start wake (w4/605).
- **If t001 picks B,** it rewrites t002 and t003 to B before they start and keeps the definition of done.

## Decision

**Option A, recorded by bex-api, not by Loki's ruler (t001, 2026-12-20).** Evidence in [t001](done/t001.md); the design is [ADR010 § Recorded request-log series](../../../../docs/ADR010-observability.md#recorded-request-log-series-w22m1206-2026-12-20).

- **Render.** Its Total Requests and Response Times read one point a day at 7, 14 and 30 days (request resolution 86,400 s; 240 s up to 12 hours, 1,800 s up to 2 days). Its percentile method cannot be read without an account ([metrics-page.md § Request and latency reads at a week](../../../../docs/render-artifacts/metrics-page.md#request-and-latency-reads-at-a-week-w22m1206-2026-12-20)). bex's service page reads about 120 points instead: filed as [108](../../done/108.md), not changed here.
- **Why not the ruler.** Loki 3.6.7 evaluates a rule group at the minute plus an offset hashed from its name (26.7 s locally), so its minutes do not sum to a chart's buckets, and it drops `query_offset`, so a line later than the evaluation is never counted. bex-api's `RequestLogRecorder` instead reads each whole minute 15 minutes after it ends, service by service (Loki's 500-series limit), and remote-writes its counts, latency buckets and a marker in one request. Loki's configuration is unchanged; Prometheus turns on its remote-write receiver and restarts once.
- **Buckets and bound.** 125 latency buckets at 2^(1/4) ratios from 61 µs to 36.4 hours. A percentile is estimated inside its buckets the way `quantile_over_time` interpolates: within 19% of it plus 61 µs, typically 0.4% to 2.4% for a 5-minute bucket. That is definition of done point 3's bound; a percentile past the last bucket is read from Loki.
- **Edges.** The two clipped edge buckets stay on Loki (definition of done point 1 amended): at most one step of lines each, about 26,000 lines for the busiest service at 7 days.
- **Local figures.** With 7 days of recorded minutes at the busiest service's rate, the 7-day count and p90 answered in 0.16 and 0.17 s together cold, the 12-hour pair in 0.02 s.

## Unblock record (2026-12-28, `/loopx w22`): the series began at 2026-12-21T13:47Z, so the 7-day pair waits until 14:00Z

- **Affected:** t004 (steps 1 and 2's 12-hour pairs done, step 3 done over the 6.4 recorded days, the 7-day pair timed early), t005 done, t008 waits. **Source:** verified evidence, no user decision.
- **The gate held.**
  - Production's pin `0b50592a0e70` (commit `d5d63b6d1e`, 2026-12-27T19:07Z) carries `014133e676`. So has every pin since `c7652b19a3c4` (`e12e77282f`, 2026-12-21T13:58Z), the first to carry it.
  - The date gate 2026-12-28 had passed (read at 00:04Z).
  - The `HCLOUD_TOKEN` in `.env` is accepted: `scripts/ops/fetch-app-kubeconfig.sh` fetched the kubeconfig. Its copy and both port-forwards were removed after the reading.
- **t004 step 1: the marker.** `bex:request_log_minutes:recorded`'s first minute ends 2026-12-21T13:47Z. From then to 2026-12-28T00:07Z it holds all 9,261 minutes, with no gap.
  - A 7-day window is therefore covered whole only from 2026-12-28T13:47Z, later than the 2026-12-28 the gate named.
  - As the gate said, the 7-day reading parks again behind `date gate: 2026-12-28T14:00Z`.
- **Method (t004 step 2).**
  - **The reads.** They are `NewRecordedRequestMetricsSource(<Loki>, <Prometheus>, client)`, the source bex-api's `metrics.Service` sends every unfiltered request and latency read to (`wireObservability`, `lego/backend/cmd/api/main.go`). Each read is `RequestMetricsRequest{Namespace, App, Metric, Quantile: 0.9, Start: now-span, End: now, Resolution: step}`, with requests and p90 read together, as the Network card reads them, three times each.
  - **Steps.** The dashboard's since w22/108 (240 s at 12 hours, 86,400 s at 7 days) and t004's own (300 s and 5,040 s).
  - **Cold.** The client's transport rewrote each Loki query's `type="request"` to `type=~"request|<nonce>"`, a new nonce per pair, and Loki's stats found no cache entry for any call. Prometheus has no results cache.
  - **Round trip.** The reads ran through port-forwards to production's Loki and Prometheus from a workstation, on pooled connections. Each call carried 0.17 to 0.25 s of round trip that bex-api, in the cluster, does not pay. A recorded read makes two rounds: the coverage, then the recorded series and Loki's parts at once. Loki's own time is given beside it.
  - **Control.** The same reads with an empty Prometheus URL read Loki alone, as bex-api did before this milestone. Traffic has fallen since 2026-12-16: the busiest request-log service (bex's own) had 265,835 request lines in the last day, against 450,000 then. The second busiest over the 7 days is a first-party fixture, with 933,902 lines recorded.
  - **Harness.** It was a throwaway test file in the `metrics` package, run with `go test -overlay` from a temporary directory, and is not committed.
  - Timed 2026-12-28 from 00:09Z to 00:13Z. Loki used 0.01 to 0.03 cores before.

| Service, window, step | Recorded, together cold: requests / p90 | Loki's longest call | Lines Loki read, both reads | Loki alone, together cold |
| --- | --- | --- | --- | --- |
| Busiest, 12 h, 240 s | 0.57 / 0.58, 0.59 / 0.59, 0.55 / 0.57 s | 0.04–0.08 s | 10,100 | 0.68 / 1.08, 1.03 / 1.38 s (Loki 0.82–0.91 s) |
| Busiest, 12 h, 300 s | 0.58 / 0.58, 0.56 / 0.56, 0.57 / 0.57 s | 0.05–0.08 s | 11,600–11,800 | — |
| Second busiest, 12 h, 240 s | 0.55 / 0.58, 0.55 / 0.55, 0.55 / 0.55 s | 0.03–0.07 s | 4,100 | — |
| Second busiest, 12 h, 300 s | 0.57 / 0.56, 0.57 / 0.57, 0.55 / 0.58 s | 0.04–0.05 s | 4,200–4,500 | — |
| Busiest, 7 days, 86,400 s | 5.51 / 6.09, 5.09 / 5.69, 5.48 / 5.99 s | 5.26–5.71 s | 1,322,000 | 15.3 / 19.8, 17.8 / 16.1 s (Loki 17.6–19.6 s) |
| Busiest, 7 days, 5,040 s | 2.00 / 2.19, 2.14 / 1.82, 1.88 / 1.88 s | 1.50–1.77 s | 871,000 | 20.5 / 12.8, 17.6 / 20.6 s (Loki 20.1–20.4 s) |
| Second busiest, 7 days, 86,400 s | 1.60 / 1.78, 1.46 / 1.48, 1.84 / 1.88 s | 1.11–1.52 s | 322,000 | — |
| Second busiest, 7 days, 5,040 s | 0.65 / 0.89, 0.89 / 0.90, 0.91 / 0.75 s | 0.40–0.54 s | 232,000 | — |

- **Against point 2.**
  - **12 hours: holds.** Every pair answered within 0.59 s together cold through the port-forward, Loki's part within 0.08 s. Before this milestone the busiest service's pair took 1.9 to 3.1 s, and Loki alone still takes 0.68 to 1.38 s at today's lower traffic.
  - **7 days: already under 10 s, with 6.4 of the 7 days recorded.** At the dashboard's day step the busiest service's pair answered within 6.09 s; at 5,040 s, within 2.19 s. Loki alone took 12.8 to 20.6 s.
  - **Why the day step still reads a million lines.** Read at 00:10Z, each day-step read took from Loki its first edge, nearly a day from the window's start to the next midnight, and the whole previous day. That day was not yet covered, because the recorder reads a minute 15 minutes after it ends. In the first 16 minutes after each midnight UTC, a day-step read therefore takes about two days of lines from Loki, so this timing is near the day step's worst case even once the series cover 7 days. At any other minute only the two edges, a day of lines between them, stay on Loki.
  - **Loki's CPU.** The recorded 12-hour reads left Loki at 0.03 to 0.06 cores, and the recorded 7-day reads took it to 1.47 (1-minute rate). Reading Loki alone took it to 2.43 of its 3 cores, CFS-throttled in up to 44% of periods.
  - **Through bex-api itself.** In t005's walk, the busiest service's first REST reads of an off-grid 7-day window at 86,400 s took 4.41 s (count) and 3.79 s (p90), one after the other, and 0.36 to 0.71 s once Loki's results cache held the window. The All overlay's first read there took 10.77 s: its four percentiles are four reads, as any read of up to 10 is, and each took about two days of lines from Loki (the last edge and the first whole day, which the series do not cover yet). Re-time it once the 7 days are covered; it is not in the definition of done.
- **t004 step 3 over the 6.4 recorded days (point 3).**
  - **Method.** For each whole bucket the marker covers, the recorded value (`recordedReader.readSeries`, Prometheus) was compared with Loki's own `count_over_time` and `quantile_over_time` on the same lines (the whole-bucket query, `lokiQueryRange`). The windows end at 2026-12-27T23:55Z.
  - **The bound.** A p90 is within it when |recorded − Loki| ≤ (2^(1/4) − 1) × Loki + 61 µs (t001).
  - **Result.** Every count equals Loki's, and every p90 is within the bound. No p90 fell past the last bucket.

| Service, window, step | Whole buckets, recorded | Lines | Counts ≠ Loki | p90 error: worst, mean | Past the bound |
| --- | --- | --- | --- | --- | --- |
| Busiest, 7 days, 5,040 s | 119, 109 | 2,102,492 | 0 | 1.32%, 0.48% | 0 |
| Busiest, 7 days, 86,400 s | 6, 5 | 1,684,304 | 0 | 0.65%, 0.40% | 0 |
| Busiest, 12 h, 240 s | 179, 179 | 139,574 | 0 | 6.62%, 1.19% | 0 |
| Busiest, 12 h, 300 s | 144, 144 | 140,098 | 0 | 5.23%, 1.05% | 0 |
| Second busiest, 7 days, 5,040 s | 119, 109 | 930,507 | 0 | 3.27%, 0.77% | 0 |
| Second busiest, 7 days, 86,400 s | 6, 5 | 830,074 | 0 | 1.04%, 0.39% | 0 |
| Second busiest, 12 h, 240 s | 179, 179 | 25,480 | 0 | 11.22%, 2.98% | 0 |
| Second busiest, 12 h, 300 s | 144, 144 | 25,668 | 0 | 9.48%, 2.58% | 0 |

- **t005: done.** REST, GraphQL, MCP and the Network card answer the same reads ([t005](done/t005.md)).
- **Next, from date gate 2026-12-28T14:00Z (t004, then t008):**
  - Time the busiest and second busiest services' 7-day pairs together cold again, at 86,400 s and 5,040 s, with the method above.
  - Compare every whole bucket of the 7 days with Loki's, as above: the 5,040 s step's 119 and the day step's 6 should then all be recorded.
  - Check that the marker still has no gap.
  - Mark definition of done points 2 and 3, and close the milestone with t008. If either fails, park it behind what is left.

## Unblock record (2026-12-28T14:26Z, `/loopx w22`): the series cover 7 days, and the 7-day pair answers within 7.03 s

- **Affected:** t004 (steps 2 and 3 over the whole 7 days), t008. **Source:** verified evidence, no user decision.
- **The gate held.**
  - Date gate 2026-12-28T14:00Z had passed (read at 14:26Z).
  - Production's pin `b7bae1633e48` (commit `3a3f8c5341`, 2026-12-28T08:34Z) carries `014133e676`.
  - Loki's pod had run 10 days without a restart, and Prometheus's 7 days.
- **t004 step 1, read again: the marker.** `bex:request_log_minutes:recorded` holds all 10,118 minutes, from the one ending 2026-12-21T13:47Z to the one ending 2026-12-28T14:24Z (read at 14:39Z). Every sample is 1 and on the minute, with no gap.
- **Method: [the record above](#unblock-record-2026-12-28-loopx-w22-the-series-began-at-2026-12-21t1347z-so-the-7-day-pair-waits-until-1400z), unchanged.**
  - **The reads.** `NewRecordedRequestMetricsSource(<Loki>, <Prometheus>, client)`, the source bex-api's `metrics.Service` sends every unfiltered request and latency read to. Each read is `RequestMetricsRequest{Namespace, App, Metric, Quantile: 0.9, Start: now-span, End: now, Resolution: step}`. Requests and p90 are read together, as the Network card reads them, in three pairs a row.
  - **Cold.** Each pair rewrote Loki's `type="request"` to `type=~"request|<nonce>"` with a new nonce. Loki's stats found no cache entry for any call, and Prometheus has no results cache.
  - **Round trip.** The reads went through port-forwards to production's Loki and Prometheus from a workstation, on pooled, warmed connections. Each Prometheus call took 0.20 to 0.46 s there, against at most 0.10 s of its own evaluation (`stats=all`). Most of a 12-hour or 5,040 s read's time below is that round trip, which bex-api in the cluster does not pay.
  - **Services.** They are ranked by recorded lines over the 7 days. The busiest (bex's own) had 2,277,285, with 282,166 in the last day. The second busiest, a first-party fixture, had 979,539.
  - **Harness.** A throwaway test file in the `metrics` package, run with `go test -overlay` from a temporary directory, and not committed.
  - Timed 2026-12-28 from 14:30:17Z to 14:34:19Z. Loki used 0.08 cores before.

| Service, window, step | Recorded, together cold: requests / p90 | Loki's longest call, round trip included | Lines Loki read, both reads | Loki alone, together cold |
| --- | --- | --- | --- | --- |
| Busiest, 12 h, 240 s | 0.54 / 0.54, 0.54 / 0.54, 0.41 / 0.56 s | 0.37 s | 12,500–12,600 | 1.14 / 0.76, 1.26 / 1.00 s (377,500 lines) |
| Busiest, 12 h, 300 s | 0.53 / 0.56, 0.54 / 0.54, 0.56 / 0.58 s | 0.37–0.39 s | 11,700–11,800 | — |
| Second busiest, 12 h, 240 s | 0.56 / 0.58, 0.53 / 0.55, 0.52 / 0.55 s | 0.35–0.41 s | 5,700–5,800 | — |
| Second busiest, 12 h, 300 s | 0.57 / 0.56, 0.52 / 0.54, 0.53 / 0.54 s | 0.35–0.39 s | 6,200 | — |
| Busiest, 7 days, 86,400 s | 4.92 / 5.46, 4.77 / 5.22, 5.15 / 5.73 s | 5.04–5.56 s | 1,118,000 | 13.27 / 20.08, 17.98 / 13.31 s (7,655,000 lines) |
| Busiest, 7 days, 5,040 s | 0.76 / 0.76, 0.68 / 0.83, 0.80 / 0.80 s | 0.59–0.66 s | 86,500 | 10.41 / 18.18, 19.81 / 19.98 s (9,277,000 lines) |
| Second busiest, 7 days, 86,400 s | 1.76 / 1.82, 1.48 / 1.59, 1.51 / 1.47 s | 1.34–1.64 s | 272,300 | — |
| Second busiest, 7 days, 5,040 s | 0.64 / 0.62, 0.41 / 0.59, 0.56 / 0.64 s | 0.37–0.47 s | 14,700 | — |

- **The day's worst minute.** At the day step both edge buckets are read from Loki whole, a step of lines each. The first always holds a day, and the last as much of today as has passed. So the busiest service's pair was also read in a window ending 2026-12-27T23:58:30Z, and 7 and 14 s later. It answered 6.30 / 6.78, 6.36 / 7.03 and 5.97 / 6.77 s together cold, with Loki's longest call 6.59 to 6.85 s over 2,066,590 lines.
- **The All overlay, with the count, five reads at once.** For the busiest service at 7 days it took 8.98 to 12.65 s at 86,400 s (2.81 million lines, both edges scanned by each of the four percentile reads) and 0.89 to 1.33 s at 5,040 s. It is not in the definition of done. Filed with the edges as w22/150.
- **Loki's CPU.** The recorded reads took it to at most 0.87 cores (1-minute rate). Reading Loki alone took it to 2.58 of its 3 cores, CFS-throttled in up to 58% of periods.
- **Against point 2: holds.**
  - **12 hours.** Every pair answered within 0.58 s together cold, through the port-forward (bound: 1.5 s).
  - **7 days.** The busiest service's pair answered within 5.73 s at the dashboard's day step and 0.83 s at 5,040 s, and within 7.03 s at the day's worst minute (bound: 10 s). The second busiest's answered within 1.82 s. Loki alone took 10.4 to 20.1 s.
  - Every read answered with its 8, 121, 145 or 181 points, and no recorded read failed over to Loki.
- **t004 step 3 over the whole 7 days (point 3): holds.**
  - **Windows.** 2026-12-21T14:19Z to 2026-12-28T14:19Z, and 02:19Z to 14:19Z for 12 hours. The marker covers every whole bucket.
  - **Method.** As in the record above: the recorded value (`recordedReader.readSeries`, Prometheus) against Loki's own `count_over_time` and `quantile_over_time` on the same lines (the whole-bucket query, `lokiQueryRange`), read cold. A p90 is within the bound when |recorded − Loki| ≤ (2^(1/4) − 1) × Loki + 61 µs (t001).
  - **Result.** Every count equals Loki's, and every p90 is within the bound. No p90 fell past the last bucket.

| Service, window, step | Whole buckets, recorded | Lines | Counts ≠ Loki | p90 error: worst, mean | Past the bound |
| --- | --- | --- | --- | --- | --- |
| Busiest, 7 days, 5,040 s | 119, 119 | 2,264,839 | 0 | 1.35%, 0.49% | 0 |
| Busiest, 7 days, 86,400 s | 6, 6 | 1,952,477 | 0 | 0.68%, 0.44% | 0 |
| Busiest, 12 h, 240 s | 179, 179 | 142,687 | 0 | 6.02%, 1.12% | 0 |
| Busiest, 12 h, 300 s | 143, 143 | 142,529 | 0 | 4.89%, 1.01% | 0 |
| Second busiest, 7 days, 5,040 s | 119, 119 | 977,581 | 0 | 3.27%, 0.78% | 0 |
| Second busiest, 7 days, 86,400 s | 6, 6 | 901,070 | 0 | 1.04%, 0.33% | 0 |
| Second busiest, 12 h, 240 s | 179, 179 | 37,399 | 0 | 10.41%, 2.37% | 0 |
| Second busiest, 12 h, 300 s | 143, 143 | 37,367 | 0 | 8.16%, 2.36% | 0 |

- **The definition of done.**
  1. **Holds.** t003's and t007's tests pin the mechanism and each fails with its break (t007). On 2026-12-28 the unit tests passed here, and the pinned-store test passed in the integration jobs of backend-test run 52293831431 on `bd25ab8c0c`.
  2. **Holds**, above.
  3. **Holds**, above.
  4. **Holds:** [t005](done/t005.md).
- **For w22/m1176's point 2 (quotable).** w22/m1206/t004, 2026-12-28 from 14:30Z to 14:39Z, on pin `b7bae1633e48`, with this record's method: bex-api's recorded read path, from a workstation through port-forwards, round trip included, Loki's results cache cold. The busiest request-log service's 12-hour requests and p90 pair answered within 0.58 s together cold, at 240 s and at 300 s. Its 7-day pair answered within 5.73 s at 86,400 s (7.03 s in the day's worst minute) and within 0.83 s at 5,040 s. No read failed or timed out.
- **Cleanup.** Both port-forwards were stopped and the kubeconfig copy deleted after the reading.
- **Next:** t008 closes the milestone.

## Source + Goal linkage

- **Source:** promoted from inbox note [w22/102](../../done/102.md), found by [w22/m1176](../../blocked/m1176/README.md) t004 on 2026-12-16. m1176's unblock record holds the table. Timed with bex-api's own `NewLokiRequestMetricsSource` through a port-forward, 2026-12-16T05:50Z to 06:03Z:
  - **Busiest request-log service** (bex's own, about 450,000 request lines a day, 5.59 million in 7 days), 7 days at a 5,040 s step:
    - alone, the count took 14.0 and 14.5 s and p90 latency 17.0 and 17.1 s;
    - read together cold, they took 24.2 and 31.1 s;
    - GraphQL gives a document 25 s (`gqlExecTimeout`, `lego/backend/internal/api/graphql_cost.go:52`), and bex-api's Loki client gives up at 30 s (`core.UpstreamTimeout`, `lego/backend/internal/core/http.go:686`).
  - **The same service at 12 hours:** 1.04 to 1.56 s alone, 1.9 to 3.1 s together cold. Polls hit Loki's results cache at every range (0.3 to 0.8 s).
  - **Why.** The scan is CPU-bound. Loki used 2.5 to 2.65 of its 3 cores and was CFS-throttled in 34% to 48% of periods. It read about 400,000 lines a second for a count and 330,000 with the latency field parsed.
- **Goal linkage:** pillar 1, [ADR008](../../../../docs/ADR008-vision.md), and [ADR010](../../../../docs/ADR010-observability.md). A service's Metrics page is how a customer sees their traffic. At 7 days, the latency chart fails for the busiest service, and every first cold open of a busy service waits on a scan.
- **Expected outcome:** the Network card's first read answers in about a second at 12 hours and within 10 s at 7 days for the busiest service, whatever was read before it. Loki's CPU goes to log reads, not to rescanning request lines.
- **Why now:** m1176 shipped what Loki's own configuration could give (14 to 17 s, from over 60 s) and leaves point 2's 7-day half to this item. A 7-day latency read on the busiest service fails today, and the scan grows with traffic.
- **Render parity included:** the request and latency reads may change source and percentile method. Their values and shapes must stay the same on REST, GraphQL, MCP and the dashboard.
- **Restarts:**
  - Argo's sync of `deploy/gitops/base/loki.yaml` restarts Loki's single pod. Log reads and the request charts fail while it restarts, and the log shipper holds lines in its WAL until Loki is back.
  - A Prometheus flag change restarts Prometheus. Every Prometheus-backed chart and alert pauses meanwhile.
  - Ship both changes in one window and say so in the commit.
