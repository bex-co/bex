# 299 — Blueprint validation, planning, and deploy preflight omit `fromGroup` environment-scope checks, returning `valid: true` and creating orphaned projects, environments, env groups, and unlinked services before failing mid-apply with `ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH`

Why: Render's environment-scoping rule forbids linking an environment-scoped environment group to a service (or build source) outside that environment (`409 ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH`). In `lego/backend/internal/apps/blueprint_state_plan.go`, `refuseStrandedEnvGroupMove` (`:777-889`) is called only from `planEnvGroupMove` (`:690-732`) — which runs solely when an *existing* env group is declared under `projects[].environments[].envVarGroups[]` and is moving to a different environment. It never checks `fromGroup` compatibility when (1) a *new* env group is declared under `projects[].environments[].envVarGroups[]` (`PlanBlueprintResource` `!exists` branch at `:286-294`), (2) an *existing* environment-scoped env group is referenced via `fromGroup` while omitted from `envVarGroups:` or declared at top level (`group.grouping == ""`), or (3) an *existing* env group is re-declared in its current environment (`:713-715` returns early before `refuseStrandedEnvGroupMove`). Meanwhile `deployParsedStack` / `preflightBlueprintEnv` (`lego/backend/internal/apps/deploy.go:1018-1026,2469-2535`) verifies only that each `fromGroup` name exists, not that its end-state environment matches the linking service or build source. As a result, invalid `fromGroup` Blueprints pass MCP `validate_bex_yml`, REST `POST /v1/blueprints/validate`, and GraphQL `validateBlueprint` as `valid: true`, and `deploy` / `ApproveBlueprint` creates the project, environment, env group, and running service before failing mid-apply in `applyDeferredGroupLinks` (`deploy.go:1217-1220`) or `LinkEnvGroup` (`deploy.go:1512-1516`) with `ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH`, leaving all four orphaned resources behind.

### Invalid `fromGroup` links to environment-scoped env groups pass Blueprint validation across MCP, REST, and GraphQL and leak orphaned project/environment/env-group/service resources on `deploy`

- **Severity:** major
- **Versions:** deployed pin `16206ec48ba7` (`ac1f17281c`, active on production during run; zero diff in `lego/backend/internal/apps/{blueprint_state_plan,deploy}.go` vs `origin/main` `eb607a6bfe`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-29, endpoints `POST /mcp` (`validate_bex_yml`, `deploy`, `list_projects`, `list_env_groups`, `list_services`), REST `POST /v1/blueprints/validate`, and GraphQL `Query.validateBlueprint`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted all-permissions API key (revoked after run). All orphaned resources created by the failing `deploy` (`prj-dc6a9nsuoe8c73fu6r8g`, `evm-dc6a9nsuoe8c73fu6r90`, `evg-dc6a9nsuoe8c73fu6rb0`, `srv-dc6a9nsuoe8c73fu6rc0`) and the disposable service `srv-dc6a4mkuoe8c73fu6q9g` were deleted and confirmed `404`; zero baseline resources were touched.
- **Repro:**
  ```sh
  # 1. Blueprint declaring a new environment-scoped envVarGroup linked via fromGroup
  #    from a top-level (workspace-scoped) service:
  YAML='projects:
    - name: qa-20261129-7b2e9a-egp
      environments:
        - name: prod
          envVarGroups:
            - name: qa-20261129-7b2e9a-eg
              envVars:
                - key: FOO
                  value: bar
  services:
    - type: web
      name: qa-20261129-7b2e9a-egsvc
      runtime: image
      plan: free
      image:
        url: ghcr.io/traefik/whoami:latest
      envVars:
        - fromGroup: qa-20261129-7b2e9a-eg
  '

  # All three validation surfaces falsely return valid: true with 3 create actions:
  python3 scripts/qa-mcp.py --key-file <key.json> call validate_bex_yml \
    "{\"workspaceId\":\"tea-daif693dqjvc73e7as3g\",\"bexYaml\":$(jq -Rs . <<< "$YAML")}"
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST /v1/blueprints/validate \
    "{\"ownerId\":\"tea-daif693dqjvc73e7as3g\",\"bexYaml\":$(jq -Rs . <<< "$YAML")}"
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($o:String!,$y:String!){ validateBlueprint(ownerId:$o, bexYaml:$y){ valid errors plan{ actions{ kind name operation } } } }' \
    "{\"o\":\"tea-daif693dqjvc73e7as3g\",\"y\":$(jq -Rs . <<< "$YAML")}"

  # Applying via MCP deploy fails mid-apply with ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH
  # AFTER creating the project, environment, env group, and unlinked running service:
  python3 scripts/qa-mcp.py --key-file <key.json> call deploy \
    "{\"workspaceId\":\"tea-daif693dqjvc73e7as3g\",\"bexYaml\":$(jq -Rs . <<< "$YAML")}"

  # 2. Existing environment-scoped env group omitted from envVarGroups: and referenced
  #    by an existing workspace-scoped service also falsely returns valid: true:
  YAML_EXISTING='services:
    - type: web
      name: qa-20261129-7b2e9a-web
      runtime: image
      plan: free
      image:
        url: docker.io/traefik/whoami:v1.10.3
      envVars:
        - fromGroup: qa-20261129-7b2e9a-eg
  '
  python3 scripts/qa-mcp.py --key-file <key.json> call validate_bex_yml \
    "{\"workspaceId\":\"tea-daif693dqjvc73e7as3g\",\"bexYaml\":$(jq -Rs . <<< "$YAML_EXISTING")}"
  ```
- **Expected / actual:**
  - **Expected:**
    1. MCP `validate_bex_yml`, REST `POST /v1/blueprints/validate`, GraphQL `validateBlueprint`, and Blueprint `preview` / `plan` reject any Blueprint whose `services[]` or `buildSources[]` declare `fromGroup: <group>` when `<group>`'s end-state environment is non-empty and differs from the linking service/carrier's end-state environment (`valid: false`, coded `ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH` naming the offending service/buildSource and env group).
    2. Direct `deploy` / `POST /v1/blueprints/deploy` / `deployStack` and `ApproveBlueprint` preflight the same rule before any write so zero projects, environments, env groups, or services are created on refusal (all-or-nothing contract).
  - **Actual:**
    1. For the new environment-scoped group + top-level service Blueprint, MCP `validate_bex_yml`, REST `POST /v1/blueprints/validate`, and GraphQL `validateBlueprint` all returned `valid: true` with 3 `create` actions (`environment` `prod`, `env_var_group` `qa-20261129-7b2e9a-eg`, `service` `qa-20261129-7b2e9a-egsvc`).
    2. MCP `deploy` failed mid-apply with `ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH: linking env group "qa-20261129-7b2e9a-eg" to "qa-20261129-7b2e9a-egsvc": linked services must have the same Environment scope as the environment group`, **after** persisting project `prj-dc6a9nsuoe8c73fu6r8g`, environment `evm-dc6a9nsuoe8c73fu6r90`, env group `evg-dc6a9nsuoe8c73fu6rb0`, and service `srv-dc6a9nsuoe8c73fu6rc0` (running without its env group).
    3. For the existing environment-scoped group (`evg-dc6a9nsuoe8c73fu6rb0` in `evm-dc6a9nsuoe8c73fu6r90`) omitted from `envVarGroups:` and referenced via `fromGroup` from workspace-scoped `qa-20261129-7b2e9a-web`, MCP `validate_bex_yml` also returned `valid: true`.
- **Wire evidence:**
  - Case 1 (new scoped group + top-level service) validation falsely accepted across all three surfaces:
    - `POST /mcp` `validate_bex_yml` (`rndr-id: 7ad11ec2-d171-d695`) → `200`, `valid: true`, `totalActions: 3` (`create` `environment` `prod`, `create` `env_var_group` `qa-20261129-7b2e9a-eg`, `create` `service` `qa-20261129-7b2e9a-egsvc`).
    - `POST /v1/blueprints/validate` (`rndr-id: 78fce7d1-b6af-d7c1`) → `200`, `valid: true`, `totalActions: 3`.
    - `POST /graphql` `validateBlueprint` (`rndr-id: 938ee5da-417c-95c5`) → `200`, `valid: true`, `errors: []`, 3 `create` actions.
  - Case 1 apply failure + orphaned resource readback:
    - `POST /mcp` `deploy` (`rndr-id: a41e568d-dffa-3963`) → `200`, `isError: true`: `"ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH: linking env group \"qa-20261129-7b2e9a-eg\" to \"qa-20261129-7b2e9a-egsvc\": linked services must have the same Environment scope as the environment group"`.
    - `POST /mcp` `list_projects` (`rndr-id: 6b5dd6a6-fd72-80bb`) confirmed orphaned project `prj-dc6a9nsuoe8c73fu6r8g` (`qa-20261129-7b2e9a-egp`).
    - `POST /mcp` `list_env_groups` (`rndr-id: 9bf722c9-9887-ffab`) confirmed orphaned env group `evg-dc6a9nsuoe8c73fu6rb0` (`qa-20261129-7b2e9a-eg`, `environmentId: "evm-dc6a9nsuoe8c73fu6r90"`).
    - `POST /mcp` `list_services` confirmed orphaned service `srv-dc6a9nsuoe8c73fu6rc0` (`qa-20261129-7b2e9a-egsvc`, `phase: "Deploying"`, unlinked).
  - Case 2 (existing scoped group omitted from `envVarGroups:` + workspace-scoped service):
    - `POST /mcp` `validate_bex_yml` (`rndr-id: 0474e462-3cf7-b9f2`) → `200`, `valid: true`.
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  1. `lego/backend/internal/apps/blueprint_state_plan.go:286-294` (`PlanBlueprintResource`, `!exists` branch for `BlueprintResourceEnvVarGroup`): checks only `checkNewEnvGroupQuota(group)` and never checks whether any service or build source linking that new group via `fromGroup` sits outside `group.grouping`.
  2. `lego/backend/internal/apps/blueprint_state_plan.go:530-545,690-732` (`planEnvGroupMove`): returns early when `group.grouping == ""` (`:692-694`, where an existing group keeps its current environment) or when `target.environmentID == current && target.environmentID != ""` (`:713-715`), and is never invoked at all when an existing scoped env group is referenced via `fromGroup` without being declared under `envVarGroups:`. Consequently `refuseStrandedEnvGroupMove` (`:777-889`) covers only existing groups changing environments, leaving all other incompatible `fromGroup` links unchecked.
  3. `lego/backend/internal/apps/deploy.go:1018-1026,2469-2535` (`deployParsedStack`, `preflightBlueprintEnv`): verifies only that every `fromGroup` name exists in `known`, never checking end-state environment compatibility before `applyBlueprintGroupings`, `applyStackEnvGroups`, `applyStackBuildSources`, and `applyStackServices` persist resources. For a newly created scoped group, `applyStackEnvGroups` (`:1262-1265`) records it in `moves`, `applyStackServices` (`:1466`) strips moving groups from `initialEnvGroups` so the service CR is created without hitting `WithInitialEnvGroups`, `applyStackEnvGroupMoves` moves the group into the environment, and `applyDeferredGroupLinks` (`:1212-1224`) finally fails with `ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH` after all four resources exist.
- **Fix:**
  1. Add a shared end-state `fromGroup` scope validation helper in `lego/backend/internal/apps/` (reusing `envMoveToken`, `blueprintEnvironmentPlacements`, `EnvGroupPlacements`, and `storedServiceEnvironment` from `blueprint_state_plan.go:734-800`):
     - Compute the end-state environment token for every env group referenced by any `svc.groupLinks` in `st.services` or `st.buildSources` (using `group.grouping` when declared under an environment, else the group's current environment from `EnvGroupPlacements`, else `"none"` for a new top-level group).
     - Whenever a referenced group's end-state token is not `"none"`, verify that every linking `service`'s end-state token (from `svc.grouping`, `svc.ungrouped`, and `StoredServiceEnvironment`) matches it, and reject every `buildSource` link (carriers never belong to an environment).
     - Return a `blueprintResourceErrors` carrying `core.NewBadRequestError("ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH", ...)` (or conflict-coded error mapped cleanly by both validate and deploy) located on the offending service/buildSource's `envVars`.
  2. Invoke this helper in **both**:
     - `blueprintActionPlan` (`lego/backend/internal/apps/blueprint_state_plan.go:45-77`), so `validate_bex_yml`, `POST /v1/blueprints/validate`, `validateBlueprint`, `preview_blueprint`, `create_blueprint`, and `plan_blueprint` all refuse incompatible `fromGroup` links with `valid: false`; and
     - `preflightBlueprintEnv` / `deployParsedStack` (`lego/backend/internal/apps/deploy.go:1018-1026,2469-2535`), before any grouping, env-group, build-source, or service write runs, preserving the all-or-nothing guarantee.
  3. Surface impact: fixes MCP (`validate_bex_yml`, `deploy`, `preview_blueprint`, `create_blueprint`, `plan_blueprint`, `approve_blueprint`), REST (`/v1/blueprints/*`), and GraphQL (`validateBlueprint`, `deployStack`, synced Blueprints) from the shared `apps` package.
- **Blast radius:** `lego/backend/internal/apps/blueprint_state_plan.go`, `lego/backend/internal/apps/deploy.go`, and Blueprint env-group link tests (`blueprint_env_group_link_order_test.go`, `blueprint_env_group_move_test.go`). Existing compatible Blueprints (workspace-scoped groups linked anywhere, or environment-scoped groups linked to services placed in the same environment) continue to validate and apply unchanged.
- **Regression checks:**
  - Unit tests in `lego/backend/internal/apps/`:
    1. New `envVarGroup` under `projects[].environments[]` linked via `fromGroup` from a top-level service, a different-environment service, or a `buildSource` → `ValidateBlueprint` returns `valid: false` with `ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH`, and `DeployStack` refuses with zero projects, environments, env groups, or services created.
    2. Existing environment-scoped `envVarGroup` (a) omitted from `envVarGroups:`, (b) declared at top level, or (c) re-declared in its current environment, linked via `fromGroup` from an out-of-scope service or `buildSource` → `ValidateBlueprint` returns `valid: false` with `ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH`, and `DeployStack` refuses with zero mutations.
    3. Positive controls: workspace-scoped `envVarGroup` linked to a service in any environment, and environment-scoped `envVarGroup` linked to a service declared in (or moving into) the same environment, both continue to validate and apply cleanly.
  - `cd lego/backend && go test ./internal/apps/...` passes.
  - Post-deploy live check: replay both repro manifests against `validate_bex_yml`, `POST /v1/blueprints/validate`, `validateBlueprint`, and `deploy` on `bex-canary`, confirming refusal with `ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH` and zero created resources.
- **Unverified:** Case 2 (`deploy` against an existing scoped group omitted from `envVarGroups:`) and `buildSources[].git.envVars[].fromGroup` against a scoped group were verified via code inspection + Case 2 `validate_bex_yml` live probe; Case 1 was reproduced live end-to-end across MCP `validate_bex_yml`, REST `POST /v1/blueprints/validate`, GraphQL `validateBlueprint`, and MCP `deploy`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done across all workstreams) for `ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH`, `refuseStrandedEnvGroupMove`, `planEnvGroupMove`, and `fromGroup` — `w4/done/m111`, `w4/done/m143`, `w4/done/m238`, `w4/done/217`, `w4/done/220`, `w4/done/731`, and `w8-routine/done/179` covered dashboard create-form/UI scope filtering and direct link APIs, and `w31/220` covers protected-environment Admin bypass on Blueprint `ApplyEnvGroup`/`LinkEnvGroup`; zero open or closed items cover Blueprint validation/planning and deploy preflight missing `fromGroup` environment-scope checks and leaving orphaned resources on `ENV_GROUP_SERVICE_ENVIRONMENT_MISMATCH`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff in `lego/backend/internal/apps/{blueprint_state_plan,deploy}.go` between deployed pin `16206ec48ba7` and `origin/main` `eb607a6bfe`).
- **Estimate:** ~40m
