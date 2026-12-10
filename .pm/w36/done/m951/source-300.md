# 300 — Blueprint apply (`DeployStack`, `CreateBlueprint`, and `runSync`) omits `previewStackCreates`, breaking all-or-nothing and leaking orphaned projects, environments, env groups, datastores, and build sources on create-time refusals across MCP, REST, and GraphQL

Why: `apps.Service.DeployStack` (`lego/backend/internal/apps/deploy.go:934-958`) documents an all-or-nothing contract ("Compilation and current-state admission run before any write — one invalid entry rejects the whole apply with a per-entry error, nothing partially created"), and `blueprintValidationWithSuffix` (`lego/backend/internal/apps/blueprint.go:951-957`) enforces create-time admission by calling `s.previewStackCreates(ctx, st, actionPlan, snap)` (`lego/backend/internal/apps/blueprint_preview_creates.go:41-159`) — which resolves existing build sources, runs `planStackApp` (`buildSourceLink`/`buildSourceStartRule`, taken service names, claimed hosts, registry credentials, create-time secret limits, App CRD admission), dry-runs Postgres and Key Value creates (`planStackDatabase`/`planStackKeyValue` + `DryRunCreate`, `blueprintFreeKeyValueRefusals`, `keyvalue.ErrPausedPlan`), and checks workspace `ResourceQuota` count caps (`previewStackCountCaps`). Yet `deployStack` (`deploy.go:948-958`), `CreateBlueprint` (`blueprint.go:1553-1605`), and `runSync` (`blueprint.go:2125-2159`, reached by `SyncBlueprint`, `ApproveBlueprint`, and auto-sync) never call `previewStackCreates` before `deployParsedStack` (`deploy.go:999-1197`) commits `applyBlueprintGroupings` (`:1078`), `applyBlueprintSourceProjects` (`:1082`), `applyStackEnvGroups` (`:1097`), `applyStackDatastores` (`:1111`), and `applyStackBuildSources` (`:1124`). Every create-time refusal that `validate_bex_yml` catches via `previewStackCreates` therefore passes preflight on apply and crashes mid-apply in `applyStackServices` (`:1157`) or `applyStackDatastores` (`:1111`), leaving every earlier project, environment, env group, database, Key Value, and build source orphaned in the workspace.

### `MCP deploy` and `REST POST /v1/blueprints/deploy` persist orphaned env groups (and projects, environments, datastores, build sources) before failing mid-apply on create-time refusals that `validate_bex_yml` already rejects

- **Severity:** major
- **Versions:** deployed pin `16206ec48ba7` (`ac1f17281c`, active on production during run; zero diff in `lego/backend/internal/apps/blueprint_preview_creates.go` and the `deployStack`/`CreateBlueprint`/`runSync`/`deployParsedStack` preflight paths vs `origin/main` `59fb2141f5`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-29, endpoints `POST /mcp` (`create_build_source`, `validate_bex_yml`, `deploy`, `list_env_groups`), REST `POST /v1/blueprints/validate`, `POST /v1/blueprints/deploy`, `GET /v1/env-groups`, and GraphQL `Query.validateBlueprint`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted all-permissions API key (revoked after run). All disposable fixtures (`bds-dc6b32cuoe8c73fu6st0`) and orphaned env groups (`evg-dc6b330ukphs739apiog`, `evg-dc6b50suoe8c73fu6t00`) were deleted and verified `404`; zero baseline resources were touched.
- **Repro:**
  ```sh
  # 1. Create a disposable image-backed build source in the workspace:
  python3 scripts/qa-mcp.py --key-file <key.json> call create_build_source \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","name":"qa-20261129-a4c9f1-bs","image":{"imageUrl":"ghcr.io/traefik/whoami:latest"}}'

  # 2. Blueprint declaring a new envVarGroup + a service linking that image build source
  #    with forbidden startCommand (any previewStackCreates refusal reproduces identically,
  #    e.g. second free Key Value, paused tier, taken service name, claimed host, count cap):
  YAML='envVarGroups:
    - name: qa-20261129-a4c9f1-orphan-eg
      envVars:
        - key: ORPHAN
          value: leaked
  services:
    - type: web
      name: qa-20261129-a4c9f1-bs-web
      plan: free
      buildSource: qa-20261129-a4c9f1-bs
      startCommand: echo should-be-refused
  '

  # 3. All three validate surfaces reject it up front via previewStackCreates:
  python3 scripts/qa-mcp.py --key-file <key.json> call validate_bex_yml \
    "{\"workspaceId\":\"tea-daif693dqjvc73e7as3g\",\"bexYaml\":$(jq -Rs . <<< "$YAML")}"
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST /v1/blueprints/validate \
    "{\"bexYaml\":$(jq -Rs . <<< "$YAML")}"
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($y:String!){ validateBlueprint(bexYaml:$y){ valid errors } }' \
    "{\"y\":$(jq -Rs . <<< "$YAML")}"

  # 4. Applying the exact same YAML via MCP deploy or REST POST /v1/blueprints/deploy
  #    returns BUILD_SOURCE_COMMAND_INCOMPATIBLE yet persists the orphaned env group:
  python3 scripts/qa-mcp.py --key-file <key.json> call deploy \
    "{\"workspaceId\":\"tea-daif693dqjvc73e7as3g\",\"bexYaml\":$(jq -Rs . <<< "$YAML")}"
  python3 scripts/qa-mcp.py --key-file <key.json> call list_env_groups \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g"}'

  # 5. REST control (with a fresh env group name) leaks identically:
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST /v1/blueprints/deploy \
    "{\"ownerId\":\"tea-daif693dqjvc73e7as3g\",\"bexYaml\":$(jq -Rs . <<< "${YAML/orphan-eg/orphan-eg2}")}"
  python3 scripts/qa-mcp.py --key-file <key.json> rest GET \
    '/v1/env-groups?ownerId=tea-daif693dqjvc73e7as3g'
  ```
- **Expected / actual:**
  - **Expected:** Matching `DeployStack`'s documented all-or-nothing guarantee (`deploy.go:936-937`) and `validate_bex_yml`'s `previewStackCreates` admission gate, `deploy` / `POST /v1/blueprints/deploy` / `CreateBlueprint` / `SyncBlueprint` / `ApproveBlueprint` must reject the invalid manifest with `BUILD_SOURCE_COMMAND_INCOMPATIBLE` (or any other `previewStackCreates` create refusal) **before** creating any project, environment, env group, datastore, or build source.
  - **Actual:**
    - MCP `validate_bex_yml`, REST `POST /v1/blueprints/validate`, and GraphQL `validateBlueprint` all rejected the YAML (`valid: false`, `BUILD_SOURCE_COMMAND_INCOMPATIBLE`).
    - MCP `deploy` returned `isError: true` (`BUILD_SOURCE_COMMAND_INCOMPATIBLE`), yet created and left behind orphaned env group `evg-dc6b330ukphs739apiog` (`qa-20261129-a4c9f1-orphan-eg`).
    - REST `POST /v1/blueprints/deploy` returned `400 BUILD_SOURCE_COMMAND_INCOMPATIBLE`, yet created and left behind orphaned env group `evg-dc6b50suoe8c73fu6t00` (`qa-20261129-a4c9f1-orphan-eg2`).
- **Wire evidence:**
  - Fixture creation: `POST /mcp` `create_build_source` (`rndr-id: de630a4b-bb5e-f4f6`) → `200`, created `bds-dc6b32cuoe8c73fu6st0` (`qa-20261129-a4c9f1-bs`).
  - Validation controls (all 3 surfaces rejected cleanly):
    - `POST /mcp` `validate_bex_yml` (`rndr-id: f17eb3cc-9cd5-0296`) → `200`, `valid: false`, `BUILD_SOURCE_COMMAND_INCOMPATIBLE` (`services[0].startCommand`).
    - `POST /v1/blueprints/validate` (`rndr-id: 851ca063-85a5-39b2`) → `200`, `valid: false`, `BUILD_SOURCE_COMMAND_INCOMPATIBLE`.
    - `POST /graphql` `validateBlueprint` (`rndr-id: fa20a9d0-60b6-9079`) → `200`, `valid: false`, `BUILD_SOURCE_COMMAND_INCOMPATIBLE`.
  - Apply failures leaking orphaned env groups:
    - `POST /mcp` `deploy` (`rndr-id: 8a9dc461-ace6-fbd9`) → `200`, `isError: true`, `BUILD_SOURCE_COMMAND_INCOMPATIBLE`; immediately followed by `POST /mcp` `list_env_groups` (`rndr-id: 1b2b38a4-73ce-8b25`) showing leaked `evg-dc6b330ukphs739apiog` (`qa-20261129-a4c9f1-orphan-eg`).
    - `POST /v1/blueprints/deploy` (`rndr-id: 249f209f-e6ce-7e8c`) → `400`, `code: "BUILD_SOURCE_COMMAND_INCOMPATIBLE"`; immediately followed by `GET /v1/env-groups?ownerId=tea-daif693dqjvc73e7as3g` (`rndr-id: b9dd28fc-b454-fb0b`) showing leaked `evg-dc6b50suoe8c73fu6t00` (`qa-20261129-a4c9f1-orphan-eg2`).
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  1. `lego/backend/internal/apps/blueprint.go:951-957` (`blueprintValidationWithSuffix`): calls `s.previewStackCreates(ctx, st, actionPlan, snap)` (`lego/backend/internal/apps/blueprint_preview_creates.go:41-159`), which runs `planStackApp` (checking `buildSourceLink`/`buildSourceStartRule`, taken service names, claimed hosts, registry credentials, create-time secret limits, App CRD dry-run admission), Postgres/Key Value create dry-runs (`planStackDatabase`, `blueprintFreeKeyValueRefusals`, `keyvalue.ErrPausedPlan`, `planStackKeyValue`, `DryRunCreate`), and multi-create `ResourceQuota` checks (`previewStackCountCaps`).
  2. `lego/backend/internal/apps/deploy.go:948-958` (`deployStack`): computes `s.blueprintActionPlan(ctx, ir, st, "", snap)` at `:954`, discards the returned `actionPlan` and `available`, and passes straight into `s.deployParsedStack(ctx, req, st, snap)` without ever calling `previewStackCreates`.
  3. `lego/backend/internal/apps/deploy.go:999-1160` (`deployParsedStack`): runs `validateBlueprintBuildSources` (`:1035`, which checks only carrier existence in `blueprintBuildSourceLinks`, not `buildSourceStartRule` or `planStackApp`), then commits `applyBlueprintGroupings` (`:1078`), `applyBlueprintSourceProjects` (`:1082`), `applyStackEnvGroups` (`:1097`), `applyStackDatastores` (`:1111`), and `applyStackBuildSources` (`:1124`) before `applyStackServices` (`:1157`) finally calls `applyStackService` → `planStackApp` and fails.
  4. `lego/backend/internal/apps/blueprint.go:1553-1605` (`CreateBlueprint`) and `lego/backend/internal/apps/blueprint.go:2125-2159` (`runSync`, called by `SyncBlueprint`, `ApproveBlueprint` at `blueprint_onboarding.go:626`, and webhook auto-sync): likewise compute `plan` via `blueprintActionPlan` (or reuse `reviewed.plannedActions`) and call `deployParsedStack` without running `previewStackCreates` prior to writes.
  5. Note: `previewStackCreates` itself (`blueprint_preview_creates.go:72-80`) resolves only existing build sources from `snap.buildSources(ctx)`; if a Blueprint declares a *new* build source and a linked service with an incompatible `startCommand` in the same file, `validateBlueprintBuildSources` should also validate `buildSourceStartRule` against newly declared `st.buildSources`.
- **Fix:**
  1. Run `s.previewStackCreates(ctx, st, actionPlan, snap)` as part of the pre-write preflight before any grouping, env-group, datastore, build-source, or service write commits:
     - In `deployStack` (`lego/backend/internal/apps/deploy.go:954-957`): capture `actionPlan, available, err := s.blueprintActionPlan(...)`; when `available`, call `creates, err := s.previewStackCreates(ctx, st, actionPlan, snap)` and return `creates[0].err` (or a joined refusal) if `len(creates) > 0` before calling `deployParsedStack`.
     - In `CreateBlueprint` (`lego/backend/internal/apps/blueprint.go:1553-1565`) and `runSync` (`lego/backend/internal/apps/blueprint.go:2125-2159`, before `AdmitBlueprintCreate` / `deployParsedStack` — or centrally inside `deployParsedStack` using `actionPlan` when passed in so every caller gets the same all-or-nothing gate): run `previewStackCreates` before committing any resource write, ensuring an invalid sync fails cleanly with zero orphaned groupings, env groups, datastores, or build sources.
  2. In `blueprint_preview_creates.go` / `validateBlueprintBuildSources` (`blueprint_build_sources.go:569-594`): also check `buildSourceStartRule` (and non-existing-carrier create checks) for services linking a *newly declared* `buildSources[]` entry in the same Blueprint so a brand-new build source + incompatible linked service is also refused before creating the build source or earlier resources.
  3. Surface impact: restores the all-or-nothing Blueprint apply contract across MCP (`deploy`, `sync_blueprint`, `approve_blueprint`), REST (`POST /v1/blueprints/deploy`, `POST /v1/blueprints`, `POST /v1/blueprints/{id}/sync`, `POST /v1/blueprints/{id}/approve`), GraphQL (`deployStack`, `createBlueprint`, `syncBlueprint`, `approveBlueprint`), and webhook auto-sync.
- **Blast radius:** `lego/backend/internal/apps/deploy.go`, `lego/backend/internal/apps/blueprint.go`, `lego/backend/internal/apps/blueprint_preview_creates.go`, `lego/backend/internal/apps/blueprint_build_sources.go`, and unit tests in `lego/backend/internal/apps/`. Check whether any existing tests expect `DeployStack` to succeed in unit-test harnesses without dry-run admission (note `available` from `blueprintActionPlan` and `DryRunCreate` already run in `ValidateStack` tests).
- **Regression checks:**
  - Unit tests in `lego/backend/internal/apps/`:
    1. `DeployStack` with a new `envVarGroups` entry + a service failing `planStackApp` (`BUILD_SOURCE_COMMAND_INCOMPATIBLE` against an existing image build source, a claimed host, or a taken service name) returns the refusal and creates zero projects, environments, env groups, datastores, or build sources.
    2. `DeployStack` with a new `envVarGroups` entry + a second free Key Value (or paused Key Value tier, or quota-exceeding multi-create) fails preflight before writing the env group.
    3. `CreateBlueprint` and `runSync` / `ApproveBlueprint` with a create-time refusal leave zero orphaned groupings, env groups, datastores, or build sources behind.
    4. Newly declared `buildSources[]` (image/docker) + linked service with `startCommand` is rejected before creating the build source or earlier env groups.
  - `cd lego/backend && go test ./internal/apps/...` passes.
  - Post-deploy live check: replay the `MCP deploy` and `REST POST /v1/blueprints/deploy` repros on `bex-canary` and confirm `BUILD_SOURCE_COMMAND_INCOMPATIBLE` leaves zero new env groups in `list_env_groups`.
- **Unverified:** `CreateBlueprint` and `runSync`/`ApproveBlueprint` paths share the same missing `previewStackCreates` preflight and were verified by code inspection (`blueprint.go:1553-1605,2125-2159`, `blueprint_onboarding.go:626`); direct `MCP deploy`, `REST POST /v1/blueprints/deploy`, and all three validate surfaces (`MCP validate_bex_yml`, `REST POST /v1/blueprints/validate`, `GraphQL validateBlueprint`) were reproduced live on production.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `previewStackCreates`, `deployParsedStack`, `BUILD_SOURCE_COMMAND_INCOMPATIBLE`, and orphaned Blueprint applies — `w31/220` covers protected-environment Admin bypasses on `DeployStack`, `w34-routine/295` covers `buildSources[].git.region` dropped in `parseBuildSource`, and `w34-routine/299` covers missing `fromGroup` environment-scope checks; zero open or closed items cover `DeployStack` / `CreateBlueprint` / `runSync` omitting `previewStackCreates` before committing writes. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff in `blueprint_preview_creates.go` and the `deployStack`/`CreateBlueprint`/`runSync` preflight paths between deployed pin `16206ec48ba7` and `origin/main` `59fb2141f5`).
- **Estimate:** ~40m
