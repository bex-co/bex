# 174 — Scoped `services: read_write`-only API keys (zero `services_env: read`) bypass `services.env.view` via `POST /v1/services/{id}/shell-ticket`, GraphQL `createShellSession`, and native SSH (`apps.ShellKeyAction`), and `CreateShellSession` omits `AuthorizeAppFresh`

Why: `scope_matrix_overrides.go:25,144-145` and `apps.Service.CreateShellSession` (`lego/backend/internal/apps/service.go:2055-2060`) both document that an interactive service shell yields arbitrary command execution inside the pod (`printenv` and `/etc/secrets/*`) and therefore equals `can_view_sensitive` (`OpClassSensitive`), yet `keyPermissionOps` (`lego/backend/internal/api/key_permission_ops.go:115,1167`), `apps.ShellKeyAction` (`apps/service.go:2030`), and native SSH (`sshgateway/nativessh/server.go:1041`) enforce only `core.KeyServicesJobs` (which `services: read_write` bundles without `services_env: read`) — and `CreateShellSession` authorizes only through cached `s.AuthorizeApp` rather than uncached `AuthorizeAppFresh`.

### Service shell ticket mint and native SSH bypass `services.env.view` (`services_env: read`) on scoped `services: read_write`-only API keys

- **Severity:** blocker
- **Versions:** deployed pin `d465649ee4` (`546d61ac7343`, active on production during run; zero diff in `lego/backend/internal/api/key_permission_ops.go`, `lego/backend/internal/apps/service.go`, and `lego/backend/internal/sshgateway/nativessh/server.go` vs `origin/main` `4dc55fa274`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-27, endpoints `/mcp` (`https://api.bex.co/mcp`), REST `/v1/services/{id}/shell-ticket`, and `/graphql` (`createShellSession`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), disposable free web service `srv-dc4t82avp92c739idjb0` (deleted and confirmed `404` after run), run-minted scoped API key holding only `services: read_write` (zero `services_env` grant, revoked after run)
- **Repro:**
  ```sh
  # 1. Mint a scoped API key with ONLY {"grants":[{"permission":"services","level":"read_write"}]}
  #    (zero services_env grant; creator is a Developer or Admin).

  # 2. Controls — direct env-var / secret-file reads are refused with api_key_permission_denied:
  python3 scripts/qa-mcp.py --key-file <key-svc-rw.json> call list_env_vars \
    '{"serviceId":"<srv-id>"}'
  python3 scripts/qa-mcp.py --key-file <key-svc-rw.json> rest GET \
    '/v1/services/<srv-id>/env-vars'

  # 3. Bypass — the same key passes the API-key permission gate, OpenFGA can_view_sensitive
  #    (via creator ceiling), and protected-environment checks on REST and GraphQL shell-ticket
  #    mints (reaching sshSessionReady — 409 on a free service, 201 + live shell ticket on any paid service):
  python3 scripts/qa-mcp.py --key-file <key-svc-rw.json> rest POST \
    '/v1/services/<srv-id>/shell-ticket' '{}'
  python3 scripts/qa-mcp.py --key-file <key-svc-rw.json> graphql \
    'mutation($id:String!){ createShellSession(id:$id){ ticket url expiresAt } }' \
    '{"id":"<srv-id>"}'
  ```
- **Expected / actual:**
  - **Expected:** Matching `scope_matrix_overrides.go:25` ("Shell tickets are sensitive (a shell is printenv — can_view_sensitive)") and `apps/service.go:2055-2060` ("an interactive shell yields arbitrary code execution in the running pod, including reading its env vars and secret files — exactly what `can_view_sensitive` gates on the API"), minting a service shell ticket (`POST /v1/services/{id}/shell-ticket`, GraphQL `createShellSession`) and opening native SSH to a service must require `core.KeyServicesEnv` (`services.env.view` / `services_env: read`) alongside `core.KeyServicesJobs`, refusing a `services: read_write`-only key with `403 api_key_permission_denied` naming `services.env.view`. `CreateShellSession` must also re-assert `AuthorizeAppFresh(ctx, core.RelCanViewSensitive, a)` before signing the bearer shell ticket.
  - **Actual:**
    - Controls refused MCP `list_env_vars` (`api_key_permission_denied: ... View environment variables and secret files`) and REST `GET /v1/services/{id}/env-vars` (`403 forbidden`, `params.required: ["services.env.view"]`).
    - Both `POST /v1/services/srv-dc4t82avp92c739idjb0/shell-ticket` and GraphQL `Mutation.createShellSession` passed the API-key permission gate and `AuthorizeApp(RelCanViewSensitive)` cleanly, reaching `sshSessionReady` (`409 conflict: shell access needs a paid compute plan; Free services have no SSH or shell`). On any running paid service, the same `services: read_write`-only key receives a signed shell ticket and executes `printenv` / `cat /etc/secrets/*` inside the container.
- **Wire evidence:**
  - Control MCP `list_env_vars` (`rndr-id: a9b73009-9e06-fcad`) → `200`, `isError: true`: `"api_key_permission_denied: this API key is not granted the permission this request needs: View environment variables and secret files"`.
  - Control REST `GET /v1/services/srv-dc4t82avp92c739idjb0/env-vars` (`rndr-id: ef32e6de-b106-4b06`) → `403`, `params.required: ["services.env.view"]`.
  - Bypass REST `POST /v1/services/srv-dc4t82avp92c739idjb0/shell-ticket` (`rndr-id: 99d34af3-d86f-b32d`) → `409`, `{"error":"conflict: shell access needs a paid compute plan; Free services have no SSH or shell","id":"conflict"}` (passed `requireKeyGrant` and `AuthorizeApp(RelCanViewSensitive)`).
  - Bypass GraphQL `createShellSession` (`rndr-id: 89d92749-7d0d-ecc5`) → `200`, `errors[0].message: "conflict: shell access needs a paid compute plan; Free services have no SSH or shell"` (passed `requireKeyGrant` and `AuthorizeApp(RelCanViewSensitive)`).
- **Attribution:** server (`lego/backend/internal/api`, `lego/backend/internal/apps`, `lego/backend/internal/sshgateway`)
- **Root cause:**
  - `lego/backend/internal/api/key_permission_ops.go:115,1167` maps `GQL Mutation.createShellSession` and `REST POST /v1/services/{id}/shell-ticket` solely to `{core.KeyServicesJobs}`, which `core.KeyPermissionCatalog` (`lego/backend/internal/core/keygrant.go:286`) bundles inside `services: read_write` without `core.KeyServicesEnv` (`services_env: read`).
  - `lego/backend/internal/apps/service.go:2030,2090` defines `ShellKeyAction = core.KeyServicesJobs` (a single action carried in `shellticket.Claims.KeyAction` and re-checked by `sshgateway/webshell`), and `lego/backend/internal/sshgateway/nativessh/server.go:1041` checks only `string(apps.ShellKeyAction)` for service SSH — neither requires `core.KeyServicesEnv` (`services.env.view`), so even live stream revalidation never notices when `services_env: read` is missing or revoked.
  - `lego/backend/internal/apps/service.go:2060` authorizes `CreateShellSession` via cached `s.AuthorizeApp(ctx, core.RelCanViewSensitive, name)` and never calls `s.AuthorizeAppFresh(ctx, core.RelCanViewSensitive, a)` before `shellticket.Mint` (`:2086`), unlike sibling credential/ticket mints (`sandbox/file_connect.go:134`, `postgres/recovery.go:710`, `deploys/deployhook.go`).
- **Fix:**
  - In `lego/backend/internal/api/key_permission_ops.go:115,1167`, require `{core.KeyServicesJobs, core.KeyServicesEnv}` on both `GQL Mutation.createShellSession` and `REST POST /v1/services/{id}/shell-ticket`.
  - Hold live shell and native SSH streams to **both** `core.KeyServicesJobs` and `core.KeyServicesEnv` (either extend `KeyGrantGate` / `shellticket.Claims` to support checking a slice of required actions or require `KeyServicesEnv` alongside `KeyServicesJobs` in `webshell` and `nativessh/server.go:1037-1050` — coordinate with `w34-routine/168` which has the parallel `KeySandboxesExec` + `KeyAgentsManage` requirement for agent-session shells).
  - In `lego/backend/internal/apps/service.go:2060`, add `if err := s.AuthorizeAppFresh(ctx, core.RelCanViewSensitive, a); err != nil { return ShellSessionView{}, err }` before minting the shell ticket.
  - Surface impact: enforces `services_env: read` consistently across REST `POST /v1/services/{id}/shell-ticket`, GraphQL `createShellSession`, Web Shell stream revalidation, and native SSH while keeping `All` keys and human sessions unaffected.
- **Blast radius:** `lego/backend/internal/api/key_permission_ops.go`, `lego/backend/internal/apps/service.go`, `lego/backend/internal/shellticket/`, `lego/backend/internal/sshgateway/{keygrant.go,webshell/,nativessh/}`, and scoped-key / shell tests.
- **Regression checks:**
  - Unit + API tests verifying:
    1. A scoped `services: read_write`-only key (no `services_env: read`) receives `403 api_key_permission_denied` naming `services.env.view` on `POST /v1/services/{id}/shell-ticket` and GraphQL `createShellSession` (before `sshSessionReady` plan checks).
    2. Adding `services_env: read` passes the permission gate; revoking `services_env: read` terminates an open Web Shell or native SSH session on the next revalidation tick.
    3. A freshly revoked member (cached allow + fresh deny) is refused `403` by `CreateShellSession` with no ticket minted.
  - `cd lego/backend && go test ./internal/api/... ./internal/apps/... ./internal/sshgateway/...`.
  - Post-deploy live check: replay the repro with a `services: read_write`-only key and confirm both REST and GraphQL return `api_key_permission_denied` (`services.env.view`) instead of `409`.
- **Unverified:** Live shell execution on a paid service was not exercised to avoid creating a paid resource; passing the permission gate and `AuthorizeApp(RelCanViewSensitive)` through to `sshSessionReady` (`409`) was proved live on both REST and GraphQL, and native SSH (`nativessh/server.go:1041`) was verified by source inspection.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `createShellSession`, `shell-ticket`, `ShellKeyAction`, and `KeyServicesJobs` — `w34-routine/168` covers `sandbox_execution: execute`-only keys bypassing `agents.manage` on agent-session shells, and `w34-routine/083` covers `link_env_group` bypassing `envgroups.values.view`; zero items cover `services: read_write`-only keys bypassing `services.env.view` on service shells or missing `AuthorizeAppFresh` in `CreateShellSession`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag.
- **Estimate:** ~35m
