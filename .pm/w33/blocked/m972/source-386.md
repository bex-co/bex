# 386 — `apps.Service.checkDockerBuildSetting` accepts `dockerContext` and `dockerfilePath` on publishing `static_site`s without a `buildCommand`, and `generateServiceSource` emits them under `runtime: static`, crashing `generate_blueprint` with `503 BLUEPRINT_GENERATE_FAILED`

Why: `apps.Service.checkDockerBuildSetting` ([lego/backend/internal/apps/settings_check.go:267-285](../../../../lego/backend/internal/apps/settings_check.go#L267-L285)) checks only `(runtime != "" && runtime != "docker") || builder == "native" || builder == "buildpack"` and omits `buildStrategy(a.Spec) != buildDockerfile` / `a.Spec.Type == appv1alpha1.TypeStaticSite`. On any publishing static site created without a `buildCommand` (`runtime == ""` and `builder == ""`, the standard prebuilt-static case), MCP `update_service`, REST `PATCH /v1/services/{id}`, and GraphQL `setDockerContext` / `setDockerfilePath` accept `dockerContext` (directly contradicting `specFromCreate` at [lego/backend/internal/apps/service.go:3898-3906](../../../../lego/backend/internal/apps/service.go#L3898-L3906)) and `dockerfilePath` with `200 OK`, flipping `buildStrategy(a.Spec)` to `buildDockerfile` ([lego/backend/internal/apps/build_strategy.go:70-71](../../../../lego/backend/internal/apps/build_strategy.go#L70-L71)). `generateServiceSource` ([lego/backend/internal/apps/blueprint_generate.go:601-602,611-613,639-647](../../../../lego/backend/internal/apps/blueprint_generate.go#L601-L647)) then emits `dockerContext` and `dockerfilePath` (and `registryCredential`) under `runtime: static`, which Render's `staticService` schema (`additionalProperties: false`) forbids, crashing MCP `generate_blueprint`, REST `POST /v1/blueprints/generate`, and GraphQL `generateBlueprint` with `503 BLUEPRINT_GENERATE_FAILED`.

### `update_service` accepts `dockerContext` / `dockerfilePath` on a publishing `static_site` and breaks Blueprint export with `503 BLUEPRINT_GENERATE_FAILED`

- **Severity:** major
- **Versions:** deployed pin `40c90a6318` (`0b7a51ed161d`, active on production during run; zero diff in `settings_check.go`, `build_strategy.go`, or `blueprint_generate.go` vs `origin/main` `7d5c1f03e5`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-12-02, endpoints `POST /mcp` (`create_static_site`, `update_service`, `generate_blueprint`), REST `POST /v1/blueprints/generate`, and GraphQL `Query.generateBlueprint` in workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted all-permissions API key (revoked after run). Executed on disposable Free static site `srv-dc7sfrkmslec738po8tg` (`qa-20261202-c3ce3e-st2`, created without `buildCommand`) and control disposable Free static site `srv-dc7s15smslec738po6u0` (`qa-20261202-c3ce3e-st`, created with `buildCommand`); both deleted and verified `404`.
- **Repro:**
  ```sh
  WS=tea-daif693dqjvc73e7as3g

  # 1. Create a Free static site without a buildCommand (runtime="", builder=""):
  python3 scripts/qa-mcp.py --key-file <key.json> call create_static_site \
    "{\"workspaceId\":\"${WS}\",\"name\":\"qa-ss-df-repro\",\"repo\":\"https://github.com/bex-co/bex\",\"branch\":\"main\",\"publishPath\":\".\",\"autoDeploy\":\"no\"}"
  # -> SRV=srv-dc7sfrkmslec738po8tg

  # 2. Setting dockerContext and dockerfilePath succeeds (200 OK):
  python3 scripts/qa-mcp.py --key-file <key.json> call update_service \
    "{\"workspaceId\":\"${WS}\",\"serviceId\":\"${SRV}\",\"dockerContext\":\"sub\"}"
  python3 scripts/qa-mcp.py --key-file <key.json> call update_service \
    "{\"workspaceId\":\"${WS}\",\"serviceId\":\"${SRV}\",\"dockerfilePath\":\"Dockerfile\"}"

  # 3. Blueprint export crashes across MCP, REST, and GraphQL:
  python3 scripts/qa-mcp.py --key-file <key.json> call generate_blueprint \
    "{\"workspaceId\":\"${WS}\",\"serviceIds\":[\"${SRV}\"]}"
  python3 scripts/qa-mcp.py --key-file <key.json> rest POST "/v1/blueprints/generate" \
    "{\"ownerId\":\"${WS}\",\"serviceIds\":[\"${SRV}\"]}"
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($o: String, $s: [String!]) { generateBlueprint(ownerId: $o, serviceIds: $s) { filename manifest } }' \
    "{\"o\":\"${WS}\",\"s\":[\"${SRV}\"]}"

  # Cleanup:
  python3 scripts/qa-mcp.py --key-file <key.json> rest DELETE "/v1/services/${SRV}"
  ```
- **Expected / actual:**
  - **Expected:** On a publishing static site (matching `specFromCreate` at `apps/service.go:3898-3906` and Render's `staticService` schema where static sites have no Dockerfile build settings), `update_service` / `PATCH /v1/services/{id}` / `setDockerContext` / `setDockerfilePath` must refuse `dockerContext` (and `dockerfilePath` unless Dockerfile-built static sites are explicitly intended and exportable) with `400 bad request`, and `generate_blueprint` must never emit `dockerfilePath`, `dockerContext`, or `registryCredential` under `runtime: static` (or fail with `503 BLUEPRINT_GENERATE_FAILED`).
  - **Actual:**
    - Control static site with `buildCommand` (`srv-dc7s15smslec738po6u0`, where `service.go:3912-3916` sets `builder: "native"`): `update_service` refused both `dockerContext` and `dockerfilePath` with `bad request: docker context/dockerfile path only applies to a Dockerfile-built service`, and `generate_blueprint` succeeded.
    - Publishing static site without `buildCommand` (`srv-dc7sfrkmslec738po8tg`, where `runtime == ""` and `builder == ""`): `update_service` accepted both `dockerContext: "sub"` and `dockerfilePath: "Dockerfile"` with `200 OK`, and then MCP `generate_blueprint`, REST `POST /v1/blueprints/generate` (`503`), and GraphQL `generateBlueprint` all crashed with `BLUEPRINT_GENERATE_FAILED: bex could not export srv-dc7sfrkmslec738po8tg as a Blueprint: the generated manifest failed its own validation (at '/services/0': additional properties 'dockerContext' not allowed); this is a bex bug, please report it`.
- **Wire evidence:**
  - Control (`srv-dc7s15smslec738po6u0` with `buildCommand`):
    - `POST /mcp` `update_service` `dockerContext: "sub"` (`rndr-id: 161e15d9-735a-a675`) → `200` `isError: true`: `"bad request: docker context only applies to a Dockerfile-built service"`.
    - `POST /mcp` `update_service` `dockerfilePath: "Dockerfile"` (`rndr-id: ff89af80-cfca-8c21`) → `200` `isError: true`: `"bad request: dockerfile path only applies to a Dockerfile-built service"`.
  - Repro (`srv-dc7sfrkmslec738po8tg` without `buildCommand`):
    - `POST /mcp` `create_static_site` (`rndr-id: 62b23899-930c-4841`) → `200 OK`, `id: "srv-dc7sfrkmslec738po8tg"`, `type: "static_site"`, `buildCommand: ""`, `publishPath: "."`.
    - `POST /mcp` `update_service` `dockerContext: "sub"` (`rndr-id: f2a68520-735a-d073`) → `200 OK` (`isError` absent).
    - `POST /mcp` `update_service` `dockerfilePath: "Dockerfile"` → `200 OK` (`isError` absent).
    - `POST /mcp` `generate_blueprint` (`rndr-id: 70db4ca0-b1ec-b16d`) → `200` `isError: true`, `"BLUEPRINT_GENERATE_FAILED: bex could not export srv-dc7sfrkmslec738po8tg as a Blueprint: the generated manifest failed its own validation (at '/services/0': additional properties 'dockerContext' not allowed); this is a bex bug, please report it"`.
    - `POST /v1/blueprints/generate` (`rndr-id: 75c23343-e18d-fbd5`) → `503 Service Unavailable`, `code: "BLUEPRINT_GENERATE_FAILED"`, same message.
    - `POST /graphql` `generateBlueprint` (`rndr-id: a9f4b8fc-1660-d452`) → `200`, `errors[0].extensions.code: "BLUEPRINT_GENERATE_FAILED"`, same message.
    - Cleanup: `DELETE /v1/services/srv-dc7sfrkmslec738po8tg` (`rndr-id: d28c18ce-bbe7-81ec`) → `204`; `GET` (`rndr-id: 5e298a83-45dc-2ebc`) → `404`.
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  - [lego/backend/internal/apps/settings_check.go:267-285](../../../../lego/backend/internal/apps/settings_check.go#L267-L285) (`checkDockerBuildSetting`) rejects only `(runtime != "" && runtime != "docker") || builder == "native" || builder == "buildpack"`. Because a publishing static site without a `buildCommand` leaves `Spec.Runtime == ""` and `Spec.Builder == ""` (whereas one with `buildCommand` gets `Spec.Builder = "native"` at [lego/backend/internal/apps/service.go:3912-3916](../../../../lego/backend/internal/apps/service.go#L3912-L3916)), `checkDockerBuildSetting` lets both `dockerContext` and `dockerfilePath` through — diverging from `specFromCreate` ([lego/backend/internal/apps/service.go:3898-3906](../../../../lego/backend/internal/apps/service.go#L3898-L3906)) which checks `buildStrategy(...) != buildDockerfile`.
  - [lego/backend/internal/apps/blueprint_generate.go:601-602,611-613,639-647](../../../../lego/backend/internal/apps/blueprint_generate.go#L601-L647) (`generateServiceSource`) sets `entry["runtime"] = "static"` for `static := svcType == appv1alpha1.TypeStaticSite`, but emits `dockerfilePath`, `dockerContext`, and `registryCredential` without a `!static` guard. Render's `definitions.staticService` schema (`lego/backend/internal/apps/schema/render.yaml.json`) has `additionalProperties: false` and permits none of those three keys, so `GenerateBlueprint`'s self-validation (`blueprint_generate.go:305-308`) fails with `503 BLUEPRINT_GENERATE_FAILED`.
- **Fix:**
  - In `checkDockerBuildSetting` ([lego/backend/internal/apps/settings_check.go:267-285](../../../../lego/backend/internal/apps/settings_check.go#L267-L285)), align with `buildStrategy(a.Spec) != buildDockerfile` (or explicitly refuse `a.Spec.Type == appv1alpha1.TypeStaticSite` when not already a Dockerfile build — and refuse `dockerContext` on any `static_site` whose `buildStrategy` is `buildPublish`).
  - In `generateServiceSource` ([lego/backend/internal/apps/blueprint_generate.go:611-613,639-647](../../../../lego/backend/internal/apps/blueprint_generate.go#L611-L647)), guard `dockerfilePath`, `dockerContext`, and `registryCredential` with `!static` (matching the existing comment at `:636-638` for legacy services that already stored those fields), so even an existing static site with legacy Dockerfile fields exports a schema-valid `render.yaml` instead of `503 BLUEPRINT_GENERATE_FAILED`.
  - Surface impact: fixes MCP (`update_service`, `generate_blueprint`), REST (`PATCH /v1/services/{id}`, `POST /v1/blueprints/generate`), and GraphQL (`setDockerContext`, `setDockerfilePath`, `generateBlueprint`).
- **Blast radius:** `lego/backend/internal/apps/{settings_check.go,blueprint_generate.go}` plus unit tests in `lego/backend/internal/apps/`. Check whether `apps/service.go:3898` intends to keep allowing `dockerfilePath` on `static_site` create (Dockerfile-built static sites) and ensure `generateServiceSource` handles them cleanly without violating `staticService`'s schema.
- **Regression checks:**
  - Unit test: publishing `static_site` (`runtime: ""`, `builder: ""`, `buildCommand: ""`) refuses `SetDockerContext` (and `SetDockerfilePath`, if disallowed) with `400 bad request`.
  - Unit test: a `static_site` carrying `DockerfilePath`, `DockerContext`, or `RegistryCredentialID` exports via `GenerateBlueprint` with `200 OK` and passes `CompileBlueprintIR` + `ValidateBlueprint`.
  - Control: Dockerfile-built `web_service` (`runtime: "docker"`) still accepts `dockerContext` / `dockerfilePath` and exports them in `generate_blueprint`.
- **Unverified:** `registryCredential` on a `static_site` was verified by code inspection (`blueprint_generate.go:611-613`), not mutated live (no private registry credential created).
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` and `.pm/w31/` (`135`, `243`, `285`, `286`, `291`, `301`, `379`, `383` are distinct `BLUEPRINT_GENERATE_FAILED` causes); zero hits for `checkDockerBuildSetting` or `staticService` `dockerfilePath`/`dockerContext`. Not deploy lag (`0b7a51ed161d..7d5c1f03e5` does not touch these files).
- **Estimate:** 30m
