# w3 · m749 — A running sandbox command can be stopped without terminating the sandbox, and the dashboard suspends sandboxes, as Render's API and dashboard do

**Worker:** worker3 **Goal:** Render's `POST /v1/sandboxes/{sandboxId}/execs/{execId}/stop` works on bex, with the same verb on GraphQL and MCP, and the sandbox group's Sandboxes page offers Suspend where Render's does. **Status:** blocked (pin must carry `da778a7511`: once production runs it, a worker walks README § Production walk in `bex-canary` with sandboxes created for it (disposable) and terminated after it. `sleep 600` stopped through REST answers 204, its execution reads ended with exit 143 and the sandbox still reads `running` and runs a new command; a second stop answers 204, a command that ignores SIGTERM ends with 137 after about 5 seconds, a command's background children are gone, a file transfer answers 400 and a foreign or unknown execution 404; GraphQL `stopSandboxExecution` and MCP `stop_sandbox_execution` answer the same; and in the dashboard as the QA user two running sandboxes are selected and suspended from the bar, then one from its row's menu and one from its drawer (DoD 1 and 3). Then t008. t001–t007 are done, shipped in `da778a7511`)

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
| [t008](t008.md) | Closeout | 15m | t006, t007 |

## Definition of done

1. On a live bex (dev-3 with its sandbox leg, or production once the pin carries this), `sleep 600` started in a sandbox is stopped through REST: the answer is 204, the execution reads ended, and the sandbox still reads `running` and runs a new command.
2. Stopping the same execution again answers 204; a file-transfer execution answers 400 with a named code; an execution in another workspace answers 404. GraphQL `stopSandboxExecution` and MCP `stop_sandbox_execution` answer the same in each case.
3. In the dashboard, selecting two running sandboxes and choosing Suspend shows the confirmation, and both rows read `suspended` afterwards; the row menu and the drawer offer Suspend sandbox; a member who may not suspend sees none of the three.
4. `docs/ADR018/render-operation-omissions.md`, `docs/render-artifacts/dashboard-operations.md` and ADR104 record both as shipped, with what is unverified against Render.

## Results (2026-12-03)

Each task file has its own result. In short:

- **The stop verb (t001, t002).** `sandbox.StopExecution` behind REST `POST /v1/sandboxes/{id}/execs/{execId}/stop` (204), GraphQL `stopSandboxExecution` and MCP `stop_sandbox_execution`. bex-api runs a script in the sandbox, over the hop the command registry's probe uses, that sends SIGTERM once to every process of the command's group but its wrapper and SIGKILL to what is left after 5 seconds; the wrapper logs the exit, so the record and the client's stream read the status the command reported. Design and what is unverified against Render: [ADR104 D2 § How a command is stopped](../../../../docs/ADR104-sandbox-render-parity.md#d2--lifecycle-timeouts-and-suspension).
- **The dashboard (t003).** Suspend on the selection bar, in a new row menu and in the drawer, for a caller with `can_operate`, through one confirmation in eight languages whose second sentence says what bex keeps. Reading and choices: [sandbox-groups.md § Suspend from the dashboard](../../../../docs/render-artifacts/sandbox-groups.md#suspend-from-the-dashboard-bundle-read-2026-12-02-w3m749).
- **Ledgers (t004).** ADR018's stop row and a new "Suspend from the dashboard" row, the two dashboard-operations rows `matched`, the MCP inventory at 295 tools, and the SDK's ports label corrected in ADR104, ADR018 and the CLI checklist to its three readings (none at the v1.12.0 tags, "Alpha" on `main` from 2026-12-03T01:42Z, "Private alpha" from 20:35Z).
- **Where it ran.** The Go suites and lint; the stop script against real processes in Linux containers under dash and busybox ash, and by hand in a `debian:12` container started as an exec is; the dashboard in a browser against the offline stub at 1280 and 390 px. dev-3 has no sandbox leg (dev-9 holds it, as the notes below expected), so nothing ran against a real sandbox.
- **Follow-ups filed:** `w3/189` (Render SDK v1.13.0, released the same day) and `w3/190` (Render's dashboard bundle of the same day: five operations with no row, one gone).

### Definition of done

| # | State | Evidence |
| --- | --- | --- |
| 1 | **Open: the production walk.** | Covered off a live sandbox by `TestStopExecutionEndsARunningCommandAndLeavesTheSandboxRunning` (204, the record ended with exit 143, the sandbox still `Running` with no lifecycle call, a new command runs) and by the script tests on real processes. A bex node runs gVisor, which no local run exercised. |
| 2 | Holds in tests; REST carries no code for the file transfer. | `TestStopExecutionAgreesAcrossRESTGraphQLMCP`, `TestStopExecutionOfAFinishedCommandChangesNothing`, `TestStopExecutionAnswersTheReadsNotFound`, `TestRenderConformanceSandboxes`. A second stop answers 204. A file transfer answers 400 with Render's sentence; `SANDBOX_EXECUTION_NOT_STOPPABLE` is on GraphQL and MCP, and REST carries `id: bad_request` with no `code`, because codes outside Render's vocabulary stay off Render's operations (w8/411; t001). Another workspace's execution answers 404. The walk repeats the three on production. |
| 3 | **Open: the production walk.** | Walked against the offline stub (t003): two running sandboxes selected, the confirmation, both rows Suspending then Suspended; the row menu and the drawer offer Suspend sandbox; the page tests cover a member without `can_operate` seeing none of the three. |
| 4 | Holds. | t004. Each row lists what is unverified against Render. |

### Production walk (what is left)

Once production's pin carries `da778a7511`, in `bex-canary` (the QA user's workspace), with sandboxes created for the walk (disposable) and terminated after it:

1. Start `sleep 600` with `bex sandboxes exec` and leave it attached. `POST /v1/sandboxes/{id}/execs/{execId}/stop` answers 204; the attached command ends with exit 143; `GET …/execs/{execId}` reads `stoppedAt` and `exitCode: 143`; the sandbox reads `running`; `echo ok` runs in it.
2. Stop the same execution again: 204. Stop a `sh -c 'trap "" TERM; sleep 600'`: 204 after about 5 seconds, `exitCode: 137`. Stop one started in the background of a shell (`sleep 600 & sleep 600 & wait`): no `sleep` is left (`pgrep sleep` in a new command prints nothing).
3. Upload a file and stop its execution: 400 with Render's sentence. Stop an execution id of another sandbox, and one the sandbox does not hold: 404.
4. The same running, finished and file-transfer cases through GraphQL `stopSandboxExecution` and MCP `stop_sandbox_execution`.
5. In the dashboard as the QA user: create a second disposable sandbox, select both, Suspend, confirm; both rows read Suspended. Resume one with an exec and suspend it from its row's menu, and again from its drawer.
6. Record the results here, tick items 1 and 3, and close with t008.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3`, 2026-12-02, item 4, filed by `/pmx 1,2,3,4 to w3` without the part that failed its check (see Notes). Render's side: its public OpenAPI gained `stop-sandbox-execution` between 2026-11-30 and 12-02, and its public dashboard bundle gained `SuspendSandbox` and `SandboxSuspensionPermission`. bex's side: `lego/backend/internal/sandbox/rest.go` mounts no stop route, and the dashboard's sandbox pages only terminate.
- **Goal linkage:** [ADR104](../../../../docs/ADR104-sandbox-render-parity.md): bex's sandboxes follow Render's `/v1/sandboxes` API, CLI and SDKs; pillar 5 is on the roadmap since 2026-07-27 (`.pm/DO_NOT_DO.md` #18). [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** an agent or a person can cancel a runaway command without losing the sandbox's files and setup, and can free a sandbox's compute from the dashboard without terminating it.
- **Why now:** `w3/m746`'s re-pin needs an owner for the new operation and the two dashboard operations before their rows can land.
- **Render parity task included:** REST, GraphQL, MCP and the dashboard all change.

## Notes / risks

- **Left out after the 2026-12-02 check:** lowering the positive `idleTimeoutSeconds` floor from 300 to 60. Only Render's OpenAPI description says 60; its docs page, both SDK reference pages and its CLI's own check say 300. bex keeps 300 and `w3/m746` records the disagreement. This is the proposal's recommendation, not a user decision.
- The stop operation has one Render source, its public API reference. It carries no alpha label there (the Sandboxes tag as a whole is "in public beta"), but no CLI, SDK or docs page mentions it yet, so the error code for a file transfer and the signal sent are bex's choices until Render publishes them. t004 lists them as unverified.
- **Wording difference to record, not to hide:** Render's confirmation says each sandbox's state is saved. bex keeps files, not memory or running processes, until `w2/m322`; t003 words the dialog for what bex keeps and ADR018 records it.
- The dev cluster's sandbox leg may be held by another `dev-N` (see `w3/m405`'s gate, which names dev-9). If `bash scripts/dev-env.sh 3 agent-up` cannot take it, items 1 and 3 of the definition of done are checked on production with a disposable sandbox after the pin carries the change, and the worker parks the milestone with that pin gate meanwhile.
- `w3/063` concerns the sandbox runtime timeout's sub-minute floor, a different setting from the idle timeout.
