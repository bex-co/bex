# w22 · m1219 — Tests exercise the functions production runs, and lint refuses a production function only tests call

**Worker:** worker22 **Goal:** a passing test says something about the code that runs, because no production file holds a function only tests reach. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Decide what happens to each test-only function | 45m | — |
| [t002](t002.md) | `apps`, `usage` and `store` | 75m | t001 |
| [t003](t003.md) | `logs` and `metrics` | 45m | t001, w22/m1218 |
| [t004](t004.md) | The remaining backend packages and `types` | 60m | t001 |
| [t005](t005.md) | The operator | 40m | t001 |
| [t006](t006.md) | `make lint` refuses a new one | 45m | t002, t003, t004, t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Total: **9 tasks, ~6h05m**.

## Definition of done

1. `make lint` fails on a production function only tests call, on a stale exception, and on a failed analysis.
2. Every exception has a reason.
3. The converted tests still fail when the behavior they pin is broken, shown for at least one per package touched.

## What the measurement found (2026-12-22)

- Without `-test`, 83 backend and 19 operator functions, and 5 in `types`, are reached only by tests, test-support packages left out. Today's check counts tests as callers and reports none of them. The task files list them.
- No production bug was found to come from this. The work is preventive, so it can follow w22/m1217 and w22/m1218.
- t003 waits for w22/m1218; the other tasks can start before it.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement and simplification for ./lego` 2026-12-22, item 3, measured at `55909f43db` and re-measured at `1507067955`, filed at the user's request (`/pm them to w22`)
- **Goal linkage:** a release gate that can be trusted.
- **Expected outcome:** a green suite covers the code production runs.
- **Why now:** w22/m1207 and w22/m1209 made the test gate fast and isolated; what the tests call is the remaining gap.
- **Render parity:** omitted: tests and lint only, with no surface change.
