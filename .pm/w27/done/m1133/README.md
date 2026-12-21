# w27 · m1133 — The Response Times and Requests charts read pre-aggregated series, so every plan's metrics window loads

**Worker:** worker27 **Goal:** a web service's Response Times and Requests charts load every preset its plan allows — a Scale workspace's 30 days, a Pro workspace's 14 — within bex-api's 28-second budget, because long windows read 5-minute recorded series instead of 15-second Traefik histograms, and Prometheus gets the CPU a long read needs. **Status:** superseded 2026-12-20 by w22/m1206 (no task run; t001 kept as w27/002)

## Triage verdict (2026-12-20): superseded

Checked on `89635b41e9`, by reading the code. Production was not read: `scripts/ops/fetch-app-kubeconfig.sh` exits 56 until this checkout has the `HCLOUD_TOKEN` issued after the 2026-12-18 rebuild.

- **The premise is wrong.** The charts do not read Traefik's Prometheus histogram. With `BEX_LOKI_URL` set, as `lego/operator/config/api/deployment.yaml` sets it, `requestMetric` (`lego/backend/internal/metrics/service.go`) answers every `http_requests` and `http_latency` read from the request log in Loki: counts since w4/m119, latency since w4/605 (2026-11-13). The Prometheus query runs only when the Loki read fails. The 83 s, 25.3 s and 7.3 s below are real timings of a query the charts do not send.
- **The recorded series would bring back two fixed bugs.** `increase()` over Traefik's counter extrapolates, so counts are inexact (w4/m119), and its histogram misses a Free service's cold-start wake (w4/605).
- **The real problem has an owner.** w22/m1176 put the charts' Loki reads on a cacheable query (`e65ee82b85`, 2026-12-15); `metrics` p95 over the next 20 hours was 0.226 s, against point 6's 2.9 s. [w22/m1206](../../../w22/blocked/m1206/README.md) takes the slow long windows, by per-minute series recorded from the request log or a warmed cache, and rules out Traefik's histogram by name.
- **What survives:** t001, Prometheus's 500m CPU limit, which bandwidth reads do meet. It is now [w27/002](../../blocked/002.md).

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Prometheus gets the CPU a long metrics read needs — **SUPERSEDED** | 30m | — |
| [t002](done/t002.md) | Recording rules for Traefik's per-router request histogram and request counter — **SUPERSEDED** | 45m | — |
| [t003](done/t003.md) | bex-api reads the recorded series for steps of 5 minutes or more — **SUPERSEDED** | 1h15m | t002 |
| [t004](done/t004.md) | Production: the busiest services' long windows before and after, and recorded against raw — **SUPERSEDED** | 1h15m | t001, t003 |
| [t005](done/t005.md) | Simplify — **SUPERSEDED** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **SUPERSEDED** | 40m | t004 |
| [t007](done/t007.md) | Closeout — **SUPERSEDED** | 10m | t005, t006 |

Total: **7 tasks, ~4h50m**.

## Definition of done

1. The production overlay gives Prometheus a CPU limit of at least 2 cores, sized from a recorded measurement (ADR010).
2. Two recording rules (`bex:traefik_router_request_duration_seconds_bucket:increase5m` by `router, code, method, le`; `bex:traefik_router_requests:increase5m` by `router, code, method`) run every 5 minutes, with a promtool test.
3. For a step that is a multiple of 300 s and a window inside the recorded era, `http_latency` and `http_requests` read the recorded series; every other read is unchanged. Unit tests pin both paths with the router matcher, a status-code filter and `code`/`method` grouping.
4. On production, for the `bex` workspace's busiest web service: p95 Response Times answers 30 days in under 2 s of Prometheus time (before: 83 s), 14 days in under 1 s (before: 25.3 s) and 12 hours in under 0.5 s (before: 3.3 s); Requests answers 30 days in under 1 s (before: 7.3 s); "All percentiles" 30 days in under 5 s. The table is in this README.
5. Recorded and raw points agree within 2% on 3 first-party web services over 7 days, or ADR010 records the difference.
6. GraphQL `metrics` p95 over the 48 hours after the pin is under 1 s (before: 2.9 s).

## Source + Goal linkage

- **Source:** `/pm-brainstorm analyze performance optimizations for telemetry`, 2026-12-14, item 1; verified on production the same day (read-only) and filed by `/pm` to w27.
- **Evidence (production, 2026-12-14):**
  - The `bex` workspace (Scale) busiest web service's p95 latency chart, with bex-api's exact PromQL and the dashboard's steps: 12h 3.3 s (1.2 M samples), 7d 18.3 s (41 M), 14d 25.3 s (83 M), 30d 83.2 s (147 M). Requests 30d: 7.3 s.
  - bex-api cancels at `core.RequestBudget` 28 s and its Prometheus client times out at 30 s, so that 30-day chart cannot load, and the 14-day "All percentiles" view (three reads in series, `metrics/service.go:941-990`) cannot either.
  - Six of the `bex` workspace's web services carry 208–544 raw histogram series each; the cost is the raw 15-second samples of every series over the window.
  - Prometheus runs with a 500m CPU limit and was throttled in 5.4% of periods over 7 days.
  - Latent: no latency read took over 5 s in the last 7 days, because nobody opened those windows on a busy service; the 30-day window became fully stored on 2026-12-13 (ADR010 § Retention).
- **Goal linkage:** pillars 1 and 3 ([ADR008](../../../../docs/ADR008-vision.md)): [ADR018 § Metrics](../../../../docs/ADR018/metrics.md)'s "Core metrics … HTTP requests · latency" row is ✅, and w7/m427 gives each plan Render's retention window, which this makes readable for busy services.
- **Expected outcome:** every Metrics preset loads on every plan, and each 25-second chart poll costs Prometheus about 1/20 of the samples.
- **Why now:** the longest windows became readable on 2026-12-13 and fail for the busiest services; the CPU cap also slows every other telemetry read, so t001 should land before w27/m1134 is measured.
- **Render parity omitted:** no REST, GraphQL, MCP or dashboard field, semantics or error shape changes; all surfaces read through one Core path, and any recorded-vs-raw difference is chart-grade and documented in ADR010.
- **Not chosen:** backfilling the recorded series (`promtool tsdb create-blocks-from rules` on the production volume). Windows that start before the rollout keep reading raw series, so the problem fixes itself within 30 days at no operational risk.
