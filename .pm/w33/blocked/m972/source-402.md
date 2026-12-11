# 402 — `apps.Service.SetCommands` (`checkCommands`) and `apps.Service.Create` (`specFromCreate`) accept and persist dead `buildCommand` on Dockerfile and buildpack services, bypassing `nativeCommandGaps` on `docker` → native switches

Why: In bex's operator ([lego/operator/internal/build/build.go:657](../../../../lego/operator/internal/build/build.go#L657)), `BuildCommand` is executed only by `BuilderNative`; Dockerfile and buildpack builds never run it. Render's OpenAPI `dockerDetailsPOST` / `dockerDetailsPATCH` carry no `buildCommand`, bex's own Blueprint compiler explicitly rejects it ([lego/backend/internal/apps/blueprint_compiler.go:375-377](../../../../lego/backend/internal/apps/blueprint_compiler.go#L375-L377): *"buildCommand requires a native runtime (elixir, go, node, python, ruby, or rust); bex does not run it for Dockerfile or prebuilt-image services"*), and `GenerateBlueprint` drops it ([lego/backend/internal/apps/blueprint_generate.go:636](../../../../lego/backend/internal/apps/blueprint_generate.go#L636)). Yet `checkCommands` ([lego/backend/internal/apps/settings_check.go:384-397](../../../../lego/backend/internal/apps/settings_check.go#L384-L397)) guards `buildCommand` only against `prebuiltImageSource(a.Spec)`, and `specFromCreate` ([lego/backend/internal/apps/service.go:3898-3906](../../../../lego/backend/internal/apps/service.go#L3898-L3906)) never refuses non-empty `buildCommand` on `buildDockerfile` or `buildBuildpack` builds. As a result, MCP `create_web_service` / `update_service`, REST `POST`/`PATCH /v1/services`, and GraphQL `setBuildCommand` all return `200 OK` while persisting a dead `spec.BuildCommand` on Dockerfile services — bumping `updatedAt`, leaking the dead command on GraphQL `service(id)`, hiding it in REST/MCP `envSpecificDetails`, and allowing a subsequent `docker` → native runtime switch without a `buildCommand` to silently inherit the dead string instead of failing `nativeCommandGaps`.

### MCP `update_service` / `create_web_service`, REST `PATCH /v1/services/{id}`, and GraphQL `setBuildCommand` persist dead `buildCommand` on Dockerfile services

- **Severity:** major
- **Versions:** deployed pin `c8bba19706` (`40fa363c7696`, active on production during run; zero diff in `lego/backend/internal/apps/settings_check.go`, `settings.go`, and `service.go` vs `origin/main` `3de5d8b625`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-12-02, endpoints `POST /mcp` (`create_web_service`, `update_service`), REST `PATCH /v1/services/{id}`, and `POST /graphql` (`Query.service`, `Mutation.setBuildCommand`) at `https://api.bex.co`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), disposable free Docker `web_service` `qa-20261202-8af7b1-doc` (`srv-dc84i9pqi08s73bl9u70`, deleted and confirmed `404`), run-minted all-permissions API key (revoked after run).
- **Repro:**
  ```sh
  # 1. MCP create_web_service dryRun with runtime: "docker" and non-empty buildCommand (accepted 200):
  python3 scripts/qa-mcp.py --key-file <key.json> call create_web_service \
    '{"name":"qa-20261202-8af7b1-dry1","repo":"https://github.com/bex-co/bex","runtime":"docker","buildCommand":"npm run build","plan":"free","dryRun":true,"workspaceId":"tea-daif693dqjvc73e7as3g"}'

  # 2. MCP update_service sets dead buildCommand on an existing Docker service (accepted 200):
  python3 scripts/qa-mcp.py --key-file <key.json> call update_service \
    '{"serviceId":"<docker-srv-id>","buildCommand":"echo dead-docker-build","workspaceId":"tea-daif693dqjvc73e7as3g"}'

  # 3. GraphQL read confirms spec.BuildCommand was persisted on the Docker service:
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($id: String!) { service(id: $id) { id runtime buildCommand startCommand } }' \
    '{"id":"<docker-srv-id>"}'

  # 4. Switching docker -> node WITHOUT buildCommand silently inherits the dead command instead of failing 400:
  python3 scripts/qa-mcp.py --key-file <key.json> rest PATCH \
    '/v1/services/<docker-srv-id>?dryRun=true' \
    '{"serviceDetails":{"runtime":"node","envSpecificDetails":{"startCommand":"node app.js"}}}'

  # 5. REST PATCH and GraphQL setBuildCommand also accept buildCommand on the Docker service:
  python3 scripts/qa-mcp.py --key-file <key.json> rest PATCH \
    '/v1/services/<docker-srv-id>?dryRun=true' \
    '{"serviceDetails":{"envSpecificDetails":{"buildCommand":"echo rest-dead-cmd"}}}'
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'mutation($id: String!, $cmd: String!) { setBuildCommand(id: $id, command: $cmd) { id runtime buildCommand updatedAt } }' \
    '{"id":"<docker-srv-id>","cmd":"echo gql-dead-cmd"}'
  ```
- **Expected / actual:**
  - **Expected:** Matching `w5/090`'s "nothing accepted is ignored" invariant (`create_inert_settings_test.go:28-32`), Render's `dockerDetailsPOST`/`dockerDetailsPATCH` schemas, and `blueprint_compiler.go:375-377`, a non-empty `buildCommand` must be refused with `400 bad_request` when the service's effective (or target, in a multi-field patch carrying `runtime`) build strategy is `buildDockerfile` or `buildBuildpack` — while keeping empty `buildCommand: ""` accepted (so legacy stored values can be cleared or echoed) and keeping non-empty `buildCommand` accepted on native runtimes and non-Dockerfile static sites (`buildPublish`/`buildNative`, which transition to `builder: "native"`).
  - **Actual:**
    - Step 1 (MCP `create_web_service` `dryRun: true` with `runtime: "docker", buildCommand: "npm run build"`) returned `200 OK`.
    - Step 2 (MCP `update_service` with `buildCommand: "echo dead-docker-build"` on Docker service `srv-dc84i9pqi08s73bl9u70`) returned `200 OK`, bumped `updatedAt`, and hid `buildCommand` in `serviceDetails.envSpecificDetails`.
    - Step 3 (GraphQL `service(id)`) returned `"runtime": "docker", "buildCommand": "echo dead-docker-build"`, proving it persisted on the CR.
    - Step 4 (REST `PATCH ?dryRun=true` switching `docker` → `node` with only `startCommand: "node app.js"` and no `buildCommand`) returned `200 OK` with `"buildCommand": "echo dead-docker-build"`, bypassing `nativeCommandGaps` (`runtime_change_test.go:69`).
    - Step 5 (REST `PATCH ?dryRun=true` and GraphQL `setBuildCommand`) both returned `200 OK`, with GraphQL persisting `"buildCommand": "echo gql-dead-cmd"` and bumping `updatedAt`.
- **Wire evidence:**
  - Step 1: `POST /mcp` `create_web_service(dryRun: true)` (`rndr-id: 7d0adffb-39ee-db12`) → `200 OK` (`runtime: "docker"`).
  - Step 2: `POST /mcp` `update_service(buildCommand: "echo dead-docker-build")` on `srv-dc84i9pqi08s73bl9u70` (`rndr-id: e4729f68-d7db-5609`) → `200 OK`, `updatedAt: "2026-12-02T16:39:30.386672918Z"`.
  - Step 3: `POST /graphql` `service(id)` (`rndr-id: 3130e4ff-b825-bfb1`) → `200 OK`, `{"data":{"service":{"buildCommand":"echo dead-docker-build","dockerContext":"examples/hello-go","dockerfilePath":"examples/hello-go/Dockerfile","id":"srv-dc84i9pqi08s73bl9u70","runtime":"docker","startCommand":""}}}`.
  - Step 4: `PATCH /v1/services/srv-dc84i9pqi08s73bl9u70?dryRun=true` (`runtime: "node"`, `startCommand: "node app.js"`) → `200 OK`, `serviceDetails.envSpecificDetails: {"buildCommand":"echo dead-docker-build","preDeployCommand":"","startCommand":"node app.js"}`.
  - Step 5: `PATCH /v1/services/srv-dc84i9pqi08s73bl9u70?dryRun=true` (`rndr-id: e20cdb48-9513-42bd`) → `200 OK`; `POST /graphql` `setBuildCommand` (`rndr-id: 4dd49169-c462-ece8`) → `200 OK`, `{"data":{"setBuildCommand":{"buildCommand":"echo gql-dead-cmd","id":"srv-dc84i9pqi08s73bl9u70","runtime":"docker","updatedAt":"2026-12-02T16:42:12.180052406Z"}}}`.
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  - [lego/backend/internal/apps/settings_check.go:384-397](../../../../lego/backend/internal/apps/settings_check.go#L384-L397) (`checkCommands`): only checks `prebuiltImageSource(a.Spec)` for non-empty `buildCommand`, never checking whether the service's effective build strategy (`targetBuildStrategy(a.Spec, patchTargetRuntime(ctx))`) is `buildDockerfile` or `buildBuildpack`.
  - [lego/backend/internal/apps/service.go:3898-3906](../../../../lego/backend/internal/apps/service.go#L3898-L3906) (`specFromCreate`): checks `dockerfilePath` and `dockerContext` against `buildStrategy != buildDockerfile` (added in `w5/090`), but has no corresponding check refusing non-empty `req.BuildCommand` when `buildStrategy` is `buildDockerfile` or `buildBuildpack` (before line 3942 writes `BuildCommand: commandText(req.BuildCommand)`).
- **Fix:**
  - In [lego/backend/internal/apps/settings_check.go:384-397](../../../../lego/backend/internal/apps/settings_check.go#L384-L397) (`checkCommands`), when `buildCommand != nil && strings.TrimSpace(*buildCommand) != ""`, compute `strat := targetBuildStrategy(a.Spec, patchTargetRuntime(ctx))` and refuse `strat == buildDockerfile || strat == buildBuildpack` with `core.ErrBadRequest` (e.g. matching `blueprint_compiler.go:377`: `buildCommand requires a native runtime; Dockerfile and buildpack builds do not run it`), while still allowing `buildCommand: ""` (to clear any legacy stored value) and allowing `buildNative` / `buildPublish` (for static sites adding a build command). Note: because `ServicePatch` runs `BuildCommand` before `Runtime`, using `targetBuildStrategy(a.Spec, patchTargetRuntime(ctx))` preserves simultaneous `docker` → `node` + `buildCommand` patches and refuses simultaneous `node` → `docker` + non-empty `buildCommand` patches.
  - In [lego/backend/internal/apps/service.go:3898-3906](../../../../lego/backend/internal/apps/service.go#L3898-L3906) (`specFromCreate`), refuse non-empty `req.BuildCommand` when `buildStrategy(...)` is `buildDockerfile` or `buildBuildpack` with the same error (verify no upstream Render MCP create test passes `buildCommand` beside `runtime: "docker"` — `mcp_docker_args_test.go` only tests the reverse, inert Docker args on native runtimes; if Render's MCP create drops `buildCommand` on `docker` instead of refusing, drop it at the MCP/REST create wire adapter `dockerDetails` just like `dockerfileOnly` does, while keeping `specFromCreate` and `checkCommands` strict).
  - Surface impact: fixes MCP `create_web_service` / `create_cron_job` / `update_service`, REST `POST`/`PATCH /v1/services`, and GraphQL `createService` / `setBuildCommand` together.
- **Blast radius:** `lego/backend/internal/apps/settings_check.go`, `lego/backend/internal/apps/service.go`, and unit tests in `lego/backend/internal/apps/`. Native runtimes, publishing static sites adding a `buildCommand`, and clearing legacy `buildCommand: ""` remain unaffected.
- **Regression checks:**
  - Add cases to `TestCreateRefusesBuildSettingsItsBuildNeverReads` (`create_inert_settings_test.go`) and `buildsettings_test.go` covering:
    1. Non-empty `buildCommand` on `runtime: "docker"` and `builder: "buildpack"` services is refused with `400` on create and on MCP `update_service`, REST `PATCH /v1/services/{id}`, and GraphQL `setBuildCommand`.
    2. Clearing a legacy `buildCommand: ""` on a Docker/buildpack service still returns `200`, and switching `docker` → `node` with `buildCommand` + `startCommand` in one `PATCH` still succeeds.
    3. Switching `node` → `docker` with a non-empty `buildCommand` in the same `PATCH` is refused with `400`.
    4. Adding `buildCommand` on a publishing `static_site` still succeeds (`builder` → `native`).
  - `cd lego/backend && go test ./internal/apps/...` passes.
  - Post-deploy live check: replay steps 1, 2, and 5 on a disposable free Docker service in `bex-canary` and confirm all three return `400`.
- **Unverified:** `builder: "buildpack"` create/update was verified by code inspection of `specFromCreate` (`service.go:3898-3945`) and `checkCommands` (`settings_check.go:384-397`), which treat `buildBuildpack` identically to `buildDockerfile`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `checkCommands`, `SetCommands`, and `buildCommand` — `w34-routine/291` covers `BuildSource`-linked services in `SetCommands`, `w34-routine/134` covers no-op writes, and `w34-routine/386` covers `dockerContext`/`dockerfilePath` on publishing static sites; zero items cover `buildCommand` accepted on Dockerfile/buildpack services. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff in `settings_check.go`, `settings.go`, and `service.go` between deployed pin `40fa363c7696` and `origin/main` `3de5d8b625`).
- **Estimate:** ~30m
