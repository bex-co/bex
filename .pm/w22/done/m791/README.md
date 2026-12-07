# w22 · m791 — A sandbox create answers 201 `creating` at once, as on Render, and the sandbox it started settles whatever the pull takes

**Worker:** worker22 **Goal:** `POST /v1/sandboxes`, GraphQL's create and MCP's create tool answer `201` with the sandbox in `creating` as soon as nothing can refuse it any more, however long its image takes to pull. Today the create waits for the pod inside the 28 s request budget, so a first pull of a large image answers `503` while the sandbox goes on to run, unbound from its group, unnamed, unrecorded and without its own network policy, and a retry makes a second one. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Pin what OpenSandbox shows while it creates, and write the asynchronous create into ADR104 and ADR042 D2 — **DONE** | 1h | — |
| [t002](done/t002.md) | The create answers `creating` once nothing can refuse it, and a `creating` record answers reads until OpenSandbox lists the sandbox — **DONE** | 2h30m | t001 |
| [t003](done/t003.md) | The create that goes on settles: running is bound, named, recorded and metered; a failure reads `errored`; a restart or a terminate mid-create is settled — **DONE** | 2h30m | t002 |
| [t004](done/t004.md) | Exec, files and the connect tokens wait for a `creating` sandbox, and the CLI's `--wait` and the SDKs' wait read `running` — **DONE** | 1h30m | t003 |
| [t005](done/t005.md) | Production: a create from an image whose pull takes longer than 28 s answers `201 creating` on REST, GraphQL and MCP — **DONE** | 1h30m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 45m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 1h | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, about 11h15m**.

## Definition of done

1. **The create answers at once.** On production, as the QA user in `bex-canary`, a create from an image no sandbox node has pulled, whose pull takes longer than 28 s, answers `201` with `status: creating` within 3 s on REST, GraphQL and MCP (t005). bex-api logs no `out of time` for it.
2. **The sandbox settles.** That sandbox then reads `running` on `GET /v1/sandboxes/{id}`, in its own group, with its name, its network policy and its record. `bex sandboxes create --image … --wait` reads `running` when the sandbox runs within the CLI's 60 s, and otherwise ends as Render's CLI does while a later `bex sandboxes get` reads `running`. It is metered from the moment it runs, as a sandbox whose create waited is today, not from the next 30 s poll.
3. **A failure after the 201 is a status, not a lost sandbox.** A create whose pod never becomes ready (an image that cannot start, the server's 300 s pod-ready timeout) reads `errored`, gives back its group slot and leaves nothing running. A terminate during the create ends it (Python SDK v1.10.0's canceled `create(wait=True)`). A create that a bex-api restart interrupts is settled by another replica.
4. **No duplicate on retry.** A client that retries after any answer the create gives does not leave an unbound or unnamed sandbox: every sandbox a create started is bound to the group the create named.
5. **Documented.** ADR104 records the create's answer and its states, ADR042 D2 no longer calls the create synchronous, and ADR018's sandbox create row reads ✅ with the production run.

## What triage found (2026-12-06, `/loopx w22`, at `d800d8b358`)

The note's premise holds.

- **Why the create is cut.** `withRequestBudget` (`lego/backend/internal/api/request_budget.go:66`) cancels every REST, GraphQL and MCP request at `core.RequestBudget` (28 s, `internal/core/http.go:312`). `budgetExempt` (`:42`) exempts only `GET /v1/logs/subscribe` and the exec stream. `Service.create` (`internal/sandbox/service.go:863`) admits the create (`admitCreate`, `:947`, a 7-minute lease), then `launch` → `createWithID` → `createResolved` blocks on `Client.Create` (`:1085`). That is OpenSandbox server 0.2.2's synchronous create, which waits up to `sandbox_create_timeout_seconds = 300` (`deploy/opensandbox/sandbox-cluster.toml:72`) under a 330 s client timeout (`client.go:146`). A cached image is ready inside the budget, so only a first pull of a large image on a node, or a slow node, is cut.
- **What a cut create leaves today** (the note's "not yet known"). `Client.Create` returns the request context's error, which is neither the pod-ready timeout nor a capacity or start failure, so:
  - `releaseFailedCreate` (`admission.go:329`) removes the sandbox's group binding. When it runs, it counts in the workspace's **default** group (`countSlots`, `admission.go:83`) and reads as a member of it (`withGroups`, `service.go:1785`), not of the group the create named. A retry admits a second sandbox, and both count.
  - `launch` deletes its name (`service.go:977`). `createWithID` deletes an allow-list sandbox's own Cilium policy (`:1015`), so such a sandbox runs under only its namespace's default deny and reaches none of its allowed domains. That fails closed, but the sandbox is useless.
  - `recordLive` and `recordCreated` (`:958`, `:959`) never run. There is no sandbox record, so it never reads `terminated` with its `terminatedAt` once it ends, and no `created` or `ready` lifecycle event.
  - `Meter.Observe` and `Meter.Label` (`:1107`, `:1108`) never run at create. `Meter.poll` (`meter.go:349`) observes every listed sandbox every 30 s (`MeterInterval`), so it is metered from the first poll that lists it, and its charge row has no `plan · image` label.
- **Render answers at once.** The pinned CLI (`render-oss/cli` `3b196c743abf`) describes `--wait` as "Wait until the sandbox is running, up to 60 seconds, instead of returning while it's still creating" (`cmd/sandboxcreate.go:234`), prints the create's `creating` once for both (`:250`), and polls `GetSandbox` from 250 ms, doubling to 2 s, for 60 s, failing early on a status that cannot lead to `running` (`pkg/sandbox/wait.go`).
- **Reads already have a fallback to build on.** `Get` answers from the sandbox's record when OpenSandbox no longer lists it (`orEnded`, `records.go:155`), and `TestACanceledSDKCreateEndsTheCreatingSandbox` (`sdk_compat_test.go:840`) already terminates a sandbox OpenSandbox lists as `Pending`. What does not exist is a sandbox bex has answered for that OpenSandbox does not list yet.
- **Exec does not wait for a creating sandbox.** `ensureRunning` (`idle.go:260`) waits for `suspending` and `resuming` (`:295`) but passes `creating` through (`default`), so an exec sent right after an at-once create would reach a pod that is not running. Today that cannot happen through the create, because it returns only once the pod runs.
- **Agent-session sandboxes keep their synchronous create.** `createAgentSandbox` (`service.go:1280`) calls `createResolved` from the session's own dispatch, which already repeats a create the server did not serve (ADR042 D2, w3-routine/m405). It is outside the request budget and outside this milestone.

## Implementation (t001–t004, 2026-12-05)

The design is [ADR104 § The create answers at once](../../../../docs/ADR104-sandbox-render-parity.md#the-create-answers-at-once-w22m791-2026-12-05); ADR042 D2 is amended and ADR018's row is ✅ after t005.

- **What OpenSandbox shows while it creates** (t001), read from `opensandbox_server` 0.2.2 and checked against w22/047's production run, not measured on a local stack (none runs a gVisor sandbox pool): the BatchSandbox exists, and is listed `Pending`, before the server starts waiting; the wait fails early only for an unschedulable pod; on its 300 s timeout the server deletes the workload and answers `504 KUBERNETES::POD_READY_TIMEOUT`; a create whose client left goes on.
- **The create** (t002, t003): everything that can refuse it runs in the request, then the record (`sandbox_records.creating_until`, migration 0371) is written and the answer is `201 creating`. OpenSandbox's create runs on, detached; the record answers reads until OpenSandbox lists the sandbox. The replica that started it, or any replica's idle sweep after a restart, settles it once (`SettleSandboxCreate`): slot, meter from that moment, charge label, `ready`. A failure terminates what OpenSandbox holds, reads `errored` and gives back the slot, name and policy. A terminate during the create ends it, and what the create makes afterwards is terminated.
- **Using it right away** (t004): exec, file transfers and the connect-token mints wait for a creating sandbox within the resume budget, then answer `503 SANDBOX_CREATING`, or `409 sandbox_not_running` when its create failed.
- **Kept synchronous:** agent-session creates, and a deployment without sandbox records.

## Decisions this milestone makes (report each in the result block's `decisions:`)

- Whether every create answers `creating`, as Render's CLI and SDK read it, or a create whose pod is ready within a short wait still answers `running` (t001 decides from Render's CLI and SDK and records it in ADR104).
- What a create that failed after its `201` reads, and for how long: `errored` in the list, or `terminated` with a failure (t003).

## Source + Goal linkage

- **Source:** promoted from [w22/050](../050.md) (found by [w22/047](../047.md) on production pin `03b4d9db9a16`, 2026-12-06): `bex sandboxes create --image <a continuumio/anaconda3:2024.10-1 build>` answered `503` after 28 s, the node pulled the image in 57.8 s, and the sandbox ran 65 s after the create.
- **Goal linkage:** Render parity for sandboxes (ADR104, ADR008 § Render parity first). Imported images are how a user brings an ML or agent toolchain to a sandbox, and they are the large ones.
- **Expected outcome:** a create never fails for a slow pull. The CLI, both SDKs and the MCP tool get a sandbox id at once and wait for it as on Render, and a retry no longer makes a second sandbox.
- **Why now:** w22/047 made imports of 1 GB+ images work (`625e0d7171`), so the create is now the step that fails for them. Every first create from such an image on each sandbox node answers `503`, and the sandbox it leaves behind is misplaced, unnamed and, with an allow-list, cut off.
- **Render parity task:** included. The create's answer and the statuses a sandbox reads are tenant-facing on REST, GraphQL, MCP, the CLI, both SDKs and the dashboard's sandbox list.
- **Related:** w3-routine/196 asks what a create answers for an image whose `WORKDIR` cannot be created ("an error, or a sandbox that never leaves `creating`"). After t003 it is an `errored` sandbox.

## Parked (2026-12-05)

t001–t004 shipped in `ed73063357`. t005 needs production to run them: when production's pin carries `ed73063357`, create sandboxes from an image no sandbox node has pulled, whose pull takes longer than 28 s, through REST, GraphQL, MCP and `bex sandboxes create --image … --wait` as the QA user in `bex-canary` (t005's steps), then t006–t009. The board line carries the gate in its checkable form.

## 解阻记录 2026-12-06（/unblock w22）

- **涉及 ID：** `w22/m791`（剩余 `t005`–`t009`）。
- **来源：** 复核证据（核查 `origin/main` `26f5f4ed24b9`；生产最新 pin 提交 `f8756baf95` 已 pin 至 `3709f51a9c45`，经 `git merge-base --is-ancestor ed73063357 3709f51a9c45` 验证已包含 `ed73063357`）。
- **路径与范围：** 原计划与 DoD 不变；对标 Render 沙箱创建立刻返回 `creating`、由 `--wait` / SDK 轮询等待的合同。
- **剩余条件：** 无人工闸门；已移回 `w22/m791/` 恢复待办。
- **worker 下一步：** 按 `t005` 在生产环境以 QA 用户在 `bex-canary` 对未预拉取、拉取超过 28 秒的大镜像通过 REST / GraphQL / MCP 和 `bex sandboxes create --image … --wait` 验证 3 秒内返回 `201 creating` 并最终进入 `running` 且计费/归属/策略正确，随后完成 `t006`–`t009`。

## Production check (t005, 2026-12-07)

Verified on production pin `3709f51a9c45` (`f8756baf95`, carrying `ed73063357`) as the QA user in `bex-canary` (`tea-daif693dqjvc73e7as3g`), inside a disposable non-default sandbox group `qa-20261207-m791` (`sbg-dcb3khfkpkcs738b0p0g`). Every image, sandbox and the disposable group were deleted afterwards (group `DELETE` → `204`, `GET` → `404`; `bex-canary` left with only `Default` and zero active sandboxes), the temporary API key was revoked (`401`) and the QA Kratos session was logged out.

| Surface | Uncached image | Create answer | Pod pull (`Pulled` event) | Settled `running` | Verified state |
| --- | --- | --- | --- | --- | --- |
| REST `POST /v1/sandboxes` | `docker.io/jupyter/scipy-notebook:x86_64-ubuntu-22.04` (1.32 GB) | `201 creating` in **1.072 s** | **43.539 s** (1,316,317,734 B) | 48.02 s (18 polls, 0 404s) | Group `sbg-dcb3khfkpkcs738b0p0g` (`lease_until` shortened at settle), name `qa-m791-rest`, Cilium `matchName: example.com`, `CREATED` + `READY`, `sandbox_meter_states` `usage_billed=t`, `resource_display_names` `1c-2g · sbb-dcb3nuvkpkcs738b0p6g`, 0 `out of time` |
| GraphQL `createSandbox` | `docker.io/continuumio/anaconda3:2023.07-1` (1.49 GB) | `200 creating` in **0.565 s** | **59.882 s** (1,490,677,094 B) | 64.12 s (27 polls, 0 404s) | Group `sbg-dcb3khfkpkcs738b0p0g` (`lease_until` shortened at settle), name `qa-m791-graphql2`, Cilium `matchName: example.com`, `CREATED` + `READY`, `sandbox_meter_states` `usage_billed=t`, `resource_display_names` `1c-2g · sbb-dcb42pqpic4c7385fl00`, 0 `out of time` (an earlier GraphQL create on `continuumio/anaconda3:2024.06-1`, 1.40 GB, pulled in 56.724 s and settled identically) |
| MCP `spawn_sandbox` | `docker.io/continuumio/anaconda3:2024.02-1` (1.38 GB) | `200 creating` in **1.543 s** (1,488 ms HTTP) | **55.348 s** (1,382,023,005 B) | 60.14 s (23 polls, 0 404s) | Group `sbg-dcb3khfkpkcs738b0p0g` (`lease_until` shortened at settle), name `qa-m791-mcp-slow`, Cilium `matchName: example.com`, `CREATED` + `READY`, `sandbox_meter_states` `usage_billed=t`, `resource_display_names` `1c-2g · sbb-dcb41pfkpkcs738b0r4g`, 0 `out of time` |
| CLI `bex sandboxes create --image … --wait` | `qa-m791-img1` (`continuumio/anaconda3:2024.06-1`) | printed `creating` then `running` + detail | — | exited 0 `running` | Verified `bex sandboxes list` and `bex sandboxes stop` |

## Render parity (t006, 2026-12-07)

Verified on production pin `3709f51a9c45` in `bex-canary` (all disposable resources deleted afterwards):

- **REST, GraphQL and MCP:** identical `creating` view across all three surfaces (GraphQL omits only the REST/MCP `default` alias on `networkPolicy` per schema); terminating mid-create left zero active sandboxes and `GET` read `terminated` with `terminatedAt`.
- **CLI (`bex` checkout build, pinned `render-oss/cli` `3b196c743abf`):** `sandboxes create` without `--wait` returned `creating` at once and `sandboxes list` tracked `creating` → `running`; `sandboxes create --wait` printed `creating` then `running`.
- **Render SDKs v1.13.0:** Python `render==1.13.0` (`create(wait=False)` → `creating` in 0.96 s → `wait_until_running` → `running`; `create(wait=True)` → `running` → `exec` → `terminate`) and TypeScript `@renderinc/sdk@1.13.0` (`create()` → `creating` in 0.91 s → `waitUntilRunning()` → `running` → `exec` → `terminate`) both matched Render.
- **Render agent template (unmodified):** `render-examples/claude-managed-agents-sandbox` (`b4b182b`, `@renderinc/sdk` 1.3.0) ran `createAndWait`, uploaded and ran `install-executor.sh` (exit 0, `ant version 2.1.0`), collected `/workspace/output/result.txt` (`m791-ok`) and terminated.
- **Dashboard (`https://dashboard.bex.co`):** watched live creates at 1280×800 and 390×844 in the group's Sandboxes list and drawer — `Creating` badge rendered in both list and drawer (with `Created` event visible) and auto-transitioned to `Running` without a reload (6.3 s at 1280 px, 5.7 s at 390 px), with zero console errors.
- Adjacent async-create edge cases (`w34-routine/522` and `w34-routine/523`) are already filed on the board; no new Render drift found.

## Done (2026-12-07, `/loopx w22`)

- **Shipped:** `ed73063357` (t001–t004) plus `resumePoll()` simplification (t007) and `Meter.Label` / failed-create name-cleanup assertions in `creating_test.go` (t008).
- **Verified:** production slow-pull check on pin `3709f51a9c45` across REST, GraphQL, MCP and CLI `--wait` (t005); Render parity across REST, GraphQL, MCP, CLI, both SDKs v1.13.0, Claude agent template and dashboard at 1280 px and 390 px (t006); 12 real-Postgres mutations caught in `creating_test.go` (t008); `docs/ADR104-sandbox-render-parity.md` and `docs/ADR018/render-operation-omissions.md` updated to ✅.
