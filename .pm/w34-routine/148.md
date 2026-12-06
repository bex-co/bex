# 148 — Scoped `agents: read_write` API keys bypass `workspaces: read_write` on 6 Admin-only workspace-wide agent skill and repository-environment verbs across `/mcp`, `/mcp/cloud-agents`, REST, and GraphQL

Why: `agentsessions.Service` enforces Admin-only `core.RelCanManage` on all six workspace-wide cloud-agent configuration mutations (`CreateAgentSkill`, `UpdateAgentSkill`, `DeleteAgentSkill`, `SetRepoEnvironment`, `DeleteRepoEnvironment`, `BuildRepoEnvironment`), yet `lego/backend/internal/api/key_permission_ops.go` gates all 18 MCP, REST, and GraphQL routes solely on Developer-level `core.KeyAgentsManage` (`agents: read_write`), letting an admin-minted `agents: read_write`-only key without `workspaces: read_write` inject arbitrary shell `setup`/`checks` scripts into repository environments, trigger image builds, and overwrite or delete workspace-wide skills injected into every member's coding-agent sessions.

### Scoped `agents: read_write` API keys mutate Admin-only workspace agent skills and repository environments without `workspaces: read_write`

- **Severity:** blocker
- **Versions:** deployed pin `9c76d4ae72` (`6ba91ca5b72f`, active on production during run; only unrelated database-upgrade lines changed in `key_permission_ops.go` and zero diff in `agentsessions/{skills,repo_environment,repo_environment_builds}.go` vs `origin/main` `f511677827`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-27, endpoints `/mcp`, `/mcp/cloud-agents`, REST `/v1/agent-skills*` & `/v1/agent-repo-environments*`, and `/graphql`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted scoped API key holding **only** `agents: read_write` (zero `workspaces` grant; revoked after run). All disposable skills (`skl-dc4jeueiskfc73d4gskg`, `skl-dc4jf86iskfc73d4gsog`) and checks-only repo environment (`bex-co/qa-2ecca4-env`) were deleted after run and verified empty.
- **Repro:**

  ```sh
  # 1. Mint a scoped API key with ONLY agents: read_write (no workspaces grant).
  # Control: confirm the key is denied workspace-admin writes:
  python3 scripts/qa-mcp.py --key-file <agents-rw-key.json> call update_billing_info \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","companyName":"ShouldFail"}'
  # -> isError: true ("api_key_permission_denied: ... Update workspace settings, plan, and billing")

  # 2. Skill mutations succeed across /mcp, /mcp/cloud-agents, REST, and GraphQL:
  python3 scripts/qa-mcp.py --key-file <agents-rw-key.json> call create_agent_skill \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","name":"qa-skill","description":"test","body":"hello"}'
  python3 scripts/qa-mcp.py --key-file <agents-rw-key.json> call update_agent_skill \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","ref":"qa-skill","description":"updated"}'
  python3 scripts/qa-mcp.py --key-file <agents-rw-key.json> rest PATCH \
    '/v1/agent-skills/qa-skill?ownerId=tea-daif693dqjvc73e7as3g' \
    '{"description":"rest-updated"}'
  python3 scripts/qa-mcp.py --key-file <agents-rw-key.json> --url https://api.bex.co/mcp/cloud-agents \
    call create_agent_skill \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","name":"qa-skill-ca","description":"ca","body":"hello"}'
  python3 scripts/qa-mcp.py --key-file <agents-rw-key.json> graphql \
    'mutation($o:String!,$r:String!,$i:AgentSkillInput!){ updateAgentSkill(ownerId:$o,ref:$r,input:$i){ id version } }' \
    '{"o":"tea-daif693dqjvc73e7as3g","r":"qa-skill-ca","i":{"description":"gql-updated"}}'

  # 3. Repository environment mutations (checks-only, zero build queued) and build trigger bypass:
  python3 scripts/qa-mcp.py --key-file <agents-rw-key.json> call set_agent_repo_environment \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","repo":"bex-co/qa-env","checks":[{"name":"lint","run":"true"}]}'
  python3 scripts/qa-mcp.py --key-file <agents-rw-key.json> call build_agent_repo_environment \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","repo":"bex-co/qa-env"}'
  # -> passes key-permission & OpenFGA Admin gates to AGENT_REPO_ENVIRONMENT_NOTHING_TO_BUILD (not api_key_permission_denied)
  python3 scripts/qa-mcp.py --key-file <agents-rw-key.json> call delete_agent_repo_environment \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","repo":"bex-co/qa-env"}'
  ```

- **Expected / actual:**
  - **Expected:** Matching `w34-routine/063` (`update_agent_environment`) and `w34-routine/069` (`take_over_agent_automation` / `githubCli`), Admin-only workspace-wide configuration verbs guarded by `core.RelCanManage` must require `core.KeyWorkspaceSettingsManage` (`workspaces: read_write`, `requiredRole: "admin"`) — never Developer-only `agents: read_write` alone. An `agents: read_write`-only key must fail all 18 routes with `api_key_permission_denied`.
  - **Actual:** An admin-minted `agents: read_write`-only key inherits its creator's `RelCanManage` via OpenFGA, passes `keyPermissionOps`'s `{core.KeyAgentsManage}` gate on all 18 routes, and executes full CRUD on workspace-wide skills and repository environments (plus triggers builds) across `/mcp`, `/mcp/cloud-agents`, REST, and GraphQL.
- **Wire evidence:**
  - Control: `POST /mcp` `update_billing_info` (`rndr-id: 638b8c02-500c-4030`) → `200`, `isError: true`, `"api_key_permission_denied: this API key is not granted the permission this request needs: Update workspace settings, plan, and billing"`.
  - Skills bypass:
    - `POST /mcp` `create_agent_skill` (`rndr-id: 2dd2aeb0-ad32-f895`) → `200 OK`, `id: "skl-dc4jeueiskfc73d4gskg"`, `version: 1`.
    - `POST /mcp` `update_agent_skill` (`rndr-id: fbcbc073-0d23-a790`) → `200 OK`, `version: 2`.
    - `PATCH /v1/agent-skills/qa-2ecca4-skill?ownerId=tea-daif693dqjvc73e7as3g` (`rndr-id: e935e046-5dbe-c4d5`) → `200 OK`, `version: 3`.
    - `POST /mcp` `delete_agent_skill` (`rndr-id: daff078c-c6e7-fd25`) → `200 OK`, `{"deleted":true}`.
    - `POST /mcp/cloud-agents` `create_agent_skill` (`rndr-id: 879ec1a3-fcf7-df5a`) → `200 OK`, `id: "skl-dc4jf86iskfc73d4gsog"`.
    - `POST /graphql` `updateAgentSkill` (`rndr-id: 5c4914e5-e639-f023`) → `200 OK`, `version: 2`.
    - `POST /mcp/cloud-agents` `delete_agent_skill` (`rndr-id: 159ea42e-97e6-4155`) → `200 OK`, `{"deleted":true}`.
  - Repository-environment bypass:
    - `POST /mcp` `set_agent_repo_environment` (`rndr-id: 972a2d52-4c85-f382`) → `200 OK`, `repo: "bex-co/qa-2ecca4-env"`.
    - `POST /mcp` `build_agent_repo_environment` (`rndr-id: be933df3-c47b-62e6`) → passed key gate & OpenFGA to `AGENT_REPO_ENVIRONMENT_NOTHING_TO_BUILD` (and nonexistent repo `rndr-id: 977b4a12-279b-610b` / REST `POST /v1/agent-repo-environments/.../builds` `rndr-id: 5ac88bfb-d587-5b4b` → `404 AGENT_REPO_ENVIRONMENT_NOT_FOUND`, not `403 api_key_permission_denied`).
    - `PUT /v1/agent-repo-environments/bex-co/qa-2ecca4-env?ownerId=tea-daif693dqjvc73e7as3g` (`rndr-id: 56e14909-3643-72b3`) → `200 OK`.
    - `POST /graphql` `setAgentRepoEnvironment` (`rndr-id: 999b4b43-0e03-3158`) → `200 OK`.
    - `POST /mcp` `delete_agent_repo_environment` (`rndr-id: 39882b9e-245a-7409`) → `200 OK`, `{"deleted":true}`.
- **Attribution:** server (`lego/backend/internal/api/key_permission_ops.go` + `lego/backend/internal/core/keygrant.go`)
- **Root cause:**
  - All six service methods enforce Admin-only `core.RelCanManage`:
    - `agentsessions.Service.{CreateAgentSkill,UpdateAgentSkill,DeleteAgentSkill}` (`lego/backend/internal/agentsessions/skills.go:214,247,281`)
    - `agentsessions.Service.{SetRepoEnvironment,DeleteRepoEnvironment}` (`lego/backend/internal/agentsessions/repo_environment.go:189,232`)
    - `agentsessions.Service.BuildRepoEnvironment` (`lego/backend/internal/agentsessions/repo_environment_builds.go:247`)
  - Yet `lego/backend/internal/api/key_permission_ops.go` maps all 18 routes solely to `{core.KeyAgentsManage}` (part of `agents: read_write`, `rels(RelCanView, RelCanCreate)` = Developer role at `lego/backend/internal/core/keygrant.go:404`):
    - GraphQL: `key_permission_ops.go:74` (`buildAgentRepoEnvironment`), `:89` (`createAgentSkill`), `:121` (`deleteAgentRepoEnvironment`), `:124` (`deleteAgentSkill`), `:213` (`setAgentRepoEnvironment`), `:297` (`updateAgentSkill`).
    - MCP (`/mcp` and `/mcp/cloud-agents`): `key_permission_ops.go:515` (`build_agent_repo_environment`), `:525` (`create_agent_skill`), `:551` (`delete_agent_repo_environment`), `:555` (`delete_agent_skill`), `:749` (`set_agent_repo_environment`), `:776` (`update_agent_skill`).
    - REST: `key_permission_ops.go:803` (`DELETE /v1/agent-repo-environments/{owner}/{repo}`), `:807` (`DELETE /v1/agent-skills/{ref}`), `:1038` (`PATCH /v1/agent-skills/{ref}`), `:1072` (`POST /v1/agent-repo-environments/{owner}/{repo}/builds`), `:1082` (`POST /v1/agent-skills`), `:1179` (`PUT /v1/agent-repo-environments/{owner}/{repo}`).
  - Because `core.KeyAgentsManage`'s catalog copy (`lego/backend/internal/core/keygrant.go:266`) explicitly bundles `"skills, and repository environments"` under Developer-level `agents: read_write`, an admin who mints a scoped `agents: read_write` key for CI or session automation unknowingly grants workspace-Admin modification of shared agent skills and repo-environment build/check scripts.
- **Fix:**
  - Update all 18 entries in `lego/backend/internal/api/key_permission_ops.go` to require `core.KeyWorkspaceSettingsManage` (either `{core.KeyAgentsManage, core.KeyWorkspaceSettingsManage}` or `{core.KeyWorkspaceSettingsManage}`, matching the convention chosen for `w34-routine/063` `update_agent_environment` and `w34-routine/069`).
  - Update `KeyAgentsManage`'s description in `lego/backend/internal/core/keygrant.go:266` (and any generated permission catalog snapshots/tests) so it no longer promises skill or repository-environment mutations under Developer-level `agents: read_write`.
  - Keep read routes (`list_agent_skills`, `get_agent_skill*`, `list_agent_repo_environments*`, `get_agent_repo_environment_build`) on `core.KeyAgentsView`.
- **Blast radius:** `lego/backend/internal/api/key_permission_ops.go`, `lego/backend/internal/core/keygrant.go`, any key-permission catalog snapshot tests, and scoped-key API tests in `lego/backend/internal/api/`.
- **Regression checks:**
  - Add unit/integration tests verifying an admin-minted `agents: read_write`-only key receives `api_key_permission_denied` on all 6 verbs across `/mcp`, `/mcp/cloud-agents` (for skills), REST, and GraphQL, while a key with `workspaces: read_write` (plus `agents: read_write` if both required) succeeds.
  - `cd lego/backend && go test ./internal/core/... ./internal/api/... ./internal/agentsessions/...` passes.
  - Post-deploy live check: repeat the `agents: read_write`-only key repro on `create_agent_skill` (`/mcp` and `/mcp/cloud-agents`) and `set_agent_repo_environment` and confirm `api_key_permission_denied`.
- **Unverified:** Did not trigger an actual remote image build on `build_agent_repo_environment` (used a checks-only repo environment and a nonexistent repo name to prove the key-permission and OpenFGA Admin gates were bypassed without spending build compute).
- **Dedupe / non-goals / deploy lag:** Distinct from `w34-routine/063` (`update_agent_environment`), `w34-routine/069` (`update_agent_session` / `take_over_agent_automation` / `githubCli`), `w34-routine/091` (no-op `UpdateAgentSkill` version bump), `w34-routine/096` (skill `updatedBy`/`createdBy` UUIDs), `w34-routine/109` (`agent_secrets` `requiredRole`), `w34-routine/110` (blank repo step command), `w34-routine/113` (secret-delete rebuild), and `w34-routine/117` (audit deferral). Not in `.pm/DO_NOT_DO.md`. Not deploy lag (`6ba91ca5b72f..f511677827` touched only unrelated Postgres upgrade lines in `key_permission_ops.go`).
- **Estimate:** ~35m
