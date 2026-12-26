# w37 · m1143 — CI answers a push to main within minutes at peak, not up to 105 minutes later

**Worker:** worker37 **Goal:** a push to `main` gets its checks started within minutes at peak, and a deploy's gates stop waiting an hour or more for a runner, on the free hosted runners and with every push's own verdict kept. **Status:** blocked (t001 to t004, t006, t007 done; Code Quality has been off since 2026-12-23T07:45Z, as the user chose on 2026-12-25; t005 reads 2026-12-25, 12-28 and 12-29 once they are over, the first already in `### After (t005)`, then t008)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | `scripts/ci-runner-load.py`: job-minutes and queue waits from the Actions API, with before figures — **DONE** | 1h | — |
| [t002](done/t002.md) | Price GitHub Code Quality on every push to main and put the choice to the user — **DONE** | 30m | t001 |
| [t003](done/t003.md) | `scripts (test)` from 22 to under 8 minutes a run — **DONE** | 1h | t001 |
| [t004](done/t004.md) | `test (bex CLI)`: stop re-running bex-api's tests and cut the OpenCode plugin's install — **DONE** | 1h | t001 |
| [t005](t005.md) | After figures over three weekdays | 30m | t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t003, t004 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t003, t004 |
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
| Mon 12-28 | not read yet | | | | | | |
| Tue 12-29 | not read yet | | | | | | |

Job-minutes by workflow on 12-25 (share of the day): `Code Quality: Push on main` 0; `scripts (test)` 1,825 (18%, 328 jobs: two jobs a run now, so fewer minutes of wall time and more job-minutes); `test (operator)` 1,245; `go lint` 1,133 (11%); `gitops (render)` 1,117; `test (backend)` 893; `test (dashboard)` 805; `test (bex CLI)` 584 (120 jobs). The longest runner wait of the day was 5.3 minutes (01:00).

Job durations on `main` on 12-25, from the sampled runs' jobs (1 in 4; test counts not read yet):

- `scripts (test)` `test`: p50 4.7, p95 5.2, max 5.3 minutes over 40 jobs.
- `scripts (test)` `test-2`: p50 6.8, p95 7.5, max 10.9 minutes over 40 jobs. Only one went over 8: run 51739241944 at 06:25Z, 10.9 minutes, a pass. Seven more took 7.1 to 7.6.
- `test (bex CLI)` `cli`: p50 5.0, p95 5.3, max 5.3 minutes over 29 jobs.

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
