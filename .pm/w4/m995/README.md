# w4 · m995 — A service on an empty repository says it has not been deployed and opens no failing deploy, as on Render

**Worker:** worker4 **Goal:** creating or deploying a service whose GitHub repository has no commits opens no doomed deploy: bex reports `isGithubRepoEmpty`, refuses the trigger with Render's sentence, and the Deploys and Events pages say the service (or cron job) has not been deployed (or run) because the repository is empty **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Reproduce on dev-4 what an empty repository does today | 30m | — |
| [t002](t002.md) | Backend: detect an empty repository, expose it and refuse the trigger | 1h30m | t001 |
| [t003](t003.md) | REST and MCP refuse it with the same sentence | 30m | t002 |
| [t004](t004.md) | Deploys and Events say why nothing deployed, and Manual Deploy shows Render's error | 1h | t002 |
| [t005](t005.md) | Walk it on dev-4 | 30m | t003, t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 15m | t007, t008 |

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
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first): a new user's first service is the path Render designed this state for, and bex has no counterpart; nothing in [ADR018 § deploys](../../../docs/ADR018/deploys.md) records a sign-off.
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
