# w37 · m1143 — CI answers a push to main within minutes at peak, not up to 105 minutes later

**Worker:** worker37 **Goal:** a push to `main` gets its checks started within minutes at peak, and a deploy's gates stop waiting an hour or more for a runner, on the free hosted runners and with every push's own verdict kept. **Status:** blocked (t001 to t007 done; the after figures of 2026-12-25, 12-28 and 12-29 miss definition of done 1 to 3, see `## Park record 2026-12-30`; t009 re-reads three weekdays once w37/093 and w37/094 are settled, then t008)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | `scripts/ci-runner-load.py`: job-minutes and queue waits from the Actions API, with before figures — **DONE** | 1h | — |
| [t002](done/t002.md) | Price GitHub Code Quality on every push to main and put the choice to the user — **DONE** | 30m | t001 |
| [t003](done/t003.md) | `scripts (test)` from 22 to under 8 minutes a run — **DONE** | 1h | t001 |
| [t004](done/t004.md) | `test (bex CLI)`: stop re-running bex-api's tests and cut the OpenCode plugin's install — **DONE** | 1h | t001 |
| [t005](done/t005.md) | After figures over three weekdays — **DONE** | 30m | t002, t003, t004 |
| [t009](t009.md) | After figures again, over three weekdays after w37/093 and w37/094 | 30m | t005 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t003, t004 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t003, t004 |
| [t008](t008.md) | Closeout | 10m | t005, t006, t007, t009 |

Total: **9 tasks, about 5h25m**.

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

## Evidence

### Before (t001), 2026-12-21 to 23

`python3 -B scripts/ci-runner-load.py --since 2026-12-DD --until 2026-12-DD+1 --sample 4`, one UTC day each. A sample of 1 in 4 runs (all of deploy.yml's), job-minutes scaled by 4; the cache in `~/.cache/bex/ci-runner-load` makes a rerun cost only the run listing.

| UTC day | commits on `main` | pushes | runs | runner-hours | hours with p95 wait > 15 min | worst hour p95 / max | deploys that deployed: p50 / max, over 60 min |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Mon 12-21 | 293 | 258 | 2,617 | 308 | 10 of 24 | 113 / 115 min (11:00) | 51 / 74 min, 1 of 3 |
| Tue 12-22 | 428 | 381 | 3,752 | 444 | 15 of 24 | 101 / 105 min (13:00) | 87 / 155 min, 4 of 4 |
| Wed 12-23 | 424 | 369 | 3,426 | 251 | 8 of 21 | 78 / 83 min (08:00) | 29 / 68 min, 1 of 4 |

Job-minutes by workflow (share of the day):

| workflow | 12-21 | 12-22 | 12-23 |
| --- | --- | --- | --- |
| Code Quality: Push on main | 4,553 (25%) | 8,850 (33%) | 2,391 (16%) |
| test (backend) | 3,302 | 3,473 | 2,226 |
| test (dashboard) | 2,742 | 2,946 | 2,299 |
| test (operator) | 1,449 | 2,912 | 1,257 |
| scripts (test) | 1,581 (72 jobs) | 2,208 (100) | 1,215 (100) |
| gitops (render) | 1,623 | 1,649 | 905 |
| test (bex CLI) | 625 (44 jobs) | 1,114 (76) | 972 (72) |

- 12-23 differs: from 09:12Z, `5b75e5de88` (a direct commit on `main`, not this milestone) batches the backend, operator and dashboard suites on a push to `main` while their last pass there is under 30 minutes old, and runs `scripts/run_tests.py` four tests at a time. Hours 19 to 21 UTC held almost no runs.
- Point 4 of the definition of done predates `5b75e5de88`: since it, a batched push's own verdict for those three suites comes from the next run in full or from deploy.yml's call on the commit it ships. This milestone changes no workflow's concurrency or batching.
- The API's rate limit is the token user's, shared with every loop: a read on 2026-12-23 was refused while `rate_limit` still showed 4,994 calls left. The script keeps `--reserve` calls and stops at the first rate-limit answer.

### GitHub Code Quality (t002)

- **What it is:** a repository setting (Settings → Code quality), not a workflow: CodeQL's quality queries, as the dynamic workflow `dynamic/github-code-quality/codeql`, on `ubuntu-latest`. It holds the same free hosted pool and the organization's concurrent-job limit as every bex job.
- **What it costs:** about one run per push to `main` (240 runs for 258 pushes on 12-21), three jobs a run, about 20 job-minutes a push: `Analyze (go)` 9.5 min on average (48%), `Analyze (javascript-typescript)` 6.0 (30%), `Analyze (python)` 4.4 (22%), over 214 sampled runs. Its share of all runner time: 25%, 33% and 16% on 12-21 to 23, the largest single consumer on the first two.
- **What it can be set to** ([docs](https://docs.github.com/en/code-security/how-tos/maintain-quality-code/enable-code-quality)): on or off; each language's analysis on or off (clear its check box); the standard runner or a labeled one. The docs offer no pull-request-only or schedule-only trigger, and document no REST API for these settings. A labeled runner means a self-hosted or a paid larger runner, which `#CI-RUNNERS` rules out.
- **The options:**
  - **Off:** frees all of it, a quarter to a third of the runner time on a busy day. Nothing on the board, in `docs/` or in CI reads its findings; `go lint`, `govulncheck`, the dashboard's eslint and the ship gates keep checking the code.
  - **On without Go:** frees about half of it (the 9.5-minute Go analysis) and keeps the JavaScript/TypeScript and Python findings.
  - **As it is:** frees nothing.
- **Recommendation:** off, since nobody reads its findings and it is the largest single user of the runners. If its findings are wanted, on without Go.
- **The user's choice:** off, on 2026-12-25 (`/unblock w37` D1, `## 解阻记录 2026-12-25`).
- **The setting, 2026-12-26:** off already, and no call was needed. `GET repos/bex-co/bex/code-quality/setup` reads `state: not-configured` (`PATCH` on that path, with `state`, is the API's switch). The last `Code Quality: Push on main` run was created at 2026-12-23T07:44:59Z: the six created from 07:40Z ran an hour later and failed at upload with `Code quality is not enabled for this repository`, and none has run since, over the 1,227 commits `main` took up to 2026-12-26T06:30Z. Who switched it off is not recorded: the organization audit log needs GitHub Enterprise Cloud, and no commit or board item says.
- **Before and after:** 4,553, 8,850 and 2,391 job-minutes on 12-21, 12-22 and 12-23 (25%, 33% and 16%, the last only until 07:45Z); 0 of 3,463 runs and 0 job-minutes on 12-25.

### scripts (test) and test (bex CLI) (t003, t004)

Before, on `main` after `5b75e5de88` (runs 51487032385 to 51496409325, 2026-12-24 UTC): `scripts (test)` took 7.3 to 10.5 minutes a job, its `Script tests` step 328 to 473 s with 4 tests at a time on the runner's 4 cores. Its two slowest tests were each the step's long pole: `clusterapi-validate.test.sh` 327–473 s and `ship-gates.test.sh` 291–463 s. `test (bex CLI)` took 11.8 to 15.1 minutes: the OpenCode plugin's step 167–392 s, the device-flow adapter step 178–250 s, `test the official Render CLI's psql and pgcli` 78 s.

What changed, and why each was slow:

- **`clusterapi-validate.test.sh`:** its gVisor tamper case slept 150 s. The bootstrap command has passed `wget -T 60` since `b99972a254`; the test's stub `wget` took the `-T` for a file, copied nothing, and the command slept through its five retries, then failed for want of a file rather than on the digest. The stub now takes the flags, and the case also fails if the tampered file never arrived. Its 71 validator runs now run four at a time, and the validator reads each DaemonSet's pool and requests and each pool's capacity hints once a run, not once per pool or per tier (303 yq starts to 230, same output). Locally 343 s to 58 s.
- **`ship-gates.test.sh`:** 22 of its gate runs use the real checkout, and each spent 2 s in `ci_test_inputs.py --affected` on an empty change list and 1.4 s in `script_callers.py --base` with no script added. Both now answer at once in that case. A gate run there went from 5.7 s to about 2 s.
- **`alerting-heartbeat.test.sh`:** its leak check ran a machine-wide `pgrep -f '^sleep 300$'`, and its `pkill` ended other tests' stubs: it failed once beside them here. It now checks only the port-forward stubs it started.
- **The step itself:** `scripts/run_tests.py --shard K/N` splits the tests by their recorded seconds, and scripts.yml runs half in `test` and half in a new job `test-2` beside it, since the step is CPU-bound on the runner's four cores. `test-2` takes shard 1, which holds `ship-gates.test.sh`, since `test` runs its checks first. The production shellcheck runs four file lists at a time (50–80 s before), and its pin moved to the workflow's `env` for both jobs. Locally, before the shards were reweighted, one shard took 118 s and the other 275 s (on a host at load 20 to 28).
- **`test (bex CLI)`:** the device-flow step runs `./internal/cliauth` and only `./internal/api`'s `TestRenderCLI*` tests (163 of its 235 s were the package's other 1,000-odd tests, which test (backend) runs on every push that changes a file they read). The PTY runner now answers a terminal's cursor-position query: the Render CLI's TUI asks one at start and waited termenv's 5-second timeout without an answer, 5 s on every one of the pgcli suite's runs (72 s to 7 s locally). The OpenCode integration test sets `npm_config_audit=false` (OpenCode's built-in npm audited `@opencode-ai/plugin` for 40 s or more of CPU per config directory) and waits for OpenCode's `listening` line before its first request (one sent earlier went unanswered until its 240 s timeout). Locally 86–336 s to 5 s, every check passing, and a plugin without `bex_validate_blueprint` still failing it.

### After (t005)

The window is the weekdays wholly after all three changes: Code Quality off from 2026-12-23T07:45Z, t003 and t004 on `main` from 2026-12-24T05:13Z. So Fri 12-25, Mon 12-28 and Tue 12-29 UTC, read the same way as the before figures (`--sample 4`).

| UTC day | commits on `main` | pushes | runs | runner-hours | hours with p95 wait > 15 min | worst hour p95 / max | deploys that deployed: p50 / max, over 60 min |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Fri 12-25 | 410 | 373 | 3,463 | 166 | 0 of 24 | 3.5 / 4.8 min (00:00) | 29 / 54 min, 0 of 4 |
| Mon 12-28 | 466 | 395 | 4,027 | 221 | 2 of 24 | 50.5 / 52.0 min (12:00) | 38 / 67 min, 1 of 4 |
| Tue 12-29 | 481 | 429 | 4,578 | 261 | 2 of 24 | 25.9 / 26.0 min (11:00) | 31 / 33 min, 0 of 3 |

Job-minutes by workflow on 12-25 (share of the day): `Code Quality: Push on main` 0; `scripts (test)` 1,825 (18%, 328 jobs: two jobs a run now, so fewer minutes of wall time and more job-minutes); `test (operator)` 1,245; `go lint` 1,133 (11%); `gitops (render)` 1,117; `test (backend)` 893; `test (dashboard)` 805; `test (bex CLI)` 584 (120 jobs). The longest runner wait of the day was 5.3 minutes (01:00).

Job-minutes by workflow on 12-28: `Code Quality: Push on main` 0; `gitops (render)` 1,872 (14%); `scripts (test)` 1,843 (14%, 256 jobs); `common Bookworm native image (build + verify)` 1,097; `deploy (bex via Argo)` 1,096; `go lint` 992; `test (dashboard)` 899; `test (operator)` 829; `test (backend)` 807; `test (bex CLI)` 735 (208 jobs, `cli` and `race`). The hours over 15 minutes were 12:00 (p95 50.5) and 13:00 (35.2); the longest wait was 52.0 minutes (12:00).

Job-minutes by workflow on 12-29: `Code Quality: Push on main` 0; `gitops (render)` 2,389 (15%); `scripts (test)` 2,333 (15%, 320 jobs); `go lint` 2,204 (14%); `test (backend)` 1,823; `test (operator)` 1,650; `test (bex CLI)` 931 (256 jobs); `deploy (bex via Argo)` 754; `test (dashboard)` 492. The hours over 15 minutes were 09:00 (p95 21.0) and 11:00 (25.9), with 10:00 at 13.7; the longest wait was 31.7 minutes (09:00).

Job durations on `main` on 12-25, from the sampled runs' jobs (1 in 4; test counts below):

- `scripts (test)` `test`: p50 4.7, p95 5.2, max 5.3 minutes over 40 jobs.
- `scripts (test)` `test-2`: p50 6.8, p95 7.5, max 10.9 minutes over 40 jobs. Only one went over 8: run 51739241944 at 06:25Z, 10.9 minutes, a pass. Seven more took 7.1 to 7.6.
- `test (bex CLI)` `cli`: p50 5.0, p95 5.3, max 5.3 minutes over 29 jobs.

Job durations on 12-28, read the same way:

- `scripts (test)` `test`: p50 7.5, p95 8.5, max 8.6 minutes over 29 jobs. Seven went over 8 (8.1 to 8.6), all passes.
- `scripts (test)` `test-2`: p50 7.2, p95 10.4, max 10.7 minutes over 29 jobs. Six went over 8, four of them from 00:20Z to 05:10Z (9.7 to 10.7).
- `test (bex CLI)` `cli`: p50 4.6, p95 5.0, max 5.1 minutes over 23 jobs.

Job durations on 12-29:

- `scripts (test)` `test`: p50 7.9, p95 8.6, max 8.6 minutes over 33 jobs. Fifteen went over 8 (8.0 to 8.6), all passes.
- `scripts (test)` `test-2`: p50 7.0, p95 7.9, max 8.0 minutes over 33 jobs; one took 8.0.
- `test (bex CLI)` `cli`: p50 4.7, p95 5.1, max 8.3 minutes over 25 jobs. Only run 52577644016 (17:42Z) went over 7.

Test counts, from `run-tests: N passed` in each shard's log. The two shards' sum equals what `scripts/run_tests.py` selects at that commit, so every test ran in exactly one:

- 12-25, run 51787621075 (`c1f92777d8`): 72 in `test` and 61 in `test-2`, 133 in all (126 on 12-23).
- 12-28, run 52229235072 (`f5106e219c`): 78 and 67, 145 in all.
- 12-29, run 52560513784 (`cba5b8d06a`): 95 and 80, 175 in all.
- The `Script tests` step took 137, 374 and 301 s in `test` in those runs, and 375, 617 and 450 s in `test-2`. On 12-29 its longest tests were `ship-gates.checks.test.sh` 415 s, `clusterapi-validate.test.sh` 390 s and `ship-gates.test.sh` 368 s in `test-2`, and `ship-gates.suites.test.sh` 266 s and `test_loopx_guard.py` 192 s in `test`. `scripts/run_tests.py`'s `SLOWEST` records 150 s for each of the three ship-gates files and 220 s for `clusterapi-validate.test.sh`.
- `test`'s `Production script shellcheck` step took 134 to 137 s in three 12-29 runs, against 19 to 21 s on 12-25 and at 05:08Z on 12-28. `a1c012c0f1` (2026-12-28T08:18Z) made it read every tracked shell script.

### What held the runners in the hours that missed (t005 step 3)

- bex-co is on GitHub's Free plan (`gh api orgs/bex-co`: `plan.name` `free`). Its standard hosted runners take 20 jobs at once, 5 of them macOS ([limits](https://docs.github.com/en/actions/reference/limits)), across the organization's repositories.
- In each window that missed, other bex-co repositories held most of the 20. These figures are 10-minute averages over every job of their runs, not a sample:
  - 12-28 12:00 to 13:50Z: `bex-co/bex-security` ran 5 to 19 jobs at once (17 to 19 from 12:20 to 12:50Z), from Linux, Windows and macOS matrices, with up to 206 of those repositories' jobs queued. bex's sampled jobs show almost none running from 12:20 to 13:10Z while its own were queued.
  - 12-28 00:00 to 01:40Z, under the target at p95 (13.0 and 14.5), but the hours of the slow deploy: `bex-security` ran 4 to 12 jobs and `bex-co/beancount-io` up to 9. Deploy run 52198871154's `test-operator / gate`, a job of seconds, waited 30.0 minutes from 01:13Z, and the run took 67.
  - 12-29 09:20 to 10:10Z and 11:10 to 11:50Z: `bex-security` ran 4 to 14 jobs and `beancount-io` up to 7, beside bex's own busiest minutes (`test (operator)`, `test (backend)` and `go lint` from 09:00Z).
  - 12-25, the day with no miss: `bex-security` started 20 runs, about 42 run-minutes, against 70 runs and about 1,491 run-minutes on 12-28 and 28 runs and about 432 on 12-29.
- So the waits that miss come from the organization's 20-job limit, which bex shares, more than from bex's own load. bex's own runner time was 221 and 261 hours a day, against 308, 444 and 251 before.

### Decision record, 2026-12-23 (w37/m1143 worker)

- t001, t003, t004, t006 and t007 are done. Their on-`main` durations are t005's to read, with the after figures.
- t002 is the gate: the user picks Code Quality's setting (off, on without Go, or as it is) and sets it in the repository's settings, or says which and a worker records it. No setting was changed.
- t005 then reads three weekdays after that setting holds, with `scripts/ci-runner-load.py` as above, and records the figures beside these.


## 解阻记录 2026-12-25（用户决定，`/unblock w37` D1）

- **涉及：** w37/m1143/t002、w37/m1143/t005。**来源：** 用户决定。**核查版本：** `origin/main` `563c16e43b`。
- **采用：** 关闭 GitHub Code Quality 对 push 到 `main` 的分析（t002 列出的三个选项中的「关闭」，即推荐项）。
- **理由：** 据 § Evidence，它在 2026-12-21、22、23 分别占全部 runner 时间的 25%、33%、16%（约每次 push 20 job-minutes），让测试排队、红 `main` 迟迟才显出来；bex 直接 push `main`、不走 PR，board 上也没有人读它的发现。对标：这是纯 CI 设置，没有客户可见的行为，render.com 不适用。
- **用户接受的取舍：** 不再看到 Code Quality 的发现；以后需要时可以再开启。
- **谁来做：** worker 用 `gh` 关闭这项仓库设置。如果 GitHub 的 API 不提供这个开关，worker 不要绕路，停回 `blocked/`，写一张行动卡：用户在仓库 Settings → Code quality 关掉对 `main` 的分析，完成标志同下。
- **完成标志：** 此后 push 到 `main` 不再出现 `Code Quality: Push on main` 的运行（`gh run list` 或 Actions 页面可查）。
- **worker 下一步：** t002 按此关闭，并在 README 记下关闭的时间和前后对照；t005 从关闭之后的三个工作日读 `scripts/ci-runner-load.py` 的数据；然后 t008 收尾。

## Park record 2026-12-26 (w37/m1143 worker)

- **t002 done, as already met.** GitHub's API has the switch (`PATCH repos/{owner}/{repo}/code-quality/setup` with `state: not-configured`), and it already reads off: see `### GitHub Code Quality (t002)`. The completion signal holds: no `Code Quality: Push on main` run since 2026-12-23T07:44:59Z. Nothing was changed.
- **t005 waits for its last two days.** Its window is Fri 2026-12-25, Mon 2026-12-28 and Tue 2026-12-29 UTC; 12-25's figures are in `### After (t005)`. The gate is `date gate: 2026-12-30T03:00Z`, three hours after the window so its last runs have finished. Then a worker runs `python3 -B scripts/ci-runner-load.py --since 2026-12-DD --until 2026-12-DD+1 --sample 4` for 12-28 and 12-29, reads the three days' job durations and test counts (t005 step 4), fills the table, and closes with t008 if the definition of done holds.

## Park record 2026-12-30 (w37/m1143 worker)

- **Gate checked:** `date gate: 2026-12-30T03:00Z` had passed when this was read, from 05:07Z on `origin/main` `29ac742ede`. t005 read 12-28 and 12-29 with `python3 -B scripts/ci-runner-load.py --since 2026-12-DD --until 2026-12-DD+1 --sample 4`, keeping its default `--reserve 1500` (the token had over 4,900 calls left throughout). The job durations come from the sampled runs' jobs, and the test counts from six job logs. All of it is in `### After (t005)`.
- **The definition of done against the three days:**
  1. **Misses.** 2 of 24 hours went over 15 minutes at p95 on 12-28 (12:00 at 50.5, 13:00 at 35.2: 35.5 and 20.2 minutes over) and on 12-29 (09:00 at 21.0, 11:00 at 25.9: 6.0 and 10.9 over). None did on 12-25. The commit rate held: 410, 466 and 481 a day, against 293 to 428 before.
  2. **Misses on 12-28, by 7 minutes:** deploy run 52198871154 took 67. 12-25 and 12-29 hold, at 54 and 33 minutes at most.
  3. **`test (bex CLI)` holds:** p95 5.0 to 5.3 each day, and one sampled job of 77 took 8.3 (12-29). **`scripts (test)` misses:** `test` ran p95 8.5 on 12-28 and 8.6 on 12-29 (0.5 and 0.6 over 8; 7 of 29 and 15 of 33 jobs over), and `test-2` p95 10.4 on 12-28 (2.4 over). Every selected test still ran in exactly one shard, but the suite grew from 133 tests to 175 in four days.
  4. **Holds:** no workflow's concurrency or batching changed, and `scripts/github-actions-validate.sh` keeps every job on `ubuntu-24.04-arm` or `ubuntu-latest`.
  5. **Holds:** `Code Quality: Push on main` used 0 job-minutes on all three days, and its cost is in `### GitHub Code Quality (t002)`.
  6. **Holds:** `scripts/ci-runner-load.py` with `scripts/test_ci_runner_load.py`.
- **t005 is done.** Its figures are recorded, and the next cuts of its step 3 are filed:
  - [w37/093](../../blocked/093.md), for points 1 and 2: bex-co's other repositories hold up to 19 of the Free plan's 20 hosted jobs at once. The worker prices the ways out and puts the choice to the user.
  - [w37/094](../../done/094.md), for point 3: bring `scripts (test)` back under 8 minutes with its 175 tests.
- **t009 is added:** once w37/093's choice is carried out and w37/094 is on `main`, it reads three weekdays again, and t008 closes the milestone if the definition of done holds. No point of the definition of done changes.
- **Gate:** the user settles w37/093 (`/unblock w37`) and it is carried out, and w37/094 ships. The worker that lands the later of the two writes t009's window here and sets this item's gate to a `date gate:` three hours after the window's third weekday.
