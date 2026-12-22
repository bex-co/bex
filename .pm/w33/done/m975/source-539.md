# 539 — `w1/m792` (`1995e08029`) added `GQL Mutation.updateOrgAllowedLoginMethods`, `GQL Mutation.updateIs2FARequiredForOrg`, and `workspaces.Service.SetOrganizationLoginMethods` at `core.OpClassWrite` without `AuthorizeMintClass` or `AuthorizeFreshOn` (bypassing `w34-routine/273` and `w34-routine/234`)

Why: Commit `1995e08029` (`w1/m792`, deployed in `4a9afa0a6266`) introduced Render's new organization security-policy mutations `GQL Mutation.updateOrgAllowedLoginMethods` and `GQL Mutation.updateIs2FARequiredForOrg` ([lego/backend/internal/workspaces/organization_login_methods_api.go:244-269](../../../../lego/backend/internal/workspaces/organization_login_methods_api.go#L244-L269)) and refactored the org login setters into `workspaces.Service.SetOrganizationRequireTwoFactor`, `SetOrganizationLoginMethods`, `setOrganizationLoginMethods`, and `ownedOrganization` ([lego/backend/internal/workspaces/organizations.go:403-500](../../../../lego/backend/internal/workspaces/organizations.go#L403-L500)). Even though [lego/backend/internal/api/key_permission_ops.go:288-289](../../../../lego/backend/internal/api/key_permission_ops.go#L288-L289) classifies both new mutations as `{core.KeyNoGrant}` (matching `CreateOrganizationWorkspace` and the legacy `setOrganizationRequire*` mutations), [lego/backend/internal/api/scope_matrix_ops.go:275,278](../../../../lego/backend/internal/api/scope_matrix_ops.go#L275-L278) leaves both at `core.OpClassWrite` (absent from `scope_matrix_overrides.go`), and `ownedOrganization` (`organizations.go:490-500`) calls only cached `s.AuthorizeOn(ctx, core.RelCanManage, core.OrganizationObject(orgID))` — omitting both `s.AuthorizeMintClass(ctx)` and uncached `s.AuthorizeFreshOn`. Consequently, a delegated third-party OAuth 2.1 client holding only `bex.write` (consented by an Org Owner) or a recently demoted Org Owner within OpenFGA's positive cache TTL can strip organization-wide login-method or 2FA enforcement via `updateOrgAllowedLoginMethods(loginMethods: [])` or `updateIs2FARequiredForOrg(enable: false)` — bypassing [w34-routine/273](source-273.md) and [w34-routine/234](../../../w34-routine/done/234.md), both of which predate `w1/m792` and enumerate only the pre-`w1/m792` mutation names and retired `setOrganizationLoginRequirement` helper.

### Delegated third-party OAuth 2.1 (`bex.write`) clients and recently demoted Org Owners can weaken org login-method and 2FA enforcement via `updateOrgAllowedLoginMethods` and `updateIs2FARequiredForOrg`

- **Severity:** major
- **Versions:** deployed pin `4a9afa0a6266` (`d61eb8e9ab`, carrying `1995e08029` `w1/m792`); `origin/main` `31ac330d17` (zero diff in `lego/backend/internal/workspaces/{organizations,organization_login_methods_api}.go` and `lego/backend/internal/api/scope_matrix_{ops,overrides}.go` vs deployed pin); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@b9c331b45b8308b59f291b6f1188bc3708677dc9`
- **Context:** 2026-12-06, GraphQL endpoint `POST https://api.bex.co/graphql` (`Mutation.updateOrgAllowedLoginMethods`, `Mutation.updateIs2FARequiredForOrg`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), synthetic `org-00000000000000000000` for zero-mutation live controls, run-minted all-permissions and read-only API keys (both revoked `204` and verified `401` after run; Kratos session logged out).
- **Repro:**
  ```sh
  # 1. Confirm both new w1/m792 mutations are OpClassWrite in scope_matrix_ops.go (absent from scope_matrix_overrides.go)
  #    while key_permission_ops.go already restricts them to KeyNoGrant:
  grep -n "updateOrgAllowedLoginMethods\|updateIs2FARequiredForOrg" \
    lego/backend/internal/api/scope_matrix_ops.go \
    lego/backend/internal/api/scope_matrix_overrides.go \
    lego/backend/internal/api/key_permission_ops.go

  # 2. Confirm ownedOrganization (shared by SetOrganizationRequireTwoFactor, SetOrganizationRequireGoogleLogin,
  #    and SetOrganizationLoginMethods) calls only cached AuthorizeOn — no AuthorizeMintClass, no AuthorizeFreshOn:
  nl -ba lego/backend/internal/workspaces/organizations.go | sed -n '403,500p'

  # 3. Live GraphQL controls on production (confirming both mutations are live and KeyNoGrant-gated):
  python3 scripts/qa-mcp.py --key-file <ro-key.json> graphql \
    'mutation { updateOrgAllowedLoginMethods(orgId: "org-00000000000000000000", loginMethods: ["pwd"]) { id } }'
  python3 scripts/qa-mcp.py --key-file <ro-key.json> graphql \
    'mutation { updateIs2FARequiredForOrg(orgId: "org-00000000000000000000", enable: false) { id } }'
  python3 scripts/qa-mcp.py --key-file <all-key.json> graphql \
    'mutation { updateOrgAllowedLoginMethods(orgId: "org-00000000000000000000", loginMethods: ["QA_UNTRUSTED_LOGIN_ECHO_12345"]) { id allowedLoginMethods } }'
  python3 scripts/qa-mcp.py --key-file <all-key.json> graphql \
    'mutation { updateIs2FARequiredForOrg(orgId: "org-00000000000000000000", enable: false) { id is2FARequired } }'
  ```
- **Expected / actual:**
  - **Expected:** Under `docs/ADR012-auth.md` § 7 / § 9 and matching `CreateOrganizationWorkspace` (`organizations.go:237`), `InviteToOrganization`, `ChangeOrganizationRole`, and sibling filings [w34-routine/273](source-273.md) and [w34-routine/234](../../../w34-routine/done/234.md):
    1. `GQL Mutation.updateOrgAllowedLoginMethods` and `GQL Mutation.updateIs2FARequiredForOrg` must be classified `core.OpClassMint` in `lego/backend/internal/api/scope_matrix_overrides.go` / `scope_matrix_ops.go` (blocking delegated third-party OAuth 2.1 `bex.write` tokens at dispatch).
    2. `workspaces.Service.ownedOrganization` ([lego/backend/internal/workspaces/organizations.go:490-500](../../../../lego/backend/internal/workspaces/organizations.go#L490-L500)) must enforce `s.AuthorizeMintClass(ctx)` and uncached `s.AuthorizeFreshOn(ctx, core.RelCanManage, core.OrganizationObject(orgID))` so neither a delegated `bex.write` OAuth token nor a recently demoted Org Owner within OpenFGA's cache TTL can weaken organization-wide login-method or 2FA enforcement.
  - **Actual:** Both `"GQL Mutation.updateIs2FARequiredForOrg"` (`scope_matrix_ops.go:275`) and `"GQL Mutation.updateOrgAllowedLoginMethods"` (`scope_matrix_ops.go:278`) are `core.OpClassWrite`, and `ownedOrganization` (`organizations.go:490-500`) calls only cached `s.AuthorizeOn(ctx, core.RelCanManage, core.OrganizationObject(orgID))` with zero `AuthorizeMintClass` and zero `AuthorizeFreshOn` checks.
- **Wire evidence:**
  - `POST https://api.bex.co/graphql` with scoped read-only API key:
    - `updateOrgAllowedLoginMethods` (`rndr-id: c570d31c-ebda-e880`) → `200`, `api_key_permission_denied`, `required: ["-"]`.
    - `updateIs2FARequiredForOrg` (`rndr-id: 449cf1de-64da-1607`) → `200`, `api_key_permission_denied`, `required: ["-"]`.
  - `POST https://api.bex.co/graphql` with all-permissions API key on synthetic `org-00000000000000000000`:
    - `updateOrgAllowedLoginMethods` (`rndr-id: 227f2691-6ce1-79bc`) → `200`, `FORBIDDEN` (reached `AuthorizeOn`, not `AuthorizeMintClass`, because API keys carry no org tuple while a delegated OAuth 2.1 `bex.write` Owner token passes `AuthorizeOn`).
    - `updateIs2FARequiredForOrg` (`rndr-id: e4b1ed1d-5d2d-8a9a`) → `200`, `FORBIDDEN`.
- **Attribution:** server (`lego/backend/internal/workspaces`, `lego/backend/internal/api`)
- **Root cause:**
  - [lego/backend/internal/api/scope_matrix_ops.go:275,278](../../../../lego/backend/internal/api/scope_matrix_ops.go#L275-L278): `w1/m792` registered `"GQL Mutation.updateIs2FARequiredForOrg"` and `"GQL Mutation.updateOrgAllowedLoginMethods"` as `core.OpClassWrite` without adding them to `scopeClassOverrides` in [lego/backend/internal/api/scope_matrix_overrides.go](../../../../lego/backend/internal/api/scope_matrix_overrides.go).
  - [lego/backend/internal/workspaces/organizations.go:490-500](../../../../lego/backend/internal/workspaces/organizations.go#L490-L500) (`ownedOrganization`, shared by `SetOrganizationRequireTwoFactor`, `SetOrganizationRequireGoogleLogin`, and `SetOrganizationLoginMethods`): calls only cached `s.AuthorizeOn(ctx, core.RelCanManage, core.OrganizationObject(orgID))`, omitting `s.AuthorizeMintClass(ctx)` and `s.AuthorizeFreshOn(ctx, core.RelCanManage, core.OrganizationObject(orgID))`.
  - Note: `w1/m792` also added `GQL Query.enforcedLoginCheck` (`scope_matrix_ops.go:361` `OpClassRead` while calling `AuthorizeOn(..., RelCanManage, ...)` at `organization_login_methods_api.go:107`), which inherits the dispatch-vs-handler `bex.read` contradiction already tracked in [w34-routine/229](../../../w34-routine/done/229.md).
- **Fix:**
  - In [lego/backend/internal/workspaces/organizations.go:490-500](../../../../lego/backend/internal/workspaces/organizations.go#L490-L500) (`ownedOrganization`), enforce `if err := s.AuthorizeMintClass(ctx); err != nil { return nil, store.Organization{}, err }` and replace/augment cached `AuthorizeOn` with uncached `s.AuthorizeFreshOn(ctx, core.RelCanManage, core.OrganizationObject(orgID))` (coordinating with [w34-routine/273](source-273.md) and [w34-routine/234](../../../w34-routine/done/234.md)).
  - In [lego/backend/internal/api/scope_matrix_overrides.go](../../../../lego/backend/internal/api/scope_matrix_overrides.go), add `"GQL Mutation.updateOrgAllowedLoginMethods": core.OpClassMint` and `"GQL Mutation.updateIs2FARequiredForOrg": core.OpClassMint` alongside the legacy org login mutations from [w34-routine/273](source-273.md), regenerate `scope_matrix_ops.go`, and pin both in `lego/backend/internal/api/scope_matrix_guard_test.go`.
- **Blast radius:** `lego/backend/internal/workspaces/organizations.go`, `lego/backend/internal/api/scope_matrix_overrides.go`, `lego/backend/internal/api/scope_matrix_ops.go`, `lego/backend/internal/api/scope_matrix_guard_test.go`, and unit/PG tests in `lego/backend/internal/workspaces/` and `lego/backend/internal/api/`. Direct human browser sessions and first-party platform OAuth clients of active Org Owners are unaffected.
- **Regression checks:**
  - Unit tests in `lego/backend/internal/workspaces/` asserting that `SetOrganizationLoginMethods` and `SetOrganizationRequireTwoFactor`:
    1. Refuse a delegated third-party OAuth 2.1 `bex.write` Owner token (`Method: "oauth2", Human: true, PlatformClient: false`) with `core.ErrForbidden` and zero DB/cache/audit mutations.
    2. Refuse a cached-positive / fresh-denied (`AuthorizeFreshOn`) demoted Owner with `core.ErrForbidden` and zero mutations.
    3. Continue to admit direct human sessions and first-party platform OAuth clients of active Org Owners.
  - Scope-matrix guard test asserting `"GQL Mutation.updateOrgAllowedLoginMethods"` and `"GQL Mutation.updateIs2FARequiredForOrg"` are `core.OpClassMint`.
  - `cd lego/backend && go test ./internal/workspaces/... ./internal/api/...` and `cd lego/operator && make lint` pass.
- **Unverified:** Direct live invocation with a delegated third-party OAuth 2.1 `bex.write` token or demoted-Owner cache window was not executed (`qa-mcp.py` uses workspace API keys and `bex-canary` is standalone); live production controls confirmed both new mutations are deployed on `4a9afa0a6266`, and the missing `OpClassMint`, `AuthorizeMintClass`, and `AuthorizeFreshOn` guards are verified directly in deployed source `1995e08029` / `4a9afa0a6266`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `updateOrgAllowedLoginMethods`, `updateIs2FARequiredForOrg`, `SetOrganizationLoginMethods`, and `ownedOrganization` — [w34-routine/273](source-273.md) and [w34-routine/234](../../../w34-routine/done/234.md) were filed on 2026-11-28/29 before `w1/m792` landed on 2026-12-05 and cover only the pre-`w1/m792` mutation names (`setOrganizationRequireTwoFactor`, `setOrganizationRequireGoogleLogin`) and retired `setOrganizationLoginRequirement`, leaving these two newly shipped Render-named mutations (`updateOrgAllowedLoginMethods`, `updateIs2FARequiredForOrg`) and `SetOrganizationLoginMethods` as a concrete bypass (analogous to [w31/449](../../../w34-routine/449.md) bypassing [w31/276](../../../w34-routine/276.md)). Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (`1995e08029` is deployed in `4a9afa0a6266` and unchanged on `origin/main` `31ac330d17`).
- **Estimate:** ~25m
