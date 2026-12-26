# w6 · m1172 — A test's result does not depend on how busy the machine is or on the date

**Worker:** worker6 **Goal:** the backend, operator, CLI and script tests pass on a starved CPU and at later dates, and a weekly run names any that stops doing so. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A script runs any test command on a starved CPU and names what fails | 45m | — |
| [t002](t002.md) | Load baseline for the backend, the operator and the scripts | 1h | t001 |
| [t003](t003.md) | Clock baseline: 60 days ahead, a month's end and a leap day | 45m | — |
| [t004](t004.md) | The four known flakes are fixed | 45m | — |
| [t005](t005.md) | Fix at most eight of what the baselines find | 1h30m | t002, t003 |
| [t006](t006.md) | A weekly run names the tests that fail | 30m | t005 |
| [t007](t007.md) | Simplify | 15m | t001, t002, t003, t004, t005, t006 |
| [t008](t008.md) | Test coverage | 20m | t001, t002, t003, t004, t005, t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Total: **9 tasks, ~6h** of a worker's time, tests included, waits for a deploy left out.

## Definition of done

1. Every test in scope has at least 20 passes under the load with no failure, or is on the skip list with a reason, or in an open note.
2. The backend, the operator and the CLI pass at all three dates, or each failure is in an open note.
3. The four known flakes are fixed.
4. Each fixed test fails with the behavior it guards reverted.
5. The weekly run has opened and closed its issue once.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-26, item 3, checked and reshaped by an independent agent at `1e0283472c`, and filed at the user's request (`/pm to w6`). It absorbs [w42-routine/043](../../w42-routine/done/043.md) and [w36/061](../../w36/done/061.md).
- **Evidence:** of 111 red runs on main read from about 2026-12-20 to 12-26, 34 were timing or races and 9 were dates.

  | Workflow | Red | Timing or race | Date |
  | --- | --- | --- | --- |
  | backend-test | 34 | 12 (4 were product races) | 1 |
  | operator-test | 17 | 4, and 1 unexplained | 0 |
  | scripts (from 12-21 17:19Z) | 36 | 11 | 0 |
  | deploy | 14 | 1 | 6 |
  | cli-test | 4 | 0 | 2 |
  | dashboard-test | 6 | 6 | 0 |

- **At least 46 commits** have fixed a timing failure since 2026-12-07, one test at a time. Failed ship gates on workers' machines are not in these counts.
- **The dashboard's six** are all `locale-catalogs.test.ts`, whose timeouts are [w37/042](../../w37/042.md)'s.
- **Goal linkage:** the ship gates, CI and deploys that every parity milestone waits on.
- **Expected outcome:** fewer pushes and deploys refused for something they did not change.
- **Why now:** flakes are found one at a time, by the push they stop. Two that turned main red had no note, and a date is a failure that is already scheduled.
- **Render parity:** omitted: tests, CI and a cache's internal lookup, with no change to an API or a page.
