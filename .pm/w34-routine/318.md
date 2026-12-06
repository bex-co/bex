# 318 — `apps.Service.CreateBlueprint` (`existingResources: "create_new"`) rejects per-service `envVarValues` (`serviceName` / `BlueprintEnvVarValueKey`) naming declared `render.yaml` services across GraphQL and REST

Why: Commit `5ca7a08b72` (`w6/195`) added per-service `serviceName` to GraphQL `BlueprintEnvVarValueInput` (`lego/backend/internal/apps/graphql.go:195-210`, mapping `{serviceName, key}` to `BlueprintEnvVarValueKey(blueprintResourceSlug(serviceName), key)`), matching REST `POST /v1/blueprints`'s `envVarValues` map (`rest.go:1697`). Yet in `apps.Service.CreateBlueprint` (`lego/backend/internal/apps/blueprint.go:1512-1543`), `existingResources: "create_new"` mints (or reuses on retry) `suffix` server-side when `resourceSuffix` is omitted, and `compileStack` (`deploy.go:2675-2688`) runs `suffixBlueprintResources` (`blueprint_suffix.go:49-71`) to rewrite every declared service name to `<name>-<suffix>` before `parseCompiledStack` and `validateBlueprintEnvVarValues` (`deploy.go:2693-2713`). Neither `validateBlueprintEnvVarValues` (`deploy.go:2700`) nor `blueprintParseOverrides.envVarValue` (`deploy.go:2728-2734`, `3828, 3853`) recognizes the unsuffixed declared service slug — so every `createBlueprint` (`GraphQL`) and `POST /v1/blueprints` (`REST`) call with `existingResources: "create_new"` and per-service `envVarValues` using the declared `render.yaml` service name (including every call omitting optional `resourceSuffix`, where the caller cannot know the server-minted random suffix ahead of time) fails with `400 bad request: envVarValues contains "<slug>/<KEY>", which is not a sync:false Blueprint prompt`.

## Finding

- **Severity:** major
- **Versions:**
  - Repo `origin/main` `HEAD`: `cf53478dbe`
  - Deployed platform pin: `1f9f8125e197` (`deploy/gitops/platform/base/kustomization.yaml`, commit `5c6ba019126feaa2c7210b92ff9fce33e56c921d`) — zero diff in `lego/backend/internal/apps/` between `1f9f8125e197` and `origin/main` `cf53478dbe` (zero deploy lag)
  - Pinned Render MCP contract: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1` (`lego/backend/internal/api/openapi/render-mcp-tools.json`)
  - MCP handshake: `protocolVersion: "2025-06-18"`, `serverInfo: {"name": "bex", "version": "0.1.0"}`
  - Target endpoints: `https://api.bex.co/mcp`, `https://api.bex.co/graphql`, `https://api.bex.co/v1/blueprints`
- **Context:**
  - Date: 2026-11-30 (UTC)
  - Workspace: `bex-canary` (`tea-daif693dqjvc73e7as3g`, Scale plan, run-minted all-permissions API key, revoked after run)
  - Public Blueprint repo under test: `https://github.com/render-examples/pgadmin` (`render.yaml` declares service `name: pgAdmin` with `sync: false` env vars `PGADMIN_DEFAULT_EMAIL` and `PGADMIN_DEFAULT_PASSWORD`)
  - Zero persistent Blueprints or services created; baseline resources untouched
- **Repro:**

  ```bash
  WS="tea-daif693dqjvc73e7as3g"
  REPO="https://github.com/render-examples/pgadmin"

  # 1. Control: MCP preview_blueprint (adopt) reports the declared serviceName "pgAdmin"
  python3 scripts/qa-mcp.py --key-file "$KEY" call preview_blueprint \
    "{\"workspaceId\":\"$WS\",\"repo\":\"$REPO\"}"

  # 2. Control: MCP preview_blueprint & GraphQL blueprintPreview (create_new) assign example suffixes
  python3 scripts/qa-mcp.py --key-file "$KEY" call preview_blueprint \
    "{\"workspaceId\":\"$WS\",\"repo\":\"$REPO\",\"existingResources\":\"create_new\"}"
  python3 scripts/qa-mcp.py --key-file "$KEY" graphql \
    'query($o:String){ blueprintPreview(ownerId:$o, repo:"https://github.com/render-examples/pgadmin", existingResources:"create_new"){ found existingResources resourceSuffix validation{ valid plan{ requiredManualEnvVars{ serviceType serviceName key } } } } }' \
    "{\"o\":\"$WS\"}"

  # 3. Bug A (GraphQL): createBlueprint with existingResources:"create_new", optional resourceSuffix omitted,
  #    and per-service envVarValues naming declared service "pgAdmin" fails 400
  python3 scripts/qa-mcp.py --key-file "$KEY" graphql \
    'mutation($o:String,$e:[BlueprintEnvVarValueInput]){ createBlueprint(ownerId:$o, repo:"https://github.com/render-examples/pgadmin", existingResources:"create_new", envVarValues:$e){ id name } }' \
    "{\"o\":\"$WS\",\"e\":[{\"serviceName\":\"pgAdmin\",\"key\":\"PGADMIN_DEFAULT_EMAIL\",\"value\":\"qa@example.com\"},{\"serviceName\":\"pgAdmin\",\"key\":\"PGADMIN_DEFAULT_PASSWORD\",\"value\":\"qa-pass\"}]}"

  # 4. Bug B (GraphQL): createBlueprint with explicit resourceSuffix:"2jnn" still rejects declared serviceName:"pgAdmin"
  python3 scripts/qa-mcp.py --key-file "$KEY" graphql \
    'mutation($o:String,$e:[BlueprintEnvVarValueInput]){ createBlueprint(ownerId:$o, repo:"https://github.com/render-examples/pgadmin", existingResources:"create_new", resourceSuffix:"2jnn", envVarValues:$e){ id name } }' \
    "{\"o\":\"$WS\",\"e\":[{\"serviceName\":\"pgAdmin\",\"key\":\"PGADMIN_DEFAULT_EMAIL\",\"value\":\"qa@example.com\"},{\"serviceName\":\"pgAdmin\",\"key\":\"PGADMIN_DEFAULT_PASSWORD\",\"value\":\"qa-pass\"}]}"

  # 5. Bug C (REST): POST /v1/blueprints (one-step create) with existingResources:"create_new"
  #    and service-qualified envVarValues fails 400 identically
  python3 scripts/qa-mcp.py --key-file "$KEY" rest POST /v1/blueprints \
    "{\"ownerId\":\"$WS\",\"repo\":\"$REPO\",\"existingResources\":\"create_new\",\"envVarValues\":{\"pgadmin\u0000PGADMIN_DEFAULT_EMAIL\":\"qa@example.com\",\"pgadmin\u0000PGADMIN_DEFAULT_PASSWORD\":\"qa-pass\"}}"
  ```

- **Expected / actual:**
  - **Expected:** When a caller invokes one-step `CreateBlueprint` (`GraphQL createBlueprint` or `REST POST /v1/blueprints`) with `existingResources: "create_new"` and per-service `envVarValues` (e.g. `{serviceName: "pgAdmin", key: "PGADMIN_DEFAULT_EMAIL", value: "..."}`), the server must resolve each service-qualified entry whether the caller supplied the declared `render.yaml` service name (`pgAdmin` / `pgadmin`, the only name a caller can know when optional `resourceSuffix` is omitted or on a retry) OR the suffixed preview name (`pgAdmin-<suffix>` / `pgadmin-<suffix>` when `resourceSuffix` was pinned from preview). Supplying both unsuffixed and suffixed values for the same `(service, key)` with conflicting values should be rejected as a duplicate/ambiguous prompt answer.
  - **Actual:** All three `existingResources: "create_new"` calls using the declared service name `pgAdmin` (`pgadmin`) are rejected with `400 bad request: envVarValues contains "pgadmin/PGADMIN_DEFAULT_EMAIL", which is not a sync:false Blueprint prompt` (or `"pgadmin/PGADMIN_DEFAULT_PASSWORD"`). Because `CreateBlueprint` mints a random suffix server-side when `resourceSuffix` is omitted, no caller omitting `resourceSuffix` can ever use `BlueprintEnvVarValueInput.serviceName` under `existingResources: "create_new"`.
- **Wire evidence:**
  - Control MCP `preview_blueprint` (`adopt`, `rndr-id: a8054ec4-b66f-4936`, 1213 ms) → `200`, `valid: true`, `requiredManualEnvVars: [{"key":"PGADMIN_DEFAULT_EMAIL","serviceName":"pgAdmin","serviceType":"web"},{"key":"PGADMIN_DEFAULT_PASSWORD","serviceName":"pgAdmin","serviceType":"web"}]`.
  - Control MCP `preview_blueprint` (`create_new`, `rndr-id: 06cf8d16-a722-0068`, 644 ms) → `200`, `resourceSuffix: "2jnn"`, `requiredManualEnvVars: [{"serviceName":"pgAdmin-2jnn",...}]`.
  - Control GraphQL `blueprintPreview` (`create_new`, `rndr-id: e131e68f-2f14-68d2`, 907 ms) → `200`, `resourceSuffix: "vrir"`, `requiredManualEnvVars: [{"serviceName":"pgAdmin-vrir",...}]`.
  - Bug A GraphQL `createBlueprint` (`create_new`, no `resourceSuffix`, `serviceName: "pgAdmin"`, `rndr-id: 8fbbd44c-3529-4742`, 708 ms) → `200`, GraphQL error: `"bad request: envVarValues contains \"pgadmin/PGADMIN_DEFAULT_EMAIL\", which is not a sync:false Blueprint prompt"`.
  - Bug B GraphQL `createBlueprint` (`create_new`, `resourceSuffix: "2jnn"`, `serviceName: "pgAdmin"`, `rndr-id: 0e094e79-5387-3bf0`, 707 ms) → `200`, GraphQL error: `"bad request: envVarValues contains \"pgadmin/PGADMIN_DEFAULT_PASSWORD\", which is not a sync:false Blueprint prompt"`.
  - Bug C REST `POST /v1/blueprints` (`create_new`, no `resourceSuffix`, `envVarValues: {"pgadmin\u0000PGADMIN_DEFAULT_EMAIL": ...}`, `rndr-id: 811b170e-f210-a9af`, 415 ms) → `400`, `id: "bad_request"`, `"bad request: envVarValues contains \"pgadmin/PGADMIN_DEFAULT_EMAIL\", which is not a sync:false Blueprint prompt"`.
  - Cleanup/state control MCP `list_blueprints` (`rndr-id: c7337287-311b-8faa`, 244 ms) → `200`, `{"blueprints": []}`.
- **Runtime evidence:** No Blueprint or service was persisted because `compileStack` failed before `AdmitBlueprintCreate` (`blueprint.go:1540-1543`).
- **Attribution:** Shared backend Blueprint compiler/suffixing bug in `lego/backend/internal/apps/{blueprint_suffix.go,deploy.go,blueprint.go,graphql.go}` (introduced/exposed by `5ca7a08b72` adding per-service `serviceName` on `BlueprintEnvVarValueInput`). Note: the two-step Render onboarding flow (`MCP create_blueprint` / `REST POST /v1/blueprints` with `source` → `approve_blueprint` with `manualEnvVars`) is unaffected because step 1 returns the assigned suffix in `sync.requiredManualEnvVars` before step 2 submits `manualEnvVars`.
- **Root cause:**
  1. `lego/backend/internal/apps/graphql.go:195-210` (`blueprintEnvVarValues`) maps each `BlueprintEnvVarValueInput` with non-empty `serviceName` to `BlueprintEnvVarValueKey(blueprintResourceSlug(serviceName), key)` before `CreateBlueprint` runs.
  2. `lego/backend/internal/apps/blueprint.go:1512-1540` (`CreateBlueprint`) assigns or reuses `suffix` (`store.NewNameSuffix()` at `:1528`, or `retry.ResourceSuffix` at `:1521`) when `mode == store.BlueprintExistingCreateNew`, then passes `req.EnvVarValues` unchanged alongside `resourceSuffix: suffix` to `compileStack(prepareReq)` (`:1539-1540`).
  3. `lego/backend/internal/apps/deploy.go:2675-2688` (`compileStack`) runs `compileBlueprintIRFor(req.Manifest, req.resourceSuffix)` → `suffixBlueprintResources` (`lego/backend/internal/apps/blueprint_suffix.go:49-71`), which overwrites `entry["name"] = name + "-" + suffix` in place (`:65`) before `NormalizeBlueprintIR` and `parseCompiledStack`, discarding the pre-suffix declared service name.
  4. Both `blueprintParseOverrides.envVarValue` (`deploy.go:2728-2734`, called from `classifyServiceEnv` at `:3828,3853`) and `validateBlueprintEnvVarValues` (`deploy.go:2693-2713`, specifically `:2700`) check only `BlueprintEnvVarValueKey(svc.req.Name, key)` (the post-suffix slug) and bare `key` — never the pre-suffix declared slug (`blueprintResourceSlug(originalName)`). Note also that when `len(originalName) + 1 + len(suffix) > 30`, `blueprintResourceSlug` hashes the suffixed name via `capResourceSlug` (`blueprint_names.go:101-111`), so `blueprintResourceSlug(originalName + "-" + suffix)` is not simply `blueprintResourceSlug(originalName) + "-" + suffix`.
- **Fix:**
  1. In `lego/backend/internal/apps/blueprint_suffix.go` (`suffixBlueprintResources` / `compileBlueprintIRFor`), record the mapping from each suffixed service's pre-suffix slug (`blueprintResourceSlug(originalName)`) to its post-suffix slug (`blueprintResourceSlug(originalName + "-" + suffix)`) whenever `suffix != ""` (coordinating with `w34-routine/284` and `w34-routine/314` if extended to `buildSources`).
  2. In `lego/backend/internal/apps/deploy.go` (`compileStack`, `:2675-2688`), normalize `req.EnvVarValues` (into a cloned map) before calling `parseCompiledStack` and `validateBlueprintEnvVarValues`: when a key has the `BlueprintEnvVarValueKey(unsuffixedSlug, varKey)` form and `unsuffixedSlug` maps to a suffixed `suffixedSlug`, rewrite it to `BlueprintEnvVarValueKey(suffixedSlug, varKey)` (returning `400 bad request` if the caller already supplied a different entry for `BlueprintEnvVarValueKey(suffixedSlug, varKey)`).
  3. This preserves preview-pinned suffixed callers (e.g. `/blueprint/new` passing `resourceSuffix` + `pgAdmin-2jnn`), fixes omitted-`resourceSuffix` and retry `create_new` callers passing declared `render.yaml` service names (`pgAdmin`), and handles >25-character names whose post-suffix slug is hash-truncated by `capResourceSlug`.
- **Blast radius:** Any GraphQL `createBlueprint` or REST `POST /v1/blueprints` caller using `existingResources: "create_new"` with per-service `envVarValues` (the only way to provide distinct `sync: false` values when two services share a key name, introduced in `w6/195`) fails `400` whenever `resourceSuffix` is omitted, when retrying a failed `create_new` Blueprint without echoing its server-assigned suffix, or when passing declared `render.yaml` service names.
- **Regression checks:**
  - Add unit tests in `lego/backend/internal/apps/blueprint_names_test.go` covering `CreateBlueprint` (and `compileStack` / GraphQL `createBlueprint`) with `existingResources: "create_new"` and two services sharing a `sync: false` key:
    - Omitting `resourceSuffix` and passing declared `serviceName`s (`"pgAdmin"`, plus a >25-character service name that triggers `capResourceSlug` hashing after suffixing) succeeds and seeds each service's distinct secret value.
    - Passing explicit `resourceSuffix` with suffixed `serviceName`s (`"pgAdmin-ab12"`) continues to succeed.
    - Passing explicit `resourceSuffix` with declared unsuffixed `serviceName`s (`"pgAdmin"`) also succeeds.
    - Passing both unsuffixed and suffixed entries for the same `(service, key)` is rejected with `400`.
  - Run `cd lego/backend && go test ./internal/apps/...`.
- **Unverified:** Did not run a live succeeding `createBlueprint` apply against `render-examples/pgadmin` to avoid spinning up a live Blueprint + Docker build on `bex-canary`; code trace of `compileStack` → `classifyServiceEnv` (`deploy.go:2680,3828,3853`) and `validateBlueprintEnvVarValues` (`deploy.go:2693-2713`) confirms both use the exact same `BlueprintEnvVarValueKey(svc.req.Name, key)` lookup.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) and `docs/ADR018/` for `BlueprintEnvVarValueKey`, `validateBlueprintEnvVarValues`, `blueprintEnvVarValues`, `requiredManualEnvVars`, `existingResources`, and `create_new` — `w6/done/195.md` added `BlueprintEnvVarValueInput.serviceName` without covering `existingResources: "create_new"` suffixing, `w34-routine/204` covers pre-authz validation in `blueprintEnvVarValues`, `w34-routine/284` covers `buildSources` `sync: false`, and `w34-routine/314` covers `suffixBlueprintResources` omitting `buildSources`; zero open or closed items cover `CreateBlueprint` (`create_new`) rejecting per-service `envVarValues` for declared service names. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff in `lego/backend/internal/apps/` between deployed pin `1f9f8125e197` and `origin/main` `cf53478dbe`).
