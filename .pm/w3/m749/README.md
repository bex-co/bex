# w3 · m749 — A running sandbox command can be stopped without terminating the sandbox, and the dashboard suspends sandboxes, as Render's API and dashboard do

**Worker:** worker3 **Goal:** Render's `POST /v1/sandboxes/{sandboxId}/execs/{execId}/stop` works on bex, with the same verb on GraphQL and MCP, and the sandbox group's Sandboxes page offers Suspend where Render's does. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | REST `POST /v1/sandboxes/{sandboxId}/execs/{execId}/stop`: 204, idempotent once the command has finished, file transfers refused | 90m | — |
| [t002](t002.md) | The same verb on GraphQL and MCP, as bex extensions, with the permissions and audit of running a command | 45m | t001 |
| [t003](t003.md) | Dashboard: Suspend on the sandbox group's Sandboxes page, from the selection bar, a row's menu and the drawer, with Render's confirmation | 75m | — |
| [t004](t004.md) | Ledgers: the exec stop operation and the dashboard Suspend rows read matched; ADR104 and ADR018 record what shipped | 30m | t002, t003 |
| [t005](t005.md) | Render parity — stopping a command on REST, GraphQL and MCP, and Suspend in the dashboard, against Render's API reference and bundle | 30m | t004 |
| [t006](t006.md) | Simplify | 20m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005 |
| [t008](t008.md) | Closeout | 15m | t006, t007 |

## Definition of done

1. On a live bex (dev-3 with its sandbox leg, or production once the pin carries this), `sleep 600` started in a sandbox is stopped through REST: the answer is 204, the execution reads ended, and the sandbox still reads `running` and runs a new command.
2. Stopping the same execution again answers 204; a file-transfer execution answers 400 with a named code; an execution in another workspace answers 404. GraphQL `stopSandboxExecution` and MCP `stop_sandbox_execution` answer the same in each case.
3. In the dashboard, selecting two running sandboxes and choosing Suspend shows the confirmation, and both rows read `suspended` afterwards; the row menu and the drawer offer Suspend sandbox; a member who may not suspend sees none of the three.
4. `docs/ADR018/render-operation-omissions.md`, `docs/render-artifacts/dashboard-operations.md` and ADR104 record both as shipped, with what is unverified against Render.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w3`, 2026-12-02, item 4, filed by `/pmx 1,2,3,4 to w3` without the part that failed its check (see Notes). Render's side: its public OpenAPI gained `stop-sandbox-execution` between 2026-11-30 and 12-02, and its public dashboard bundle gained `SuspendSandbox` and `SandboxSuspensionPermission`. bex's side: `lego/backend/internal/sandbox/rest.go` mounts no stop route, and the dashboard's sandbox pages only terminate.
- **Goal linkage:** [ADR104](../../../docs/ADR104-sandbox-render-parity.md): bex's sandboxes follow Render's `/v1/sandboxes` API, CLI and SDKs; pillar 5 is on the roadmap since 2026-07-27 (`.pm/DO_NOT_DO.md` #18). [ADR008 § Render parity first](../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** an agent or a person can cancel a runaway command without losing the sandbox's files and setup, and can free a sandbox's compute from the dashboard without terminating it.
- **Why now:** `w3/m746`'s re-pin needs an owner for the new operation and the two dashboard operations before their rows can land.
- **Render parity task included:** REST, GraphQL, MCP and the dashboard all change.

## Notes / risks

- **Left out after the 2026-12-02 check:** lowering the positive `idleTimeoutSeconds` floor from 300 to 60. Only Render's OpenAPI description says 60; its docs page, both SDK reference pages and its CLI's own check say 300. bex keeps 300 and `w3/m746` records the disagreement. This is the proposal's recommendation, not a user decision.
- The stop operation has one Render source, its public API reference. It carries no alpha label there (the Sandboxes tag as a whole is "in public beta"), but no CLI, SDK or docs page mentions it yet, so the error code for a file transfer and the signal sent are bex's choices until Render publishes them. t004 lists them as unverified.
- **Wording difference to record, not to hide:** Render's confirmation says each sandbox's state is saved. bex keeps files, not memory or running processes, until `w2/m322`; t003 words the dialog for what bex keeps and ADR018 records it.
- The dev cluster's sandbox leg may be held by another `dev-N` (see `w3/m405`'s gate, which names dev-9). If `bash scripts/dev-env.sh 3 agent-up` cannot take it, items 1 and 3 of the definition of done are checked on production with a disposable sandbox after the pin carries the change, and the worker parks the milestone with that pin gate meanwhile.
- `w3/063` concerns the sandbox runtime timeout's sub-minute floor, a different setting from the idle timeout.
