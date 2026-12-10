# w4 · m884 — An empty log window says when the newest log was and jumps there, as Render's explorer does

**Worker:** worker4 **Goal:** On a preset range with no lines and no search, the service, Postgres, Key Value and project explorers say how long ago the newest log was captured and offer **Jump to most recent logs**, or Render's retention state when none is kept; the Custom range picker offers "Open in metrics"; and the ledger no longer calls `mostRecentLog` matched while bex lacks it. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [GraphQL `mostRecentLog` reads the newest line in the explorer's scope](done/t001.md) — **DONE** | 1h30m | — |
| t002 | [The empty state reads as Render's and jumps to the newest log](done/t002.md) — **DONE** | 1h30m | t001 |
| t003 | [Custom range offers "Open in metrics"](done/t003.md) — **DONE** | 30m | — |
| t004 | [The ledgers say what ships](done/t004.md) — **DONE** | 15m | t001, t002 |
| t005 | [Render parity](done/t005.md) — **DONE** | 20m | t003, t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 15m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 30m | t005, t006 |
| t008 | [Closeout](done/t008.md) — **DONE** | 10m | t007 |

Total: **8 tasks, about 5h**.

## Definition of done

- A service quiet for 3 hours, opened on Last hour, reads Render's "captured 3 hours ago" state, and Jump moves to the smallest range that shows the line.
- With no log in retention, the explorer reads Render's "No logs in the past N days" state with the plan's N.
- Custom range's "Open in metrics" opens the same window on the resource's Metrics page.
- GraphQL `mostRecentLog` answers for services, Postgres, Key Value and project views, and the dashboard-operations and ADR018 rows describe it.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w4`, 2026-12-08 (the aspect: logs, as `render.com/docs/logging`, Render's logs API and MCP tools, and its dashboard bundle show). Three parallel read-only research agents, each claim re-checked by hand; verified non-duplicate against `origin/main` `06153aaa61` before filing with `/pm`. Item 2 of 5.
- **Evidence:** Render's `Logs-*.js` empty-state strings and its `mostRecentLog` call; bex's `log-viewer.tsx` empty state; no `mostRecentLog` anywhere in bex though `dashboard-operations.md:540` marks it matched.
- **Goal linkage:** ADR008 Render parity first (the dashboard is one of the four surfaces).
- **Expected outcome:** a reader who opens a quiet service's logs learns when it last logged and reaches the line in one click, instead of an empty page.
- **Why now:** an empty first view is the most common confusion on a quiet service's logs, and the wrong `matched` row hides the gap from the weekly ledger audits.
- **Render parity:** included (GraphQL and dashboard).

## Implementation notes (2026-12-09)

- **t001, no new field:** Render's `mostRecentLog` is an operation name over its own `logs` root field (`query mostRecentLog($query: LogQueryInput!) { logs(query: $query) { logs { timestamp } } }`, pageSize 1, `BACKWARD`, the plan's 7, 14 or 30 days back from the moment it asks; `Logs-C6fmEBvs.js`, crawled 2026-12-09). bex's `logs` already serves that read, so the dashboard sends it as `MostRecentLog` (`dashboard/src/features/logs/api/logs.graphql`, one line 30 days back from the empty read's end, floored by bex-api at the plan's window) and `lego/backend/internal/logs/most_recent_log_test.go` pins it for a service (a log type and All logs), a Postgres, a Key Value and a project view, saved or not: the newest line, none past the plan's window, and a caller without access answered as `logs` answers them.
- **t002:** the service, Postgres, Key Value and project explorers show Render's states (`log-empty-state.tsx` `NewestLogState`); a sandbox's tab and the version upgrade page's log keep their own words. On Scale and Enterprise Render suggests a log stream, a non-goal here, so bex says only how long logs are kept. The age is `formatWholeUnitsAgo` in the dashboard language.
- **t003:** `RangeSelect` takes a `customLink`; `LogRangeSelect` builds Open in metrics from a `metricsPath` on the service, Postgres and Key Value Logs (`range=custom&rangeStart&rangeEnd`, which every Metrics page reads; Render writes `t=<startMs>,<endMs>`, which bex's Metrics also reads).
- **t005 drift filed:** w4/818 (Render's Metrics offers Open in logs back) and w4/819 (Live tail and custom-range empty states read Render's words).
- **t006:** `/simplify` moved the plan-page link into `update-plan-link.tsx` for the Request logs tooltip and the empty state, and the hook reads the plan through `useLogRetention`.
- **t007:** removing the empty state's `newest`, the Jump's extra minute, the sandbox skip, or the Open in metrics link each fails its test; so does dropping the retention floor in `floorAt` for the backend test.

