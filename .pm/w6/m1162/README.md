# w6 · m1162 — `/logs/values` lists instance, type and build values day by day, oldest first, over whole UTC days, as Render's do

**Worker:** worker6 **Goal:** a client or picker that shows Render's order shows the same order on bex: `instance`, `type` and `build` values come by the UTC day of their first line, oldest day first, with each day's values sorted (a cron job's runs in the order they started), over the whole UTC days the window touches; `statusCode` stays sorted over the window's lines. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | An App's `instance`, `type` and `build` values come day by day, oldest first | 1h30m | — |
| [t002](t002.md) | Those values cover the whole UTC days the window touches | 45m | t001 |
| [t003](t003.md) | A line-filtered read orders its values the same way | 30m | t001 |
| [t004](t004.md) | Job, datastore and sandbox-group reads order their values the same way | 45m | t001 |
| [t005](t005.md) | Several resources and a project merge their values day by day on REST, GraphQL and MCP | 45m | t001, t004 |
| [t006](t006.md) | The dashboard's Instance and Status code pickers keep the answer's order | 45m | t005 |
| [t007](t007.md) | Render parity | 45m | t002, t003, t005, t006 |
| [t008](t008.md) | Simplify | 20m | t007 |
| [t009](t009.md) | Test coverage | 45m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

Total: **10 tasks, about 7h**.

## Definition of done

- REST `GET /v1/logs/values`, GraphQL `logLabelValues` (a resource's read and a project's) and MCP `list_log_label_values` answer `instance`, `type` and `build` by the UTC day of each value's first line, oldest day first, each value once. Within a day the values are sorted, except a cron job's run instances, which come in the order the runs started. Several resources or a project merge each day's values across their resources, sorted, before the next day's.
- Those three labels list the values of the whole UTC days the window touches: a 10-minute window lists the day's every cron run. `statusCode` and `host` list the values of the window's own lines, sorted. `level` and `method` keep Render's fixed lists, and `resource` stays sorted (w6/355).
- Tests pin each label's order against the read below: a day-ordered `type` that is not sorted (`request`, `app`, `build`), two instances of one day sorted, a cron job's runs of one day in start order, two resources merged day by day, and a sub-day window that lists its whole day. Each fails with its change reverted.
- The dashboard's Instance picker lists discovery's values in the answer's order. The Status code picker keeps its classes first and the codes sorted, as the answer is.
- [ADR018 logs.md](../../../docs/ADR018/logs.md) and the label-values paragraph of [ADR010](../../../docs/ADR010-observability.md) record the read and the rule.

## Render's answers, as the promoting worker read them

Read 2026-12-24 between 04:08Z and 04:45Z, live and read-only, with the reference account's Render CLI login (`GET /v1/logs/values` and `GET /v1/logs` on `api.render.com`). A value's first line is `GET /v1/logs?instance=<id>&direction=forward&limit=1`, or `type=<type>` in place of the instance. Four rounds 4 seconds apart answered the same orders.

- **Cron job A**, every 2 minutes. With no `startTime`, `label=instance` answers 5,165 instances: every run from 2026-12-17T00:00Z, the start of the UTC day seven days back, to the read. 32 positions across the answer, and 12 consecutive ones, each started after the one before. A window of 2026-12-19T18:40Z to 18:50Z answers 720: the day's every run, 00:00:07 to 23:58:04, in the order they started, the same slice as positions 1440 to 2159 of the week's answer. The instance suffixes are not sorted.
- **Cron job B**, every 5 minutes. A one-minute window at 2026-12-21T12:00Z answers 288 runs, the whole day, the first six starting at 00:00, 00:05, 00:10, 00:15, 00:20 and 00:25.
- **Cron job C**, daily at 09:00. Seven instances, 2026-12-17 to 2026-12-23 in turn.
- **Web service D.** `label=type` answers `app`, `build`, `request`. On 2026-12-17 its request lines run from the day's start, its build lines from 22:41 and its app lines from 22:58: all three types first appear that day, and come sorted. `label=instance` answers three instances, first lines 2026-12-17 22:59, 2026-12-18 00:44 and 2026-12-23 15:26, in that order. A window of 2026-12-17 05:00 to 06:00 answers `app`, `build`, `request` too, though `/v1/logs?type=app` finds no app line from 05:00 to 22:50 that day. Windows inside 2026-12-18 to 2026-12-24 answer `app`, `request`.
- **Web service E.** `label=type` answers `request`, `app`, `build`: request lines from 2026-12-17, app lines from 2026-12-20 12:23, build lines from 2026-12-21 03:56. Day windows answer `request` on 2026-12-17, `app`, `request` on 2026-12-20, and `app`, `build`, `request` on 2026-12-21 and 2026-12-23. `label=instance` answers five instances, first lines 2026-12-20 12:23, 2026-12-21 05:45, 2026-12-21 04:03, 2026-12-22 06:48 and 2026-12-24 00:03. The two of 2026-12-21 come in the order of their ids, not of their first lines. `label=build` answers four builds, sorted, which for Render's time-ordered `bld-` ids is also oldest first. A one-minute window at 2026-12-21T12:00Z answers that day's two builds, whose lines start at 03:56.
- **D and E together** (`resource=D&resource=E`, and in the other order): `instance` answers D's of 2026-12-17, D's of 2026-12-18, E's of 2026-12-20, E's two of 2026-12-21 sorted, E's of 2026-12-22, D's of 2026-12-23, E's of 2026-12-24. `type` answers `app`, `build`, `request`, the union of 2026-12-17, sorted. `build` answers the five builds sorted.
- **`statusCode`** answers D's 15 codes sorted over the week (`"200"`, `"204"`, `"301"`, … `"503"`), and E's six. It reads lines, not days: one-minute windows answer only their own codes (`["503"]` at 2026-12-17 12:00, `[]` in the future), and 503, the only code of that minute on 2026-12-17, still sorts last in the week's answer.
- **`host`** answered one value on each service, so its order is unread.

**The rule this gives:** `instance`, `type` and `build` are listed per UTC day over the whole days the window touches, oldest day first, each value at the first day it occurs; a day's values are sorted, except a cron job's runs, which come in start order. The other labels answer as before.

**Why Render answers this way, and why bex cannot borrow it.** It is Loki's own shape: a TSDB index with a 24-hour period, label queries split by day, and the day answers merged in order, each value kept at its first. bex's production Loki has the same 24-hour index period (`deploy/gitops/base/loki.yaml`), but one label-values call answers bex sorted. On the pinned Loki 3.6.7 (a private container, removed), seven pods pushed across four days answered sorted, under a 4-day window and a 1-hour one alike: the ingester ignores the window. So bex orders the values itself, from reads it splits by day.

## Source + Goal linkage

- **Source:** inbox note [w6/360](../done/360.md), filed by the w6/352 worker on 2026-12-23, promoted on 2026-12-24 by `/loopx w6` after the read above: Render's order is per UTC day, which needs bex's app, job, datastore, sandbox-group and project reads, three surfaces and the dashboard pickers, and Render's day windows were a second difference the note did not name.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)): `/logs/values` and its GraphQL and MCP siblings answer as Render's do (w6/344, w6/348, w6/352, w6/355).
- **Expected outcome:** a client or picker that shows Render's order shows the same values in the same order on bex, and a window shorter than a day lists the same instances, types and builds Render's lists.
- **Why now:** w6/352 made each answer whole, so its order is now all that differs for these labels, and the dashboard pickers read the same answer. Render parity is included: the change touches REST, GraphQL, MCP and the dashboard.
