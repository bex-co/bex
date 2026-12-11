# 322 — `workspaces.Service.PlanChangeEffects` (`GQL Query.workspacePlanChangeEffects`, `w3-routine/165`) omits `KeyGrant` checks, letting `workspaces: read` API keys bypass `KeyNoGrant` (organizations), `services.view`, and `postgres.view`

Why: `lego/backend/internal/api/key_permission_ops.go:506` maps `GQL Query.workspacePlanChangeEffects` (added in `a7ed8f4120`, `w3-routine/165`) solely to `{core.KeyWorkspaceSettings}` (`workspaces: read`), whereas every organization read requires `{core.KeyNoGrant}` (`required: ["-"]`), reading services requires `{core.KeyServicesView}` (`services.view`), and reading Postgres databases requires `{core.KeyPostgresView}` (`postgres.view`). Yet `PlanChangeEffects` and `planEffectUsage` (`lego/backend/internal/workspaces/plan_effects.go:95-327`) perform zero `RequireKeyGrant` / `KeyGrantAllows` checks before reading organization state (`orgs.GetOrganization`), listing all workspace services (`s.ListByTenant(ctx, &apps, workspaceID)`), and listing all workspace Postgres databases (`s.ListByTenant(ctx, &dbs, workspaceID)`) — letting a scoped `workspaces: read`-only API key (refused `MCP list_organizations`, `GQL Query.organizations`, `MCP list_services`, `GQL Query.services`, `MCP list_postgres_instances`, and `GQL Query.databases` with `api_key_permission_denied`) learn organization membership and org-level login enforcement (`organization_removed`, `organization_login_enforcement`, and on a secondary workspace `ORGANIZATION_PLAN_ON_PRIMARY` carrying `organizationId` and `primaryWorkspaceId`), enumerate autoscaled and Managed OIDC service names, count custom domains (`custom_domains_metered`), and enumerate paid/backup-enabled Postgres database names (`pitr_retention`).

### `workspacePlanChangeEffects` bypasses `KeyNoGrant`, `services.view`, and `postgres.view` on scoped `workspaces: read` API keys

- **Severity:** major
- **Versions:** deployed pin `b2be89d550` (`ffa14bb9328e`, active on production during run; matches `origin/main` `b2be89d550` for `lego/backend/internal/workspaces/plan_effects.go` and `lego/backend/internal/api/key_permission_ops.go`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-30, endpoints `POST /mcp` (`list_organizations`, `list_services`, `list_postgres_instances`) and `POST /graphql` (`Query.{organizations,services,databases,workspacePlanChangeEffects}`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`, Scale plan, organization primary), run-minted scoped API key holding **only** `workspaces: read` (zero `services`, zero `postgres`, zero organization grants) and all-permissions control key (both revoked and Kratos session logged out after run). Zero baseline resources mutated.
- **Repro:**

  ```sh
  WS="tea-daif693dqjvc73e7as3g"

  # 1. Mint a scoped API key holding ONLY workspaces: read:
  #    {"grants":[{"permission":"workspaces","level":"read"}]}

  # 2. Denial controls — the workspaces:read key is refused organizations, services, and Postgres on MCP & GraphQL:
  python3 scripts/qa-mcp.py --key-file <key-ro.json> call list_organizations '{}'
  python3 scripts/qa-mcp.py --key-file <key-ro.json> call list_services "{\"workspaceId\":\"${WS}\"}"
  python3 scripts/qa-mcp.py --key-file <key-ro.json> call list_postgres_instances "{\"workspaceId\":\"${WS}\"}"
  python3 scripts/qa-mcp.py --key-file <key-ro.json> graphql 'query { organizations { id name } }'
  python3 scripts/qa-mcp.py --key-file <key-ro.json> graphql "query { services(ownerId: \"${WS}\") { id name } }"
  python3 scripts/qa-mcp.py --key-file <key-ro.json> graphql "query { databases(ownerId: \"${WS}\") { id name } }"

  # 3. Bypass — the SAME workspaces:read key calls workspacePlanChangeEffects for plan "hobby" and "pro":
  python3 scripts/qa-mcp.py --key-file <key-ro.json> graphql \
    'query($id: String!, $plan: String!) { workspacePlanChangeEffects(id: $id, plan: $plan) { kind items from to } }' \
    "{\"id\":\"${WS}\",\"plan\":\"hobby\"}"
  python3 scripts/qa-mcp.py --key-file <key-ro.json> graphql \
    'query($id: String!, $plan: String!) { workspacePlanChangeEffects(id: $id, plan: $plan) { kind items from to } }' \
    "{\"id\":\"${WS}\",\"plan\":\"pro\"}"
  ```

- **Expected / actual:**
  - **Expected:** Matching `lego/backend/internal/api/key_permission_ops.go` (`KeyNoGrant` on every organization read and mutation; `KeyServicesView` on service reads; `KeyPostgresView` on Postgres reads; and the file's own rule at `:35-37` that an operation spanning multiple areas must require each area's action), `GQL Query.workspacePlanChangeEffects` — a GraphQL-only dashboard downgrade-confirmation read mirroring `workspacePlanChangeBlockers` (`w34-routine/252`) — must refuse scoped `workspaces: read`-only API keys with `api_key_permission_denied` before reading organization state, workspace services, or workspace Postgres databases.
  - **Actual:**
    - All six denial controls refused the `workspaces: read` key with `api_key_permission_denied` (`required: ["-"]`, `["services.view"]`, `["postgres.view"]`).
    - `GQL Query.workspacePlanChangeEffects` succeeded (`200 OK`) for the exact same `workspaces: read` key on both `plan: "hobby"` and `plan: "pro"`, returning `{"kind": "organization_removed", "items": [], "from": null, "to": null}` (proving `bex-canary` is an organization primary) and executing both `s.ListByTenant` service and Postgres inventories — returning the identical payload as the all-permissions control key.
- **Wire evidence:**
  - Control 1 `POST /mcp` `list_organizations` (`key-ro`, `rndr-id: 354f16f3-e9a9-95d8`) → `200`, `isError: true`: `"api_key_permission_denied: this API key is not granted the permission this request needs: a permission no scoped API key can hold (create a key with All)"`.
  - Control 2 `POST /mcp` `list_services` (`key-ro`, `rndr-id: 691f8084-c1f5-6a11`) → `200`, `isError: true`: `"api_key_permission_denied: this API key is not granted the permission this request needs: View services and their configuration"`.
  - Control 3 `POST /mcp` `list_postgres_instances` (`key-ro`, `rndr-id: b724a4ef-64ea-195d`) → `200`, `isError: true`: `"api_key_permission_denied: this API key is not granted the permission this request needs: View databases and their configuration"`.
  - Control 4 `POST /graphql` `organizations` (`rndr-id: d3b9eb27-0615-9d2d`), `services` (`rndr-id: 6ce374ac-fc6a-2408`), and `databases` (`rndr-id: 5fe3e214-0971-10fe`) with `key-ro` → `200`, `errors[0].extensions.code: "api_key_permission_denied"`, `required`: `["-"]`, `["services.view"]`, `["postgres.view"]`.
  - Bypass 1 `POST /graphql` `workspacePlanChangeEffects(id: "tea-daif693dqjvc73e7as3g", plan: "hobby")` (`key-ro`, `rndr-id: 65466f8f-2623-2eed`) → `200 OK`: `{"data":{"workspacePlanChangeEffects":[{"from":null,"items":[],"kind":"organization_removed","to":null},{"from":7,"items":[],"kind":"pitr_retention","to":3},{"from":30,"items":[],"kind":"logs_metrics_retention","to":7},{"from":30,"items":[],"kind":"kept_builds","to":5},{"from":null,"items":[],"kind":"autoscaling","to":null},{"from":100,"items":[],"kind":"webhooks","to":0},{"from":null,"items":[],"kind":"request_logs_and_metrics","to":null},{"from":null,"items":[],"kind":"audit_logs","to":null}]}}`.
  - Bypass 2 `POST /graphql` `workspacePlanChangeEffects(id: "tea-daif693dqjvc73e7as3g", plan: "pro")` (`key-ro`, `rndr-id: 19c249af-30c2-4979`) → `200 OK`: `{"data":{"workspacePlanChangeEffects":[{"from":null,"items":[],"kind":"organization_removed","to":null},{"from":30,"items":[],"kind":"logs_metrics_retention","to":14},{"from":30,"items":[],"kind":"kept_builds","to":15},{"from":100,"items":[],"kind":"webhooks","to":1}]}}`.
  - Positive control `POST /graphql` `workspacePlanChangeEffects(id: "tea-daif693dqjvc73e7as3g", plan: "hobby")` (`key-all`, `rndr-id: d8fd2213-8d54-0b31`) → `200 OK`, byte-identical effect list.
- **Attribution:** server (`lego/backend/internal/api/key_permission_ops.go`, `lego/backend/internal/workspaces/plan_effects.go`)
- **Root cause:**
  - `lego/backend/internal/api/key_permission_ops.go:506` maps `"GQL Query.workspacePlanChangeEffects"` solely to `{core.KeyWorkspaceSettings}` (`workspaces: read`), omitting `KeyNoGrant`, `KeyServicesView`, and `KeyPostgresView`.
  - `lego/backend/internal/workspaces/plan_effects.go:95-136,263-301` (`PlanChangeEffects` / `planEffectUsage`) performs zero `s.RequireKeyGrant` checks before:
    1. reading `orgs.GetOrganization(ctx, t.OrganizationID)` (`:105-114`), returning `organization_removed` (`:125-129`), `organization_login_enforcement` (`:130-135`), or `ORGANIZATION_PLAN_ON_PRIMARY` carrying `organizationId` and `primaryWorkspaceId` (`:110-112`);
    2. listing all workspace services via `s.ListByTenant(ctx, &apps, workspaceID)` (`:266-285`), returning autoscaled service names (`:187-192`), Managed OIDC service names (`:221-226`), and `custom_domains_metered` count (`:235-242`); and
    3. listing all workspace Postgres databases via `s.ListByTenant(ctx, &dbs, workspaceID)` (`:286-300`), returning paid/backup-enabled database names in `pitr_retention.items` (`:158-165`).
- **Fix:**
  - Align `GQL Query.workspacePlanChangeEffects` with `w34-routine/252` (`workspacePlanChangeBlockers` / `changeWorkspacePlan`):
    - **Option A (recommended — Render parity by absence & least privilege):** Since `workspacePlanChangeEffects` is a GraphQL-only dashboard downgrade-confirmation read (`w3-routine/165`) that Render does not expose to scoped API keys, map `"GQL Query.workspacePlanChangeEffects"` in `lego/backend/internal/api/key_permission_ops.go:506` to `{core.KeyNoGrant}` (human sessions, authorized OAuth tokens, and `All` API keys keep working; every scoped key is refused before touching organizations, services, or databases).
    - **Option B (if scoped keys must remain allowed on standalone workspaces):** Require `{core.KeyWorkspaceSettings, core.KeyServicesView, core.KeyPostgresView}` in `key_permission_ops.go:506` and call `s.RequireKeyGrant(ctx, core.KeyNoGrant)` in `PlanChangeEffects` (`plan_effects.go:105`) whenever `t.OrganizationID != ""` before reading `orgs.GetOrganization`.
  - Surface impact: GraphQL `Query.workspacePlanChangeEffects` only (no REST or MCP route exists). Dashboard browser sessions, OAuth tokens, and `All` API keys continue to work unchanged.
- **Blast radius:** `lego/backend/internal/api/key_permission_ops.go`, `lego/backend/internal/workspaces/plan_effects.go`, and tests in `lego/backend/internal/workspaces/plan_effects_test.go` / `lego/backend/internal/api/`.
- **Regression checks:**
  - Unit / integration tests:
    1. A `workspaces: read`-only scoped API key calling `GQL Query.workspacePlanChangeEffects` receives `api_key_permission_denied` and never reads `organization_removed`, `organization_login_enforcement`, `ORGANIZATION_PLAN_ON_PRIMARY`, `autoscaling.items`, `managed_oidc.items`, `custom_domains_metered`, or `pitr_retention.items`.
    2. Human admin sessions and `All` API keys continue to receive the full downgrade effects list.
  - `cd lego/backend && go test ./internal/workspaces/... ./internal/api/...` passes.
  - Post-deploy live check: replay the `key-ro` `workspacePlanChangeEffects` query on `bex-canary` and confirm `api_key_permission_denied`.
- **Unverified:** Populated `autoscaling.items`, `managed_oidc.items`, `pitr_retention.items`, `custom_domains_metered`, and secondary-workspace `ORGANIZATION_PLAN_ON_PRIMARY` responses were not triggered live on `bex-canary` because creating paid services/Postgres instances or attaching unowned custom domains is disallowed in QA; all four read directly from `planEffectUsage` (`plan_effects.go:105-136,265-301`) on the same unguarded code path proven live via `organization_removed`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `PlanChangeEffects` and `workspacePlanChangeEffects` — only `.pm/w3-routine/done/165.md` (which created the query in `a7ed8f4120` on 2026-11-30) matched. `w34-routine/252` (filed 2026-11-29 before `a7ed8f4120` existed) covers the sibling `PlanChangeBlockers` and `ChangePlan` bypasses only and does not mention `PlanChangeEffects`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (`a7ed8f4120` and `ffa14bb932` are in deployed pin `b2be89d550` / `ffa14bb9328e`).
- **Estimate:** ~20m
