# w4 · m884 — An empty log window says when the newest log was and jumps there, as Render's explorer does

**Worker:** worker4 **Goal:** On a preset range with no lines and no search, the service, Postgres, Key Value and project explorers say how long ago the newest log was captured and offer **Jump to most recent logs**, or Render's retention state when none is kept; the Custom range picker offers "Open in metrics"; and the ledger no longer calls `mostRecentLog` matched while bex lacks it. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | GraphQL `mostRecentLog` reads the newest line in the explorer's scope | 1h30m | — |
| [t002](t002.md) | The empty state reads as Render's and jumps to the newest log | 1h30m | t001 |
| [t003](t003.md) | Custom range offers "Open in metrics" | 30m | — |
| [t004](t004.md) | The ledgers say what ships | 15m | t001, t002 |
| [t005](t005.md) | Render parity | 20m | t003, t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005, t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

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
