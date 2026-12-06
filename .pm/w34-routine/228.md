# 228 — `core.KeyPermissionCatalog` advertises `agents: read` (`KeyAgentsView`) and `git: read` (`KeyGitView`) with `requiredRole: "viewer"` despite `RelCanOperate` / `RelCanCreate` enforcement across 27 read verbs

Why: `lego/backend/internal/core/keygrant.go:403,412` declare both `agents: read` (`KeyAgentsView`) and `git: read` (`KeyGitView`) with `rels(RelCanView)` (`requiredRole: "viewer"`), contradicting the catalog's own rule (`keygrant.go:276-281`: "the relation bex's own verbs decide its actions with, the strongest where a level bundles several") — because 22 of 23 verbs gated by `KeyAgentsView` require `core.RelCanOperate` (Contributor: all 11 session-read verbs) or `core.RelCanCreate` (Developer: all 11 automation, skill, agent-secret, and repository-environment read verbs, leaving only `GetEnvironment` at `RelCanView`), and `github/service.go:851-861` upgraded all 4 repository-read verbs under `KeyGitView` (`ListRepos`, `ListBranches`, `ProbeRepoTree`, `DetectRepoRuntime`) to `repoReadRelation = core.RelCanCreate` (Developer) on 2026-11-22 (while `agentsessions/mcp.go:404` also still tells callers `"every member can read [skills]"`). As a result, `MCP list_api_key_permissions`, `REST GET /v1/api-keys/permissions`, and `GraphQL apiKeyPermissionCatalog` advertise both permissions as `requiredRole: "viewer"` (`grantable: true` for Viewers and Contributors), allowing them to mint scoped keys whose creator ceiling unconditionally fails `403 FORBIDDEN` on every session, automation, skill, agent-secret, repository-environment, and repository read.

### `list_api_key_permissions`, `GET /v1/api-keys/permissions`, and GraphQL `apiKeyPermissionCatalog` advertise `agents: read` and `git: read` as Viewer-grantable despite Contributor/Developer enforcement

- **Severity:** major
- **Versions:** deployed pin `682f8608ed` (`2bce5149f7e1`, active during run; zero diff in `lego/backend/internal/core/keygrant.go`, `lego/backend/internal/agentsessions/`, or `lego/backend/internal/github/` vs `HEAD` `19a47ff1fa`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-28, endpoints `/mcp` (`https://api.bex.co/mcp`), `/mcp/cloud-agents`, REST `/v1/api-keys/permissions`, and GraphQL `apiKeyPermissionCatalog`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted all-permissions API key (`94abf70c-af94-486a-bbab-8da20520b832`) and scoped read-only API key (`f2dd7ee1-d79e-401b-a17f-671870825da7`, holding `agents: read` without `git: read`), both revoked after run
- **Repro:**
  ```sh
  # 1. Inspect agents: read and git: read in the permission catalog across MCP, REST, and GraphQL:
  python3 scripts/qa-mcp.py --key-file <all-key.json> call list_api_key_permissions \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g"}'
  python3 scripts/qa-mcp.py --key-file <all-key.json> rest GET \
    '/v1/api-keys/permissions?ownerId=tea-daif693dqjvc73e7as3g'
  python3 scripts/qa-mcp.py --key-file <all-key.json> graphql \
    'query { apiKeyPermissionCatalog(ownerId: "tea-daif693dqjvc73e7as3g") { id permissions { id levels { level requiredRole grantable actions { id } } } } }'

  # 2. Verify live operations gated by KeyAgentsView and KeyGitView:
  python3 scripts/qa-mcp.py --key-file <ro-key.json> call list_agent_sessions '{"workspaceId":"tea-daif693dqjvc73e7as3g"}'
  python3 scripts/qa-mcp.py --key-file <ro-key.json> call list_agent_skills '{"workspaceId":"tea-daif693dqjvc73e7as3g"}'
  python3 scripts/qa-mcp.py --key-file <ro-key.json> call list_agent_automations '{"workspaceId":"tea-daif693dqjvc73e7as3g"}'
  python3 scripts/qa-mcp.py --key-file <ro-key.json> call list_agent_secrets '{"workspaceId":"tea-daif693dqjvc73e7as3g"}'
  python3 scripts/qa-mcp.py --key-file <ro-key.json> call list_agent_repo_environments '{"workspaceId":"tea-daif693dqjvc73e7as3g"}'
  python3 scripts/qa-mcp.py --key-file <ro-key.json> call list_repos '{"workspaceId":"tea-daif693dqjvc73e7as3g"}'

  # 3. Compare catalog rels(RelCanView) against actual RBAC checks in the verbs:
  #    - KeyAgentsView (core/keygrant.go:403):
  #        * RelCanView (Viewer): ONLY Environment (agentsessions/environment.go:418)
  #        * RelCanOperate (Contributor): Capabilities (service.go:1130), List (:1326),
  #          Transcript (:1529), ToolOutput (:1609), Get (:1661), Wait (wait.go:118,204),
  #          Tree (lineage.go:362), ModelCost (modelcost.go:78), QueuedMessages (queue.go:321),
  #          GetAttachment/AttachmentInline/ListAttachments (attachments.go:313,335,389)
  #        * RelCanCreate (Developer): AgentAutomations/AgentAutomation/AgentAutomationRuns
  #          (automations.go:271,309; automation_run.go:106), AgentSkills/AgentSkill/
  #          AgentSkillVersions/AgentSkillVersion (skills.go:185,205; skills_versions.go:104,138),
  #          AgentSecrets (secrets.go:200), RepoEnvironments/RepoEnvironmentBuilds/
  #          RepoEnvironmentBuild (repo_environment.go:166; repo_environment_builds.go:183,221)
  #    - KeyGitView (core/keygrant.go:412):
  #        * RelCanView (Viewer): ListConnections, GetConnection (github/service.go:742,765)
  #        * RelCanCreate (Developer): ListRepos, ListBranches, ProbeRepoTree, DetectRepoRuntime
  #          (github/service.go:861,875,956,1032; runtime_detection.go:96)
  ```
- **Expected / actual:**
  - **Expected:** Per `lego/backend/internal/core/keygrant.go:276-281`, every permission level's `Relations` (and surfaced `requiredRole` / `grantable`) must match the workspace relation its verbs actually require (the strongest relation when a level bundles several, or split levels if Viewer-only reads are meant to be granted separately). A Viewer or Contributor must not be shown `agents: read` (`"View agent sessions, automations, skills, and repository environments"`) or `git: read` (`"View Git connections and repositories"`) as `requiredRole: "viewer"` and `grantable: true` when the creator ceiling immediately rejects 22 of 23 `agents.view` verbs (for Viewers; 11 of 23 for Contributors) and every repository read under `git.view`. Likewise, `create_agent_skill`'s tool description (`agentsessions/mcp.go:404`) must not claim `"every member can read them"` while `AgentSkills` / `AgentSkill` enforce `RelCanCreate` (Developer only).
  - **Actual:**
    - `MCP list_api_key_permissions`, `REST GET /v1/api-keys/permissions`, and `GraphQL apiKeyPermissionCatalog` all report `"requiredRole": "viewer"` for both `agents: read` (`agents.view`) and `git: read` (`git.view`).
    - A workspace Viewer passes `RequireGrantableKeyGrant` (`apikeys/service.go:386`) for both permissions, yet every session, automation, skill, agent-secret, repository-environment, and repository read fails `403 FORBIDDEN` via the creator ceiling (and a Contributor-minted key fails `403 FORBIDDEN` on every automation, skill, agent-secret, repository-environment, and repository read).
- **Wire evidence:**
  - `POST https://api.bex.co/mcp` `list_api_key_permissions` (`rndr-id: eea108b1-cc3b-7130`) → `200`:
    - `cloud_agents` → `agents` level `read`: `{"actions":[{"bex":true,"id":"agents.view","name":"View agent sessions, automations, skills, and repository environments"}],"grantable":true,"level":"read","name":"Read","requiredRole":"viewer"}`
    - `git` → `git` level `read`: `{"actions":[{"bex":true,"id":"git.view","name":"View Git connections and repositories"}],"grantable":true,"level":"read","name":"Read","requiredRole":"viewer"}`
  - `GET https://api.bex.co/v1/api-keys/permissions?ownerId=tea-daif693dqjvc73e7as3g` (`rndr-id: ae9564e3-cba7-6f49`) → `200`: identical `"requiredRole":"viewer"` on both `agents: read` and `git: read`.
  - `POST https://api.bex.co/graphql` `apiKeyPermissionCatalog` (`rndr-id: 74affdc0-eb3e-4dee`) → `200`: identical `"requiredRole":"viewer"` on both `agents: read` and `git: read`.
  - Live controls confirming the affected verbs are routed through `KeyAgentsView` / `KeyGitView` (Admin-minted keys):
    - `ro` key (`agents: read`, no `git: read`): `list_agent_sessions` (`2518b619-5177-669a`), `list_agent_skills` (`3fef44bb-d81a-86a6`), `list_agent_automations` (`5fba4ac7-7a3b-e703`), `list_agent_secrets` (`5276ce30-6ddb-24b6`), `list_agent_repo_environments` (`4713acb1-195a-11bc`) → `200`; `list_repos` (`3e44651f-66d4-aafb`) → `isError: true`, `"api_key_permission_denied: this API key is not granted the permission this request needs: View Git connections and repositories"`.
    - `all` key: `list_repos` (`06f70722-2863-6f75`) → `200` `{"repos":[]}`, `REST GET /v1/repos` (`9f81c970-8d4f-8c10`) → `200` `[]`, `GQL Query.repos` (`8008ed7c-c391-cd15`) → `200` `{"data":{"repos":[]}}`.
- **Attribution:** server (`lego/backend/internal/core`, `lego/backend/internal/agentsessions`)
- **Root cause:**
  - `lego/backend/internal/core/keygrant.go:402-405` defines `agents: read` with `rels(RelCanView)` instead of the actual relations enforced by `agentsessions` (`RelCanOperate` for session reads at `service.go:1130,1326,1529,1609,1661`, `wait.go:118,204`, `lineage.go:362`, `modelcost.go:78`, `queue.go:321`, `attachments.go:313,335,389`, and `RelCanCreate` for automations/skills/secrets/repo-environments at `automations.go:271,309`, `automation_run.go:106`, `skills.go:185,205`, `skills_versions.go:104,138`, `secrets.go:200`, `repo_environment.go:166`, `repo_environment_builds.go:183,221`).
  - `lego/backend/internal/core/keygrant.go:411-414` still defines `git: read` with `rels(RelCanView)` from before `github/service.go:851-861` upgraded `repoReadRelation` to `core.RelCanCreate` on 2026-11-22 (its own comment notes: "Until 2026-11-22 they were member reads").
  - `lego/backend/internal/agentsessions/mcp.go:404` still describes `create_agent_skill` with `"Skills are instructions, not secrets: every member can read them"`, contradicting `skills.go:182-210` (`core.RelCanCreate`, Developer only).
- **Fix:**
  - Decide and align `core.KeyPermissionCatalog` (`lego/backend/internal/core/keygrant.go:403,412`) with verb RBAC enforcement:
    - Update `agents: read` (`keygrant.go:403`) from `rels(RelCanView)` to `rels(RelCanCreate)` (`requiredRole: "developer"`, or `rels(RelCanOperate)` if Contributor session-read keys are intentionally supported while documenting/splitting Developer-only automation/skill/secret/repo-environment reads — per `keygrant.go:277-279`, "the strongest where a level bundles several" points to `rels(RelCanCreate)`).
    - Update `git: read` (`keygrant.go:412`) from `rels(RelCanView)` to `rels(RelCanCreate)` (`requiredRole: "developer"`, matching `github.repoReadRelation`), unless connection-status-only reads are split into their own action.
  - Update `lego/backend/internal/agentsessions/mcp.go:404` (and any matching REST/GraphQL doc strings) so `create_agent_skill` accurately states who may read workspace skills (`Developers and Admins`, matching `skills.go:182-185`), or relax `AgentSkills`/`AgentSkill` if Viewer read was intended.
  - Add a catalog-vs-verb guard test in `lego/backend/internal/core/keygrant_test.go` / `lego/backend/internal/apikeys/` verifying that `agents: read` and `git: read` report the exact `requiredRole` their verbs enforce and refuse minting by lower roles.
  - Surface impact: updates `MCP list_api_key_permissions`, `REST GET /v1/api-keys/permissions`, `GraphQL apiKeyPermissionCatalog`, `CreateAPIKey` / `UpdateAPIKeyPermissions` grantability checks, and the dashboard API key permission picker.
- **Blast radius:** `lego/backend/internal/core/keygrant.go`, `lego/backend/internal/agentsessions/mcp.go`, and catalog/API-key tests in `internal/core/`, `internal/apikeys/`, and `internal/api/`. Existing Developer/Admin-minted keys holding `agents: read` or `git: read` are unaffected; Viewer/Contributor keys could never pass the verb checks anyway.
- **Regression checks:**
  - Unit tests asserting `PermissionCatalog` reports `requiredRole: "developer"` (`grantable: false` for Viewer and Contributor, `grantable: true` for Developer and Admin) on `agents: read` and `git: read`, and `CreateAPIKey` / `UpdateAPIKeyPermissions` refuses lower roles (`403`).
  - `cd lego/backend && go test ./internal/core/... ./internal/apikeys/... ./internal/agentsessions/... ./internal/github/... ./internal/api/...` and `cd lego/operator && make lint` pass.
  - Post-deploy live check: query `list_api_key_permissions`, `GET /v1/api-keys/permissions`, and GraphQL `apiKeyPermissionCatalog` and confirm `requiredRole` matches the enforced RBAC relation on both `agents: read` and `git: read`.
- **Unverified:** Live minting as a non-Admin Viewer or Contributor was not executed because the QA account is workspace Admin; `requiredRole: "viewer"` was confirmed live across MCP, REST, and GraphQL, and `RelCanOperate` / `RelCanCreate` enforcement in all 26 affected verbs is verified directly in source (`agentsessions/*.go`, `github/service.go`, `github/runtime_detection.go`).
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `KeyAgentsView`, `KeyGitView`, `agents.view`, `git.view`, `repoReadRelation`, and `requiredRole` — `w34-routine/109` covers `agent_secrets: write` (`keygrant.go:407`) only, and `w34-routine/063`, `w34-routine/069`, `w34-routine/148` cover `agents: read_write` bypassing `workspaces: read_write` on Admin mutations; none covers `agents: read` or `git: read` advertising `requiredRole: "viewer"`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag.
- **Estimate:** ~30m
