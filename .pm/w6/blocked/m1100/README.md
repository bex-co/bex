# w6 · m1100 — The log explorer and the Metrics pages point to log and metrics streams where Render's do

**Worker:** worker6 **Goal:** where Render's dashboard suggests a log stream or the metrics stream, bex's does too, in Render's words, now that both ship:

- the log explorer's "outside your log retention period" empty state;
- the log explorer's end-of-retention line, which bex lacks entirely;
- the Metrics pages' banner and footer, "Want to stream your metrics to another observability tool?".

**Status:** blocked (t001–t004, t006 and t007 done in `1a577480fa`; t005 compared Render's bundle, filed w6/302 and w6/306, and walked production on 2026-12-21; on 2026-12-25 the floor was reached but `tianpan-v4-web` logs too much to page back to it, so the end-of-retention line waits for a quiet week, then t008 closes out)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The retention empty state suggests a log stream, as Render's does](done/t001.md) — **DONE** | 1h | — |
| t002 | [Paging back past the plan's retention says so, and suggests a log stream](done/t002.md) — **DONE** | 1h | — |
| t003 | [Service, cron job, Postgres and Key Value Metrics pages show Render's metrics stream banner and footer](done/t003.md) — **DONE** | 1h15m | — |
| t004 | [The records stop calling these suggestions non-goals](done/t004.md) — **DONE** | 30m | t001, t002, t003 |
| t005 | [Render parity](t005.md) | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 15m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005 |
| t008 | [Closeout](t008.md) | 10m | t006, t007 |

## Definition of done

- The "No logs to show" retention state reads "The time range is outside your log retention period."
  - Below Scale and with no default log stream endpoint, it adds "Consider setting up a log stream or upgrading your workspace."
  - On Scale and higher with no endpoint, it adds "Consider setting up a log stream."
  - With an endpoint, it adds nothing.
- Paging back to the plan's retention floor shows "No more logs to show. Any older entries exceed your account's log retention period." It adds "Consider setting up a log stream." when the workspace has no default endpoint.
- A service's (web, private service, worker), a cron job's, a Postgres's and a Key Value's Metrics page show:
  - a dismissible banner, "Want to stream your metrics to another observability tool?" with "Visit Integrations", which stays dismissed;
  - the same question as a footer.
  Both link to `/observability#metrics-stream`.
- Every string exists in all 8 locales, and `yarn lint && yarn test` pass in `dashboard/`.
- The production walk in t005 is recorded.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w6` 2026-12-13, item 4, verified and filed by the user at `origin/main` `2fce26c595`.
  - **Render's dashboard bundle** (entry `index-CyDLP_q0.js`, read 2026-12-13):
    - `Logs-*.js`: the empty state takes `ownerTier` and `logEndpoint`. It reads "The time range is outside your [log retention period.]" (`/logging#retention-period`). When `!logEndpoint.endpoint` it adds "Consider setting up a [log stream]" (`/log-streams`), and below `TIER3` " or [upgrading your workspace]" (`/billing/update-plan`).
    - `Logs-*.js`, the line shown when paging back reaches the plan's limit: "No more logs to show. Any older entries exceed your account's [log retention period.]", adding " Consider setting up a [log stream.]" without an endpoint.
    - `index-*.js`: a dismissible banner (`message: "Want to stream your metrics to another observability tool?"`, action "Visit Integrations" → `<integrations>#metrics-stream`) and a centred footer with the same words. `ServiceMetrics-*.js`, `CronJobMetrics-*.js` and `DatabaseMetrics-*.js` import both, with banner sources `service metrics`, `cron job metrics` and `database metrics`. The Key Value metrics page in `index-*.js` uses source `key value metrics`.
  - **Earlier records:**
    - [ADR018 § Logs](../../../../docs/ADR018/logs.md), row "Log explorer display and shortcuts", quotes the empty-state wording and says "log streams are a non-goal … so bex says only how long logs are kept".
    - `docs/render-artifacts/metrics-page.md:35` lists the "Observability-integrations banner" as accepted drift, because "External metric drains are an explicit non-goal". Its line 269 leaves the cron job page's banner and footer out for the same reason.
    - w3-routine/103 and w5/m42 excluded the banner on the same ground.
  - **bex at `2fce26c595`:**
    - `dashboard/src/features/logs/components/log-empty-state.tsx:213` and `:319` suggest only an upgrade, "log streams are a non-goal".
    - `log-viewer.test.tsx:2026` asserts that no "log stream" text appears.
    - `dashboard/src/features/logs/locales/en.ts` has "Load older" and "Loading older logs…" but no end-of-retention line.
    - No dashboard file has "stream your metrics".
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR018 § Logs](../../../../docs/ADR018/logs.md) and [§ Metrics](../../../../docs/ADR018/metrics.md); [ADR129](../../../../docs/ADR129-telemetry-streams.md).
- **Expected outcome:** a customer who hits the retention limit or reads a Metrics page learns the streams exist, where Render tells them. bex's pages stop hiding a feature it ships.
- **Why now:** each omission was justified only by the drains non-goal, which the user reopened on 2026-12-10. The streams have shipped (w6/m1002–m1006), and the dashboard still behaves as if they had not.
- **Render parity task included (t005):** dashboard only. No API carries these strings.

## Unblock record (2026-12-20)

- **Affected:** w6/m1100 t005, then t008.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images to b30b6c89aab8` (`9d6e17e042`) carries `1a577480fa`: `git merge-base --is-ancestor 1a577480fa b30b6c89aab8` succeeds.
- **Gate cleared:** `pin must carry 1a577480fa`. No gate remains.
- **Next:** t005 step 2, the production walk as the QA user in `bex-canary` at 1440 px and 390 px, then t008 closes out.
- **Parked again (2026-12-20):** t005's walk passed everything but the end-of-retention line, which needs a resource whose lines reach its plan's floor. Production's log store starts about 2026-12-18 09:48Z, so the first such floor is Hobby's on 2026-12-25. Remaining gate: `date gate: 2026-12-25T12:00Z`, then t005 pages `tian-personal`'s `tianpan-v4-web` back to the floor and t008 closes out.

## Unblock record (2026-12-25)

- **Affected:** w6/m1100 t005, then t008.
- **Source:** verified evidence. The newest `chore(deploy): pin platform images to 46118435a76a` (`5f3c450fdf`) carries `1a577480fa` (`git merge-base --is-ancestor 1a577480fa 46118435a76a` succeeds), and the date gate 2026-12-25T12:00Z has passed (checked at 12:24Z).
- **Gate cleared:** `date gate: 2026-12-25T12:00Z`. No gate remains.
- **Next:** t005's last walk step. As the QA user, page `tian-personal`'s `tianpan-v4-web` (Hobby, 7 days, read only) back over Last 7 days to the floor at 1440 px and 390 px, and record the end-of-retention line. Use log type All logs: since w6/302, a web service's opening Application logs ends with "All N matching logs loaded" instead. Then t008 closes out.
- **Parked again (2026-12-25):** the read window and bex-api's oldest line now reach Hobby's floor. Since about 2026-12-24 05:00Z, though, `tianpan-v4-web` logs about 28,000 lines an hour, so its 7-day window holds on the order of a million lines, more than 10,000 Load older pages (t005, Production walk 2026-12-25). Remaining gate: `date gate: 2027-01-01T13:00Z`. Then count its last 7 days with `GET /v1/logs`: under about 30,000 lines, t005 pages it back to the floor and t008 closes out; otherwise park again 7 days after its last loud hour.
