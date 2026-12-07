# w3-routine · m758 — An instance keeps at most 6,000 application log lines in any rolling 60-second window, as Render's Logging page states, and a live tail still shows the lines history keeps

**Worker:** worker3 **Goal:** a flood that follows a quiet spell keeps 6,000 lines in its first minute, where bex's token bucket keeps up to 12,000, on every surface that reads application logs; and the log shipper and bex-api's live tail still keep the same lines as each other, for a tail opened at any point of a flood. **Status:** done (2026-12-04: the production flood of t005 and the four-surface read of t006 on pin `3c628aa47aea`, below; t001–t004, t007 and t008 shipped in `75e369bbd0`, `a433961082` and `b2fce2f96d`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | bex-api: the rolling-window rule in Go, a property test that holds it to the cap and to a late reader, and its shared table — **DONE** | 1h30m | — |
| [t002](done/t002.md) | Alloy patch: `stage.limit` runs the same rule on each entry's own timestamp, tested against the shared table in the image build — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | One commit switches both: the pinned image and `app_logs`, the tail's `lineCap` and its warm-up, the shipper harness and the pins — **DONE** | 1h15m | t001, t002 |
| [t004](done/t004.md) | ADR010, ADR018 § Logs and the docs-pages `logging` row describe the window and the edges that remain — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Live check on production: a flood after a quiet spell, and a tail opened late in it — **DONE** | 45m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, about 6h35m**.

## Definition of done

1. **Render's window.** For any stream of one instance's application lines, history (the shipper's `app_logs` stage) and the live tail (`lineCap`) keep at most 6,000 lines whose own timestamps fall in any 60-second window. A flood of 200 lines a second that follows a quiet spell keeps 6,000 lines in its first minute and in each later one. A property test over random streams in `linecap_test.go`, the shared table, and `scripts/test_log_shipper.py` flooding the pinned image after a quiet spell all check it.
2. **Nothing under the cap is lost.** A stream that never passes 6,000 lines in a rolling 60 seconds is kept whole: for example 6,000 lines at once, then 6,000 more 61 seconds later.
3. **Same lines.** A copy of the rule that starts late (a tail's warm-up, a restarted shipper) keeps exactly the lines the long-running copy keeps, from a point the rule defines and the tail's warm-up reaches, on every shape in [the model](#the-rule-what-a-model-of-the-candidates-shows). On production, a 40-second tail opened at least 400 seconds into a flood of about 190 lines a second shows lines of which at most 2% are missing from history, and history holds at most 2% the tail lacks (w8-routine/m525 measured 0% on the bucket for a tail opened at 100 seconds).
4. **A flood keeps what the cap allows.** A sustained flood keeps 6,000 lines in every minute, within 1%. On each on/off shape in the model the rule keeps at least 90% of the lines a plain sliding window keeps, or t001 records why a lower share was chosen and the result block's `decisions:` names it.
5. **Nothing else moves.** Request, Postgres, Key Value, build and platform lines stay uncapped; `sandbox_logs` keeps upstream's limiter; the drop counters (`loki_process_dropped_lines_total`, `…_by_label_total`) and `AppLogLinesRateLimited` keep their names and meaning.
6. **Documented.** ADR010 § Per-instance line cap, ADR018 § Logs' application-logs row, the `logging` row of `docs/render-artifacts/docs-pages.md`, the comments in `deploy/gitops/base/log-shipper.yaml` and the Grafana panel's description state the rule that ships. None of them says "a minute" where the rule is the rolling window.

## What triage found (2026-12-03, `/loopx w3-routine`, at `c1abc041de`)

- **Render:** "Render processes a maximum of 6,000 application-generated log lines in any rolling 60-second window for each running instance of a service." ([Logging](https://render.com/docs/logging) § Rate limit, read again 2026-12-03; the docs-pages row's hash is `c0e4288b64fb`). The excess is dropped and appears in neither the log explorer nor log streams.
- **bex:** still the token bucket. `appLineRate = 100` and `appLineBurst = 6000` (`lego/backend/internal/logs/linecap.go:30-31`), and `stage.limit { rate = 100, burst = 6000, …, refill_by_entry_timestamp = true }` (`deploy/gitops/base/log-shipper.yaml:388-395`). `TestLineCapKeepsOneBurstThenRendersRateAndNothingOfANeighbor` asserts about 12,000 lines in a flood's first minute. The last commits on `linecap.go` and the carried patch are w8-routine/m525's (`6ad7ebee0b`, `1c3ee254f3`); nothing shipped since the note was filed touches them (`w3-routine/m747`, `w3-routine/m748`, `w3-routine/m749`, `w3-routine/177`, `w3-routine/178`).
- **Not the sign-off route.** The note's second option keeps the bucket and asks the user to sign the difference off in ADR018. Render's behavior is reachable without that decision, so the window is the work ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)). The user can still choose the bucket by signing the difference off in ADR018; nothing here waits for it.
- **Why a milestone.** The change lands in the same two places w8-routine/m525 changed: the carried Alloy patch and `lineCap`, with an image build, a digest pin, the shipper harness and a production check behind a pin gate. That milestone took 9 tasks and two ships. This one also has a design question the note did not see, below.

## The rule: what a model of the candidates shows

A plain sliding window ("keep a line while fewer than 6,000 were kept in the 60 seconds before it") meets Render's sentence and breaks w8-routine/m525. Its state is the lines it kept in the last minute, and during a flood that depends on when the flood began. Two copies started at different moments keep different lines for as long as the flood lasts. Today's bucket does not have this problem: a flood drains every copy to the same empty bucket on the same 10 ms grid.

The triage modelled six rules on one instance's stamped lines (integer milliseconds; a small Python model, not committed, which t001 rebuilds as the property test). Each stream runs 30 minutes after a quiet spell. Twelve 40-second tails open 20, 45, 70, 100, 130, 250, 400, 777, 1,000, 1,250, 1,601 and 1,700 seconds into it. A tail runs its own copy of the rule from its warm-up point with an empty state: 120 seconds before the tail, or the start of the minute before the latest re-seed boundary when that is earlier. "Differ" counts the lines only one of the two views holds, over the lines the tails showed.

- **S1:** 200 lines a second, sustained (20 lines every 100 ms).
- **S2:** 190 lines a second in 20-line bursts every 105.3 ms, the w8-routine/341 replay's shape.
- **S3:** 6,000 lines at once every 31 seconds.
- **S4:** 1,000 lines a second for 20 seconds, then 25 seconds quiet.
- **S5:** 9,000 lines at once every 50 seconds.

Lines kept, as a share of the plain window's (180,000, 180,000, 174,000, 162,000 and 108,000 lines):

| rule | S1 | S2 | S3 | S4 | S5 |
| --- | --- | --- | --- | --- | --- |
| window, re-seeded every epoch minute | 100% | 99.9% | 96.6% | 40.7% | 38.9% |
| window, re-seeded every 5 epoch minutes | 100% | 99.9% | 96.6% | 90.7% | 100% |
| today's bucket, then the window over what it passes | 100% | 100% | 100% | 80.2% | 100% |
| bucket, then the window re-seeded every minute | 98.8% | 98.7% | 99.9% | 66.2% | 59.3% |
| bucket, then the window re-seeded every 5 minutes | 100% | 100% | 99.9% | 78.3% | 100% |

Tail lines that differ from history, over the lines the twelve tails showed:

| rule | S1 | S2 | S3 | S4 | S5 |
| --- | --- | --- | --- | --- | --- |
| plain window, 120 s warm-up | 31,000 / 63,000 | 28,340 / 62,860 | 36,000 / 60,000 | 33,000 / 53,000 | 18,000 / 54,000 |
| window, re-seeded every epoch minute | 0 | 0 | 0 | 0 | 0 |
| window, re-seeded every 5 epoch minutes | 0 | 0 | 0 | 0 | 0 |
| bucket, then the window, 120 s warm-up | 0 | 56 / 44,676 | 1,200 / 39,700 | 12,000 / 24,300 | 12,000 / 45,000 |
| bucket, then the window re-seeded every minute | 0 | 542 / 41,055 | 0 | 0 | 0 |
| bucket, then the window re-seeded every 5 minutes | 0 | 27 / 44,700 | 0 | 540 / 36,270 | 0 |

What the model shows:

- **Today's bucket breaks the cap on every shape.** The most it keeps in a rolling 60 seconds is 11,990 on S1, 9,100 on S3, 11,992 on S4 and 11,000 on S5.
- **Every other rule holds the cap and loses nothing under it.** None kept more than 6,000 lines in any rolling 60 seconds on these shapes or on 120 random streams, and none dropped a line of those streams once thinned to fit the cap.
- **The plain window passes w8-routine/m525's own replay and fails later tails.** A tail opened 100 seconds into S1 differs in no line, because its 120-second warm-up reaches the quiet spell before the flood. One opened at 250 seconds shows 6,000 lines of which 2,000 are missing from history, and one at 400 seconds 6,000 of which 4,000 are missing. A longer warm-up does not help (300 seconds gives the same 4,000). The production check therefore opens its tail later than the warm-up reaches (DoD 3).
- **Re-seeding makes a window rebuildable.** At each boundary of a grid fixed to the Unix epoch, the window is replaced by the stamps of the last 6,000 lines the instance wrote, kept or not, in the minute that just ended. That seed holds at least as many lines after any instant as the real window did (the lines kept in one minute number at most 6,000 and are among the lines written), so the cap survives the swap. It depends only on that minute's lines, so a reader that starts at the minute before the latest boundary rebuilds the same window. A stream under the cap is unaffected: its seed is the window itself.
- **The re-seed interval trades lines for replay.** The seed is the most pessimistic window the minute allows, so an on/off flood loses up to a window's worth of lines at each boundary. Every minute keeps as little as 39% of the plain window's lines on S4 and S5 and replays at most 2 minutes, as the warm-up does today. Every 5 minutes keeps at least 90.7% and replays up to 6 minutes (55,400 lines on S1 where today's warm-up reads 24,000; 120,000 on S4).
- **Keeping the bucket in front keeps today's steady sample.** A sustained flood then still keeps about 100 lines a second, where a window alone keeps every line for part of each minute and none for the rest (30 seconds of each minute on S1, 6 seconds at 1,000 lines a second). But the window behind the bucket has the plain window's problem on S4 and S5 (half of a tail's lines differ) unless it is re-seeded too. A re-seeded window behind the bucket still differs in a few lines on S2 (542 and 27). The likely cause is that the bucket passes exactly 6,000 lines a minute, so the window binds on which line of a 10 ms step came first; the model did not isolate it.

**Recommended, for t001 to confirm or replace:** the window alone, re-seeded every 5 epoch minutes. It is the only modelled rule that meets DoD 1 to 4 as written. Which lines of a flood bex keeps, and the interval, are choices the user will meet in their logs: Render's dropped lines cannot be observed from outside, so the reference product does not settle them. The worker that ships the rule reports both in `decisions:`.

Not modelled, for t001:

- **Stamps out of order.** A stderr line can be stamped behind the stdout line before it, and the rest of a split line carries no stamp (`TestLineCapCountsAnUnstampedRestAtTheLastStep`). Today's bucket counts both at its last step.
- **A replay the kubelet cannot serve.** The kubelet serves a follow from the container's current log file, and the repository sets no `containerLogMaxSize`, so the file rotates at the kubelet's default. A flood heavy enough to rotate it inside the replay leaves the tail without its seed until the next boundary whose minute it has read in full.
- **The store-less read.** `readPodLogs` warms by line count (`capWarmUpLines`), not by time.
- **Memory.** A window and a seed are at most 6,000 stamps each for an instance that floods. Alloy keeps up to `max_distinct_labels = 10000` buckets per node, so both are allocated as lines arrive, not up front.

## Ship order

1. **t001 and t002 ship together and switch nothing.** The rule lands in Go beside `lineCap`, reached only by its tests (`hack/deadcode.sh` analyses with `-test`), with a new shared table beside `linecap-shared.json`. The patch gains the rule under its own opt-in argument. `log-shipper-image.yml` then publishes the image (it rebuilds on `deploy/log-shipper/**`; add the new table to its `paths` and to the Dockerfile's `linecap` copy). Production keeps the pinned image and the bucket in both places: `scripts/test_log_shipper.py` runs against the pinned image in `gitops.yml`, so the old table and the old rule stay until the pin moves.
2. **t003 switches both in one commit**, so production never runs the tail on one rule and the shipper on the other for longer than a roll: the digest pin, the `app_logs` arguments, `newLineCap()`, the warm-up, the harness and the validators. t004 and t006 to t008 ride with it.
3. **Park for the pin.** t005 needs production to run t003's commit: park the milestone with a `pin must carry` gate that names t003's commit, and the check to run. t009 closes after t005.

## Source + Goal linkage

- **Source:** inbox note [w3-routine/179](../../done/179.md), filed by w3-routine/m746 t006 on 2026-12-03 from Render's rewritten Logging page, and promoted the same day by `/loopx w3-routine`.
- **Goal linkage:** Render parity of logging ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR010 § Per-instance line cap](../../../../docs/ADR010-observability.md#per-instance-line-cap), [ADR018 § Logs](../../../../docs/ADR018/logs.md)). It amends w3-routine/m506's cap and keeps w8-routine/m525's result.
- **Expected outcome:** an instance that starts flooding keeps 6,000 lines in its first minute, as Render documents, and an owner watching it live sees only lines that are still there when they scroll back.
- **Why now:** Render's Logging page now states its window (w3-routine/m746's re-read, 2026-12-03), which removes ADR010's reason for the bucket ("Render does not document its window"). ADR018's application-logs row and the docs-pages `logging` row now record a difference with no sign-off, which the parity rule does not let stand.
- **Render parity included:** the cap decides what every application-log surface returns (REST `GET /v1/logs` and `/v1/logs/subscribe`, GraphQL `logs`, MCP `list_logs`, the CLI's `bex logs`, the dashboard's explorer and live viewer, the project views). t006 walks them.
- **Test floods on production:** each flood counts against the drop counters and `AppLogLinesRateLimited`. t005 records its pod and window in this README, as [w8-routine/342](../../../w8-routine/done/342.md) did for w8-routine/341's replay.

## Shipped (2026-12-03, `/loopx w3-routine`)

- **`75e369bbd0` and `a433961082` (t001, t002):** the rule beside the bucket in `linecap.go` with its property test and shared table, and the same rule in the carried Alloy patch. They switched nothing. Run 47252310194 published `bex-alloy@sha256:eaaa321baf4dc0589e4b3c0d2cec080f77bd5482c4ca3d7bf1eaec8f83181647` from them.
- **The switch (t003, t004, t007, t008), one commit:** the pinned image and `entry_window` on `app_logs`, `lineCap` and the tail's replay, the harness, the validators and the documents. Its sha is in the workstream line's gate.
- **The rule is t001's:** the window alone, re-seeded every 5 epoch minutes. [t001](done/t001.md) has what the property test measured. DoD 4's 90% holds on four of the five shapes at every start; the fourth keeps 87.7% to 92.6% depending on where the flood begins on the grid, and t001 records why the interval stays at 5 minutes.
- **Choices the user has not made**, all recommendations, each in ADR010 § Per-instance line cap:
  - Which lines of a flood are kept: the first 6,000, then none until those are a minute old, where the bucket kept about every second line throughout.
  - The 5-minute interval.
  - A Render sandbox's command output (`render_sandbox_logs`, w1/m757) takes the same window per sandbox. It set the bucket's argument, which the new image refuses.
  - A deployment without Loki shows fewer lines of a flood than a store would hold, never more.
- **DoD 5 as it stands:** request, Postgres, Key Value, build and platform lines are uncapped; `sandbox_logs` keeps upstream's limiter; the drop counters and `AppLogLinesRateLimited` keep their names and expressions. The alert's annotations and the Grafana panel's description now say "rolling 60 seconds".
- **Open:** t005 (the production flood), [t006](done/t006.md)'s step 1 (one flood window read through each history surface, which is t005's flood), and t009.

## Parked (2026-12-03, `/loopx w3-routine`)

- **Gate:** production's pin must carry `b2fce2f96d`, the switch. It clears by itself.
- **What rolls when:** the log-shipper Application follows `main`, so the DaemonSet takes the new image and `entry_window` when Argo CD syncs that commit. bex-api's tail takes the window with the next production pin. In between, a flooding instance's tail keeps the token bucket's lines and its history the window's.
- **Next:** t005 as its file says, with one flood serving [t006](done/t006.md)'s step 1 too, then t009. Confirm first that the DaemonSet runs `bex-alloy@sha256:eaaa321baf4d` (`alloy_build_info{version="v1.11.3-bex-cri-first-ts-limit-entry-window-discovery-250ms"}`).

## Unblocked (2026-12-04, `/loopx w3-routine`)

- **Affected:** t005, t006 (step 1) and t009.
- **Source:** verified evidence; the gate named no user decision and no date. Production's pin `3c628aa47aea` (`2bcc8dd147`, 15:16 UTC) carries the switch: `git merge-base --is-ancestor b2fce2f96d 3c628aa47aea` succeeds.
- **Both sides run the rule.** Read with the production kubeconfig before the flood:
  - The `log-shipper` DaemonSet is 16 of 16 on `bex-alloy@sha256:eaaa321baf4d…` (its pods started between 03:20 and 03:28 UTC), and its live ConfigMap's `app_logs` `stage.limit` carries `entry_window = "60s"` and `entry_window_reseed = "5m"`.
  - Both `bex-api` pods run `bex-operator@sha256:ded0ee6daeb7…`, the digest the pin commit set, since 15:21 UTC.
  - `alloy_build_info`, which the park record above names, is not in production's Prometheus: the `alloy` scrape job keeps a fixed list of series (`deploy/gitops/base/prometheus.yaml`). The DaemonSet's digest is the check.
- **Remaining gates:** none.
- **Next:** t005, t006's step 1 and t009, done in the same run (below).

## Production check (2026-12-04, pin `3c628aa47aea`, `/loopx w3-routine`)

- **Fixture:** `qa-20261204-m758-py` (`srv-dc9g5m1fkllc73alpl5g`, free native Python web service, `render-examples/flask-hello-world@main`, `autoDeploy` off, bex-canary; deploy `dep-dc9g5m1fkllc73alpl60`, live 18:16:45 UTC). Created at 18:13:44 UTC and deleted at 18:45:01 UTC (`GET` 404).
- **The flood, for a reader of the drop counters.** Instance `srv-dc9g5m1fkllc73alpl5g-5c84n`, pod `tea-daif693dqjvc73e7as3g-qa-20261204-m758-py-6f4b9785f8-hjlv2`, from 18:19:35.869 to 18:29:35.081 UTC on 2026-12-04. It wrote 117,241 `FLOOD758` lines (195.7 a second) after 2 minutes 9 seconds of silence. History kept 59,741 of them, and `loki_process_dropped_lines_by_label_total` for the pod read 57,500, every line history lacks. It is a deliberate test flood: exclude it from a read of customer drops, or report it separately. `AppLogLinesRateLimited` did not fire.
- **DoD 1, the window.** History holds 6,000 lines of the flood's first 60 seconds (`seq` 1 to 6,000, then none until the first is a minute old) and never more than 6,000 in any 60 seconds of it, by the lines' own stamps. The token bucket, modelled on the same stamps, keeps 11,740 in that first minute.
- **History is the rule, line for line.** `lineCap.keep`, ported and run over the pod's own 117,248 stamped lines (`kubectl logs --timestamps`), keeps 59,748. History (GraphQL `logs`, 598 pages) holds each of them and no other.
- **The 5-minute re-seed.** It changed nothing at 18:20:00, 24 seconds into the flood, when the window was not yet full. At 18:25:00 it cost 1,320 lines once: history kept none from 18:24:59.956 to 18:25:29.499, where a window never rebuilt keeps on to 18:25:06.825. After it the kept part of each minute ended on the grid. Over the whole flood history kept 99.6% of what a never-rebuilt window keeps on the same stamps (59,741 of 60,000), and every clock minute from 18:20 to 18:28 holds 5,980 to 6,000 lines. The fewest in any 60 seconds inside the flood is 4,680, across that quiet half-minute.
- **DoD 3, the tail.** A 40-second `bex logs --tail` opened 404 seconds into the flood showed 5,940 lines. None is missing from history, and history holds no other line for the same stamps (0.0% both ways; 2% allowed). A second tail, opened 494 seconds in across the end of a kept part, and a 12-second one opened 14 seconds in also differ from history in no line.
- **t006, the surfaces.** REST `GET /v1/logs`, GraphQL `logs`, MCP `list_logs` and `bex logs` each return the same 5,960 lines for 18:26:20 to 18:27:00 UTC, with the same ids in the same order.
- **The stop-and-start shapes were not flooded on production.** The fourth shape's 87.7% to 92.6% beside a never-rebuilt window is still [t001](done/t001.md)'s number, below this README's 90%. The user has been told and has not answered; this run changed neither the interval nor the bar.
- **Detail:** [t005](done/t005.md) and [t006](done/t006.md). The numbers are also in [ADR010 § Per-instance line cap](../../../../docs/ADR010-observability.md#per-instance-line-cap) and [ADR018 § Logs](../../../../docs/ADR018/logs.md).
