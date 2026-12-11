# 401 — `apps.applyRuntimeChange` leaves `dockerfilePath` and `dockerContext` stranded on native services when switching from `docker`, blocking clears and resurrecting stale paths

Why: `applyRuntimeChange` ([lego/backend/internal/apps/runtime_change.go:49-58](../../../../lego/backend/internal/apps/runtime_change.go#L49-L58)) clears stale native `BuildCommand`/`StartCommand` when moving a service from a native or buildpack build to `docker`, but never clears `spec.DockerfilePath` or `spec.DockerContext` when moving from `docker` to a native runtime (`node`, `python`, `go`, `rust`, `ruby`, `elixir`) — directly contradicting `ApplyBlueprintServiceSpec` (`TestBlueprintSyncOffADockerfileBuildClearsItsSettings`, [lego/backend/internal/apps/create_inert_settings_test.go:175-189](../../../../lego/backend/internal/apps/create_inert_settings_test.go#L175-L189)). Because `servicePatchTable` ([lego/backend/internal/apps/settings.go:480-531](../../../../lego/backend/internal/apps/settings.go#L480-L531)) runs `Runtime` before `DockerfilePath` and `DockerContext`, even a caller who explicitly passes `dockerfilePath: ""` or `dockerContext: ""` in the same `PATCH` is rejected with `400 bad_request` (`dockerfile path/docker context only applies to a Dockerfile-built service`). After switching `docker` → native, the stale `dockerfilePath` and `dockerContext` stay stranded on the `App` CR, leak on GraphQL `service(id)` reads, cannot be cleared through MCP `update_service`, REST `PATCH`, or GraphQL, and silently resurrect if the service later switches back to `docker`.

### Switching a Dockerfile service to a native runtime leaves `dockerfilePath` and `dockerContext` permanently stranded and un-clearable across MCP, REST, and GraphQL

- **Severity:** major
- **Versions:** deployed pin `c8bba19706` (`40fa363c7696`, active on production during run; zero diff in `lego/backend/internal/apps/runtime_change.go`, `settings.go`, and `settings_check.go` vs `origin/main` `3de5d8b625`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-12-02, endpoints `POST /mcp` (`create_web_service`, `update_service`), REST `PATCH /v1/services/{id}`, and `POST /graphql` (`Query.service`) at `https://api.bex.co`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), disposable free Docker `web_service` `qa-20261202-8af7b1-doc` (`srv-dc84i9pqi08s73bl9u70`, deleted and confirmed `404`), run-minted all-permissions API key (revoked after run).
- **Repro:**
  ```sh
  # 1. Create a free Docker web service with explicit dockerfilePath and dockerContext:
  python3 scripts/qa-mcp.py --key-file <key.json> call create_web_service \
    '{"name":"qa-20261202-8af7b1-doc","repo":"https://github.com/bex-co/bex","branch":"main","runtime":"docker","dockerfilePath":"examples/hello-go/Dockerfile","dockerContext":"examples/hello-go","plan":"free","autoDeploy":"no","workspaceId":"tea-daif693dqjvc73e7as3g"}'

  # 2. Attempt to switch docker -> node while explicitly clearing dockerfilePath: "" (fails 400):
  python3 scripts/qa-mcp.py --key-file <key.json> rest PATCH \
    '/v1/services/<srv-id>?dryRun=true' \
    '{"serviceDetails":{"runtime":"node","envSpecificDetails":{"buildCommand":"yarn","startCommand":"node app.js","dockerfilePath":""}}}'

  # 3. Switch docker -> node without Dockerfile fields (succeeds 200), then read back via GraphQL:
  python3 scripts/qa-mcp.py --key-file <key.json> rest PATCH \
    '/v1/services/<srv-id>' \
    '{"serviceDetails":{"runtime":"node","envSpecificDetails":{"buildCommand":"yarn","startCommand":"node app.js"}}}'
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query($id: String!) { service(id: $id) { id runtime buildCommand startCommand dockerfilePath dockerContext } }' \
    '{"id":"<srv-id>"}'

  # 4. Attempt to clear the stranded fields via MCP update_service (both fail 400):
  python3 scripts/qa-mcp.py --key-file <key.json> call update_service \
    '{"serviceId":"<srv-id>","dockerfilePath":"","workspaceId":"tea-daif693dqjvc73e7as3g"}'
  python3 scripts/qa-mcp.py --key-file <key.json> call update_service \
    '{"serviceId":"<srv-id>","dockerContext":"","workspaceId":"tea-daif693dqjvc73e7as3g"}'

  # 5. Preview switching back node -> docker (stale dockerfilePath and dockerContext resurface):
  python3 scripts/qa-mcp.py --key-file <key.json> rest PATCH \
    '/v1/services/<srv-id>?dryRun=true' '{"serviceDetails":{"runtime":"docker"}}'
  ```
- **Expected / actual:**
  - **Expected:** Matching `ApplyBlueprintServiceSpec` (`TestBlueprintSyncOffADockerfileBuildClearsItsSettings`, `create_inert_settings_test.go:175-189`) and `applyRuntimeChange`'s own reverse path (`non-docker` → `docker` clearing `BuildCommand`/`StartCommand`), switching a Dockerfile service off `docker` to a native runtime must clear `spec.DockerfilePath` and `spec.DockerContext` on the `App` CR. A caller passing `dockerfilePath: ""` / `dockerContext: ""` alongside `runtime: "node"` should also succeed as an explicit clear (no-op once cleared), GraphQL `service(id)` on the native service must report empty `dockerfilePath` and `dockerContext`, and a later switch back to `docker` must start from defaults (`./Dockerfile` / `.`) instead of resurrecting pre-switch paths.
  - **Actual:**
    - Step 2 (`PATCH ?dryRun=true` switching `docker` → `node` with `dockerfilePath: ""`) failed `400 bad_request`: `"bad request: dockerfile path only applies to a Dockerfile-built service"`.
    - Step 3 (`PATCH` switching `docker` → `node`) returned `200 OK`, yet GraphQL `service(id)` still returned `"runtime": "node"`, `"dockerfilePath": "examples/hello-go/Dockerfile"`, `"dockerContext": "examples/hello-go"`.
    - Step 4 (MCP `update_service` attempting to clear `dockerfilePath: ""` and `dockerContext: ""`) both returned `isError: true`: `"bad request: dockerfile path only applies to a Dockerfile-built service"` and `"bad request: docker context only applies to a Dockerfile-built service"`.
    - Step 5 (`PATCH ?dryRun=true` switching `node` → `docker`) resurrected `"dockerfilePath": "examples/hello-go/Dockerfile"` and `"dockerContext": "examples/hello-go"` under `serviceDetails.envSpecificDetails`.
- **Wire evidence:**
  - Create `qa-20261202-8af7b1-doc`: `POST /mcp` `create_web_service` (`rndr-id: 2a0edda1-5cab-8bd2`) → `200`, `id: "srv-dc84i9pqi08s73bl9u70"`.
  - Step 2: `PATCH /v1/services/srv-dc84i9pqi08s73bl9u70?dryRun=true` (`rndr-id: cd2b8e1c-9426-8699`) → `400`, `{"error":"bad request: dockerfile path only applies to a Dockerfile-built service","id":"bad_request","message":"bad request: dockerfile path only applies to a Dockerfile-built service"}`.
  - Step 3: `PATCH /v1/services/srv-dc84i9pqi08s73bl9u70` (`rndr-id: e230debf-7719-4fc0`) → `200` (`runtime: "node"`); `POST /graphql` `service(id)` (`rndr-id: 1bc28a2f-1285-677b`) → `200`, `{"data":{"service":{"buildCommand":"yarn","dockerContext":"examples/hello-go","dockerfilePath":"examples/hello-go/Dockerfile","id":"srv-dc84i9pqi08s73bl9u70","runtime":"node","startCommand":"node app.js","undeployedChanges":false}}}`.
  - Step 4: `POST /mcp` `update_service(dockerfilePath: "")` (`rndr-id: 0a172a60-78db-1c71`) → `isError: true`, `"bad request: dockerfile path only applies to a Dockerfile-built service"`; `POST /mcp` `update_service(dockerContext: "")` (`rndr-id: 6357dac3-5552-1321`) → `isError: true`, `"bad request: docker context only applies to a Dockerfile-built service"`.
  - Step 5: `PATCH /v1/services/srv-dc84i9pqi08s73bl9u70?dryRun=true` (`rndr-id: 3a5b342c-e47c-ab24`) → `200`, `serviceDetails.envSpecificDetails: {"dockerCommand":"","dockerContext":"examples/hello-go","dockerfilePath":"examples/hello-go/Dockerfile"}`.
- **Attribution:** server (`lego/backend/internal/apps`)
- **Root cause:**
  - [lego/backend/internal/apps/runtime_change.go:49-58](../../../../lego/backend/internal/apps/runtime_change.go#L49-L58) (`applyRuntimeChange`): clears `spec.BuildCommand` and `spec.StartCommand` when `runtime == "docker" && !wasDocker`, but has no symmetric branch clearing `spec.DockerfilePath = ""` and `spec.DockerContext = ""` when `wasDocker && runtime != "docker"` (moving off a Dockerfile build to a native runtime).
  - Because `servicePatchTable` ([lego/backend/internal/apps/settings.go:480-531](../../../../lego/backend/internal/apps/settings.go#L480-L531)) applies `Runtime` before `DockerfilePath` and `DockerContext`, `probe` still holds the old `DockerfilePath`/`DockerContext` when `checkDockerfilePath` (`settings_check.go:252`) and `checkDockerContext` (`settings_check.go:306`) run — so `"" != viewDockerfilePath(probe.Spec)` falls through to `checkDockerBuildSetting` and fails `400`.
- **Fix:**
  - In [lego/backend/internal/apps/runtime_change.go:49-58](../../../../lego/backend/internal/apps/runtime_change.go#L49-L58) (`applyRuntimeChange`), when leaving a Dockerfile build (`buildStrategy(*spec) == buildDockerfile` before the change, or `wasDocker`) for a non-Docker runtime (`runtime != "docker"`), clear `spec.DockerfilePath = ""` and `spec.DockerContext = ""` (matching `ApplyBlueprintServiceSpec` and `w34-routine/289`'s symmetric fix for build sources).
  - Once `applyRuntimeChange` clears them on `probe` (in `settings.go:493`) and on `a.Spec` (in `SetRuntime`, `runtime_change.go:79`), an explicit `dockerfilePath: ""` or `dockerContext: ""` sent in the same `PATCH` naturally matches the cleared value (`viewDockerfilePath(probe.Spec) == ""` and `storedDockerContext(probe.Spec.RootDir, "") == ""`) and succeeds as a no-op, while a non-empty `dockerfilePath`/`dockerContext` beside a native runtime is still properly refused.
  - Surface impact: fixes REST `PATCH /v1/services/{id}` (live and `?dryRun=true`), GraphQL `setRuntime`, and MCP `update_service` (once `w34-routine/287` exposes `runtime` on MCP) through one shared function.
- **Blast radius:** `lego/backend/internal/apps/runtime_change.go` (called by `SetRuntime` and `servicePatchTable`'s `Runtime` preflight check) and runtime-change unit tests in `lego/backend/internal/apps/`. Switching `non-docker` → `docker` and `image` source switches (which intentionally retain Git/Dockerfile settings for switch-back per `w4/m202` / `w32/103`) are unaffected.
- **Regression checks:**
  - Add unit tests in `lego/backend/internal/apps/runtime_change_test.go` verifying:
    1. `PATCH /v1/services/{id}` and `SetRuntime` switching a Dockerfile service with custom `dockerfilePath` and `dockerContext` to `node` clear both `spec.DockerfilePath` and `spec.DockerContext` (and GraphQL `service(id)` reads both empty).
    2. `PATCH /v1/services/{id}` switching `docker` → `node` while also sending `dockerfilePath: ""` and `dockerContext: ""` returns `200 OK`, whereas sending a non-empty `dockerfilePath` or `dockerContext` alongside `runtime: "node"` still returns `400`.
    3. Switching `docker` → `node` → `docker` restores default `./Dockerfile` / `.` instead of resurrecting the pre-switch paths.
  - `cd lego/backend && go test ./internal/apps/...` passes.
  - Post-deploy live check: replay steps 1–5 on a disposable free Docker service in `bex-canary` and confirm step 2 returns `200`, step 3 GraphQL returns `""` for both fields, and step 5 shows `./Dockerfile` and `.`.
- **Unverified:** Direct GraphQL `Mutation.setRuntime` was verified by code inspection (it delegates directly to `s.SetRuntime`, which executes the exact same `applyRuntimeChange` exercised live through `PATCH /v1/services/{id}`).
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `applyRuntimeChange`, `SetRuntime`, `dockerfilePath`, and `dockerContext` — `w34-routine/131` covers empty `runtime: ""` / build-source-linked mutation / no-op restarts, `w34-routine/289` covers `UpdateBuildSource` (`build_sources.go`), `w34-routine/373` covers `PortMode` on runtime transitions, and `w34-routine/386` covers `checkDockerBuildSetting` on publishing static sites; zero items cover `applyRuntimeChange` stranding `DockerfilePath`/`DockerContext` on `docker` → native service transitions. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff in `runtime_change.go`, `settings.go`, and `settings_check.go` between deployed pin `40fa363c7696` and `origin/main` `3de5d8b625`).
- **Estimate:** ~25m
