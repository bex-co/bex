# 307 — Blueprint planner (`PlanBlueprintResource` and `planBlueprintBuildSource`) reports `operation: "noop"` for new `fromGroup` links, `generateValue` / `sync: false` seeded env vars, and build-source `fromDatabase` / Key Value `fromService` references across MCP, REST, and GraphQL

Why: `blueprintActionResolver.PlanBlueprintResource` (`lego/backend/internal/apps/blueprint_state_plan.go:371-485`) and `planBlueprintBuildSource` (`lego/backend/internal/apps/blueprint_build_sources.go:451-489`) diff only `App.Spec.Env` literals (plus `withPlannedRefs` on services alone), completely omitting (1) unlinked `fromGroup` env-group links (`svc.groupLinks`), (2) unseeded `generateValue: true` / `sync: false` env vars (`svc.seedGenerates` / `svc.seedLiterals`) on existing services and build sources, and (3) `r.withPlannedRefs(b.svc)` for `fromDatabase` / Key Value `fromService` references on existing build sources. As a result, `validate_bex_yml`, REST `POST /v1/blueprints/validate`, GraphQL `validateBlueprint`, and `plan_blueprint` report `operation: "noop"` even though `deploy` mutates the live service/build source and rolls a deploy — and Git-connected Blueprint onboarding (`planBlueprintSync`, `blueprint_onboarding.go:331`) settles as `planningOutcome: "no_changes"`, making it impossible to approve or apply those manifest edits.

### Adding `fromGroup`, `generateValue: true`, or build-source `fromDatabase`/`fromService` (Key Value) refs to an existing resource plans as `noop` across MCP, REST, and GraphQL while `deploy` mutates and rolls it

- **Severity:** major
- **Versions:** deployed pin `16206ec48ba7` (`ac1f17281c`, active on production during run; zero relevant diff in `lego/backend/internal/apps/{blueprint_state_plan,blueprint_build_sources,deploy}.go` vs `origin/main` `5ca7a08b72`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-30, endpoints `POST /mcp` (`validate_bex_yml`, `deploy`, `get_service`, `list_env_vars`), REST `POST /v1/blueprints/validate`, and GraphQL `Query.validateBlueprint`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), disposable free fixtures `srv-dc6db1suoe8c73fu74h0` (`qa-20261130-k9x2-web`), `bds-dc6dkv4uoe8c73fu76a0` (`qa-20261130-k9x2-bds-git`), `dpg-dc6db18ukphs739apmvg` (`qa-20261130-k9x2-pg`), `red-dc6db1gukphs739apn0g` (`qa-20261130-k9x2-kv`), and `evg-dc6ddkoukphs739apn5g` (`qa-20261130-k9x2-evg`) (all deleted and confirmed `404` after run), run-minted all-permissions API key (revoked after run). Zero baseline resources mutated.
- **Repro:**
  ```sh
  WS=tea-daif693dqjvc73e7as3g

  # 1. Existing web service (traefik/whoami:v1.10.3, unlinked, no QA_NEW_GEN_VAR)
  #    adding a new fromGroup link and a new generateValue: true env var:
  YAML_SVC='services:
    - name: qa-20261130-k9x2-web
      type: web
      runtime: image
      plan: free
      image:
        url: traefik/whoami:v1.10.3
      envVars:
        - fromGroup: qa-20261130-k9x2-evg
        - key: QA_NEW_GEN_VAR
          generateValue: true
  '

  # Bug: MCP, REST, and GraphQL all report operation: "noop" (zero changedFields):
  python3 scripts/qa-mcp.py --key-file <key.json> call validate_bex_yml \
    "{\"workspaceId\":\"${WS}\",\"bexYaml\":$(jq -Rs . <<< "$YAML_SVC")}"
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST /v1/blueprints/validate \
    "{\"ownerId\":\"${WS}\",\"bexYaml\":$(jq -Rs . <<< "$YAML_SVC")}"
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($o:String!,$y:String!){ validateBlueprint(ownerId:$o, bexYaml:$y){ valid plan{ actions{ kind name operation changedFields{ path } } } } }' \
    "{\"o\":\"${WS}\",\"y\":$(jq -Rs . <<< "$YAML_SVC")}"

  # Control on the same web service: adding fromDatabase reports operation: "update" (path: "envVars").
  # Yet deploying the exact "noop" YAML_SVC links evg-dc6ddkoukphs739apn5g, mints QA_NEW_GEN_VAR, and rolls a deploy:
  python3 scripts/qa-mcp.py --key-file <key.json> call deploy \
    "{\"workspaceId\":\"${WS}\",\"bexYaml\":$(jq -Rs . <<< "$YAML_SVC")}"
  python3 scripts/qa-mcp.py --key-file <key.json> call get_service \
    "{\"workspaceId\":\"${WS}\",\"serviceId\":\"srv-dc6db1suoe8c73fu74h0\"}"
  python3 scripts/qa-mcp.py --key-file <key.json> call list_env_vars \
    "{\"workspaceId\":\"${WS}\",\"serviceId\":\"srv-dc6db1suoe8c73fu74h0\"}"

  # 2. Existing git build source adding fromDatabase, Key Value fromService, fromGroup, and generateValue: true:
  YAML_BDS='buildSources:
    - name: qa-20261130-k9x2-bds-git
      git:
        repo: https://github.com/bex-co/bex
        branch: main
        runtime: docker
        dockerfilePath: examples/hello-go/Dockerfile
        dockerContext: examples/hello-go
        envVars:
          - key: DATABASE_URL
            fromDatabase:
              name: qa-20261130-k9x2-pg
              property: connectionString
          - key: REDIS_URL
            fromService:
              name: qa-20261130-k9x2-kv
              type: keyvalue
              property: connectionString
          - fromGroup: qa-20261130-k9x2-evg
          - key: QA_BDS_GEN_VAR
            generateValue: true
  '

  # Bug: MCP, REST, and GraphQL all report operation: "noop" (while a literal envVar control reports update git.envVars):
  python3 scripts/qa-mcp.py --key-file <key.json> call validate_bex_yml \
    "{\"workspaceId\":\"${WS}\",\"bexYaml\":$(jq -Rs . <<< "$YAML_BDS")}"
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST /v1/blueprints/validate \
    "{\"ownerId\":\"${WS}\",\"bexYaml\":$(jq -Rs . <<< "$YAML_BDS")}"
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($o:String!,$y:String!){ validateBlueprint(ownerId:$o, bexYaml:$y){ valid plan{ actions{ kind name operation changedFields{ path } } } } }' \
    "{\"o\":\"${WS}\",\"y\":$(jq -Rs . <<< "$YAML_BDS")}"

  # Yet deploying the exact "noop" YAML_BDS writes DATABASE_URL, REDIS_URL, QA_BDS_GEN_VAR, and links the env group:
  python3 scripts/qa-mcp.py --key-file <key.json> call deploy \
    "{\"workspaceId\":\"${WS}\",\"bexYaml\":$(jq -Rs . <<< "$YAML_BDS")}"
  python3 scripts/qa-mcp.py --key-file <key.json> call list_env_vars \
    "{\"workspaceId\":\"${WS}\",\"serviceId\":\"bds-dc6dkv4uoe8c73fu76a0\"}"
  ```
- **Expected / actual:**
  - **Expected:** Whenever applying a Blueprint will mutate an existing service or build source — by linking an env group not yet in `rollout.EffectiveGroupSecrets(current)`, seeding a missing `generateValue: true` / `sync: false` key via `SeedEnvVars`, or writing a new/changed `fromDatabase` or Key Value `fromService` reference onto a build source's `spec.env` — the current-state planner reports `operation: "update"` with `changedFields: [{path: "envVars"}]` (services) or `[{path: "git.envVars"}]` (build sources), so `validate_bex_yml` agrees with `deploy` and `plan_blueprint` creates an approvable planned sync instead of settling as `no_changes`. Re-planning after those links/keys/refs are already present returns `operation: "noop"`.
  - **Actual:**
    - Adding `fromGroup` alone, `generateValue: true` alone, or both to existing `srv-dc6db1suoe8c73fu74h0` returned `operation: "noop"` on MCP `validate_bex_yml`, REST `POST /v1/blueprints/validate`, and GraphQL `validateBlueprint` (whereas the `fromDatabase` control on the same service returned `operation: "update"`, `changedFields: [{"path":"envVars"}]`). Applying that `"noop"` manifest via `deploy` linked `evg-dc6ddkoukphs739apn5g`, minted `QA_NEW_GEN_VAR`, and started a live deploy (`phase: "Deploying"`).
    - Adding `fromDatabase`, Key Value `fromService`, `fromGroup`, and `generateValue: true` simultaneously to existing `bds-dc6dkv4uoe8c73fu76a0` returned `operation: "noop"` across MCP, REST, and GraphQL (whereas adding a literal `QA_BDS_LIT: hello` control returned `operation: "update"`, `changedFields: [{"path":"git.envVars"}]`). Applying that `"noop"` manifest via `deploy` wrote `DATABASE_URL` (`managedBy: "blueprint"`), `REDIS_URL` (`managedBy: "blueprint"`), and minted `QA_BDS_GEN_VAR` onto the build source and linked `evg-dc6ddkoukphs739apn5g`.
- **Wire evidence:**
  - Existing service `srv-dc6db1suoe8c73fu74h0`:
    - MCP `validate_bex_yml` (`fromGroup` alone, `rndr-id: 0bd9fc47-49a9-2302`) → `200`, `operation: "noop"`.
    - MCP `validate_bex_yml` (`generateValue: true` alone, `rndr-id: 68c4fb9e-b0b2-3d3c`) → `200`, `operation: "noop"`.
    - Control MCP `validate_bex_yml` (`fromDatabase`, `rndr-id: 2c172bbc-1fbb-7312`) → `200`, `operation: "update"`, `changedFields: [{"path":"envVars"}]`.
    - REST `POST /v1/blueprints/validate` (`fromGroup` + `generateValue: true`, `rndr-id: e5683996-9569-fab2`) → `200`, `operation: "noop"`.
    - GraphQL `validateBlueprint` (`generateValue: true`, `rndr-id: 8a284584-d4d7-f112`) → `200`, `operation: "noop"`, `changedFields: []`.
    - MCP `deploy` of that exact `"noop"` manifest (`rndr-id: 734ab493-af66-b2d1`) → `200`; follow-up `get_service` confirmed `"linkedEnvGroupIds": ["evg-dc6ddkoukphs739apn5g"]` and `"phase": "Deploying"`, and `list_env_vars` (`rndr-id: f5f1457a-d5d3-524e`) confirmed `"QA_NEW_GEN_VAR"` minted (`<redacted>`, `revision: "evr1_AAAAAAAAAAM"`).
  - Existing build source `bds-dc6dkv4uoe8c73fu76a0`:
    - MCP `validate_bex_yml` (`fromDatabase` + KV `fromService` + `fromGroup` + `generateValue: true`, `rndr-id: a4c1db09-6f51-8c1f`) → `200`, `operation: "noop"`.
    - REST `POST /v1/blueprints/validate` (`rndr-id: 6ec1de83-06d1-d984`) → `200`, `operation: "noop"`.
    - GraphQL `validateBlueprint` (`rndr-id: ae889a34-54c0-9717`) → `200`, `operation: "noop"`, `changedFields: []`.
    - Control MCP `validate_bex_yml` (literal `QA_BDS_LIT`, `rndr-id: d3222a45-1610-464d`) → `200`, `operation: "update"`, `changedFields: [{"path":"git.envVars"}]`.
    - MCP `deploy` of that exact `"noop"` manifest (`rndr-id: d3590e20-f332-0b47`) → `200`; follow-up `list_env_vars` (`rndr-id: b3f90b7b-43e8-5ee9`) confirmed `DATABASE_URL` (`managedBy: "blueprint"`), `REDIS_URL` (`managedBy: "blueprint"`), and `QA_BDS_GEN_VAR` (`<redacted>`) written onto `bds-dc6dkv4uoe8c73fu76a0`.
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  1. `lego/backend/internal/apps/blueprint_build_sources.go:451-489` (`planBlueprintBuildSource`): even though `classifyRefs` (`lego/backend/internal/apps/deploy.go:3013,3175-3179`) populates `b.svc.databaseRefs` and `b.svc.kvRefs` and `applyStackBuildSources` (`blueprint_build_sources.go:328`) resolves them into `b.svc.req.Env`, `planBlueprintBuildSource` never calls `r.withPlannedRefs(b.svc)` (compare `PlanBlueprintResource` at `blueprint_state_plan.go:378-380,457-459`), so `want.Env` drops every `fromDatabase` and Key Value `fromService` entry and `refsPending` is never checked.
  2. `lego/backend/internal/apps/blueprint_state_plan.go:371-485` (`PlanBlueprintResource`, `BlueprintResourceService` branch) and `lego/backend/internal/apps/blueprint_build_sources.go:451-489` (`planBlueprintBuildSource`): neither inspects `svc.groupLinks` (`fromGroup`) against the resource's currently linked env-group secrets (`rollout.EffectiveGroupSecrets(current)`), even though `applyStackServices` (`deploy.go:1535-1555`) and `applyStackBuildSource` (`blueprint_build_sources.go:396-404`) call `LinkEnvGroup` for every unlinked `fromGroup`.
  3. Neither planner branch inspects `svc.seedGenerates` (`generateValue: true`) or `svc.seedLiterals` (`sync: false` with a value) against the resource's existing env var keys (`current.Spec.Env` + `s.EnvNames.ListEnvVarNames`), even though `applyStackServices` (`deploy.go:1558-1567`) and `applyStackBuildSource` (`blueprint_build_sources.go:405-407,417-426`) call `s.EnvSeeder.SeedEnvVars` to mint and persist any missing keys.
  4. `lego/backend/internal/apps/blueprint_onboarding.go:331-347` (`planBlueprintSync`): calls `planChangesAnything(actions)` (`:414-418`) and settles the plan as `PlanningNoChanges` whenever every action is `noop`, blocking approval and sync of any Blueprint PR whose changes are limited to these fields.
- **Fix:**
  1. In `planBlueprintBuildSource` (`lego/backend/internal/apps/blueprint_build_sources.go:451-489`), call `b.svc.req, refsPending, err = r.withPlannedRefs(b.svc)` before `blueprintReadSpec(ctx, b.svc.req)`, and mark `"git.envVars"` changed (setting `action.Operation = BlueprintPlanUpdate`) whenever `refsPending` is true — mirroring `PlanBlueprintResource` (`blueprint_state_plan.go:378-380,457-459`).
  2. Add shared helper checks called by both `PlanBlueprintResource` (`blueprint_state_plan.go:371-485`) and `planBlueprintBuildSource` (`blueprint_build_sources.go:451-489`):
     - **Unlinked `fromGroup` detection:** resolve each name in `svc.groupLinks` via `r.liveEnvGroups(ctx)` (and `r.envGroups` for newly declared groups) to its `<gid>-env` secret name; if any group is newly created by this Blueprint or absent from `rollout.EffectiveGroupSecrets(current)`, mark `envVars` (or `git.envVars`) changed and set `action.Operation = BlueprintPlanUpdate` (and include this in `rolls` on `blueprint_state_plan.go:465` since linking a group rolls a release).
     - **Unseeded `generateValue` / `sync: false` detection:** when `len(svc.seedGenerates) > 0 || len(svc.seedLiterals) > 0`, check whether any key is missing from `current.Spec.Env` union `s.EnvNames.ListEnvVarNames(ctx, current.Name)` (using `core.WithBuildSources(ctx)` for carriers). Coordinate with `w34-routine/219`: only consult `ListEnvVarNames` when the caller is authorized to view env metadata (`RelCanViewSensitive` + key grant + unprotected/admin), falling back conservatively to marking `envVars` (`git.envVars`) changed (never silently `noop` and never acting as an unauthorized key-existence oracle, matching `planEnvGroupVars`).
  3. Surface impact: fixes MCP (`validate_bex_yml`, `preview_blueprint`, `create_blueprint`, `plan_blueprint`, `update_blueprint`), REST (`/v1/blueprints/*`), GraphQL (`validateBlueprint`, `blueprintPreview`, `createPlannedBlueprint`, `planBlueprintSync`), and the dashboard Blueprint plan summary from one shared planner layer.
- **Blast radius:** `lego/backend/internal/apps/blueprint_state_plan.go`, `lego/backend/internal/apps/blueprint_build_sources.go`, and Blueprint plan/round-trip tests. Already-linked `fromGroup` entries, already-seeded `generateValue`/`sync: false` keys, and unchanged `fromDatabase`/Key Value `fromService` refs continue to plan as `noop` (preserving `w4/m146` idempotency).
- **Regression checks:**
  - Unit tests in `lego/backend/internal/apps/` asserting:
    1. Adding an unlinked `fromGroup` (existing or newly declared in the same Blueprint) to an existing service or build source plans `operation: "update"` with `envVars` / `git.envVars`, while an already-linked `fromGroup` plans `operation: "noop"`.
    2. Adding a missing `generateValue: true` or `sync: false` literal key to an existing service or build source plans `operation: "update"` with `envVars` / `git.envVars`, while an already-present key plans `operation: "noop"`.
    3. Adding or retargeting `fromDatabase` or Key Value `fromService` (existing or newly declared in the same Blueprint) on an existing build source plans `operation: "update"` with `git.envVars`, while an unchanged ref plans `operation: "noop"`.
    4. `PlanBlueprint` (`planBlueprintSync`) produces `PlanningPlanned` (not `PlanningNoChanges`) for all three cases.
  - `cd lego/backend && go test ./internal/apps/...` passes.
  - Post-deploy live check: replay the MCP `validate_bex_yml`, REST `POST /v1/blueprints/validate`, and GraphQL `validateBlueprint` commands above against a disposable service and build source and confirm `operation: "update"` with `envVars` / `git.envVars`, then re-validate after `deploy` and confirm `operation: "noop"`.
- **Unverified:** Git-connected `plan_blueprint` settling `no_changes` on a live repo commit carrying only a `fromGroup` / `generateValue` / build-source `fromDatabase` edit was traced directly from `planBlueprintSync` (`blueprint_onboarding.go:331-347` calling `planChangesAnything(validation.Plan.Actions)`) without pushing a test commit to a GitHub repo; all planner `noop` responses and live `deploy` mutations were reproduced live across MCP, REST, and GraphQL.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `planBlueprintBuildSource`, `withPlannedRefs`, `groupLinks`, `seedGenerates`, and `fromGroup` `noop` — `w34-routine/219` covers unauthorized secret-value guessing in `PlanBlueprintResource`/`planBlueprintBuildSource`, `w34-routine/284` covers `sync: false` on `buildSources` in `syncFalseVars`/`requiredManualEnvVars`, `w34-routine/299` covers `fromGroup` environment-scope mismatches, and `w4/done/m146` tested only an *already-linked* `fromGroup` re-planning as `noop`; zero open or closed items cover `PlanBlueprintResource` / `planBlueprintBuildSource` falsely reporting `noop` for unlinked `fromGroup`, unseeded `generateValue`/`sync: false`, or build-source `fromDatabase`/`fromService` refs. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero relevant diff between deployed pin `16206ec48ba7` and `origin/main` `5ca7a08b72`).
- **Estimate:** ~45m
