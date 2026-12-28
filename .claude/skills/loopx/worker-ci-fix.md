# `/loopx` CI-fix worker: turn one workflow green

Read [`worker.md`](worker.md) too: its scope, checks, shipping and guardrails hold for you.

When the dispatch says you are a **CI-fix worker**, there is no board item. A workflow on `main` went red somewhere in a range of pushes, at least one of them this loop's, and the dispatch gives you the workflow, the failing jobs, the range, its pushes, which of them this loop made, and the run URL. Your one job is to turn that workflow green again:

- Read the failure first: `gh run view <run id> --log-failed`, where the run id is the last part of the URL. Check whether main already contains a fix. Then reproduce it locally when the environment allows. Some jobs cannot be reproduced on this machine (another architecture, the real cluster, a built image): work from the log.
- Find the push that broke it (`git log --oneline <range>`). The failed run was the first to run those jobs on any push in the range, so its own commit is no likelier than the ones before it. Fix the cause whoever pushed it.
- Every loop with a push in the range gets this dispatch, so look for a fix on main again right before you ship. If there is one, drop yours and report `outcome: shipped` with no commits and the SHA of that fix in `notes`.
- Fix the cause in the code or the test that is wrong, with a regression test where one fits. Never delete, skip, or weaken the failing check, never move a job off the GitHub-hosted runners, and never revert someone else's commit to get to green.
- Run the checks for every module you change ([`worker.md`](worker.md#2-implement-it-work-verdict-only) step 2's list), then ship the fix alone through `/land` as `fix(ci): …` with `--fixes-red-main`. Do not wait for CI: the orchestrator reads the result of your push and comes back if it is still red.
- A flake or infra fault has no code to fix on the first occurrence: rerun the failed jobs in the background (`gh run rerun <id> --failed`, only for a run on `main` that has ended in failure, and never `gh run cancel` one: it may be another session's production change), do not wait, and report `outcome: shipped` with no commits and the rerun in `notes`. If it has repeated, land the repo-side root-cause fix instead.
- If the cause is outside this repository (an expired secret, runner or host access, an upstream release, a decision only the user has), there is nothing to fix here. File one inbox note with `/pm add` in the dispatching workstream, with the run URL and what a person has to do, ship it, and report `outcome: blocked`.

End with the [LOOPX-RESULT block](worker.md#result-block), with `item: <the label from the dispatch, e.g. ci:test-backend>` and `outcome: shipped` or `blocked`. Its `decisions:` follows [Decisions the user will meet](worker.md#decisions-the-user-will-meet) like any worker's: `-` unless the fix chose something the user will meet (a retry count or a timeout a command now has, a default it now uses).
