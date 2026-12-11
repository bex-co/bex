# 252 — `workspaces.Service.{PlanChangeBlockers,ChangePlan}` (`downgradePreconditions` / `inboundIPRules`) omit `KeyGrant` checks, letting `workspaces: read` API keys bypass `services.view`, `projects.view`, and `KeyNoGrant` (organizations)

Why: `lego/backend/internal/api/key_permission_ops.go:82,503` maps `GQL Query.workspacePlanChangeBlockers` to `{core.KeyWorkspaceSettings}` (`workspaces: read`) and `GQL Mutation.changeWorkspacePlan` to `{core.KeyWorkspaceSettingsManage}` (`workspaces: read_write`), whereas reading services requires `{core.KeyServicesView}` (`services.view`), reading projects/environments requires `{core.KeyProjectsView}` (`projects.view`), and every organization read or mutation (`Query.organization`, `Query.organizations`, `MCP get_organization`, `MCP list_organizations`, `Mutation.createOrganizationWorkspace`, `Mutation.renameOrganization`, `Mutation.setOrganizationRequire*`) requires `{core.KeyNoGrant}` (`required: ["-"]`). Yet `PlanChangeBlockers` (`lego/backend/internal/workspaces/plan_blockers.go:47-154`) and `changeOrganizationPlan` (`lego/backend/internal/workspaces/organizations.go:459-517`) perform zero `RequireKeyGrant`/`KeyGrantAllows` checks before reading organization state (`orgs.GetOrganization`, `orgs.ListOrganizationWorkspaces`), workspace environments (`orgs.ListWorkspaceEnvironments`), and workspace services (`s.ListByTenant`, `s.servicesExceeded`) — allowing a scoped `workspaces: read`-only API key (refused `MCP list_services`, `MCP list_environments`, `MCP list_organizations`, and their GraphQL equivalents with `api_key_permission_denied`) to enumerate restricted service names (`"service:<name>"`), restricted environment names (`"environment:<name>"`), sibling organization workspace names (`secondary_workspaces`), secondary-workspace `organizationId`/`primaryWorkspaceId`, and service-cap excess via `workspacePlanChangeBlockers` (and allowing a `workspaces: read_write` key to read the same data or mutate an organization's plan via `changeWorkspacePlan`).

### `workspacePlanChangeBlockers` (and `changeWorkspacePlan`) bypass `services.view`, `projects.view`, and `KeyNoGrant` on scoped API keys

- **Severity:** major
- **Versions:** deployed pin `1fa5985cc2` (`a55c5c8850e2`, active on production during run; zero Go diff vs `origin/main` `ba476670e8`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-29, endpoints `/mcp` (`list_services`, `list_environments`, `list_organizations`) and `POST /graphql` (`Query.{services,environments,organizations,workspacePlanChangeBlockers}`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`, Scale plan, organization primary), disposable fixtures created and deleted in the same run (`srv-dc5q3ka15rps73a1f5f0` `qa-20261129-990106-web` with `ipAllowList: ["192.0.2.1/32"]`, `prj-dc5q3ra15rps73a1f5h0` `qa-20261129-990106-prj`, and `evm-dc5q3rm2v89s739cbim0` `qa-20261129-990106-env` with `ipAllowList: [{"cidrBlock":"192.0.2.2/32","description":"qa"}]`; all three deleted and confirmed `404`), run-minted scoped API key holding **only** `workspaces: read` (zero `services`, zero `projects`, zero organization access) and all-permissions control key (both revoked after run). Zero baseline resources mutated.
- **Repro:**

  ```sh
  WS="tea-daif693dqjvc73e7as3g"

  # 1. With a disposable web service (qa-20261129-990106-web, ipAllowList 192.0.2.1/32)
  #    and environment (qa-20261129-990106-env, ipAllowList 192.0.2.2/32) present,
  #    mint a scoped API key holding ONLY workspaces: read:
  #    {"all":false,"grants":[{"permission":"workspaces","level":"read"}]}

  # 2. Denial controls — the workspaces:read key is refused services, environments, and organizations on MCP & GraphQL:
  python3 scripts/qa-mcp.py --key-file <key-wsro.json> call list_services "{\"workspaceId\":\"${WS}\"}"
  python3 scripts/qa-mcp.py --key-file <key-wsro.json> call list_environments "{\"workspaceId\":\"${WS}\"}"
  python3 scripts/qa-mcp.py --key-file <key-wsro.json> call list_organizations "{}"
  python3 scripts/qa-mcp.py --key-file <key-wsro.json> graphql "query { services(ownerId: \"${WS}\") { id name } }"
  python3 scripts/qa-mcp.py --key-file <key-wsro.json> graphql "query { environments(ownerId: \"${WS}\") { id name } }"
  python3 scripts/qa-mcp.py --key-file <key-wsro.json> graphql "query { organizations { id name } }"

  # 3. Bypass — the SAME workspaces:read key calls workspacePlanChangeBlockers for plan "hobby" or "pro":
  python3 scripts/qa-mcp.py --key-file <key-wsro.json> graphql \
    "query { workspacePlanChangeBlockers(id: \"${WS}\", plan: \"hobby\") { kind items limit } }"
  python3 scripts/qa-mcp.py --key-file <key-wsro.json> graphql \
    "query { workspacePlanChangeBlockers(id: \"${WS}\", plan: \"pro\") { kind items limit } }"
  ```

- **Expected / actual:**
  - **Expected:** Matching `lego/backend/internal/api/key_permission_ops.go` (`KeyNoGrant` on every organization read and mutation; `KeyServicesView` on service reads; `KeyProjectsView` on environment reads; and the file's own rule at `:35-37` that an operation spanning multiple areas must require each area's action), a scoped API key holding only `workspaces: read` must receive `api_key_permission_denied` when `workspacePlanChangeBlockers` would inspect organization workspaces (`KeyNoGrant`), environments (`KeyProjectsView`), or services (`KeyServicesView`) — and `changeWorkspacePlan` must enforce `KeyNoGrant` on organization workspaces (and `KeyServicesView`/`KeyProjectsView` before surfacing `downgradePreconditions` details) so no scoped key can probe restricted service/environment/organization names or dissolve/change an organization's plan.
  - **Actual:**
    - All six denial controls refused the `workspaces: read` key with `api_key_permission_denied` (`services.view`, `projects.view`, and `-`).
    - `GQL Query.workspacePlanChangeBlockers` succeeded (`200 OK`) for the exact same `workspaces: read` key on both `plan: "hobby"` and `plan: "pro"`, returning `inbound_ip_rules` containing `"environment:qa-20261129-990106-env"` and `"service:qa-20261129-990106-web"` (identical to the all-permissions key control).
- **Wire evidence:**
  - Control 1 `POST /mcp` `list_services` (`key-wsro`, `rndr-id: 78219e2e-9ec9-fb6c`) → `200`, `isError: true`: `"api_key_permission_denied: this API key is not granted the permission this request needs: View services and their configuration"`.
  - Control 2 `POST /mcp` `list_environments` (`key-wsro`, `rndr-id: 91475aa1-cf65-4c25`) → `200`, `isError: true`: `"api_key_permission_denied: this API key is not granted the permission this request needs: View projects and environments"`.
  - Control 3 `POST /mcp` `list_organizations` (`key-wsro`, `rndr-id: 87eb598e-c6f5-177c`) → `200`, `isError: true`: `"api_key_permission_denied: this API key is not granted the permission this request needs: a permission no scoped API key can hold (create a key with All)"`.
  - Control 4 `POST /graphql` `services` (`rndr-id: e7b5b35c-bcf6-0394`), `environments` (`rndr-id: b0bbc7a8-1823-47ac`), and `organizations` (`rndr-id: bb98a0a6-17d6-476f`) with `key-wsro` → `200`, `errors[0].extensions.code: "api_key_permission_denied"`, `required`: `["services.view"]`, `["projects.view"]`, `["-"]`.
  - Bypass 1 `POST /graphql` `workspacePlanChangeBlockers(id: "tea-daif693dqjvc73e7as3g", plan: "hobby")` (`key-wsro`, `rndr-id: abb8eca6-0926-3cd1`) → `200 OK`:
    `{"data":{"workspacePlanChangeBlockers":[{"items":["environment:qa-20261129-990106-env","service:qa-20261129-990106-web"],"kind":"inbound_ip_rules","limit":null}]}}`.
  - Bypass 2 `POST /graphql` `workspacePlanChangeBlockers(id: "tea-daif693dqjvc73e7as3g", plan: "pro")` (`key-wsro`, `rndr-id: 980eabfa-6c92-c89b`) → `200 OK`:
    `{"data":{"workspacePlanChangeBlockers":[{"items":["environment:qa-20261129-990106-env","service:qa-20261129-990106-web"],"kind":"inbound_ip_rules","limit":null}]}}`.
  - Positive control `POST /graphql` `workspacePlanChangeBlockers(plan: "hobby")` (`key-all`, `rndr-id: f0787830-d4a8-f799`) → `200 OK`, identical `inbound_ip_rules` payload.
- **Attribution:** server (`lego/backend/internal/api/key_permission_ops.go`, `lego/backend/internal/workspaces/plan_blockers.go`, `lego/backend/internal/workspaces/organizations.go`)
- **Root cause:**
  - `lego/backend/internal/api/key_permission_ops.go:82,503` maps `GQL Mutation.changeWorkspacePlan` solely to `{core.KeyWorkspaceSettingsManage}` and `GQL Query.workspacePlanChangeBlockers` solely to `{core.KeyWorkspaceSettings}` — omitting `KeyNoGrant` (for organization plan reads/changes), `KeyServicesView`, and `KeyProjectsView`.
  - `lego/backend/internal/workspaces/plan_blockers.go:64-90,131-137` (`PlanChangeBlockers` / `planCapacityBlockers`) and `lego/backend/internal/workspaces/organizations.go:459-517,541-653` (`changeOrganizationPlan` / `downgradePreconditions` / `inboundIPRules`) perform zero `s.RequireKeyGrant` checks before:
    1. calling `orgs.GetOrganization` and `orgs.ListOrganizationWorkspaces` (returning `secondary_workspaces` names, or `ORGANIZATION_PLAN_ON_PRIMARY` with `organizationId`/`primaryWorkspaceId` on a secondary workspace; and on `ChangePlan`, changing the organization's plan across all org workspaces or dissolving the organization);
    2. calling `orgs.ListWorkspaceEnvironments` (`organizations.go:630-638`) and returning `"environment:<name>"` for each environment with restricting inbound IP rules; and
    3. calling `s.ListByTenant` (`organizations.go:643-650`) and `s.servicesExceeded` (`plan_blockers.go:131-137`), returning `"service:<name>"` for each web service or static site with restricting inbound IP rules and reporting `service_limit` excess.
- **Fix:**
  - Enforce scoped-key boundaries cleanly on plan-change reads and writes (two aligned options; option A is strictest and matches `key_permission_ops.go:44-46` for account/org-wide billing & plan transitions):
    - **Option A (recommended — Render parity by absence & least privilege):** Since Render exposes neither `workspacePlanChangeBlockers` nor `changeWorkspacePlan` to scoped API keys (both are GraphQL-only dashboard plan-page verbs, `w3-routine/m708`), map `GQL Query.workspacePlanChangeBlockers` (`key_permission_ops.go:503`) and `GQL Mutation.changeWorkspacePlan` (`key_permission_ops.go:82`) to `{core.KeyNoGrant}` (allowing human sessions, OAuth tokens with `RelCanManage`, and `All` keys, while refusing every scoped key before reading orgs, services, or environments).
    - **Option B (if scoped keys must remain allowed on standalone workspaces):** Keep `KeyWorkspaceSettings` / `KeyWorkspaceSettingsManage` at the static route gate only alongside `KeyServicesView` (for `servicesExceeded`), and inside `PlanChangeBlockers` (`plan_blockers.go:64`) and `changeOrganizationPlan` (`organizations.go:459`) call `s.RequireKeyGrant(ctx, core.KeyNoGrant)` whenever `t.OrganizationID != ""` (and on `upgradeToOrganization` when upgrading to Scale/Enterprise, since creating an organization is an org mutation) before calling `orgs.GetOrganization`, `orgs.ListOrganizationWorkspaces`, `orgs.ListWorkspaceEnvironments`, or `s.ListByTenant`.
  - Surface impact: GraphQL `Query.workspacePlanChangeBlockers` and `Mutation.changeWorkspacePlan` (neither has REST or MCP routes). Dashboard browser sessions, OAuth tokens, and `All` API keys continue to work unchanged.
- **Blast radius:** `lego/backend/internal/api/key_permission_ops.go`, `lego/backend/internal/workspaces/{plan_blockers,organizations}.go`, and scoped-key tests in `lego/backend/internal/api/` and `lego/backend/internal/workspaces/`.
- **Regression checks:**
  - Unit / integration tests:
    1. A `workspaces: read`-only scoped API key calling `GQL Query.workspacePlanChangeBlockers` on an organization workspace (with restricted service/environment IP allowlists or secondary workspaces) receives `api_key_permission_denied` and never learns `"service:…"`, `"environment:…"`, `secondary_workspaces`, or `organizationId`/`primaryWorkspaceId`.
    2. A `workspaces: read_write`-only scoped API key calling `GQL Mutation.changeWorkspacePlan` on an organization workspace receives `api_key_permission_denied` (neither reading `downgradePreconditions` nor mutating/dissolving the organization).
    3. Human admin sessions and `All` API keys continue to receive the full blocker list from `workspacePlanChangeBlockers`.
  - `cd lego/backend && go test ./internal/workspaces/... ./internal/api/...` passes.
  - Post-deploy live check: replay the `key-wsro` `workspacePlanChangeBlockers` query on `bex-canary` and confirm `api_key_permission_denied`.
- **Unverified:** `changeWorkspacePlan` mutation and secondary-workspace `ORGANIZATION_PLAN_ON_PRIMARY` / `secondary_workspaces` leak were not executed live on `bex-canary` to avoid mutating the workspace's billing plan or creating organization workspaces; both share the exact `downgradePreconditions` / `inboundIPRules` code path (`organizations.go:459-653`) proven live through `workspacePlanChangeBlockers`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `PlanChangeBlockers`, `workspacePlanChangeBlockers`, `downgradePreconditions`, `inboundIPRules`, and `changeOrganizationPlan` — `w3-routine/blocked/m708` is the original feature milestone, `w34-routine/229` covers `OpClassRead` vs `RelCanManage` (`bex.write`) OAuth scope mismatch, and `w34-routine/251` covers `Workspace.{overlappingDeployPolicy,organization,primary}` nested resolvers (using `workspacePlanChangeBlockers` only as a zero-`workspaces` denial control); zero open or closed items cover `PlanChangeBlockers` / `ChangePlan` bypassing `services.view`, `projects.view`, and `KeyNoGrant` for `workspaces: read`/`read_write` scoped keys. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero Go diff between deployed pin `1fa5985cc2` / `a55c5c8850e2` and `origin/main` `ba476670e8`).
- **Estimate:** ~25m
