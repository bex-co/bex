# w5 · m520 — A text search over a day of a busy service answers in a few seconds: Loki drops the lines that cannot match before bex-api reads them

**Worker:** worker5 **Goal:** a `text` search over a day of the busiest service answers in a few seconds with its whole answer, instead of reading every raw line of the window into bex-api and stopping at the 18 s scan budget with a partial page. **Status:** done (t001 to t007 shipped in `c3d4c075e`; t008's full-day reading on production, 2026-11-20T04:26:49Z to 2026-11-21T04:27Z, met the bar)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Time candidate prefilters against production Loki and record where the busiest service's lines are — **DONE** | 1h | — |
| [t002](done/t002.md) | A proven-superset Loki prefilter for lines whose message is the stored line or its prefix (app, build, Postgres, Key Value) — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Request lines: a prefilter that is a superset of `requestLine`'s rendered message, or the request streams read raw with the cost recorded — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | Re-time the shapes against production Loki and record before → after — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 45m | t005, t006 |
| [t008](done/t008.md) | Closeout (24 h production reading) — **DONE** | 15m | t007 |

Total: **8 tasks, about 6h**.

## Definition of done

1. A no-match `text` search over a day of the busiest service answers under 5 s against production Loki (t004's timing), and over 24 hours of production traffic after bex-api rolls onto the pin carrying the fix, `bex_api_logs_page_duration_seconds{filter="text"}` p95 is under 5 s (panel 41/42 on `bex-api-gateways`).
2. The prefiltered read returns exactly the matches the Go matcher finds today: tests cover Unicode case folding (U+0130 and U+212A lowercase to ASCII `i` and `k` in Go), invalid UTF-8, escapes, a line over the 64 KiB cap whose message ends in ` …[truncated]`, `textMode=display` over ANSI text, wildcards and `/…/` regexes, and a rendered request line (`responseTimeMS=12` from a stored `Duration` in nanoseconds), on the fake frontend and the pinned Loki (`BEX_TEST_LOKI_URL`).
3. REST `GET /v1/logs`, GraphQL and MCP `list_logs` still answer the same bytes for the same query (w4/m378), and `hasMore`, `nextStartTime` and `nextEndTime` keep their meaning.
4. `BexApiLogsReadSlow` stays quiet over the same day of production traffic.
5. The Findings below record each timed shape before and after, and which term shapes still read raw lines and why.

## Source + Goal linkage

- **Source:** inbox note [w5/198](../../done/198.md), promoted 2026-11-19 by `/loopx w5`. It came from w5/m503 t002's Findings ([m503](../../done/m503/README.md), cause 3): after m503 a `text` search reads every raw line once, about 0.4 to 0.5 s of Loki time and 12 to 14 MB to decode per hour of the busiest service (about 20,000 request lines an hour), so a day's or a week's search covers about four hours before the budget and answers a partial page with `hasMore`.
- **Code:** `lego/backend/internal/logs/loki.go` (`NewLokiSource`, `lokiPipelineFor`, `scanLokiWindow`, `textScanPage`, `parseLokiStreams`, `requestLine`), `service.go` (`localTextSearch`, `matchesText`, `normalizeLogText`, `capLogMessage`), `filterpattern.go` (`textMatcher`), `display.go` (`displayText`); timing harness `loki_timing_test.go` (build tag `lokitiming`, targets from the environment, never committed).
- **Goal linkage:** hosting observability on Render's API ([ADR018](../../../../docs/ADR018-render-parity.md) Logs rows, [ADR010](../../../../docs/ADR010-observability.md)): Render's `text` filter answers a search over the window the caller names.
- **Expected outcome:** a search for a term over a day of a busy service comes back whole in a few seconds on REST, GraphQL, MCP, the CLI and the dashboard, instead of an 18 s partial page the caller has to page through.
- **Why now:** it is the shape m503 left above 5 s, and m503's 24 h reading (t007) names it. Since w5/197 (`e0dc599d3`) a search with no `startTime` covers one hour (about 1 s), so the slow reads are the ones that name a day or more.
- **Why the match stays in Go:** Loki's case-insensitive regexp simplifier is not a safe Unicode superset of the API's literal match (w4/m189, w8-routine/m58), a request line's message is rendered from its stored JSON, and display mode matches text with ANSI escapes removed. A prefilter only drops lines that provably cannot match; Go's matcher still decides every line Loki returns.
- **Render parity:** included (t005). `text` is a Render filter on REST, GraphQL and MCP, and the CLI and dashboard search through them.

## Findings

### 2026-11-19 — t001: where the lines are, and what a filter costs (loopx w5, read-only)

Timed against production Loki (3.6.7, the same build as the pinned test image) through `kubectl port-forward`, with `TestLokiTimingPrefilter` in `lego/backend/internal/logs/loki_timing_test.go` (build tag `lokitiming`; targets from the environment, never committed). Compare requests, Loki's own `execTime` and MB: the port-forward carries 3–5 MB/s, so its wall time overstates the cluster's.

**The busiest service's day is request lines.** `count_over_time` and `bytes_over_time` over 24 hours: 387,535 request lines and 306.5 MB (about 790 bytes each, Traefik's JSON record with 17 fields), against 657 app lines and 1.2 MB. Its selector holds no build, Postgres or Key Value streams. Reading every line of the day in Loki alone is about 2 s of Loki time (a `count_over_time` over the day took 2.07 s).

**One `query_range` of a day, limit 1000, backward, by candidate filter** (Loki s; a no-match term and the common `mozilla`):

| Candidate | request, no match | all types, no match | request, common |
| --- | --- | --- | --- |
| `\|= "term"` (case-sensitive, not a superset) | 1.42 | 1.35 | 2.77 (no line: the case differs) |
| `\|~ "(?i)term"`, which Loki answers with its own lowercase compare | 2.11 | 2.29 | 0.70 (1000 lines) |
| `\|~` with `i` and `k` as classes (`[iI\x{0130}]`), which keeps Loki on Go's regexp | 13.24 | 13.74 | 1.21 (1000 lines) |
| `\| json \| line_format` rendering the request line, then `(?i)` | 5.91 | 6.11 | 5.95 (1000 lines) |

Over one hour every candidate but the classes (0.46 s) and the render (0.25 s) is under 0.05 s. Unfiltered, the day is about 290 MB of answers to decode (m503: 12 MB and 0.4 s of Loki time an hour).

**Chosen: `|~ "(?i)<needle>"`.** Loki turns a regex that parses to a literal into its own substring compare (`containsLower` in `pkg/logql/log/filter.go`), six times cheaper than Go's regexp on this volume. That compare lowercases U+0130 and U+212A except as the needle's first character (the pinned Loki misses `\u212aill` for `(?i)kill`), and Go's `(?i)i` never matches U+0130, which `strings.ToLower` turns into `i`. So a needle holds no `i` and does not start with `k`: then it keeps every line Go's matcher can accept under either engine. The LogQL render was dropped: three times the cost and no proof that it equals `requestLine`.

### 2026-11-19 — t002 to t007 (loopx w5)

- **t002 and t003, the prefilter (`lego/backend/internal/logs/textprefilter.go`).** Each term gives one needle, the longest run of it that every line it can match must hold, and the read sends `|~ "(?i)<needle>" or …` ahead of the path and host stages; Go's matcher still decides every line Loki returns, and the raw page, its saturation and edge rules, are unchanged. A run is printable ASCII with no `i`, and loses a leading `k`. A run inside the cap marker (` …[truncated]`) gives no needle, and a trailing space is dropped (it may span the cut). When the read can return request lines, a run also holds no space, `=`, `"`, `\`, `<`, `>` or `&`, is not inside a rendered key name (`clientIP`, `requestID`, `responseTimeMS`, `responseBytes`, `userAgent`) and is not a number, and loses any leading text that can be the tail of an escape `strconv.Quote` writes (`\x07`, `\u00a0`): what is left lies inside one quoted value, which Traefik's Go encoding/json stores as written. `textMode=display` is prefiltered too, keeping every line with an ESC or a CR: `displayText` returns any other message unchanged.
- **What still reads raw lines:** a `/…/` regex term, and a term with no needle (one made of `i`, `k` and characters outside the runs, one inside the cap marker, and, with request lines, a key name, a number, or a run of up to eight hex digits). With several terms, one such term reads the whole window raw.
- **t005, Render parity.** REST, GraphQL and MCP share `queryLogPage` and `NewLokiSource`: one prefiltered search answers REST's bytes on MCP and the same lines, `hasMore` and cursors on GraphQL (`TestAPrefilteredSearchIsOneAnswerOnRESTGraphQLAndMCP`), and a cursor walk pages exactly as an unfiltered one. A search the budget still cuts (a week of the busiest service, below) pages on with `hasMore` and the cursor at the scan edge, as before. No drift found.
- **t006, `/simplify`:** `quoteEscapeTail` branches on the first character instead of taking maxima, and a test holds `requestLineKeys` to the keys `requestLine` writes. Nothing else.
- **t007, tests (`textprefilter_test.go`).** Two fuzz targets (stored lines on app, build, Postgres and Key Value streams; access records and request lines that are not records) check that every line Go's matcher accepts passes the filter under Loki's compare (a port of `containsLower`) and under Go's regexp, with seeds for U+0130 and U+212A, invalid UTF-8, a cut at the cap and the marker, ANSI and CR in display mode, wildcards, regexes, `responseTimeMS=12` from 12,345,678 ns, a response under 1 ms, a user agent with `"`, `\`, NBSP and `&`, a record with no fields and a line that is not one; fuzzed for 3.5 minutes without a failure. On the fake frontend, now able to apply the filter, a cursor walk across split cuts with saturated raw pages gives the same pages, `hasMore` and cursors filtered as unfiltered. On the pinned Loki, 126 searches over that corpus return exactly what Go finds in the unfiltered read. Each rule's removal fails them: a leading `k`, an `i`, a key name, escape tails, request rules off, the marker, a trailing space, display without ESC and CR, and JSON-escaped characters (the number rule is also covered by the escape-tail rule, so no test can tell it is gone).

### 2026-11-19 — t004: before → after on production Loki

`TestLokiTiming`'s text shapes with a term neither service logs, before (this tree with the prefilter switched off) and after, as requests / Loki s / MB / wall s through the port-forward (lines); `partial` is a page the 18 s budget cut, with how far it reached:

| Service | Shape | Before | After |
| --- | --- | --- | --- |
| busy | 1 h, all types, backward | 22 / 0.56 / 17.3 / 8.5 (0) | 2 / 0.09 / 0.0 / 0.8 (0) |
| busy | 1 h, request, forward | 19 / 0.49 / 15.6 / 4.6 (0) | 2 / 0.05 / 0.0 / 0.4 (0) |
| busy | 24 h, all types, backward | 68 / 3.16 / 53.4 / 18 (partial, 3 h 28 m) | 5 / 2.27 / 0.0 / 3.3 (0) |
| busy | 24 h, request, backward | 24 / 0.68 / 18.9 / 18 (partial, 1 h 4 m) | 5 / 2.03 / 0.0 / 3.1 (0) |
| busy | 24 h, all types, forward | 72 / 1.85 / 58.9 / 18 (partial, 20 h 22 m) | 5 / 2.39 / 0.0 / 3.3 (0) |
| busy | 7 days, all types, backward | 68 / 1.86 / 53.6 / 18 (partial, 3 h 30 m) | 8 / 11.67 / 0.0 / 18 (partial, 127 h) |
| idle | 24 h, all types, backward | 77 / 0.77 / 4.8 / 18 (partial, 17 h 55 m) | 5 / 0.33 / 0.0 / 1.3 (0) |
| idle | 24 h, all types, forward | 91 / 0.90 / 6.0 / 18 (partial, 2 h 28 m) | 5 / 0.61 / 0.0 / 1.7 (0) |

A day's no-match search on the busiest service is now 5 requests and 2.0–2.4 s of Loki time with its whole answer, the floor being Loki reading the day's lines at all. A common term (`mozilla`, needle `moz`) still fills the busiest service's page in 2 requests and 1.8 MB, as before (its first raw page already held the page), at 0.1–1.3 s of Loki time; a day of it on the idle service went from 46 requests, 2.8 MB and 9 s through the port-forward to 4 requests, 0.2 MB and 1 s. Left above 5 s: a no-match search over a week of the busiest service, about 2.3 s of Loki time a day, which covers 5 of its 7 days before the budget (it covered 3.5 hours).

### 2026-11-21 — unblock: the pin gate holds, the day after the roll does not yet (loopx w5)

- **Affected:** w5/m520 t008. **Source:** verified evidence; no user decision was needed.
- **Finding:** production's newest pin `820edf28d22d` (`7474e1c6a`) carries `c3d4c075e` (`git merge-base --is-ancestor`), and the date gate 2026-11-21T02:00Z has passed. The first pin carrying it was `3e53abbe3bc3` (`a47204c7e`, committed 04:24Z on 2026-11-20). bex-api's first pods on that pin's image were ready at 04:25:23Z and 04:26:06Z. kube-state-metrics last listed a bex-api pod on the older image (`98e053468f52`) at 04:25:49Z and none at 04:26:49Z, and that pod's last scrape was 04:26:24Z (`kube_pod_container_info`, `kube_pod_status_ready_time`). Every bex-api pod since has run a pin that carries the fix (`3e53abbe3bc3`, `12716d1d7097`, `11b1e8f85f06`, `820edf28d22d`), and no container restarted. So the day after the roll runs from 2026-11-20T04:26:49Z to 2026-11-21T04:27Z. That ends 2 h 27 m after the gate the park assumed, so only 21.6 h existed at dispatch.
- **Remaining gate:** the date 2026-11-21T04:27Z, which clears by itself; the item stays parked until then.
- **Next:** t008 reads the whole day from 2026-11-20T04:26:49Z to 2026-11-21T04:27Z with the queries below and closes the milestone if the definition of done holds. The 21.6 h read below already meets DoD 1's production half and DoD 4. The last 2.4 h can only change that if a burst of slow reads arrives in them.

### 2026-11-21 — t008: the first 21.6 h of production after the fix (loopx w5, read-only)

**How it was read.** The window ran from 2026-11-20T04:26:49Z to 2026-11-21T02:03:46Z (21.6 h). Each series' counter was taken at its highest over the window and the pods summed, as `sum by (…) (max_over_time(<series>[<window>s]))` at the window's end. The older image's pods have no sample after 04:26:24Z, so a range that starts at 04:26:49Z reads only pods that carry the fix. Buckets were matched as `le=~"5|5\\.0"`, since Prometheus 3 stores `le="5.0"` (w5/m503). The edge's access log in Loki (`{namespace="bex-system",service="bex-api",type="request"}`, `RequestMethod="GET"`, path `/v1/logs`) holds 833 lines against 832 counted. The extra line is a 401 that the auth layer answered before the route, as in m503.

| REST `GET /v1/logs`, 21.6 h | value |
| --- | --- |
| reads | 832: 829 × 200, two 400, one 404, no 5xx |
| over 5 s | 0 (0%) |
| over 1 s | 1, the slowest read, 2.32 s at the edge |
| p50 / p95 / p99 | 0.05 s / 0.19 s / 0.32 s, interpolated from the buckets |

**`bex_api_logs_page_duration_seconds{filter="text"}` by shape.** This histogram times every logs page on REST, GraphQL, MCP and project views. It counted 114 text pages of 1,278 logs pages. Every text page answered `ok`, and none took over 0.5 s, so the 2.32 s read above was another shape. The p95 over all text pages is 0.14 s: 1 h windows had 75 pages at p95 0.17 s, and 1 d windows 39 pages at p95 0.10 s. Each p95 is interpolated from the buckets, so a shape with a few pages shows its bucket, not a measured value.

| window, type, direction | pages | p95 |
| --- | --- | --- |
| 1h, default, backward | 49 | 0.18 s |
| 1d, build, backward | 24 | 0.09 s |
| 1h, app, backward | 8 | 0.22 s |
| 1d, default, backward | 8 | 0.19 s |
| 1h, app, forward | 8 | 0.08 s |
| 1h, build, forward | 6 | 0.09 s |
| 1d, app, forward | 4 | 0.05 s |
| 1h, request, backward | 3 | 0.02 s |
| 1d, build, forward | 2 | 0.10 s |
| 1h, build, backward | 1 | 0.05 s |
| 1d, app, backward | 1 | 0.10 s |

No page of any shape took over 5 s. The slowest shapes were `1h, app, label, backward` (17 pages, p95 0.45 s) and `1d, default, none, backward` (5 pages, p95 0.44 s). No text search over 7 days came in, so production did not exercise the shape t004 left above 5 s: a no-match search over a week of the busiest service.

**`BexApiLogsReadSlow` stayed quiet.** The rule is loaded (`/etc/rules/alerting_rules.yml`, health `ok`, state inactive). The window holds no `ALERTS` or `ALERTS_FOR_STATE` series for it, and Alertmanager holds none. Prometheus reloaded its rules at 18:20:26Z on 2026-11-20, after `ba85c6972`, so the rule has matched `le="5.0"` and could fire since then. Before that it read nothing. The corrected expression, evaluated over the whole window at 1-minute steps, never rose above 0, because no read took over 5 s. Its floor of 20 reads in 30 minutes was met (up to 348), so the rule was in a position to fire.

**Who read.** 796 of the 833 edge reads came from the Render CLI (2.36.0 and 2.35.0). curl sent 30, browsers 3 and a QA client 3. Only 46 reads came after 18:10Z on 2026-11-20, so the reading rests on 832 reads, most of them in the morning CLI bursts m503 recorded.

### 2026-11-21 — unblock: the date gate holds (loopx w5)

- **Affected:** w5/m520 t008. **Source:** verified evidence; no user decision was needed.
- **Finding:** the date gate 2026-11-21T04:27Z had passed when checked at 04:27:35Z. Production's newest pin `f797f525f5df` (`4c41a69d7`, 02:20Z on 2026-11-21) also carries `c3d4c075e`. Every bex-api pod kube-state-metrics listed during the day ran one of the five pins that carry it (`3e53abbe3bc3`, `12716d1d7097`, `11b1e8f85f06`, `820edf28d22d`, `f797f525f5df`, matched by image digest against each pin commit), and no `api` container restarted. So summing each pod's counter at its highest counts the day once.
- **Next:** read the whole day and close the milestone (below).

### 2026-11-21 — t008: the full day after the fix (loopx w5, read-only)

**How it was read.** The same method as the 21.6 h reading below, over the whole day: `sum by (…) (max_over_time(<series>[86411s]))` at `time=2026-11-21T04:27:00Z`, which spans 2026-11-20T04:26:49Z to 2026-11-21T04:27Z, with buckets matched as `le=~"5|5\\.0"`.

| REST `GET /v1/logs`, 24 h | value |
| --- | --- |
| reads | 836: 833 × 200, two 400, one 404, no 5xx |
| over 5 s | 0 (0%) |
| over 1 s | 1, the same 2.32 s read the 21.6 h reading found, still the slowest |
| p50 / p95 / p99 | 0.05 s / 0.19 s / 0.32 s, interpolated from the buckets |

The edge's access log holds 837 lines for the day, with none over 5 s. The extra line is the same 401 the auth layer answered. The last 2.4 h added 4 reads, all 200.

**`bex_api_logs_page_duration_seconds{filter="text"}` by shape.** 128 text pages of 1,471 logs pages, all `ok`, none over 0.25 s. The p95 over all text pages is 0.14 s: 1 h windows had 86 pages at p95 0.16 s, and 1 d windows 42 pages at p95 0.10 s.

| window, type, direction | pages | p95 |
| --- | --- | --- |
| 1h, default, backward | 54 | 0.17 s |
| 1d, build, backward | 24 | 0.09 s |
| 1h, app, backward | 14 | 0.20 s |
| 1d, default, backward | 11 | 0.21 s |
| 1h, app, forward | 8 | 0.08 s |
| 1h, build, forward | 6 | 0.09 s |
| 1d, app, forward | 4 | 0.05 s |
| 1h, request, backward | 3 | 0.02 s |
| 1d, build, forward | 2 | 0.10 s |
| 1h, build, backward | 1 | 0.05 s |
| 1d, app, backward | 1 | 0.10 s |

No logs page of any filter took over 5 s. Production still sent no text search over 7 days (its only 7 d pages were 2 unfiltered ones at p95 0.10 s), so the shape t004 left above 5 s, a no-match search over a week of the busiest service, went unexercised. It still answers a partial page with `hasMore` and the cursor at the scan edge.

**`BexApiLogsReadSlow` stayed quiet.** The rule is loaded (health `ok`, state inactive) with the corrected `le=~"5|5\\.0"` expression since Prometheus reloaded it at 18:20:26Z on 2026-11-20. The day holds no `ALERTS` or `ALERTS_FOR_STATE` series for it, and Alertmanager holds none. The corrected expression, evaluated over the whole day at 1-minute steps, never rose above 0. Its floor of 20 reads in 30 minutes was met (up to 346), so the rule was in a position to fire.

**Who read.** 796 of the 837 edge reads came from the Render CLI (792 on 2.36.0, 4 on 2.35.0). curl sent 30, browsers 7, a QA client 3, and one read had no user agent.

**Verdict.** Over the full day, DoD 1's production half holds (text p95 0.14 s, every shape under 0.25 s), and so does DoD 4 (the alert stayed quiet with no read over 5 s). DoD 1's timing half and DoD 2, 3 and 5 held at t004 to t007. The milestone is closed.
