# w22 · m1131 — A web service's Logs tab reads host values only while a host filter is typed, as Render's Common filter values are, so a poll's label batch stops costing 1.3 s

**Worker:** worker22 **Goal:** an open Logs tab stops asking Loki for a seven-day sample of request lines every 25 seconds. The host values are read when someone types a `host:` filter, as the datastore and project log views already do, and the other labels' batch answers in well under a quarter of a second. **Status:** done (2026-12-28: t007 closed it against t003's after row and the user's decision on point 3, see the last section. Was: t001 to t006 done; t003's after row, taken 2026-12-15 on a pin carrying `ae0196dadb`, meets two of point 3's three clauses, and its server-time clause holds against the 150 to 175 s the definition names but not against `hello-go`'s own before row; the user decides which applies)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The service log filter bar reads `host` only while a `host:` chip is being edited — **DONE** | 1h | — |
| [t002](done/t002.md) | The Metrics page's Network card never holds a batch with its `host` read — **DONE** | 30m | — |
| [t003](done/t003.md) | Production: a QA session with a web service's Logs tab open, before and after — **DONE** | 45m | t001, t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

Total: **7 tasks, ~3h50m**.

## Definition of done

1. A dashboard test: with a web service's Logs tab open and no `host:` chip being edited, no `host` label-values query is sent over at least two poll intervals. Editing a `host:` chip sends one and lists its values. `level`, `method`, `statusCode` and `instance` poll as before, so a value first seen after load is still selectable on the next visible poll (w4/178).
2. A dashboard test: the Network card's `host` read is never a member of a batch with other queries.
3. On production, in a QA session with a web service's Logs tab open for at least 20 minutes: server time per open-tab hour falls at least 85% (before: about 150 to 175 s), `logLabelValues` has a p95 of at most 0.25 s (before: 1.56 s), and each poll's label batch answers in under 0.2 s (before: about 1.3 s). The table is in this README.
4. [m1090](../m1090/README.md) t004 step 3 links this milestone instead of filing `logLabelValues` again.

## Production measurement (t003)

One web service's Logs tab open in a QA session, nothing typed, and `bex_api_graphql_operation_duration_seconds{operation="logLabelValues"}` summed over both bex-api pods, read from Prometheus at the window's two ends. The service is `hello-go` in `bex-canary`. No other `logLabelValues` call reached either pod in the window: every call counted was this tab's.

| Window | Pin | Calls | Server time | Per open-tab hour | Mean | p50 | p95 | p99 | Per poll's batch |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Before: 2026-12-15T03:18:20Z to 03:38:20Z | `8332ebf9be91`; bex-api pods rolled to it at 03:17Z | 220 (44 polls of 5) | 32.15 s | 96.5 s | 0.146 s | 0.035 s | 0.84 s | 0.97 s | 0.73 s |
| After: 2026-12-15T21:07:15Z to 21:27:15Z | `6891292baf61`; bex-api pods on it since 16:43Z | 192 (48 polls of 4) | 7.29 s | 21.9 s | 0.038 s | 0.026 s | 0.154 s | 0.231 s | 0.152 s |

- **Before, by bucket:** 162 of 220 calls finished within 0.1 s and 34 took between 0.5 and 1.0 s, about one in each poll of five: the `host` read.
- **Against the definition of done:** `hello-go` costs less than the service the README's 150 to 175 s came from, so the after row is compared with this before row. Point 3 holds when the after window's server time per open-tab hour is at most 14.5 s (85% below 96.5 s), its p95 at most 0.25 s, and its time per poll's batch under 0.2 s.
- **Point 4 already holds:** [m1090](../m1090/README.md) t004 step 3 links this milestone.
- **After, by bucket:** 92 of 192 calls finished within 0.025 s, 177 within 0.1 s and all 192 within 0.25 s. The browser saw 48 label requests, each carrying `level`, `method`, `statusCode` and `instance` and none carrying `host`, and 48 times 4 is the 192 the two pods counted (100 and 92). The tab left the page at 21:27:18Z; its last label read was at 21:27:11Z.
- **Against the definition of done:** the p95 (0.154 s, at most 0.25 s) and the time per poll's batch (0.152 s, under 0.2 s) hold. Server time per open-tab hour is 21.9 s: 77% below this before row's 96.5 s, where the line above asks for at most 14.5 s, and 85% to 87% below the 150 to 175 s point 3 names.
- **Where the 21.9 s goes:** to the four polled labels, about 0.038 s a call. If they cost the same in the before window, its 176 polled-label calls took about 6.7 s and `host` about 25 s of its 32.15 s (79%), less than the 90% it was on the service the 150 to 175 s came from. Of each call, Loki's query frontend took 7.7 to 9.5 ms on average (p50 6.4 to 7.8 ms, by label, from Loki's own query log). bex-api spent about 30 ms on average of its own (p50 about 14 ms between one label's Loki answer and the next label's Loki request, max 189 ms). That is where each member of the batch resolves and authorizes the service again and reads its workspace plan (`labelValues` in `lego/backend/internal/logs/service.go`); it was not profiled further. The milestone left that cost out (**Considered and left out** below took the four labels at Loki's 5 ms).
- **Loki's label results cache ([m1176](../../blocked/m1176/README.md)) is on for this row:** 282 of the 288 day-long sub-reads each label made in the window came from it. Loki's share was about 5 ms a label without it, so it does not move these figures by more than a few milliseconds a call.
- **A `host:` chip still lists its values:** at 21:31:56Z, with Request logs chosen, typing `host:` in the search box sent one request holding only the `host` read, which took between 0.25 and 0.5 s on the server, and Common filter values listed `hello-go.onbex.co`. With Application logs chosen (the tab's default), the search box offers no `host:` field and reads nothing.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnoze where we need performance optimization`, 2026-12-14 (second run), item 3. Reshaped by an independent read-only verification on production the same day, and filed by `/pm`.
- **Evidence (production, 2026-12-14T00:36Z to 23:38Z, after m1090 gave each batch member its own timing):**
  - `logLabelValues` is first by total GraphQL server time: 391 calls, 103.0 s, 36% of all 289 s. Mean 0.264 s, p50 0.023 s, p95 1.56 s, p99 2.40 s.
  - All but one of those calls came from one open Logs tab between about 05:20Z and 06:00Z: about 11 calls a minute, five labels every 25 seconds. So this is the cost of one open tab, not of general traffic.
  - The calls split in two: 302 under 0.1 s and about 79 between 0.5 and 2.5 s. About one in five is slow, and that one is `host`.
  - In Loki's own query logs, `level`, `method`, `status` and pod label-value reads take about 5 ms. The `host` read samples 1,000 request lines over seven days, split into 15-minute sub-queries: p50 1.15 s, max 2.2 s. Thirteen such reads fanned out into 2,803 sub-queries. `host` is about 90% of `logLabelValues`' time.
  - The five discovery queries carry no `unbatched` flag, so they go in one batch, and bex-api runs a batch's members one after another (`lego/backend/internal/api/server.go`). One poll's batch takes about 1.3 s, almost all of it `host`.
  - The `host` read ignores the search filters, so it keeps polling while a search narrows the other labels.
  - The Metrics page's Network card adds one more `host` poll for Pro web services (`dashboard/src/features/metrics/components/network-metrics-card.tsx`).
- **How Render reads these values:** the datastore and project log views already read a chip's values only while it is being typed, which the code records as Render's "Common filter values" (`dashboard/src/features/logs/components/datastore-log-viewer.tsx`, `project-log-viewer.tsx`). The service view is the one that preloads them.
- **Goal linkage:** pillar 1 ([ADR008](../../../../docs/ADR008-vision.md)). The Logs tab is one of the most used dashboard pages, and every open tab costs Loki and bex-api for as long as it is visible.
- **Expected outcome:** an open service Logs tab stops costing seconds of server time and thousands of Loki sub-queries an hour, and its filter bar's batch answers in tens of milliseconds.
- **Why now:** it is the top GraphQL operation by server time since per-member timing went live, and [m1090](../m1090/README.md) t004 step 3 (date gate 2026-12-16T00:40Z) would file it from the same table without this diagnosis.
- **Render parity included:** the service log filter bar changes when it lists `host` values. REST `/v1/logs/values` and MCP `list_log_label_values` do not change.
- **Considered and left out (2026-12-14):**
  - **A server-side cache of label values:** the four cheap labels cost about 5 ms in Loki, so caching saves nothing there. A 60-second cache would also need w4/178 amended, and with two bex-api pods a tab would hit it about half the time.
  - **Running a batch's members concurrently:** saves about 0.1 s once `host` is out, and [m1090](../m1090/README.md) already rejected it for the CPU it adds.

## Gate cleared, t003's after row, parked again (2026-12-15)

- **Gate (verified evidence):** production pin `6891292baf61` (`196bbabe0e`, 2026-12-15T16:38Z) carries `ae0196dadb` (`git merge-base --is-ancestor ae0196dadb 6891292baf61`), and so does the pin before it, `e65ee82b85b8`. At 21:05Z both `bex-system/bex-api` pods (ReplicaSet `659676b6b8`, started 16:42:56Z and 16:43:09Z) ran that pin's `bex-operator` digest (`sha256:3cd3a891…`) and the dashboard pod (`dashboard-779b489c9d`, started 16:42:21Z) its `bex-dashboard` digest (`sha256:a79a8c6e…`). Neither bex-api pod had served a `logLabelValues` call before the window opened.
- **t003 done:** the after row and the findings under it are in [Production measurement (t003)](#production-measurement-t003), and the QA session was logged out at 21:32Z. Points 1, 2 and 4 hold, and so do point 3's p95 and time per poll's batch.
- **What is left (user decision):** point 3's server-time clause. Production makes no `host` read until a `host:` chip is typed, and an open tab costs 21.9 s of server time an hour. That is 85% to 87% below the 150 to 175 s point 3 names as its before, and 77% below `hello-go`'s own 96.5 s, against which t003 set at most 14.5 s. The rest is the four polled labels at bex-api's own cost of about 30 ms a read, which this milestone does not touch. Either:
  1. **Judge it against the 150 to 175 s point 3 names.** Then point 3 holds and t007 closes the milestone. Cutting the per-read cost becomes its own item if it is wanted; every log and label read bex-api serves pays it, not this tab alone.
  2. **Judge it against `hello-go`'s 96.5 s, as t003 did.** Then a task goes in before t007 to bring each polled label read to about 25 ms or less on average, for example by letting a batch's label reads share one resolution and authorization of the service, and t003's after row is taken again once production runs it.
- **Next (worker):** apply the decision. For 1, record it here and run t007. For 2, `/pm add-task` the task, implement it, and park the milestone with a pin gate on its commit.

## Unblock record (2026-12-28, `/unblock w22`): point 3 is judged against the 150 to 175 s it names

- **IDs:** w22/m1131 (t007).
- **Source:** the user's decision, choice 1 of the section above.
- **Decision:** definition of done point 3's server-time clause is judged against the 150 to 175 s it names. Production's 21.9 s per open-tab hour is 85% to 87% below it, so point 3 holds, together with its p95 (0.154 s) and its time per poll's batch (0.152 s). A customer's Logs tab already behaves as Render's Common filter values do: it reads no `host` values until a `host:` chip is typed.
- **Not taken:** a task that cuts each polled label read to about 25 ms. If it is wanted later, it is its own item, because every log and label read bex-api serves pays that cost, not this tab alone.
- **Next (worker):** run t007 and close the milestone against t003's after row and this record.
