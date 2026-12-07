# w3-routine · m749 — A running sandbox command can be stopped without terminating the sandbox, and the dashboard suspends sandboxes, as Render's API and dashboard do

**Worker:** worker3 **Goal:** Render's `POST /v1/sandboxes/{sandboxId}/execs/{execId}/stop` works on bex, with the same verb on GraphQL and MCP, and the sandbox group's Sandboxes page offers Suspend where Render's does. **Status:** done (2026-12-04: the production walk held on pin `04a6aac342e2`, § Production walk results, and t008 closed the milestone; t001–t007 shipped in `da778a7511`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | REST `POST /v1/sandboxes/{sandboxId}/execs/{execId}/stop`: 204, idempotent once the command has finished, file transfers refused — **DONE** | 90m | — |
| [t002](done/t002.md) | The same verb on GraphQL and MCP, as bex extensions, with the permissions and audit of running a command — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Dashboard: Suspend on the sandbox group's Sandboxes page, from the selection bar, a row's menu and the drawer, with Render's confirmation — **DONE** | 75m | — |
| [t004](done/t004.md) | Ledgers: the exec stop operation and the dashboard Suspend rows read matched; ADR104 and ADR018 record what shipped — **DONE** | 30m | t002, t003 |
| [t005](done/t005.md) | Render parity — stopping a command on REST, GraphQL and MCP, and Suspend in the dashboard, against Render's API reference and bundle — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 15m | t006, t007 |

## Definition of done

1. On a live bex (dev-3 with its sandbox leg, or production once the pin carries this), `sleep 600` started in a sandbox is stopped through REST: the answer is 204, the execution reads ended, and the sandbox still reads `running` and runs a new command.
2. Stopping the same execution again answers 204; a file-transfer execution answers 400 with a named code; an execution in another workspace answers 404. GraphQL `stopSandboxExecution` and MCP `stop_sandbox_execution` answer the same in each case.
3. In the dashboard, selecting two running sandboxes and choosing Suspend shows the confirmation, and both rows read `suspended` afterwards; the row menu and the drawer offer Suspend sandbox; a member who may not suspend sees none of the three.
4. `docs/ADR018/render-operation-omissions.md`, `docs/render-artifacts/dashboard-operations.md` and ADR104 record both as shipped, with what is unverified against Render.

## Results (2026-12-03)

Each task file has its own result. In short:

- **The stop verb (t001, t002).** `sandbox.StopExecution` behind REST `POST /v1/sandboxes/{id}/execs/{execId}/stop` (204), GraphQL `stopSandboxExecution` and MCP `stop_sandbox_execution`. bex-api runs a script in the sandbox, over the hop the command registry's probe uses, that sends SIGTERM once to every process of the command's group but its wrapper and SIGKILL to what is left after 5 seconds; the wrapper logs the exit, so the record and the client's stream read the status the command reported. Design and what is unverified against Render: [ADR104 D2 § How a command is stopped](../../../../docs/ADR104-sandbox-render-parity.md#d2--lifecycle-timeouts-and-suspension).
- **The dashboard (t003).** Suspend on the selection bar, in a new row menu and in the drawer, for a caller with `can_operate`, through one confirmation in eight languages whose second sentence says what bex keeps. Reading and choices: [sandbox-groups.md § Suspend from the dashboard](../../../../docs/render-artifacts/sandbox-groups.md#suspend-from-the-dashboard-bundle-read-2026-12-02-w3-routinem749).
- **Ledgers (t004).** ADR018's stop row and a new "Suspend from the dashboard" row, the two dashboard-operations rows `matched`, the MCP inventory at 295 tools, and the SDK's ports label corrected in ADR104, ADR018 and the CLI checklist to its three readings (none at the v1.12.0 tags, "Alpha" on `main` from 2026-12-03T01:42Z, "Private alpha" from 20:35Z).
- **Where it ran.** The Go suites and lint; the stop script against real processes in Linux containers under dash and busybox ash, and by hand in a `debian:12` container started as an exec is; the dashboard in a browser against the offline stub at 1280 and 390 px. dev-3 has no sandbox leg (dev-9 holds it, as the notes below expected), so nothing ran against a real sandbox.
- **Follow-ups filed:** `w3-routine/189` (Render SDK v1.13.0, released the same day) and `w3-routine/190` (Render's dashboard bundle of the same day: five operations with no row, one gone).

### Definition of done

| # | State | Evidence |
| --- | --- | --- |
| 1 | Holds on production (2026-12-04). | Walk steps 1 and 2 (§ Production walk results), on a gVisor node: 204, the attached command's exit 143, the record's `stoppedAt` and `exitCode: 143`, the sandbox `running`, and `echo ok` exiting 0. Off a live sandbox it is covered by `TestStopExecutionEndsARunningCommandAndLeavesTheSandboxRunning` and by the script tests on real processes. |
| 2 | Holds in tests, and on production (2026-12-04) for every case but the other workspace's caller; REST carries no code for the file transfer. | `TestStopExecutionAgreesAcrossRESTGraphQLMCP`, `TestStopExecutionOfAFinishedCommandChangesNothing`, `TestStopExecutionAnswersTheReadsNotFound`, `TestRenderConformanceSandboxes`. A second stop answers 204. A file transfer answers 400 with Render's sentence; `SANDBOX_EXECUTION_NOT_STOPPABLE` is on GraphQL and MCP, and REST carries `id: bad_request` with no `code`, because codes outside Render's vocabulary stay off Render's operations (w8-routine/411; t001). Another workspace's execution answers 404. On production (walk steps 2 to 4) the second stop answered 204 and the file transfer 400 on each surface, and another sandbox's execution, an unknown execution and an unknown sandbox answered 404. The walk had one workspace's credential: under another bex workspace's id it was refused before the lookup (403 `forbidden`), so the 404 for a member of another workspace rests on `TestStopExecutionAnswersTheReadsNotFound`. |
| 3 | Holds on production (2026-12-04) for a member who may suspend; the member who may not is held by the page tests. | Walk step 5: two running sandboxes selected, the confirmation, both rows Suspending then Suspended; then Suspend sandbox from the row menu and from the drawer of a resumed sandbox. The QA user administers `bex-canary`, so a member without `can_operate` was not walked: the page tests cover it seeing none of the three (t003). Each suspend from the page went through. The suspend itself, on every surface, can be accepted and lost on a sandbox that was resumed before: this walk's own REST suspends found it, and [`w3-routine/194`](../../done/194.md) holds it. |
| 4 | Holds. | t004. Each row lists what is unverified against Render. |

### Production walk (the plan, as parked on 2026-12-03)

Once production's pin carries `da778a7511`, in `bex-canary` (the QA user's workspace), with sandboxes created for the walk (disposable) and terminated after it:

1. Start `sleep 600` with `bex sandboxes exec` and leave it attached. `POST /v1/sandboxes/{id}/execs/{execId}/stop` answers 204; the attached command ends with exit 143; `GET …/execs/{execId}` reads `stoppedAt` and `exitCode: 143`; the sandbox reads `running`; `echo ok` runs in it.
2. Stop the same execution again: 204. Stop a `sh -c 'trap "" TERM; sleep 600'`: 204 after about 5 seconds, `exitCode: 137`. Stop one started in the background of a shell (`sleep 600 & sleep 600 & wait`): no `sleep` is left (`pgrep sleep` in a new command prints nothing).
3. Upload a file and stop its execution: 400 with Render's sentence. Stop an execution id of another sandbox, and one the sandbox does not hold: 404.
4. The same running, finished and file-transfer cases through GraphQL `stopSandboxExecution` and MCP `stop_sandbox_execution`.
5. In the dashboard as the QA user: create a second disposable sandbox, select both, Suspend, confirm; both rows read Suspended. Resume one with an exec and suspend it from its row's menu, and again from its drawer.
6. Record the results here, tick items 1 and 3, and close with t008.

### Gate cleared (2026-12-04)

- **2026-12-04, `/loopx w3-routine` (verified evidence, no user decision):** the gate, pin must carry `da778a7511`, holds. The newest pin on `origin/main` is `3771e9ce75` `chore(deploy): pin platform images to 04a6aac342e2`, and `git merge-base --is-ancestor da778a7511 04a6aac342e2` exits 0. Production runs it: the stop route answered 204, MCP listed 295 tools with `stop_sandbox_execution`, and the dashboard showed Suspend. No gate remains, so the walk followed. Affects t008.

### Production walk results (2026-12-04, 03:36 to 03:58Z, pin `04a6aac342e2`)

The first run on real sandboxes and on gVisor. Every step of the plan held.

**Setup.** `bex-canary`, as the QA user (`scripts/qa-login.sh`), with an API key minted for the run and revoked after it (`scripts/qa-mcp.py mint-key`, which also sent the REST, GraphQL and MCP calls). The `bex` CLI was built from the checkout, because the installed v0.2.1 predates `BEX_API_KEY`. Two sandboxes, `qa-20261204-m749-a` and `qa-20261204-m749-b` (disposable; 1c-2g, base image, Default group, Frankfurt), were created for the walk and terminated after it; the workspace lists no sandbox afterwards.

| Step | Result |
| --- | --- |
| 1 | `bex sandboxes exec <a> -- sleep 600` left attached. `POST …/execs/{execId}/stop` answered 204 in 0.9 s; the attached command printed `Terminated` and exited 143 within a second; `GET …/execs/{execId}` read `stoppedAt` and `exitCode: 143`; the sandbox read `running`; `echo ok` printed `ok` and exited 0. |
| 2 | The same execution again: 204, the record unchanged. `sh -c 'trap "" TERM; sleep 600'`: 204 after 6.7 s, the attached command printed `Killed` and exited 137, `exitCode: 137`. `sh -c 'sleep 600 & sleep 600 & wait'`: a new command's `ps -eo pid,ppid,pgid,stat,args` listed the shell and both `sleep 600` in the wrapper's process group; the stop answered 204 in 0.7 s, the attached command exited 143 and the record read `exitCode: 143`; `ps` in a new command then listed neither `sleep 600` nor a zombie, only the sandbox's own `sleep infinity`. The base image has no `pgrep` (exit 127), so `ps` stood in for the plan's `pgrep sleep`. |
| 3 | A file uploaded with `bex sandboxes copy` (type `files`, operation `upload`): its stop answered 400, `id: bad_request`, "File-transfer executions cannot be stopped with this endpoint.", `params` naming the id and `type: files`, and no `code`. Sandbox b's running execution addressed under sandbox a: 404 `sandbox execution not found`, and b's command kept running. An execution id the sandbox does not hold: the same 404. An unknown sandbox: 404 `sandbox not found`. The reads answer the same 404s. |
| 4 | GraphQL `stopSandboxExecution`: a running `sleep 300` answered `true`, its attached command exited 143, its record read `exitCode: 143`, the sandbox read `running` and ran a new command; the finished one answered `true` with the record unchanged; the file transfer answered `SANDBOX_EXECUTION_NOT_STOPPABLE` with Render's sentence; another sandbox's execution and an unknown one `SANDBOX_EXECUTION_NOT_FOUND`; an unknown sandbox `SANDBOX_NOT_FOUND`. MCP `stop_sandbox_execution`: the same five, as `{"stopped": true}` twice and as tool errors whose text starts with the same three codes. `tools/list` names 295 tools, and this one takes `sandboxId`, `executionId` and `workspaceId`, annotated destructive and idempotent. |
| 5 | Dashboard at 1280 px, the group's Sandboxes page. Both rows Running; with both selected the bar read "2 sandboxes selected" with Suspend and Terminate. Suspend opened "Suspend 2 sandboxes" with both names and both sentences; confirming it showed "Suspension requested for 2 sandboxes.", both rows read Suspending within a second and Suspended after 15 s, and REST read `suspended` for both. An exec resumed sandbox a (about 5 s). Its row menu offered Suspend sandbox above Terminate sandbox; "Suspend 1 sandbox" named it; the row read Suspended after 15 s. After another exec, its drawer's menu offered the same two; the drawer read Suspending, then Suspended after 16 s. The Events tab and `sandboxEvents` list each of the page's suspends as Suspended, triggered from the dashboard. A suspended sandbox's row menu and drawer menu offered Terminate sandbox alone, and a selection with nothing running had Suspend disabled. At 390 px the bar wrapped with both buttons, each card carried its menu and nothing scrolled sideways. |

**Beyond the plan.**

- **Another workspace's id.** With the run's key and `tian-personal`'s id as `ownerId`, the stop of a running command answered 403 `forbidden` on REST and `FORBIDDEN` on GraphQL, and MCP answered "cannot access workspace …: forbidden" for `workspaceId` (it refuses `ownerId` by name). The command kept running. A key is bound to its workspace, so the 404 for a member of another workspace was not reachable with it (definition of done, row 2).
- **A suspended sandbox's execution.** Suspending a sandbox while its command runs ended the attached command with exit 137 and closed its record with `exitCode: 137`. A stop of that record then answered 204 with nothing changed, and the sandbox stayed `suspended`. So the record that closes with no exit code (ADR104 D2, "What the record reads") did not occur on production: the suspension had already closed it.
- **Finding, filed as [`w3-routine/194`](../../done/194.md):** three of the five suspends of a sandbox that had been resumed before were accepted (202, a "Suspended" event) and never happened: the sandbox kept reading `running` with its command still running. The two that went through were the dashboard's in step 5; the three lost ones were REST suspends added to this walk. The cause is in the suspend every surface shares, not in the page or the stop verb: bex-api moves the sandbox's expiry just before it sets the pause, and the OpenSandbox controller reads that first write as a resume request and can acknowledge the pause with it.

**To repeat it:** mint a key in `bex-canary`, create a sandbox, and run the five steps as written above with `python3 scripts/qa-mcp.py --key-file <file> rest|graphql|call …` and `BEX_API_KEY=<key> bex sandboxes exec|copy`. The page is `/sandbox-groups/<sbg-id>` of the workspace's Default group.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3-routine`, 2026-12-02, item 4, filed by `/pmx 1,2,3,4 to w3-routine` without the part that failed its check (see Notes). Render's side: its public OpenAPI gained `stop-sandbox-execution` between 2026-11-30 and 12-02, and its public dashboard bundle gained `SuspendSandbox` and `SandboxSuspensionPermission`. bex's side: `lego/backend/internal/sandbox/rest.go` mounts no stop route, and the dashboard's sandbox pages only terminate.
- **Goal linkage:** [ADR104](../../../../docs/ADR104-sandbox-render-parity.md): bex's sandboxes follow Render's `/v1/sandboxes` API, CLI and SDKs; pillar 5 is on the roadmap since 2026-07-27 (`.pm/DO_NOT_DO.md` #18). [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** an agent or a person can cancel a runaway command without losing the sandbox's files and setup, and can free a sandbox's compute from the dashboard without terminating it.
- **Why now:** `w3-routine/m746`'s re-pin needs an owner for the new operation and the two dashboard operations before their rows can land.
- **Render parity task included:** REST, GraphQL, MCP and the dashboard all change.

## Notes / risks

- **Left out after the 2026-12-02 check:** lowering the positive `idleTimeoutSeconds` floor from 300 to 60. Only Render's OpenAPI description says 60; its docs page, both SDK reference pages and its CLI's own check say 300. bex keeps 300 and `w3-routine/m746` records the disagreement. This is the proposal's recommendation, not a user decision.
- The stop operation has one Render source, its public API reference. It carries no alpha label there (the Sandboxes tag as a whole is "in public beta"), but no CLI, SDK or docs page mentions it yet, so the error code for a file transfer and the signal sent are bex's choices until Render publishes them. t004 lists them as unverified.
- **Wording difference to record, not to hide:** Render's confirmation says each sandbox's state is saved. bex keeps files, not memory or running processes, until `w2/m322`; t003 words the dialog for what bex keeps and ADR018 records it.
- The dev cluster's sandbox leg may be held by another `dev-N` (see `w3-routine/m405`'s gate, which names dev-9). If `bash scripts/dev-env.sh 3 agent-up` cannot take it, items 1 and 3 of the definition of done are checked on production with a disposable sandbox after the pin carries the change, and the worker parks the milestone with that pin gate meanwhile.
- `w3-routine/063` concerns the sandbox runtime timeout's sub-minute floor, a different setting from the idle timeout.
