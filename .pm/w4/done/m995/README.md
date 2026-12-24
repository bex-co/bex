# w4 · m995 — A service on an empty repository says it has not been deployed and opens no failing deploy, as on Render

**Worker:** worker4 **Goal:** creating or deploying a service whose GitHub repository has no commits opens no doomed deploy: bex reports `isGithubRepoEmpty`, refuses the trigger with Render's sentence, and the Deploys and Events pages say the service (or cron job) has not been deployed (or run) because the repository is empty **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Reproduce on dev-4 what an empty repository does today — **DONE** | 30m | — |
| [t002](done/t002.md) | Backend: detect an empty repository, expose it and refuse the trigger — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | REST and MCP refuse it with the same sentence — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Deploys and Events say why nothing deployed, and Manual Deploy shows Render's error — **DONE** | 1h | t002 |
| [t005](done/t005.md) | Walk it on dev-4 (walked on production) — **DONE** | 30m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 15m | t007, t008 |

9 tasks, 320m (5h20m).

## Definition of done

- A web service or cron job created from an empty GitHub repository opens no deploy; GraphQL `isGithubRepoEmpty` reads true; a trigger through the dashboard, REST, MCP or the hook is refused with the empty-repository message and opens nothing.
- The Deploys and Events pages show Render's notice (service and cron variants), and Manual Deploy shows Render's error, in eight locales.
- The first push to the repository deploys the service, and every point above has a test.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4` 2026-12-10, item 5 (deploys and rollbacks, as Render's [deploys](https://render.com/docs/deploys), [rollbacks](https://render.com/docs/rollbacks) and [deploy-hooks](https://render.com/docs/deploy-hooks) pages, the pinned OpenAPI `lego/backend/internal/api/openapi/render-public-api-1.json` and Render's public dashboard bundle (entry `index-srwP8GAU.js`, chunks `index-C1TLYQNg.js`, `DeployDetailsHeader-DeGwstbD.js`, `CancelReasonText-DEKCFOK-.js`, `ExternalImageSHA-4QQEhsef.js`, fetched signed out 2026-12-10) show; three read-only research agents, each claim re-checked by hand at `origin/main` `6c5f840845` and every citation below re-checked at `ce86b8fc05` before filing; deduplicated with `scripts/pm-search.py`), filed by `/pm` to w4 on the user's request.
  - Render: the notice, the Manual Deploy error and `isGithubRepoEmpty` are quoted in t002 and t004 from bundle chunks `index-C1TLYQNg.js`, `server-BObZbrTf.js` and `cronjob-C8t_DPZ1.js`.
  - bex: no field, notice or refusal names an empty repository, and `lookupCommit` ignores the resolve failure, so the deploy is expected to fail in its build (t001 confirms).
  - Not duplicated: no board item names an empty repository (`scripts/pm-search.py` "empty repo", "repository is empty", "isGithubRepoEmpty").
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): a new user's first service is the path Render designed this state for, and bex has no counterpart; nothing in [ADR018 § deploys](../../../../docs/ADR018/deploys.md) records a sign-off.
- **Expected outcome:** A user who creates a service before their first commit reads why nothing deployed and what to do, instead of a failed build.
- **Why now:** Creating a repository and a service before pushing is a common first step for new users. The confidence is medium because bex's current behavior has not been walked, which is why t001 comes first.
- **Render parity task:** included, because this milestone changes GraphQL, REST, MCP and dashboard behavior.

## Parked 2026-12-12

All nine tasks are implemented and verified locally (dashboard gate, CLI suite, api/deploys/apps/github/core tests, operator envtest) and sit on branch `loopx-w4-995` at a35db17b40, rebased on `origin/main` d190c24d6e. The push is blocked because `scripts/ship-gates.sh`'s real-dependency backend suite cannot start: Docker Desktop on the host has a read-only containerd store (`docker run` fails with `meta.db: read-only file system`). Nothing from the branch is on `origin/main`: the board still shows the milestone's tasks as todo.

## 解阻记录 2026-12-21（复核证据，非用户决定）

- **涉及：** w4/m995 全部任务。**核查版本：** `origin/main` `4d4882b52f`。
- **结论：** 原卡点已消失。宿主机的 Docker Desktop 29.7.2 能运行容器（`docker run --rm alpine:latest true` 退出码 0），containerd 只读的问题不再出现；真实依赖的后端套件本身尚未在此次复核中运行。
- **范围不变：** 实现仍在本地分支 `loopx-w4-995`（`a35db17b40`），未合入 `main`，落后 `origin/main` 1193 个提交。对标依据仍是上文记录的 Render 空仓库提示，无新的产品决定。
- **worker 下一步：** 把该分支 rebase 到最新 `origin/main` 并解决冲突（至少 `.pm/w4` 的 board 文件会冲突），复查实现仍符合现有代码，按 `/land` Step 5–6 跑门禁并推送，再逐条核对 DoD，满足后走 t009 收尾。
- **用户无需操作。**

## Outcome (2026-12-21)

The branch's work is on `main`, re-checked against today's code. What holds, each with a test:

- **Detection.** GitHub answers `409` "Git Repository is empty." to the commit list of a repository with no commits (checked against the live API 2026-12-21). `core.AppRepoEmpty` is the one check. A trigger and a create ask it only when no commit resolved, so GitHub's lagging REST answers never refuse a deploy of a commit that was just pushed. Hosts other than GitHub are not checked.
- **Create** opens no first deploy and stamps `app.bex.co/repo-empty`; the operator starts no build while it stands (Pending, `RepoEmpty`).
- **Trigger** is refused with `400 repo_empty` and Render's sentence on REST, the hook, MCP and GraphQL.
- **The first push** ends the wait, both on commit and under After CI Checks Pass.
- **Dashboard.** The Deploys, Events and cron Runs pages show the notice; Manual Deploy shows the error; eight locales.

Four gaps the branch had, found in the re-check and fixed before landing:

- Under After CI Checks Pass, the first push left the wait in place, so its deploy would never have built.
- A settings or environment save on a waiting service opened a deploy row nothing would ever build, and the first push would have waited behind it. The save is now held for the first deploy; a save that gives the service another source ends the wait.
- A Blueprint sync did the same.
- Resuming a suspended service on an empty repository was refused; it now resumes without a deploy.

## Gate

No live walk has run. t005 needs the GitHub scope below. The QA sign-in it also needs works from this checkout: `bash scripts/qa-login.sh` reads `muse.env` too, and w4/760 and w4/764 signed in with it (2026-12-23).

- A GitHub token with the `delete_repo` scope (`gh auth refresh -h github.com -s delete_repo`). The current token can create a repository but not delete it, and t001/t005 require a disposable one that is deleted.

dev-4 is no way round it: it needs the same disposable repository, and this checkout's kubeconfig no longer matches the shared cluster's certificate.

Production carries the change: its pin `ef22e67e8d9f` contains `b5e4b34a31`. Checked 2026-12-22, the `gh` token's scopes are `gist`, `read:org`, `repo` and `workflow`. With `delete_repo` added:

1. Create an empty public repository, and a Free web service from it in `bex-canary`. Expect no deploy, `isGithubRepoEmpty: true`, and the notice on Deploys and Events.
2. Manual Deploy, the deploy hook and REST `POST /v1/services/{id}/deploys` are each refused with the sentence and open nothing.
3. Create a cron job from the same repository and read its notice (a cron job has a monthly minimum charge; stay inside the $1 walk limit).
4. Push a first commit. Expect a deploy that goes live, and the notices gone. If the repository has no bex GitHub App installed, no push event arrives: install it, or use Manual Deploy and say so.
5. Delete the services and the repository, record the result here, then close with t009.

## 解阻记录 2026-12-23（复核证据，`/unblock w4`）

- **涉及：** w4/m995 的 t005、t009。**核查版本：** `origin/main` `15e7b6f0cf`。
- **结论：** 用户已补上 GitHub 权限；2026-12-23 复查，`gh` token 的 scope 含 `delete_repo`。QA 登录和生产版本也已满足，上文 Gate 全部解除。
- **worker 下一步：** 按上文 Gate 的五步在 `bex-canary` 实测；`delete_repo` 只用于删除本次创建的临时仓库。然后以 t009 关闭。
- **验收不变。**

## Live walk (2026-12-24, 02:24–02:31 UTC)

On production in `bex-canary`, pin `c021b2d71208` (carries `b5e4b34a31`). Fixtures: an empty public GitHub repository, a Free web service `srv-dcm85019qj3c73bdq73g` (disposable) and a Starter cron job `crn-dcm850est30c739qnotg` (disposable) created from it.

- **Create:** both answered `isGithubRepoEmpty: true` and had no deploy.
- **Refusals:** GraphQL `triggerDeploy`, REST `POST /v1/services/{id}/deploys`, the deploy hook and MCP `trigger_deploy` each refused both services with the empty-repository sentence (REST and the hook with `400`). The deploy lists stayed empty.
- **Dashboard (English):** the service notice shows on Deploys and Events, the cron notice on Deploys, Events and Runs. Manual Deploy and the cron job's Manual Build show the error and stay on the page.
- **First commit:** pushed 02:26:44. No push event reached bex: `bex-canary` has no GitHub connection for the repository's account, and none was added. Manual Deploy from the dashboard opened one deploy for each service on that commit. Both went live within 90 seconds, the web service answered `200`, and every notice was gone.
- **Not exercised live:** the automatic deploy on the first push. `TestFirstPushEndsTheEmptyRepositoryWait` (`lego/backend/internal/apps/create_repo_empty_test.go`) covers it. The other seven locales were not opened.
- **Found:** without a GitHub connection, `isGithubRepoEmpty` stayed true after the push, and while the first deploy was building, until that deploy went live: filed as w4/865.
- **Cleanup:** both services and the repository were deleted at 02:31 and answer `404`. Each service lived about 6 minutes. List price: at most $0.70 (the cron job's monthly minimum); the Free service costs nothing.
- Local branch `loopx-w4-995` (`a35db17b40`) was compared with `main`, which has everything on it in the same or a reworked form, and deleted.
