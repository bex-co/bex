# w6 · m1171 — A push that breaks a script check or a fast script test is stopped before it is pushed

**Worker:** worker6 **Goal:** `scripts/ship-gates.sh` runs the static checks of `scripts.yml` and the fast script tests a push can break, so the workflow stops being the one most often red on main. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | The gate runs `scripts.yml`'s static checks | 30m | — |
| [t002](t002.md) | The gate runs the fast script tests a push can break | 45m | t001 |
| [t003](t003.md) | Replay the red runs and record what the gate stops and costs | 30m | t002 |
| [t004](t004.md) | Simplify | 15m | t001, t002, t003 |
| [t005](t005.md) | Test coverage | 20m | t001, t002, t003 |
| [t006](t006.md) | Closeout | 10m | t004, t005 |

Total: **6 tasks, ~2h30m** of a worker's time, tests included, waits for a deploy left out.

## Definition of done

1. In the replay, 9 of the 12 causes are refused at their own commit and not at its parent. The three misses are listed with their reasons.
2. A push that does not trigger `scripts.yml` starts no new check.
3. Over 100 pushes that do, on this Mac, the added wall time is at most 30 s at p50 and 120 s at p90, with the load recorded. These are targets set from estimates; if t003 measures more, the selection is cut, not the target.
4. A failure the base has, one only macOS has, or one that does not repeat warns and never refuses.
5. `scripts.yml` still runs everything.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-26, item 2, checked and reshaped by an independent agent at `1e0283472c`, and filed at the user's request (`/pm to w6`).
- **Evidence:** `scripts (test)` failed 37 of the newest 200 failed runs on main, more than any other workflow (references 21, gitops 20). In 26.7 hours it went red 6 times, 86 minutes in all. Three streaks on 2026-12-25 and 12-26 were a script left in, or missing from, `scripts/manual-scripts.txt`, which gate 25 reads only for scripts a push adds.
- **Not urgent, and said so:** a red main blocks no push, and `deploy.yml` does not call this workflow. The cost is about two fix commits a day.
- **Limits:** the user retired gate 23 on 2026-12-23 because it stopped work, so the time targets are part of the definition of done.
- **w37/m1143** (parked) measures `scripts (test)` on 2026-12-28 and 12-29 UTC. This milestone does not change that workflow.
- **Goal linkage:** conventions are carried by checks, not prose (the root [`AGENTS.md`](../../../AGENTS.md)).
- **Expected outcome:** about 70% fewer deterministic red runs of `scripts (test)`: 20 of the 28 since 2026-12-21 would not have happened.
- **Why now:** it is the workflow most often red on main, and the gate already covers the backend, operator, dashboard, CLI and mobile suites the same way.
- **Render parity:** omitted: scripts and the ship gate only, with no REST, GraphQL, MCP or dashboard surface.
