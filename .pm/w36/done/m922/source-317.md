# 317 — Blueprint `ungrouped.envVarGroups` silently ignores ungrouping environment-scoped environment groups on plan and apply across MCP, REST, and GraphQL

Why: `lego/backend/internal/apps/deploy.go:2882` calls `mergeDecls(m.EnvVarGroups, ungrouped.EnvVarGroups, false)` with a stale comment (`:2811`, `"env groups intentionally do not"`) predating environment-scoped env groups, `parsedEnvGroup` (`:684-693`) has no `ungrouped bool` field, `planEnvGroupMove` (`lego/backend/internal/apps/blueprint_state_plan.go:719`) returns `nil` whenever `group.grouping == ""`, and `applyStackEnvGroups` (`deploy.go:1297-1301`) only queues `envGroupMove` when `g.grouping != ""`. As a result, declaring an existing environment-scoped env group under `ungrouped.envVarGroups` plans as `noop` and leaves the group trapped in its environment on apply — and moving a service and its linked env group together under `ungrouped:` ungroups the service while leaving the env group in the old environment with a cross-scope link.

## Finding

- **Severity:** major
- **Versions:**
  - Repo `origin/main` `HEAD`: `9eb56cca6baa78c42484d29c6a8fcee800b9445a`
  - Deployed platform pin: `1f9f8125e197` (`deploy/gitops/platform/base/kustomization.yaml`, commit `5c6ba019126feaa2c7210b92ff9fce33e56c921d`) — post-pin backend commits (`8871d6da28`, `9eb56cca6b`) do not touch `lego/backend/internal/apps/deploy.go` or `blueprint_state_plan.go` (zero deploy lag)
  - Pinned Render MCP contract: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1` (`lego/backend/internal/api/openapi/render-mcp-tools.json`)
  - MCP handshake: `protocolVersion: "2025-06-18"`, `serverInfo: {"name": "bex", "version": "0.1.0"}`
  - Target endpoints: `https://api.bex.co/mcp`, `https://api.bex.co/v1/blueprints/validate`, `https://api.bex.co/graphql`
- **Context:**
  - Workspace: `bex-canary` (`tea-daif693dqjvc73e7as3g`, Scale plan, all-permissions API key)
  - Disposable fixtures (all deleted and confirmed `404`): project `prj-dc6gl10dmphc738qbvk0` (`qa-20261130-a4c43f-proj`), environment `evm-dc6gl10dmphc738qbvkg` (`qa-env`), environment-scoped env group `evg-dc6gl5odmphc738qbvlg` (`qa-20261130-a4c43f-grp`, `environmentId: evm-dc6gl10dmphc738qbvkg`), free image web service `srv-dc6gl5qqemrc73bhgfv0` (`qa-20261130-a4c43f-svc`, placed in `evm-dc6gl10dmphc738qbvkg`)
- **Repro:**

  ```bash
  # 1. Create a project/environment, an environment-scoped env group, and a linked service in it
  python3 scripts/qa-mcp.py --key-file "$KEY" call create_project \
    '{"name":"qa-ug-proj","environments":[{"name":"qa-env"}]}'
  python3 scripts/qa-mcp.py --key-file "$KEY" call create_env_group \
    '{"name":"qa-ug-grp","environmentId":"<env-id>","envVars":[{"key":"FOO","value":"bar"}]}'
  python3 scripts/qa-mcp.py --key-file "$KEY" call create_web_service \
    '{"name":"qa-ug-svc","plan":"free","environmentId":"<env-id>","image":{"imagePath":"docker.io/traefik/whoami:latest"}}'
  python3 scripts/qa-mcp.py --key-file "$KEY" call link_env_group \
    '{"envGroupId":"<evg-id>","serviceId":"<srv-id>"}'

  # 2. Validate & apply a Blueprint moving the env group (and/or its linked service) to ungrouped:
  YAML='ungrouped:
    envVarGroups:
      - name: qa-ug-grp
        envVars:
          - key: FOO
            value: bar
    services:
      - type: web
        name: qa-ug-svc
        runtime: image
        plan: free
        image:
          url: docker.io/traefik/whoami:latest'

  python3 scripts/qa-mcp.py --key-file "$KEY" call validate_bex_yml "{\"yaml\":$(jq -Rn --arg y "$YAML" '$y')}"
  python3 scripts/qa-mcp.py --key-file "$KEY" rest POST /v1/blueprints/validate "{\"bexYaml\":$(jq -Rn --arg y "$YAML" '$y')}"
  python3 scripts/qa-mcp.py --key-file "$KEY" gql \
    'query($y: String!) { validateBlueprint(bexYaml: $y) { valid planActions { operation kind name changedFields { path from to } } } }' \
    "{\"y\":$(jq -Rn --arg y "$YAML" '$y')}"
  python3 scripts/qa-mcp.py --key-file "$KEY" call deploy "{\"yaml\":$(jq -Rn --arg y "$YAML" '$y')}"
  python3 scripts/qa-mcp.py --key-file "$KEY" call get_env_group '{"envGroupId":"<evg-id>"}'
  python3 scripts/qa-mcp.py --key-file "$KEY" call get_service '{"serviceId":"<srv-id>"}'
  ```

- **Expected / actual:**
  - **Expected:** Matching `ungrouped.services`, `ungrouped.databases`, and `ungrouped.keyValues`, declaring an existing environment-scoped env group under `ungrouped.envVarGroups` plans an `update` with `changedFields: [{"path": "environment", "from": "<project> / <env>", "to": "ungrouped"}]` (while top-level `envVarGroups:` continues to leave its current environment unchanged), and `deploy` / Blueprint sync calls `SetGroupEnvironment(ctx, name, "")` to move the group to workspace scope. When moved alongside its linked service under `ungrouped:`, both end up ungrouped with a valid workspace-scoped link.
  - **Actual:**
    - On validate (MCP, REST, and GraphQL), `ungrouped.envVarGroups` returns `operation: "noop"` with no `changedFields`, while the control `ungrouped.services` returns `operation: "update"` with `changedFields: [{"path": "environment", "from": "qa-20261130-a4c43f-proj / qa-env", "to": "ungrouped"}, {"path": "project"}]`.
    - On `deploy`, the env group stays pinned to `environmentId: "evm-dc6gl10dmphc738qbvkg"`.
    - When both the linked service and env group are declared under `ungrouped:`, `deploy` ungroups the service (`environmentId` cleared) while leaving `evg-dc6gl5odmphc738qbvlg` scoped to `evm-dc6gl10dmphc738qbvkg` and still linked to the now-ungrouped service — creating a cross-scope link that `validateGroupServiceEnvironment` (`ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH`) otherwise forbids.
- **Wire evidence:**
  - Standalone `ungrouped.envVarGroups` validate:
    - MCP `validate_bex_yml` (`rndr-id: f1f47126-7c8b-6b67`, 346 ms) → `200`, `planActions: [{"operation":"noop","kind":"envVarGroup","name":"qa-20261130-a4c43f-grp","resourceId":"evg-dc6gl5odmphc738qbvlg","sourcePath":"#/ungrouped/envVarGroups/0"}]`.
    - REST `POST /v1/blueprints/validate` (`rndr-id: ac42f0a3-fb3e-ae9e`, 315 ms) → `200`, identical `operation: "noop"`.
    - GraphQL `Query.validateBlueprint` (`rndr-id: 26b5265b-1285-cc38`, 277 ms) → `200`, identical `operation: "noop"`.
  - Control `ungrouped.services` validate:
    - MCP `validate_bex_yml` (`rndr-id: e333337a-0e85-2433`, 287 ms) → `200`, `operation: "update"`, `changedFields: [{"from":"qa-20261130-a4c43f-proj / qa-env","path":"environment","to":"ungrouped"},{"path":"project"}]`.
  - Standalone `ungrouped.envVarGroups` apply:
    - MCP `deploy` (`rndr-id: ce84bced-c9fc-19fa`, 702 ms) → `200`.
    - MCP `get_env_group` (`rndr-id: 82dad795-392a-cfe6`) → `200`, `"environmentId": "evm-dc6gl10dmphc738qbvkg"` unchanged.
  - Combined linked service + env group under `ungrouped:`:
    - MCP `link_env_group` (`rndr-id: a038cfb8-ce43-a927`) → `200`.
    - MCP `validate_bex_yml` (`rndr-id: 3f62f549-fcce-cbce`) → `200`, env group `operation: "noop"`, service `operation: "update"` to `"ungrouped"`.
    - MCP `deploy` (`rndr-id: cab6f729-9f53-82cf`) → `200`.
    - MCP `get_service` → `200`, `srv-dc6gl5qqemrc73bhgfv0` has no `environmentId`/`projectId` while still listing `linkedEnvGroupIds: ["evg-dc6gl5odmphc738qbvlg"]`.
    - MCP `get_env_group` (`rndr-id: 95d5e0cd-7f98-378f`) → `200`, `evg-dc6gl5odmphc738qbvlg` still has `"environmentId": "evm-dc6gl10dmphc738qbvkg"` and `serviceLinks: [{"id":"srv-dc6gl5qqemrc73bhgfv0",...}]`.
- **Runtime evidence:** Confirmed on live workspace state via `get_env_group` and `get_service` immediately after both `deploy` calls: `evg-dc6gl5odmphc738qbvlg` retained `environmentId: "evm-dc6gl10dmphc738qbvkg"` while `srv-dc6gl5qqemrc73bhgfv0` lost `environmentId` and `projectId`.
- **Attribution:** Shared backend Blueprint parser/planner/applier bug in `lego/backend/internal/apps/deploy.go` and `lego/backend/internal/apps/blueprint_state_plan.go`, exposed identically across MCP (`validate_bex_yml`, `preview_blueprint`, `deploy`, `sync_blueprint`), REST (`POST /v1/blueprints/validate`, Blueprint create/sync), and GraphQL (`Query.validateBlueprint`, Blueprint mutations).
- **Root cause:**
  1. `lego/backend/internal/apps/deploy.go:2882` passes `markUngrouped = false` in `mergeDecls(m.EnvVarGroups, ungrouped.EnvVarGroups, false)` (comment `:2811` states `"env groups intentionally do not"`, predating environment-scoped env groups), whereas `services` (`:2880`) and `databases` (`:2881`) pass `true`.
  2. `parsedEnvGroup` (`lego/backend/internal/apps/deploy.go:684-693`) has no `ungrouped bool` field, so `parseCompiledStack` (`:2918-2926`) drops `egDecl.ungrouped`.
  3. `planEnvGroupMove` (`lego/backend/internal/apps/blueprint_state_plan.go:717-759`) returns `nil` at `:719` whenever `group.grouping == ""`, never checking `group.ungrouped` to emit `{"path": "environment", "from": placements.envLabels[current], "to": "ungrouped"}`.
  4. `applyStackEnvGroups` (`lego/backend/internal/apps/deploy.go:1297-1301`) only appends an `envGroupMove` when `g.grouping != ""`, never queueing `envGroupMove{name: g.name, environmentID: ""}` for `g.ungrouped` to call `s.EnvGroups.SetGroupEnvironment(ctx, g.name, "")`.
- **Fix:**
  1. Change `lego/backend/internal/apps/deploy.go:2882` to `mergeDecls(m.EnvVarGroups, ungrouped.EnvVarGroups, true)` (updating comment `:2809-2811`), add `ungrouped bool` to `parsedEnvGroup` (`:684-693`), and copy `pg.ungrouped = egDecl.ungrouped` at `:2924-2925`.
  2. In `planEnvGroupMove` (`lego/backend/internal/apps/blueprint_state_plan.go:717-759`):
     - Return early only when `group.grouping == "" && !group.ungrouped` (so top-level `envVarGroups:` still preserves current scope).
     - When `group.ungrouped` is true: if `!unknown && current == ""`, return `nil` (already workspace-scoped); otherwise emit `BlueprintFieldChange{Path: "environment", From: placements.envLabels[current], To: "ungrouped"}` (moving to workspace scope never strands a linked service, so `refuseStrandedEnvGroupMove` is skipped).
  3. In `applyStackEnvGroups` (`lego/backend/internal/apps/deploy.go:1297-1301`): when `g.ungrouped` is true, append `envGroupMove{name: g.name, environmentID: ""}` so `applyStackEnvGroupMoves` calls `s.EnvGroups.SetGroupEnvironment(ctx, g.name, "")` (which routes through `MoveEnvGroup(ctx, g.ID, "")`, preserving `PROTECTED_ENVIRONMENT_ADMIN_REQUIRED` exit guards and deferred `fromGroup` link ordering via `movingGroupNames(moves)` / `applyDeferredGroupLinks`).
  4. Verify `envGroupMoveOnly` (`lego/backend/internal/apps/blueprint_sync_page.go:166-173`) and `applyStackEnvGroupMoves` error wording (`deploy.go:1335`) handle `m.environmentID == ""` cleanly.
- **Blast radius:** Any Blueprint (via MCP `deploy`/`validate_bex_yml`, REST, GraphQL, or Git-synced Blueprints) that promotes an environment-scoped env group back to workspace scope via `ungrouped.envVarGroups` silently does nothing, and any Blueprint that moves a service together with its linked env group into `ungrouped:` silently leaves the env group behind in the old environment with an illegal cross-scope link.
- **Regression checks:**
  - Add unit/planner/apply tests in `lego/backend/internal/apps/blueprint_plan_moves_test.go` and `lego/backend/internal/apps/blueprint_env_group_link_order_test.go`:
    - Existing environment-scoped env group declared under `ungrouped.envVarGroups` plans `operation: "update"` with `changedFields: [{Path: "environment", From: "<proj> / <env>", To: "ungrouped"}]` and calls `SetGroupEnvironment(ctx, name, "")` on apply.
    - Existing workspace-scoped env group declared under `ungrouped.envVarGroups` plans `noop` (no spurious move).
    - Existing environment-scoped env group declared at top-level `envVarGroups:` keeps its current environment (`noop`).
    - Moving a service and its linked environment-scoped env group together under `ungrouped:` (including adding a new `fromGroup` link from another ungrouped service in the same sync) validates and applies cleanly with both ungrouped.
    - Un-scoping an env group out of a protected environment via `ungrouped.envVarGroups` still respects protected-environment Admin exit guards.
- **Unverified:** Git-repo-backed `sync_blueprint` was not run separately; code inspection confirms both `deploy` and `sync_blueprint` share `parseCompiledStack`, `planEnvGroupMove`, and `applyStackEnvGroups`/`applyStackEnvGroupMoves`. (Separately, `mergeDecls(m.BuildSources, ungrouped.BuildSources, false)` at `deploy.go:2887` was not probed live because build sources are project-scoped rather than environment-scoped.)
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) and `docs/ADR018/` for `planEnvGroupMove`, `ungrouped.*envVarGroups`, `ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH`, and `ENV_GROUP_MOVE_INCOMPATIBLE_SERVICES` — `w34-routine/299` covers `fromGroup` environment-scope preflight checks and `w1/191` covers whether moving a service out of an environment while linked to env groups should be refused; zero open or closed items cover `ungrouped.envVarGroups` being silently ignored in `mergeDecls`/`parsedEnvGroup`/`planEnvGroupMove`/`applyStackEnvGroups`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (deployed pin `1f9f8125e197` runs the exact code on `origin/main`).
- **Estimate:** ~40m
