# 249 — `secrets.Service.{EnvVarKeys,SecretFileNames}` omit `RequireKeyGrant(ctx, envValueKeyGrant(service))`, letting `services: read`-only API keys enumerate env-var keys, secret revisions, and secret-file names via GraphQL `service` / `server` / `services`

Why: `secrets.Service.EnvVarValue` (`lego/backend/internal/secrets/service.go:1000-1003`) and `secrets.Service.SecretFileContent` (`lego/backend/internal/secrets/files.go:710-713`) both enforce `s.RequireKeyGrant(ctx, envValueKeyGrant(service))` (`services.env.view` / `buildsources.env.view`) because scoped API keys inherit their creator's OpenFGA `RelCanViewSensitive` and reach nested fields under `GQL Query.{service,server,services}` (`{core.KeyServicesView}`). Yet their sibling nested resolvers right above them — `secrets.Service.EnvVarKeys` (`secrets/service.go:976-995`) and `secrets.Service.SecretFileNames` (`secrets/files.go:696-706`) — omit `s.RequireKeyGrant`, allowing a scoped `services: read`-only API key (explicitly denied `MCP list_env_vars`, `MCP list_secret_files`, `REST GET /v1/services/{id}/{env-vars,secret-files}`, `GQL Query.{envVars,secretFiles}`, and `Service.{envVar,secretFile}` with `403 api_key_permission_denied`, `required: ["services.env.view"]`) to query OpenBao and enumerate every env-var key name, secret revision token, `managedBy` attribution, and secret-file name across all services in the workspace.

### Scoped `services: read`-only API keys bypass `services.env.view` (`KeyServicesEnv`) to read env-var keys and secret-file names via GraphQL `service` / `server` / `services`

- **Severity:** major
- **Versions:** deployed pin `1fa5985cc2` (`a55c5c8850e2`, active on production during run; zero diff in `lego/backend/internal/secrets/{service,files,staged}.go`, `lego/backend/internal/apps/graphql.go`, and `lego/backend/internal/api/key_permission_ops.go` vs `origin/main` `1fa5985cc2`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-29, endpoints `/mcp` (`list_env_vars`, `list_secret_files`), REST (`GET /v1/services/{id}/env-vars`), and GraphQL (`Query.{envVars,secretFiles,service,services}`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted scoped API keys holding only `{"grants":[{"permission":"services","level":"read"}]}` and all-permissions control key (all revoked after run), disposable free web service `srv-dc5nmbu2v89s739cbeeg` (`qa-20261129-01c0f0-web` with env var `QA_MARKER` and secret file `qa-test.txt`; deleted and confirmed `404` after run). Zero baseline resources mutated.
- **Repro:**
  ```sh
  WS=tea-daif693dqjvc73e7as3g
  SRV=<disposable-srv-id>

  # 0. Mint a scoped key holding ONLY services: read (zero services_env grant):
  python3 scripts/qa-mcp.py mint-key --jar <jar> --owner-id "$WS" \
    --name qa-svc-ro --permissions '{"grants":[{"permission":"services","level":"read"}]}' \
    --out <key-svc-ro.json>

  # 1. Working controls — MCP, REST, top-level GraphQL, and nested value resolvers all deny services.env.view:
  python3 scripts/qa-mcp.py --key-file <key-svc-ro.json> call list_env_vars \
    "{\"workspaceId\":\"${WS}\",\"serviceId\":\"${SRV}\"}"
  python3 scripts/qa-mcp.py --key-file <key-svc-ro.json> call list_secret_files \
    "{\"workspaceId\":\"${WS}\",\"serviceId\":\"${SRV}\"}"
  python3 scripts/qa-mcp.py --key-file <key-svc-ro.json> rest GET \
    "/v1/services/${SRV}/env-vars"
  python3 scripts/qa-mcp.py --key-file <key-svc-ro.json> graphql \
    "query { envVars(serviceId: \"${SRV}\") { key } }"
  python3 scripts/qa-mcp.py --key-file <key-svc-ro.json> graphql \
    "query { secretFiles(serviceId: \"${SRV}\") { name } }"
  python3 scripts/qa-mcp.py --key-file <key-svc-ro.json> graphql \
    "query { service(id: \"${SRV}\") { id envVar(key: \"QA_MARKER\") { key value } } }"

  # 2. Bypass — the exact same services: read-only key reads envVarKeys and secretFileNames via GraphQL:
  python3 scripts/qa-mcp.py --key-file <key-svc-ro.json> graphql \
    "query { service(id: \"${SRV}\") { id name envVarKeys { id key revision managedBy } secretFileNames { id name } } }"
  python3 scripts/qa-mcp.py --key-file <key-svc-ro.json> graphql \
    "query { services(ownerId: \"${WS}\") { id name envVarKeys { key } secretFileNames { name } } }"
  ```
- **Expected / actual:**
  - **Expected:** Matching `lego/backend/internal/api/key_permission_ops.go` (which gates every service env-var and secret-file listing — including names-only `MCP list_secret_files` `:705` and `GQL Query.secretFiles` `:472` — on `{core.KeyServicesEnv}`), `secrets.Service.EnvVarValue` (`secrets/service.go:1001`), and `secrets.Service.SecretFileContent` (`secrets/files.go:711`), a scoped API key lacking `services.env.view` (`core.KeyServicesEnv`) must receive `api_key_permission_denied` (`required: ["services.env.view"]`) when selecting `Service.envVarKeys` or `Service.secretFileNames` on `Query.service`, `Query.server`, or `Query.services`, without reading OpenBao.
  - **Actual:**
    - All six controls (`MCP list_env_vars`, `MCP list_secret_files`, `REST GET /v1/services/{id}/env-vars`, `GQL Query.envVars`, `GQL Query.secretFiles`, and `GQL Query.service { envVar(...) }`) denied the `services: read`-only key with `api_key_permission_denied` (`required: ["services.env.view"]`, `"View environment variables and secret files"`).
    - Both `GQL Query.service` and `GQL Query.services` on the exact same `services: read`-only key queried OpenBao and returned `envVarKeys` (`key`, `revision`, `managedBy`) and `secretFileNames` (`name`) for every service in `bex-canary` (including baseline `hello-go`'s `MESSAGE` key and disposable `qa-20261129-01c0f0-web`'s `QA_MARKER`, `evr1_AAAAAAAAAAE`, and `qa-test.txt`).
- **Wire evidence:**
  - Control 1 `POST /mcp` `list_env_vars` (`svc-ro`, `rndr-id: fc41144e-2dc8-cb8b`) → `200`, `isError: true`: `"api_key_permission_denied: this API key is not granted the permission this request needs: View environment variables and secret files"`.
  - Control 2 `POST /mcp` `list_secret_files` (`svc-ro`, `rndr-id: c92b8a32-7657-39b9`) → `200`, `isError: true`: `"api_key_permission_denied: this API key is not granted the permission this request needs: View environment variables and secret files"`.
  - Control 3 `GET /v1/services/srv-dc5nmbu2v89s739cbeeg/env-vars` (`svc-ro`, `rndr-id: 37a32ecb-de50-3af7`) → `403`, `params.required: ["services.env.view"]`.
  - Control 4 `POST /graphql` `envVars` (`svc-ro`, `rndr-id: 1670b91e-ad7a-023d`) → `200`, `errors[0].extensions: {"code":"api_key_permission_denied","required":["services.env.view"]}`.
  - Control 5 `POST /graphql` `secretFiles` (`svc-ro`, `rndr-id: b19b0d6e-67f8-1027`) → `200`, `errors[0].extensions: {"code":"api_key_permission_denied","required":["services.env.view"]}`.
  - Control 6 `POST /graphql` `service { envVar(key: "QA_MARKER") { key value } }` (`svc-ro`, `rndr-id: 421b1a5e-67d7-1747`) → `200`, `errors[0].extensions: {"code":"api_key_permission_denied","required":["services.env.view"]}`.
  - Bypass 1 `POST /graphql` `service(id: "srv-dc5nmbu2v89s739cbeeg") { id name envVarKeys { id key revision managedBy } secretFileNames { id name } }` (`svc-ro`, `rndr-id: 6317ef77-1444-e174`) → `200`, `{"data":{"service":{"envVarKeys":[{"id":"QA_MARKER","key":"QA_MARKER","managedBy":"","revision":"evr1_AAAAAAAAAAE"}],"id":"srv-dc5nmbu2v89s739cbeeg","name":"qa-20261129-01c0f0-web","secretFileNames":[{"id":"qa-test.txt","name":"qa-test.txt"}]}}}`.
  - Bypass 2 `POST /graphql` `services(ownerId: "tea-daif693dqjvc73e7as3g") { id name envVarKeys { key } secretFileNames { name } }` (`svc-ro`, `rndr-id: ff5b96b6-d8e5-e61d`) → `200`, returned `envVarKeys` and `secretFileNames` across all services in `bex-canary` (`hello-go` `["MESSAGE"]`, `qa-20261129-01c0f0-web` `["QA_MARKER"]` / `["qa-test.txt"]`).
- **Attribution:** server (`lego/backend/internal/secrets`)
- **Root cause:**
  - `lego/backend/internal/api/key_permission_ops.go:473,475,480` maps `GQL Query.server`, `GQL Query.service`, and `GQL Query.services` to `{core.KeyServicesView}` (`services: read`), whereas every top-level env-var and secret-file listing (`GQL Query.envVars` `:398`, `GQL Query.secretFiles` `:472`, `MCP list_env_vars` `:675`, `MCP list_secret_files` `:705`, `REST GET /v1/services/{id}/env-vars` `:1009`, `REST GET /v1/services/{id}/secret-files` `:1020`) requires `{core.KeyServicesEnv}` (`services.env.view`).
  - Nested GraphQL fields `Service.envVarKeys` (`lego/backend/internal/apps/graphql.go:387-390,962-972`) and `Service.secretFileNames` (`apps/graphql.go:401-404,1012-1022`) delegate directly to `secrets.Service.EnvVarKeys` (`lego/backend/internal/secrets/service.go:976-995`) and `secrets.Service.SecretFileNames` (`lego/backend/internal/secrets/files.go:696-706`).
  - While sibling nested resolvers `EnvVarValue` (`secrets/service.go:1001`) and `SecretFileContent` (`secrets/files.go:711`) explicitly call `s.RequireKeyGrant(ctx, envValueKeyGrant(service))` before touching OpenBao, `EnvVarKeys` and `SecretFileNames` rely solely on `s.readAuthorizedEnv` / `s.ListSecretFiles` (`core.RelCanViewSensitive`). Because scoped API keys are `CapabilityExempt` (`api/scope_matrix_enforcement_test.go:157`) and inherit their creator's OpenFGA `RelCanViewSensitive`, omitting `RequireKeyGrant` lets any `services: read` key bypass `services.env.view`.
- **Fix:**
  - In `lego/backend/internal/secrets/service.go:976` (`EnvVarKeys`) and `lego/backend/internal/secrets/files.go:696` (`SecretFileNames`), enforce `s.RequireKeyGrant(ctx, envValueKeyGrant(service))` at entry (matching `EnvVarValue` at `:1001` and `SecretFileContent` at `:711`):
    ```go
    if err := s.RequireKeyGrant(ctx, envValueKeyGrant(service)); err != nil {
        return nil, err
    }
    ```
  - Surface impact: closes the scoped-key bypass on GraphQL `Query.service`, `Query.server`, and `Query.services` (`envVarKeys`, `secretFileNames`) while keeping human dashboard sessions, OAuth callers, `All` keys, and keys granted `services_env: read` unchanged; REST and MCP have no nested `envVarKeys`/`secretFileNames` fields.
- **Blast radius:** `lego/backend/internal/secrets/service.go`, `lego/backend/internal/secrets/files.go`, and scoped-key unit tests in `lego/backend/internal/secrets/` and `lego/backend/internal/api/`. Note `EnvVarKeys` and `SecretFileNames` are only wired to GraphQL `Service` nested resolvers (`apps/graphql.go:389,403`), never to internal Blueprint/deploy helpers (which call `ListEnvVarNames` / `ListSecretFiles` directly).
- **Regression checks:**
  - Add unit tests in `lego/backend/internal/secrets/` (and/or `lego/backend/internal/api/`) asserting that:
    1. A scoped API key holding only `services: read` (no `services_env: read`) receives `api_key_permission_denied` (`required: ["services.env.view"]`) from `EnvVarKeys`, `SecretFileNames`, and GraphQL `service { envVarKeys { key } secretFileNames { name } }` / `services { envVarKeys { key } secretFileNames { name } }` with zero OpenBao reads.
    2. A scoped API key holding `services: read` + `services_env: read` (as well as an `All` key and a human session) still reads `envVarKeys` and `secretFileNames` normally.
    3. A `KeyGrants` resolver error fails closed without reading OpenBao.
  - `cd lego/backend && go test ./internal/secrets/... ./internal/api/...` passes.
  - Post-deploy live check: replay Bypass 1 and Bypass 2 with a `services: read`-only key on a disposable service and confirm both `envVarKeys` and `secretFileNames` fail with `api_key_permission_denied` (`required: ["services.env.view"]`).
- **Unverified:** None — all six controls (`MCP list_env_vars`, `MCP list_secret_files`, `REST GET /v1/services/{id}/env-vars`, `GQL envVars`, `GQL secretFiles`, `GQL service { envVar }`) and both bypass queries (`GQL service`, `GQL services`) were reproduced live on production.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `EnvVarKeys`, `SecretFileNames`, `envVarKeys`, `secretFileNames`, and `envValueKeyGrant` — `w34-routine/050` covers `patch_service_environment` (`KeyProjectsMove`), `w34-routine/051` covers top-level MCP/GraphQL `bds-…` target-kind grants, `w34-routine/215` covers missing uncached `AuthorizeAppFresh` on `ListSecretFiles`, `w34-routine/246` covers `Database.storageUsed`, and `w34-routine/247` covers `ServiceInstance.deployId`; zero open or closed items cover `EnvVarKeys` / `SecretFileNames` omitting `RequireKeyGrant`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff between deployed pin `1fa5985cc2` and `origin/main` `1fa5985cc2`).
- **Estimate:** ~20m
