# w22 · m1219 — Tests exercise the functions production runs, and lint refuses a production function only tests call

**Worker:** worker22 **Goal:** a passing test says something about the code that runs, because no production file holds a function only tests reach. **Status:** todo (t001 to t008 done 2026-12-23; t009 closes)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Decide what happens to each test-only function — **DONE** | 45m | — |
| [t002](done/t002.md) | `apps`, `usage` and `store` — **DONE** | 75m | t001 |
| [t003](done/t003.md) | `logs` and `metrics` — **DONE** | 45m | t001, w22/m1218 |
| [t004](done/t004.md) | The remaining backend packages and `types` — **DONE** | 60m | t001 |
| [t005](done/t005.md) | The operator — **DONE** | 40m | t001 |
| [t006](done/t006.md) | `make lint` refuses a new one — **DONE** | 45m | t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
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

## Decisions

- **2026-12-23, unblocked (verified finding):** w22/m1218 is closed on `origin/main` (`.pm/w22/done/m1218/`; `67c062ebfc`, `d074ddb2d1`, `c08b4ac648`, `c52f49721a`), and every logs and metrics read now opens its scope through `openLogRead` or `openMetricRead`. t003's only gate is cleared; no other gate remains. Its eight entries in `lego/operator/hack/deadcode-test-only.txt` are not stale yet: m1218 left them reachable only from tests (`projectMetrics` keeps its test callers, w22/m1218/t006). Next: t003 re-measures, moves or converts each of the eight and removes its line, then t009 closes the milestone once `make lint`'s dead-code check passes with no t003 entry left.
