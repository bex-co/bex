# w1 · m757 — A sandbox's output is kept and read through Render's `sandbox` logs filter, and its drawer has Render's Logs tab

**Worker:** worker1 **Goal:** a sandbox's command output can be read after the command ends, as on Render. REST `list-logs` (`GET /v1/logs?resource=<sbg-…>&sandbox=<sbx-…>`), its `values` and `subscribe` routes, GraphQL and MCP serve it for a sandbox the caller can see in their own workspace; the sandbox drawer has Render's Logs tab, and an execution event's "View in logs" opens it at the command's time. Another workspace's sandbox, and one the caller's own boundary hides, answers not found on every surface and with every key scope. **Status:** done (2026-12-04: every task done; t009's production walk held at pin `04a6aac342e2`, and its frame re-check, a direct load of an ended sandbox's Logs tab with the sandbox's read held, matched the ready tab at 1440 and 390 px at pin `5eeb1d06dec8`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Read Render's sandbox logs contract and decide how bex keeps a sandbox's output — **DONE** | 1h15m | — |
| [t002](done/t002.md) | Capture: a Render sandbox's command output reaches Loki under that sandbox's own labels — **DONE** | 2h | t001 |
| [t003](done/t003.md) | bex-api: `/v1/logs`, `/values` and `/subscribe` serve `resource=sbg-…` and `sandbox=sbx-…`, scoped as a sandbox read — **DONE** | 2h | t001 |
| [t004](done/t004.md) | GraphQL `logs` and MCP `list_logs` / `list_log_label_values` take the sandbox filter — **DONE** | 1h | t003 |
| [t005](done/t005.md) | Isolation review: no surface or key scope reads another workspace's, or an unseen, sandbox's output — **DONE** | 1h15m | t003, t004 |
| [t006](done/t006.md) | Dashboard: the sandbox drawer's Logs tab — **DONE** | 2h | t004 |
| [t007](done/t007.md) | Dashboard: an execution event's "View in logs" opens the Logs tab at the command's time — **DONE** | 45m | t006 |
| [t008](done/t008.md) | Docs: what bex serves for a sandbox's logs — **DONE** | 45m | t005, t007 |
| [t009](done/t009.md) | Verify: locally, and on production in `bex-canary` — **DONE** | 1h30m | t002, t008 |
| [t010](done/t010.md) | Render parity — **DONE** | 30m | t009 |
| [t011](done/t011.md) | Simplify — **DONE** | 15m | t010 |
| [t012](done/t012.md) | Test coverage — **DONE** | 45m | t010 |
| [t013](done/t013.md) | Closeout — **DONE** | 10m | t011, t012 |

Total: **13 tasks, about 14h10m**.

## Definition of done

1. A command run in a Render sandbox (pinned CLI `sandboxes exec`, an SDK, MCP `sandbox_exec`) has its stdout and stderr lines readable after it ends, each at the time it was written, including what it writes after its client disconnected, within the bounds t001 sets (line size, rate, retention by the workspace plan). An agent-session sandbox's pipeline is unchanged.
2. `GET /v1/logs?ownerId=…&resource=<sbg-…>&sandbox=<sbx-…>` answers that sandbox's lines in Render's log shape, `/v1/logs/values` its label values and `/v1/logs/subscribe` new lines live. `resource=<sbg-…>` alone answers the lines of the group's sandboxes the caller can see. `sandbox` leaves `unsupportedLogFilters`; `task` and `taskRun` stay refused.
3. Isolation, on REST, GraphQL and MCP alike: another workspace's group or sandbox, a sandbox of the caller's workspace that the per-caller boundary hides (an ordinary member naming another member's sandbox), a `sandbox` that is not in the named group, and a deleted group each answer exactly what an id that does not exist answers. A scoped API key reads sandbox output only with the actions t001 decides, recorded in `lego/backend/internal/api/key_permission_ops.go` (or in the dispatch check, if the catalog cannot express it) and tested allowed and refused. An ended sandbox stays readable as its execution history does.
4. GraphQL and MCP answer the same lines and the same refusals as REST for the same request.
5. The drawer has a Logs tab in Render's tab order, showing the sandbox's output in the log explorer (time range, search, live tail) with Render's empty and error states, in all eight locales. Render's `/sandbox-group/<sbg-…>/sandboxes/<sbx-…>/logs` opens it (today it opens Events). Its loading frame matches its ready state at 1440 and 390 px, nothing moves after it mounts, and the window cannot scroll sideways.
6. An execution event's "View in logs" opens the Logs tab on `[startedAt, completedAt]`, or from `startedAt` to now for a command still running, as Render's `onViewLogs({startedAt, completedAt})` does.
7. [sandbox-groups.md § What bex does](../../../../docs/render-artifacts/sandbox-groups.md#what-bex-does-w1m658) (its Logs tab row), [dashboard-operations.md](../../../../docs/render-artifacts/dashboard-operations.md), [ADR010](../../../../docs/ADR010-observability.md)'s filter table, [ADR104](../../../../docs/ADR104-sandbox-render-parity.md) (the decisions of t001) and [ADR018's omissions row](../../../../docs/ADR018/render-operation-omissions.md) say what bex serves.
8. `cd lego/backend && go test ./...`, `make lint`, `yarn lint`, `yarn test` and, if the shipper changes, `python3 scripts/test_log_shipper.py` pass. Production serves the commits, and the QA user has read a disposable sandbox's output in `bex-canary` through REST and the drawer, and been refused another workspace's.

## What Render does

- **Public API** (pinned `lego/backend/internal/api/openapi/render-public-api-1.json`, `GET /logs`): `resource` is "the id of a server, cronjob, job, postgres, redis, workflow, or sandbox group", and `sandbox` (an array) is "Filter logs by sandbox ID." `/logs/values` takes the labels `instance host statusCode method level type`. The public spec has no `/sandboxes/{id}/logs` route; [ea-sandbox.md](../../../../docs/render-artifacts/ea-sandbox.md) lists `GET /v1/sandboxes/{sandboxId}/logs?ownerId=` from the CLI's source.
- **Dashboard** (bundle read 2026-11-26, [w1/m658 README](../../done/m658/README.md)): the drawer's tabs are `events`, `configurations` (Details), `snapshots`, `logs` and `shell`. The Logs tab shows only with the group permission `viewSandboxLogs`, and is Render's log explorer filtered to the sandbox. An execution event has "View in logs", which calls `onViewLogs({startedAt, completedAt})`. The group's delete confirmation says its "run history, logs, and settings" go with it.
- **Docs** (render.com/docs/sandboxes and /docs/sandboxes-executing, read 2026-12-03): nothing about logs. "Commands execute in the sandbox's isolated environment and stream `stdout`/`stderr` output back to your client." What a sandbox's log line carries (its labels, its level, whether it names the execution) is therefore t001's to read from Render's bundle.

## bex today

Verified 2026-12-03 on main `85eaa44789`.

- **The filter is refused by name:** `unsupportedLogFilters` (`lego/backend/internal/logs/rest.go:945-954`) answers 400 on `/logs`, `/logs/values` and `/logs/subscribe` ("sandbox output is not served by the logs API"); `TestEveryDeclaredLogFilterIsParsedOrRefused` keeps every declared filter parsed or refused; ADR010's table records it. The logs service reads `srv-`, `bds-`, `dpg-` and `red-` resources (`lego/backend/internal/logs/mcp.go:48`), none of a sandbox kind.
- **Nothing keeps a command's output.** bex-api reverse-proxies the gateway's SSE stream (`StreamExec`) or buffers it for MCP (`Exec`, `streamExecWithLimit` in `lego/backend/internal/sandbox/exec.go`). The exec wrapper `homeExecScript` (`exec.go:141`) and the command registry (`commands.go`) record PIDs and exits, not output. An exec'd command's output never reaches the container's own stdout.
- **The shipper takes agent-session sandbox pods only** (`deploy/gitops/base/log-shipper.yaml`, `discovery.relabel "sandbox_pods"`, keep `.+-sandbox;ags-.+`: "a tenant's own Render sandboxes carry no session label and stay out"), as `type=sandbox` with a 16 KiB line cap, 20 lines/s and a 400-line burst per pod, and credential-shaped lines dropped.
- **The authorization to reuse:** `executionsTarget` (`lego/backend/internal/sandbox/executions.go:217`) resolves a sandbox for a history read exactly as `Get` does: the workspace scope, the relation, and the per-caller boundary (an ordinary member sees their own sandboxes, an explicit admin every fully hardened one; foreign, ownerless and incompletely hardened ones read as missing, [ea-sandbox.md § Deliberate bex divergences](../../../../docs/render-artifacts/ea-sandbox.md#deliberate-bex-divergences)). An ended sandbox's history stays readable (`orEnded`). Key catalog: `REST GET /v1/logs` needs `core.KeyMonitoringLogs`; execution history needs `core.KeySandboxesHistory` (`key_permission_ops.go:470-487`, `:716`).
- **Dashboard:** the drawer has Events, Snapshots and Details (`dashboard/src/features/sandbox-group-pages/lib/drawer-tabs.ts`, `components/sandbox-drawer.tsx:64-75`). Render's `logs` path opens Events (`dashboard/src/common/lib/render-alias.ts:238-243`). The Events tab's execution row (`sandbox-drawer.tsx`, `EventsTab`) has no View in logs. The log explorer is `LogViewer` (`dashboard/src/features/logs/components/log-viewer.tsx`, takes a `resource`, a range and filters), with `DatastoreLogViewer` beside it.

## Isolation first

A sandbox runs its tenant's code and prints whatever that code prints, so its output is at least as sensitive as the run stream. These rules hold on every surface:

- A sandbox's lines are readable only by a caller who may read its execution history: the same workspace, relation and per-caller boundary as `executionsTarget`. Every other case answers the not-found an unknown id answers, with no difference in status, body or timing that tells "exists elsewhere" from "does not exist".
- The read is bound to the resolved workspace's own streams (its `<ws>-sandbox` namespace and the sandbox's own labels), never to a label value the caller supplied. A `sandbox` that is not in the named group is not found, never another group's lines.
- A group-wide read (`resource=<sbg-…>` without `sandbox`) and a project-scoped read return only the sandboxes the caller could read one by one.
- A scoped API key needs the actions t001 decides, and a key without sandbox read access never reads sandbox output through the logs routes, whatever its monitoring actions.
- Lines from the tenant's own code are data: they never set a label the read path trusts.

## Source + Goal linkage

- **Source:** [w1/162](../../done/162.md), filed by w1/m658 t001 (2026-11-26). Promoted 2026-12-03 by `/loopx w1`: the output has to be captured into the log store first, the logs service needs a new resource kind with per-caller isolation on three surfaces and every key scope, and the drawer a new tab with frames in eight locales, more than one sitting.
- **Goal linkage:** Render parity, the top product principle ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)), on Render's documented `list-logs` filter and its dashboard's sandbox drawer ([ADR104](../../../../docs/ADR104-sandbox-render-parity.md)).
- **Expected outcome:** a user who ran a command in a sandbox, from any client, reads its output later in the drawer's Logs tab or through `GET /v1/logs`, GraphQL and MCP, as on Render; no other workspace, and no member the boundary hides, can.
- **Why now:** w1/m658 shipped the drawer without the tab and recorded the gap in sandbox-groups.md, and the logs API names its refusal. Until output is kept, a command whose client disconnected has no output anywhere.
- **Render parity task included:** the milestone changes REST, GraphQL, MCP and the dashboard; t010 compares all four with Render's contract and bundle.
- **Not duplicated (checked 2026-12-03 across every workstream, open, blocked and done):** no item serves sandbox output through the logs API or adds the drawer's Logs tab. [w9-routine/m349](../../../w9-routine/blocked/m349/README.md) ships agent-session sandbox pods' container logs as operator evidence, which is the `sandbox_pods` pipeline above and no tenant read; w5/165 only reworded the refusal. w1/163 (a sandbox's Cost) and w1/164 (renaming a group) are the drawer's other follow-ups.

## Unblock (2026-12-04, pin `04a6aac342e2`)

- **Affected:** w1/m757 t009 (step 3, production) and t013.
- **Source:** verified evidence for the pin.
  - **The pin carries m757.** Production's newest pin, `chore(deploy): pin platform images to 04a6aac342e2` (`3771e9ce75`, 2026-12-04 02:13:16Z), carries `e0dcc8077c` (`git merge-base --is-ancestor e0dcc8077c 04a6aac342e2` exits 0).
  - **Its `deploy.yml` run (47246317937) deployed it.** `build` 01:47:23–02:12:00Z and `deploy` 02:12:07–02:19:36Z, both successful; no run was in flight at any read.
  - **Production serves this pin's dashboard and bex-api.** The sign-in page's 11 files and the 22 the walk loaded were byte for byte the pinned dashboard image's (`sha256:2c7c7357…`), and bex-api answered the `sandbox` filter it used to refuse. The shipper's `render_sandbox_logs` is live: the sandbox's lines arrived under the labels only it writes (Argo CD's status is not public, and this checkout has no cluster credential).
- **Next:** t009 step 3 as the QA user in `bex-canary`, then the logout (401), then t013 if the definition of done holds.
- **Outcome (2026-12-04):** t009 step 3 held at pin `04a6aac342e2` except for one frame ([t009 § Production walk](done/t009.md#production-walk-2026-12-04-pin-04a6aac342e2)). Capture works under gVisor from all three entry paths, a command's output after its client left included; REST, GraphQL, MCP and the live tail answer the same lines; every refusal reads as an unknown id, a deleted group's too; the drawer's Logs tab, View in logs and Render's path work at 1440 and 390 px. The defect: a direct load of an ended sandbox's Logs tab drew a running sandbox's toolbar before the sandbox's read landed, and at 390 px the log panel then moved 44 px down. `d0c10ed138` warms that read in the group page's loader; parked again until production runs it. Follow-ups [w1/227](../../done/227.md) and [w1/228](../228.md).

## Unblock (2026-12-04, pin `5eeb1d06dec8`)

- **Affected:** w1/m757 t009 (the frame re-check on production) and t013.
- **Source:** verified evidence for the pin.
  - **The pin carries the fix.** Production's newest pin, `chore(deploy): pin platform images to 5eeb1d06dec8` (`02f7425490`, 2026-12-04 08:44:30Z), carries `d0c10ed138` (`git merge-base --is-ancestor d0c10ed138 5eeb1d06dec8` exits 0).
  - **Its `deploy.yml` run (47295840636) deployed it.** `build` 08:15:19–08:39:30Z and `deploy` 08:43:15–08:50:22Z, both successful; the three later runs (`87f50b0dce`, `d5c8277980`, `22001a0951`) built and deployed nothing.
  - **Production serves this pin's dashboard.** The sign-in page's 11 script and style files (09:27:38Z) were byte for byte the pinned image's (`bex-dashboard@sha256:25b1c234…`, amd64 layer `sha256:35397794…`), and that image's SSR router carries `warmSandboxDetails` in the group page's loader.
- **Next:** the direct load of an ended sandbox's Logs tab with the sandbox's read held, compared with the ready tab at 1440 and 390 px as the QA user in `bex-canary`, then the logout (401), then t013 if it holds.
- **Outcome (2026-12-04):** the frame held ([t009 § Production frame re-check](done/t009.md#production-frame-re-check-2026-12-04-pin-5eeb1d06dec8)). The drawer painted the ended sandbox's run range from its first frame, its tab bar, toolbar, controls and panel matched the ready tab at 1440 and 390 px (390: toolbar 180 px tall and the panel at y 353 in both), nothing moved after mounting, and nothing scrolled sideways. The fixture was terminated by its id and the logout answered 401. The definition of done holds; closed (t013).
