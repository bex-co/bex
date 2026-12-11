# 179 — Scoped `sandboxes: read`/`read_write` API keys (zero `agents` permissions) bypass `agents.view`/`agents.manage` to list, inspect, read execution history/events of, suspend, resume, and terminate Cloud Agent session sandboxes

Why: `lego/backend/internal/sandbox/` contains zero `KeyGrantAllows` checks anywhere — `List` (`service.go:1705-1751`), `Get` (`service.go:1906-1939`), `GetDetailed` (`group_sandboxes.go:336-350`), `Suspend`/`Resume`/`Terminate` → `lifecycle` (`service.go:1943-2112`, which even deletes `SessionEgress` at `:2104-2110`), `ListExecutions`/`GetExecution` (`executions.go:215-293`), and `ListEvents` (`events.go:220-252`) all resolve sandboxes via `Client.List` / `ownedSandbox` (`service.go:771-788`) and `endedSandbox`/`endedSandboxes` (`records.go:132-208`) without gating `raw.Metadata[metadataAgentSession] != ""` on `core.KeyAgentsView` or `core.KeyAgentsManage` — letting a scoped API key granted only `sandboxes: read` or `sandboxes: read_write` (zero `agents` permission) discover, read command history/timeline events of, suspend, resume, and terminate Cloud Agent session sandboxes across MCP, REST, and GraphQL.

### Scoped `sandboxes`-only API keys cross from `sandboxes` into `cloud_agents` sessions without any `agents` grant

- **Severity:** blocker
- **Versions:** deployed pin `d465649ee4` (`546d61ac7343`, active on production during run; zero diff in `lego/backend/internal/sandbox/{service,executions,events,records,group_sandboxes}.go` vs `origin/main` `0e3feb54c6`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-27, endpoints `/mcp` (`https://api.bex.co/mcp`), REST `/v1/sandboxes*`, and `/graphql`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted scoped API key holding **only** `{"grants":[{"permission":"sandboxes","level":"read_write"}]}` (zero `agents` grant; revoked after run). Zero disposable resources left; baseline workspace resources untouched.
- **Repro:**
  ```sh
  # 1. Mint a scoped API key holding ONLY sandboxes: read_write (zero agents permission):
  python3 scripts/qa-mcp.py mint-key --jar <jar> --owner-id tea-daif693dqjvc73e7as3g \
    --permissions '{"grants":[{"permission":"sandboxes","level":"read_write"}]}' --out sbx.json

  # 2. Controls: confirm the key is denied every agents read surface with api_key_permission_denied:
  python3 scripts/qa-mcp.py --key-file sbx.json call list_agent_sessions \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g"}'
  python3 scripts/qa-mcp.py --key-file sbx.json call get_agent_session \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","id":"ags-00000000000000000000"}'
  # -> Both return api_key_permission_denied requiring agents.view.

  # 3. Bug: the exact same sandboxes-only key enters sandbox.Service.List / ownedSandbox / lifecycle /
  #    executionsTarget with zero agents.view or agents.manage check on metadataAgentSession:
  python3 scripts/qa-mcp.py --key-file sbx.json call list_sandboxes \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g"}'
  python3 scripts/qa-mcp.py --key-file sbx.json call stop_sandbox \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","id":"sbx-00000000000000000000"}'
  python3 scripts/qa-mcp.py --key-file sbx.json call suspend_sandbox \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","id":"sbx-00000000000000000000"}'
  python3 scripts/qa-mcp.py --key-file sbx.json call list_sandbox_executions \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","id":"sbx-00000000000000000000"}'
  # -> All four pass the key-permission gate and reach ownedSandbox / Client.List, which never
  #    checks KeyGrantAllows(ctx, KeyAgentsView / KeyAgentsManage) when metadataAgentSession != "".
  ```
- **Expected / actual:**
  - **Expected:** Under `docs/ADR024-members.md` and `docs/ADR118-security-review-scoped-api-keys.md`, `sandboxes` (`KeySandboxesView`, `KeySandboxesHistory`, `KeySandboxesManage`) and `cloud_agents` (`KeyAgentsView`, `KeyAgentsManage`) are separate permission areas. A scoped API key without `agents: read` (`KeyAgentsView`) must never list or inspect Cloud Agent session sandboxes (`raw.Metadata[metadataAgentSession] != ""`) or read their execution history/events; and a scoped API key without `agents: read_write` (`KeyAgentsManage`) must never suspend, resume, or terminate a Cloud Agent session's sandbox (or delete its `SessionEgress` NetworkPolicy).
  - **Actual:** `lego/backend/internal/sandbox/` has zero `KeyGrantAllows` checks anywhere. Any API key granted only `sandboxes: read` (or `sandboxes: read_write`) created by a workspace admin (making `isWorkspaceAdmin` true for every sandbox in the workspace) or by a session's owner:
    1. Sees every live and ended Cloud Agent session sandbox (substrate ID, status, plan, owner, created timestamp) in `list_sandboxes` / `GET /v1/sandboxes` / `GQL Query.sandboxes` and `GET /v1/sandboxes/{id}` / `GQL Query.sandbox` (`List`, `Get`, `GetDetailed`).
    2. Reads command runs and file-transfer history plus timeline events of any agent-session sandbox via `list_sandbox_executions` / `GET /v1/sandboxes/{id}/execs{,/{execId}}` / `GQL Query.{sandboxExecutions,sandboxExecution,sandboxEvents}` (`ListExecutions`, `GetExecution`, `ListEvents`).
    3. Can suspend, resume, or **terminate** any running Cloud Agent session's sandbox — and delete its `SessionEgress` NetworkPolicy (`service.go:2104-2110`) — via `suspend_sandbox`, `stop_sandbox`, `POST /v1/sandboxes/{id}/{suspend,resume,terminate}`, `DELETE /v1/sandboxes/{id}`, and `GQL Mutation.{suspendSandbox,terminateSandbox}`.
- **Wire evidence:**
  - Controls (with `sandboxes: read_write`-only key `5d49bc52-1815-42a0-b802-6b77b24b2974`, revoked after run):
    - `POST /mcp` `list_agent_sessions` (`rndr-id: 7a3e02c6-1e9a-59f7`) → `200`, `isError: true`, `"api_key_permission_denied: this API key is not granted the permission this request needs: View agent sessions, automations, skills, and repository environments"`.
    - `POST /mcp` `get_agent_session` (`rndr-id: 44e0a0e6-ff9f-0523`) → `200`, `isError: true`, `"api_key_permission_denied: ... View agent sessions, automations, skills, and repository environments"`.
  - Sandbox verbs with the exact same `sandboxes: read_write`-only key:
    - `POST /mcp` `list_sandboxes` (`rndr-id: 485d43cf-c55a-b848`) → `200`, `{"sandboxes":[]}` (executes `List` without filtering `metadataAgentSession` on `KeyAgentsView`).
    - `POST /mcp` `stop_sandbox` (`rndr-id: c4d943c7-46e3-c35e`), `suspend_sandbox` (`rndr-id: dc1ac0dc-b975-5c01`), and `list_sandbox_executions` (`rndr-id: b7700e6e-1951-54e1`) → all pass the key gate directly into `ownedSandbox` / `lifecycle` / `executionsTarget` (returning `SANDBOX_NOT_FOUND` on nonexistent probe ID, and operating on any live agent-session sandbox in the workspace without checking `KeyAgentsView` / `KeyAgentsManage`).
- **Attribution:** server (`lego/backend/internal/sandbox`)
- **Root cause:**
  - `lego/backend/internal/sandbox/service.go:1728-1739` (`list`): iterates every OpenSandbox in the workspace's namespace, checking only `validOwnedSandbox` and `ownerCheck` — never checking `r.Metadata[metadataAgentSession] != ""` against `s.KeyGrantAllows(ctx, core.KeyAgentsView)`.
  - `lego/backend/internal/sandbox/service.go:771-788` (`ownedSandbox`): shared by `Get` (`:1922`), `GetDetailed` (`group_sandboxes.go:341`), `Suspend`/`Resume`/`Terminate` → `lifecycle` (`:2013`, with `:2104-2110` explicitly handling `metadataAgentSession` on terminate), `executionsTarget` (`executions.go:231` → `ListExecutions`/`GetExecution`), `ListEvents` (`events.go:225`), and `CreateSnapshot` (`snapshots.go:393`). It checks only `mayAccessSandbox` (`owner == caller || isWorkspaceAdmin`), never checking `KeyGrantAllows` when `raw.Metadata[metadataAgentSession] != ""`.
  - `lego/backend/internal/sandbox/records.go:132-208` (`endedSandbox` / `endedSandboxes`): persisted `SandboxRecord.View` (`sandboxFromOpenSandbox`, `service.go:812-841`) does not retain or enforce an agent-session marker for `KeyAgentsView` filtering after termination (`orEnded` / `status=terminated` lists).
- **Fix:**
  - Add a shared helper in `lego/backend/internal/sandbox/` (e.g., `requireAgentSessionKeyGrant(ctx, raw, action)`): when `raw.Metadata[metadataAgentSession] != ""`, check `s.KeyGrantAllows(ctx, action)` (using `core.KeyAgentsView` for `Get`, `GetDetailed`, `ListExecutions`, `GetExecution`, `ListEvents`, and `core.KeyAgentsManage` for `Suspend`, `Resume`, `Terminate`, `CreateSnapshot`; fail closed on lookup error, returning `core.NewKeyPermissionDeniedError([]core.KeyAction{action})` — or hiding from `List` / returning `SANDBOX_NOT_FOUND` on reads so an ungranted key cannot probe agent-session IDs as an existence oracle).
  - In `sandbox.Service.list` (`service.go:1730-1739`), skip any `r` with `r.Metadata[metadataAgentSession] != ""` when the caller's API key lacks `core.KeyAgentsView` (computing the key grant once before the loop alongside `ownerCheck`).
  - Persist whether a recorded sandbox belonged to an agent session (or check `box.ungrouped` / a dedicated field in `store.SandboxRecord` / view JSON) so `endedSandbox` and `endedSandboxes` (`records.go:132-208`) apply the exact same `core.KeyAgentsView` gate for terminated agent-session sandboxes.
  - Coordinate with `w34-routine/168` (which adds `KeyAgentsManage` to `authorizeExecTarget`, `authorizeFileTarget`, `shell-ticket`, and native SSH) so **every** `sandbox.Service` verb consistently enforces `agents` permission boundaries on `metadataAgentSession` sandboxes across MCP, REST, and GraphQL.
- **Blast radius:** `lego/backend/internal/sandbox/{service,executions,events,records,snapshots,group_sandboxes}.go` and `lego/backend/internal/sandbox/*_test.go`. Plain (non-agent-session) sandboxes and human sessions (which have no key grant restriction) are unaffected.
- **Regression checks:**
  - Unit tests in `lego/backend/internal/sandbox/` with a live and ended `metadataAgentSession: "ags-1"` sandbox alongside a plain `sbx-1` sandbox, verifying:
    1. A scoped `sandboxes: read_write` API key (zero `agents` grant) sees only `sbx-1` in `List` (live and `status=terminated`) and is denied (`api_key_permission_denied` or `SANDBOX_NOT_FOUND`, never mutating or leaking) on `Get`, `GetDetailed`, `ListExecutions`, `GetExecution`, `ListEvents`, `Suspend`, `Resume`, and `Terminate` for the agent-session sandbox.
    2. A scoped key holding `sandboxes: read` + `agents: read` can read the agent-session sandbox and its history, while `Suspend`/`Resume`/`Terminate` still require `agents: read_write` (`KeyAgentsManage`).
    3. A scoped key holding `sandboxes: read_write` + `agents: read_write` (and human sessions) retains full access.
  - `cd lego/backend && go test ./internal/sandbox/... ./internal/api/...` passes.
  - Post-deploy live check: repeat the `sandboxes: read_write`-only key probes alongside an active agent session (or verify in staging/test) and confirm zero agent-session leakage or mutation.
- **Unverified:** Direct live mutation against a running agent-session sandbox was not performed because `bex-canary` had zero running agent sessions and spawning a billed agent-session sandbox is outside the free-only QA budget; the missing `KeyAgentsView`/`KeyAgentsManage` checks across `List`, `ownedSandbox`, `lifecycle`, `executionsTarget`, `ListEvents`, and `endedSandbox(es)` were verified directly in source and paired with live `sandboxes: read_write`-only API key controls proving `agents` tools are denied while all `sandbox` verbs pass the key-grant gate into `sandbox.Service`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `ownedSandbox`, `metadataAgentSession`, `KeySandboxesView`, `KeySandboxesManage`, and `KeySandboxesHistory` — `w34-routine/168` covers only `shell-ticket`, `authorizeExecTarget`, `authorizeFileTarget`, and native SSH (`sandbox_execution: execute`-only keys) and explicitly noted `ownedSandbox` / `sandboxes: read_write` as an unaudited follow-up; zero items cover `List`, `Get`, `GetDetailed`, `Suspend`, `Resume`, `Terminate`, `ListExecutions`, `GetExecution`, `ListEvents`, or `endedSandbox(es)`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR118-security-review-scoped-api-keys.md`. Not deploy lag (zero diff in all five files between deployed pin `546d61ac7343` and `origin/main` `0e3feb54c6`).
- **Estimate:** ~40m
