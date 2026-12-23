# w37 · m1143 — CI answers a push to main within minutes at peak, not up to 105 minutes later

**Worker:** worker37 **Goal:** a push to `main` gets its checks started within minutes at peak, and a deploy's gates stop waiting an hour or more for a runner, on the free hosted runners and with every push's own verdict kept. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | `scripts/ci-runner-load.py`: job-minutes and queue waits from the Actions API, with before figures | 1h | — |
| [t002](t002.md) | Price GitHub Code Quality on every push to main and put the choice to the user | 30m | t001 |
| [t003](t003.md) | `scripts (test)` from 22 to under 8 minutes a run | 1h | t001 |
| [t004](t004.md) | `test (bex CLI)`: stop re-running bex-api's tests and cut the OpenCode plugin's install | 1h | t001 |
| [t005](t005.md) | After figures over three weekdays | 30m | t002, t003, t004 |
| [t006](t006.md) | Simplify | 15m | t003, t004 |
| [t007](t007.md) | Test coverage | 30m | t003, t004 |
| [t008](t008.md) | Closeout | 10m | t005, t006, t007 |

Total: **8 tasks, about 4h55m**.

## Definition of done

1. Over three weekdays at the same or a higher commit rate than t001's, the p95 wait for a runner of jobs triggered by pushes to `main` is at most 15 minutes in every hour (before: up to 105 minutes).
2. Every deploy run that deploys finishes within 60 minutes (before: 68 and 145 minutes on 2026-12-22).
3. `scripts (test)` runs in under 8 minutes and `test (bex CLI)` in under 7, with the same tests, and a failing test still fails its job.
4. Every push to `main` still gets its own verdict (block-eden-mono w1/m26), on the free GitHub-hosted runners (`#CI-RUNNERS`).
5. GitHub Code Quality is set as the user chose, with its measured cost in the README.
6. `scripts/ci-runner-load.py` is in the repository with a fixture test.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality and performance improvement for w37`, 2026-12-23, item 3, filed with `/pm them to w37`.
- **Evidence** (Actions API, 2026-12-22 and 23):
  - 373 commits on `main` in 24 hours and at least 2,500 workflow runs.
  - Runner waits: deploy run 51067071664's `test-backend` jobs waited 98–105 minutes and the run took 145. `test (backend)` finished in p50 36 and p90 151 minutes over 300 runs, a median run taking 21.
  - In a 3-hour sample (459 jobs, 1,851 job-minutes): GitHub Code Quality 421 job-minutes (23%), `test (backend)` 415, `scripts (test)` about 21 minutes a job (1,307 s in one step), `test (bex CLI)` about 13, `gitops (render)` about 12 (w37/m1140's).
  - Each push to `main` runs every suite it touches to completion on purpose: the concurrency group is the run id (`backend-test.yml:170-176`, block-eden-mono w1/m26). This milestone keeps that.
- **Goal linkage:** the loop every parity milestone rides on: ship gates, CI, the deploy pin, then the live check. Every `pin must carry` gate on the board waits on a deploy run whose gates wait in this queue. Kept within `.pm/DO_NOT_DO.md` `#CI-RUNNERS`.
- **Expected outcome:** a red `main` shows within minutes, deploys stop losing an hour to queueing, and Code Quality's share of the runners is a recorded choice.
- **Why now:** about 40 parallel loops now fill the free runner pool at peak, and the largest consumer lives outside the repository, where nothing records it.
- **Render parity omitted:** CI configuration and scripts only, with no REST, GraphQL, MCP or dashboard surface.
- **Decision state:** Code Quality's setting is the user's call (t002); nothing changes it without the user's word.
