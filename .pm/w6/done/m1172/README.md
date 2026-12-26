# w6 · m1172 — A test's result does not depend on how busy the machine is or on the date

**Worker:** worker6 **Goal:** the backend, operator, CLI and script tests pass on a starved CPU and at later dates, and a weekly run names any that stops doing so. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A script runs any test command on a starved CPU and names what fails — **DONE** | 45m | — |
| [t002](done/t002.md) | Load baseline for the backend, the operator and the scripts — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Clock baseline: 60 days ahead, a month's end and a leap day — **DONE** | 45m | — |
| [t004](done/t004.md) | The four known flakes are fixed — **DONE** | 45m | — |
| [t005](done/t005.md) | Fix at most eight of what the baselines find — **DONE** | 1h30m | t002, t003 |
| [t006](done/t006.md) | A weekly run names the tests that fail — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t001, t002, t003, t004, t005, t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 20m | t001, t002, t003, t004, t005, t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, ~6h** of a worker's time, tests included, waits for a deploy left out.

## Definition of done

1. Every test in scope has at least 20 passes under the load with no failure, or is on the skip list with a reason, or in an open note.
2. The backend, the operator and the CLI pass at all three dates, or each failure is in an open note.
3. The four known flakes are fixed.
4. Each fixed test fails with the behavior it guards reverted.
5. The weekly run has opened and closed its issue once.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-26, item 3, checked and reshaped by an independent agent at `1e0283472c`, and filed at the user's request (`/pm to w6`). It absorbs [w42-routine/043](../../../w42-routine/done/043.md) and [w36/061](../../../w36/done/061.md).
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
- **The dashboard's six** are all `locale-catalogs.test.ts`, whose timeouts are [w37/042](../../../w37/042.md)'s.
- **Goal linkage:** the ship gates, CI and deploys that every parity milestone waits on.
- **Expected outcome:** fewer pushes and deploys refused for something they did not change.
- **Why now:** flakes are found one at a time, by the push they stop. Two that turned main red had no note, and a date is a failure that is already scheduled.
- **Render parity:** omitted: tests, CI and a cache's internal lookup, with no change to an API or a page.

## Baselines (2026-12-26)

**Load** (w6/m1172/t002; `test-under-load.yml` run 51959916436 at `ca9a3aace6`, 6 jobs, 262 job-minutes): each test binary in a cgroup at `cpu.max` `90000 300000` beside two busy loops, 45 minutes of passes per job.

| suite | passes | tests run | runs each | failed |
| --- | --- | --- | --- | --- |
| backend-unit | 26 | 959 | 26 | `sandboxports` `TestProxyVisitorWhoLeavesTheHoldIsNotAnswered` 1 of 26 ([w6/443](../../443.md)) |
| backend-integration-1 | 1 (cut at 45 min) | 3,750 | 1 | none |
| backend-integration-2 | 5 | 3,611 | 5 | `sandboxbroker` `TestTransparentUnnamedClientHelloGetsTheCredentialWheneverItComes` 1 of 5 |
| backend-integration-3 | 2 | 6,468 | 2 | `store` `TestPGRateLimitBurstHoldsNoRowAcrossARoundTrip` 2 of 2 |
| operator | 2 | 3,665 | 2 | `build` `TestNativeBuildReportsTheSilenceFromItsVersionLines`, `controller` `TestADrainingProxyLeavesTheReserveToThePlatform`, `staticserver` `TestWaitersAreBoundedPerClientAndPerReplica`, each 1 of 2 |
| scripts | 1 (cut at 45 min) | 140 files | 1 | `test_loopx_guard.py`, `test_qa_login.py`, `test_test_under_load.py`, each 1 of 1 |

Each failure's output is in the run's job summaries and artifacts. Every test that ran fewer than 20 times is in [w6/442](../../442.md); `scripts/test-under-load.skip` lists none, since no failing test measured a bound a starved CPU cannot meet.

**Clock** (w6/m1172/t003; run 51962190786 at `1d4dc7528c`, 18 jobs, 96 job-minutes): the backend's unit packages and three service shards, the operator with `TestControllers` and the CLI, each once at +60 days, 2027-01-31T23:50Z and 2028-02-29T12:00Z. No test failed. The operator's 104 Docker-backed tests stay off at a date (a registry pull meets a certificate the moved clock refuses).
