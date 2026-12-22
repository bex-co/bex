# w33 · m974 — A scoped API key reaches only what its permissions name

**Worker:** worker33 **Goal:** a key with `services: read_write` and no `services_env: read` opens no shell, agent-session sandboxes answer only to keys with the agents permissions, Admin-only verbs and previews need an Admin-level permission, and two guards keep the class from coming back. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A shell ticket needs `services_env: read` as well as `services: read_write` — **DONE** | 1h | — |
| [t002](done/t002.md) | Web Shell and native SSH hold an open session to both permissions — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Agent skills and repository environments need `workspace.settings.manage` from a key — **DONE** | 1h15m | — |
| [t004](done/t004.md) | Making a bucket public needs `workspace.settings.manage` from a key — **DONE** | 40m | — |
| [t005](done/t005.md) | Agent-session sandboxes answer only to keys with the agents permissions — **DONE** | 1h30m | — |
| [t006](done/t006.md) | An ended agent-session sandbox stays hidden from such keys — **DONE** | 1h | t005 |
| [t007](done/t007.md) | A preview read needs the permission of the write it previews — **DONE** | 45m | — |
| [t008](done/t008.md) | The sensitive-read guard names its exceptions instead of passing every write — **DONE** | 40m | t001 |
| [t009](done/t009.md) | Every Admin-only operation needs an Admin-level key permission — **DONE** | 2h | t003, t004, t007 |
| [t010](done/t010.md) | Live check on production — **DONE** | 40m | t002, t006, t008, t009 |
| [t011](done/t011.md) | Render parity — **DONE** | 30m | t010 |
| [t012](done/t012.md) | Simplify — **DONE** | 20m | t011 |
| [t013](done/t013.md) | Test coverage — **DONE** | 40m | t011 |
| [t014](done/t014.md) | Closeout — **DONE** | 10m | t012, t013 |

14 tasks, 760m (12h40m).

## Definition of done

1. A key with `services: read_write` and no `services_env: read` gets `403` naming `services_env` for a shell ticket on REST and GraphQL, and an open Web Shell or native SSH session ends at its next re-check once `services_env` is revoked. With both permissions it still opens a shell.
2. A key without `agents: read` lists and reads no agent-session sandbox, live or ended, and a key without `agents: read_write` cannot suspend, resume or terminate one, on REST, GraphQL and MCP.
3. Agent skills and repository environments, and making a bucket public, need `workspace.settings.manage` from a key; the catalog copy and ADR024 say so.
4. `workspaceLoginRequirementImpact`, `workspacePlanChangeBlockers` and `workspacePlanChangeEffects` need the permission of the write they preview.
5. The sensitive-read guard and the Admin-only table test pass, and each fails on the mapping this milestone replaced.
6. t010's production check is recorded and its keys are revoked.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w33`, item 1, 2026-12-10, re-verified by an independent read of origin/main `ce86b8fc05` and against Render's API-key permission tables before filing. Absorbs w34-routine/148, 150, 174, 179, 221, 252 and 322 (`/qa-find-bugs-mcp w31`, 2026-11-27 to 12-01): [source-148.md](source-148.md), [source-150.md](source-150.md), [source-174.md](source-174.md), [source-179.md](source-179.md), [source-221.md](source-221.md), [source-252.md](source-252.md), [source-322.md](source-322.md).
- **Severity, as verified:** no finding lets a key exceed its creator. A key's OpenFGA checks run on a tuple copying its creator's role (`core/keyrole.go`), so each one gives a key more of its creator's power than its permission label says. The notes' "blocker" overstates it; 174 is the one that reveals secret values (every env var and secret file through a shell), 179 lets a key end other members' agent sessions, and the rest expose names and settings.
- **Closed in w34-routine instead of transferred:** [151](../../../w34-routine/done/151.md) (superseded by `823b45bf56`, w36/m921), [216](../../../w34-routine/done/216.md) (the fix would make bex stricter than Render's tables, which have no registry permission), [251](../../../w34-routine/done/251.md) (metadata only, and refusing a non-null field breaks scoped-key clients).
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). bex's key catalog is Render's API-key permission tables ([ADR024](../../../../docs/ADR024-members.md#an-api-key-carries-a-chosen-set-of-permissions-w9-routinem496), `TestKeyPermissionCatalogMatchesRendersTables`), so a line Render draws (env var values apart from service config) has to hold on bex's own surfaces, and bex's own areas (agents, previews, bucket publishing) have to need what their verbs need. Roadmap V0 item 7 (security review).
- **Expected outcome:** a deploy key a customer scoped to `services: read_write` can no longer read their secrets through a shell, an `objects` key cannot publish a bucket, and agent sessions answer only to keys given the agents permissions. Two guards keep the class from coming back.
- **Why now:** the shell is the only way a key runs a command (one-off jobs answer 410), and the guard meant to catch it exempts it by design. The w34-routine queue (at about note 104) reaches 148–179 next, one note at a time; one milestone fixes the class and adds the guards.
- **Render parity:** included (t011): the operation map, the gateway and the sandbox verbs change on REST, GraphQL and MCP. Agent sessions follow Devin (ADR047).

## Parked 2026-12-11

t001–t009 shipped in `2ba37b33d0`. t010 checks the definition of done on production, so it waits for a `chore(deploy): pin platform images` that carries that commit; t011–t014 follow it. On resume: mint the four scoped keys t010 names in `bex-canary` as the QA user (`scripts/qa-login.sh`), record each surface's answer and the pin here, revoke the keys, then walk t011. Simplify ran over the change before it shipped, and the tests t013 asks for shipped with each task (each task file names them), so t012 and t013 are a review of that.

## Unblocked 2026-12-11

- **Affected:** t010–t014. **Source:** verified evidence. The newest `chore(deploy): pin platform images to d78ccf58f0d6` (`f9e7562b1b`) carries `2ba37b33d0` (`git merge-base --is-ancestor 2ba37b33d0 d78ccf58f0d6` holds), and both `bex-api` pods and both `bex-ssh-gateway` pods run that pin's `bex-operator` digest (`sha256:adc568b5…`). The gate cleared by itself; no decision was needed.
- **Next:** t010's production check, then t011–t014, as the park note says.

## Production check 2026-12-11 (t010)

Pin `d78ccf58f0d6`, workspace `bex-canary`, the QA user, ten run-minted keys (named `qa-20261211-m974-*`), every one revoked afterwards (`DELETE /v1/api-keys/{id}` 204; the workspace's key list then held none of them) and the QA session logged out. Nothing was created besides the keys.

1. **Shell ticket.** A `services: read_write` key: REST `POST /v1/services/{hello-go}/shell-ticket` 403 `api_key_permission_denied`, `required: [services.jobs, services.env.view]`; GraphQL `createShellSession` the same code, message and list. A key with `services_env: read` as well passed both gates and the fresh `can_view_sensitive` check and stopped at the plan check (409 "Free services have no SSH or shell"): `bex-canary` has no paid web service to open a shell on, so a minted ticket and the open-session revocation rest on `TestScopedKeyShellTicketNeedsTheEnvironmentVariableView`, `TestWebSocketKeyShellEndsWhenItsEnvironmentVariableViewIsRevoked` and `TestNativeSSHKeyOwnedSessionEndsWhenItsEnvironmentVariableViewIsRevoked`.
2. **Agent-session sandboxes.** `bex-canary` has no live agent session (GitHub is not connected, so none can start there); its one ended agent-session sandbox (a pre-`sbx-` id, backfilled by migration 0402) served the check. A `sandboxes: read_write` key: absent from REST `GET /v1/sandboxes?status=terminated` (415 of the all-permissions key's 416), GraphQL `sandboxes(status: ["terminated"])` and MCP `list_sandboxes`; GraphQL `sandbox`, `sandboxEvents`, `terminateSandbox` and MCP `stop_sandbox`, `list_sandbox_executions` answer `SANDBOX_NOT_FOUND`. A key with `agents: read` as well: GraphQL `terminateSandbox` and MCP `stop_sandbox` 403 naming `agents.manage`. The all-permissions key reads it and gets Render's idempotent terminate (`true`, `{"stopped":true}`) on the already-ended record. REST `GET /v1/sandboxes/{id}` answers 400 "invalid path parameter" for that legacy id to every key, as before this milestone.
3. **Bucket publishing.** An `objects: read_write` key: REST `PUT /v1/object-storage/{bex-canary}/buckets/render-frankfurt/public` 403 and GraphQL `setObjectBucketPublic` the same, `required: [objects.view, objects.manage, workspace.settings.manage]`. With `workspaces: read_write` as well both answer 200 (sent with `enabled: false` on the private bucket, a no-op).
4. **Previews.** A `workspaces: read` key: `workspaceLoginRequirementImpact`, `workspacePlanChangeBlockers` and `workspacePlanChangeEffects` 403 naming `workspace.settings.manage`, and `workspaceNonCompliantMembers` too; a `workspaces: read_write` key gets all three answers.
5. **Skills.** An `agents: read_write` key: MCP `create_agent_skill` on `/mcp` and `/mcp/cloud-agents` and REST `DELETE /v1/agent-skills/{ref}` 403 naming `agents.manage` and `workspace.settings.manage`; `agentSkills` and `agentRepoEnvironments` still answer it.

## Render parity 2026-12-11 (t011)

- **Surfaces answer alike.** Each refusal above is the same code, message and `required` list on REST, GraphQL and both MCP mounts wherever the verb exists. The shell, bucket publishing and the previews have no MCP tool, as Render's MCP server has none for them. The SSH gateway holds a key's Web Shell and native SSH to the same two actions as the ticket (`apps.ShellKeyActions`).
- **Render's tables** ([render.com/docs/api-keys](https://render.com/docs/api-keys), re-read 2026-12-11): the shell is held to Render's own "View environment variables and secret files" row; Render's table has no shell row, no bucket publishing (its Object storage rows are "View and download objects" and "Upload and delete objects") and no previews, so those are bex ahead, recorded in [ADR018's API-key row](../../../../docs/ADR018/identity-workspaces-account.md). Render's page does not describe a refusal's body; bex names every permission the operation needs (`params.required`), the missing one among them, as `TestScopedKeyBlueprintPlanOnlyVsApplyPermissions` and its siblings pin, so ADR018's "naming the missing permission" now reads "naming the permissions the request needs".
- **Devin** ([API v3](https://docs.devin.ai/api-reference/v3/overview)): ViewOrgSessions reads sessions and ManageOrgSessions messages, terminates and archives them, the split `agents: read` and `agents: read_write` now draw on a session's sandbox. Nothing to file.

## Simplify and test coverage 2026-12-11 (t012, t013)

- `/simplify` over `2ba37b33d0`'s code: the exec revalidator's own agent-session special case (`sshgateway/revalidate.go`) now passes its actions as one list, as the Web Shell and native SSH do since t002, and a comment naming the removed `KeyAction` field is corrected. Left as they are: an ended sandbox's lifecycle verb reads the grant twice (the record read and the verb each make a gate), and the gateway asks bex-api once per action; both are off the hot path or need a protocol change.
- Every definition-of-done item fails its tests on the mapping this milestone replaced (mutation spot-checks, 2026-12-11): the pre-m974 shell, bucket, preview and skill entries fail the four `TestScopedKey…` reach tests and both guards; a gate that passes every sandbox fails seven of the eight agent-session sandbox tests in `sandbox` and `api` (the eighth counts grant reads); a shell held to one-off jobs alone fails the Web Shell and native SSH revocation tests; dropping agents.manage from the exec revalidator fails `TestRevalidateExecHoldsSessionBoundStreamsToAgentsManage`. No test was missing.
