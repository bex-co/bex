# w22 · m1176 — The Metrics page's request and latency charts answer from Loki in under 1.5 s, and a 7-day range never times out

**Worker:** worker22 **Goal:** the service Metrics page's charts no longer wait on Loki's slowest reads, and its request and latency charts answer quickly at every range, 7 days included, for the busiest services. **Status:** blocked (t001, t002, t003, t006, t007 done in `e65ee82b85`; t004 waits for production's pin to carry it, then times the busiest services' reads and, 7 days on, the `metrics` p95)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The Metrics page's Loki-backed chart reads go unbatched, so the CPU and memory charts never wait on them — **DONE** | 30m | — |
| [t002](done/t002.md) | Without a host or path filter, request and latency reads skip JSON extraction, and the percentile reads run concurrently — **DONE** | 1h30 | — |
| [t003](done/t003.md) | Windows align to the step, the per-line time filter goes, Loki's results cache is on and its CPU limit raised — **DONE** | 1h30 | t002 |
| [t004](t004.md) | Production: 12-hour and 7-day reads on the busiest services, and the `metrics` p95 over 7 days | 45m | t001, t002, t003 |
| [t005](t005.md) | Render parity | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005 |
| [t008](t008.md) | Closeout | 10m | t007 |

Total: **8 tasks, ~5h50m**.

## Definition of done

1. Tests: the Loki-backed chart reads are never batched with the CPU or memory reads; an unfiltered read has no JSON stage; two polls a few seconds apart send the same query; step-aligned windows give the same values as today for the same buckets.
2. On production, for the busiest request-log service: a 12-hour requests or latency read takes at most 1.5 s (before: 6.8 s), and a 7-day read at most 10 s and never times out (before: over 60 s).
3. Over 7 days after the pin, the `metrics` operation's p95 is at most 1 s (before: 2.88 s), and the CPU and memory charts render within 0.5 s of the page opening.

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
- **Why now:** the 7-day range is broken today for the services that need it most, and Loki is at its CPU limit. Sequence it after [m1131](../m1131/README.md), which changes the same cards.
- **Render parity included:** chart reads change shape, and window alignment could move bucket edges; the values must stay the same on every surface.
