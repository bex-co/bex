# 210 — `scope_matrix_overrides.go` omits `OpClassSensitive` on `clone_env_group` (MCP, REST, GraphQL) and omits `OpClassMint` on all 8 `AuthorizeMintClass` workspace-creation operations (leaving `Query.workspaceCreationPolicy` and `Query.workspaceCreationAttempt` at `OpClassRead`)

Why: `envgroups.Service.CloneEnvGroup` (`lego/backend/internal/envgroups/clone.go:36-48`) reads every secret env var and secret file value server-side under `core.RelCanViewSensitive` + `authorizeGroupSensitiveFresh` (and `REST POST /v1/env-groups/{id}/clone` reveals those copied values in the response via `committedRevealed`, `lego/backend/internal/envgroups/rest.go:160`), yet `lego/backend/internal/api/scope_matrix_overrides.go` omits all three clone operations (`scope_matrix_ops.go:42,491,1077`), leaving them at `core.OpClassWrite` instead of `core.OpClassSensitive` like `link_env_group` (`:103-105`); similarly, all 8 workspace-creation operations backed by `AuthorizeMintClass` (`workspaces/organizations.go:237`, `workspaces/service.go:465,505,1190`) are omitted from `scope_matrix_overrides.go`, leaving `GQL Query.workspaceCreationPolicy` and `GQL Query.workspaceCreationAttempt` (`scope_matrix_ops.go:464-465`) at `core.OpClassRead` (`bex.read`) despite requiring `AuthorizeMintClass` + `RelCanCreate` (`bex.write`) and leaving the 6 workspace-creation mutations/tools (`scope_matrix_ops.go:37,62,76,120,137,505`) at `core.OpClassWrite` instead of `core.OpClassMint`.

### Missing `OpClassSensitive` on `clone_env_group` and missing `OpClassMint` on all 8 `AuthorizeMintClass` workspace-creation operations in `scope_matrix_overrides.go`

- **Severity:** major
- **Versions:** deployed pin `8da265c1e0` (`45b1e8ec4f09`, active on production during run; zero diff in `lego/backend/internal/api/scope_matrix_overrides.go` and `scope_matrix_ops.go` vs `origin/main` `9f6c8566a6`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-28, endpoints `/mcp` (`https://api.bex.co/mcp`), `/graphql`, and REST `/v1/env-groups/{id}/clone`, workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), OAuth 2.1 delegated scope enforcement (`bex.read`, `bex.write`, `bex.sensitive`)
- **Repro:**
  ```sh
  # 1. Inspect scope_matrix_ops.go vs scope_matrix_overrides.go:
  grep -n "cloneEnvGroup\|clone_env_group\|/clone\|WorkspaceCreation\|workspaceCreation\|createWorkspace\|createOrganizationWorkspace\|create_organization_workspace" \
    lego/backend/internal/api/scope_matrix_ops.go lego/backend/internal/api/scope_matrix_overrides.go

  # 2. With a delegated OAuth token holding ONLY bex.write (no bex.sensitive):
  #    - MCP link_env_group / GQL linkEnvGroup / REST POST /v1/env-groups/{id}/services/{serviceId}
  #      -> refused immediately at requireScopeClass (OpClassSensitive -> 403 insufficient_scope, audited as api.ScopeClass).
  #    - MCP clone_env_group / GQL Mutation.cloneEnvGroup / REST POST /v1/env-groups/{id}/clone
  #      -> PASSES requireScopeClass (OpClassWrite) and enters envgroups.Service.CloneEnvGroup,
  #         where authorizeGroup runs a Postgres groupOwner lookup before failing on RelCanViewSensitive.

  # 3. With a delegated OAuth token holding ONLY bex.read (no bex.write):
  #    - GQL Query.workspaceCreationPolicy(plan: "hobby") and GQL Query.workspaceCreationAttempt(id: "...")
  #      -> PASSES requireScopeClass (OpClassRead -> bex.read) and enters AuthorizeMintClass + RelCanCreate,
  #         failing with 403 FORBIDDEN inside the verb instead of 403 insufficient_scope (bex.write) at the scope gate.

  # 4. Live controls confirming AuthorizeMintClass on workspaceCreationPolicy and create_organization_workspace:
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'query { workspaceCreationPolicy(plan: "hobby") { mode paymentRequired providerAvailable } }'
  python3 scripts/qa-mcp.py --key-file <key.json> call create_organization_workspace \
    '{"workspaceId":"tea-daif693dqjvc73e7as3g","organizationId":"org-00000000000000000000","name":"qa-check"}'
  ```
- **Expected / actual:**
  - **Expected:** Matching `docs/ADR006-bex-api.md` and `lego/backend/internal/api/scope_matrix_overrides.go:44-76,102-105,125,152-169`:
    1. `MCP clone_env_group`, `REST POST /v1/env-groups/{id}/clone`, and `GQL Mutation.cloneEnvGroup` must be `core.OpClassSensitive` (like `link_env_group` / `POST /v1/env-groups/{id}/services/{serviceId}` / `Mutation.linkEnvGroup` and `Mutation.deployPostgresAdminApp`), because `CloneEnvGroup` reads and copies every secret env var and secret file under `RelCanViewSensitive` (and REST reveals them via `committedRevealed`), so a `bex.write`-only OAuth caller must be stopped at `requireScopeClass` before touching Postgres.
    2. All 8 workspace-creation operations backed by `AuthorizeMintClass` (`MCP create_organization_workspace`, `GQL Mutation.createOrganizationWorkspace`, `GQL Mutation.createWorkspace`, `GQL Mutation.prepareWorkspaceCreation`, `GQL Mutation.finalizeWorkspaceCreation`, `GQL Mutation.cancelWorkspaceCreation`, `GQL Query.workspaceCreationPolicy`, `GQL Query.workspaceCreationAttempt`) must be `core.OpClassMint` (like every other `AuthorizeMintClass` operation in `scope_matrix_overrides.go`), so `Query.workspaceCreationPolicy` and `Query.workspaceCreationAttempt` require `bex.write` at `requireScopeClass` rather than passing `bex.read`-only OAuth tokens through `OpClassRead`.
  - **Actual:**
    - `scope_matrix_ops.go:42,491,1077` classifies `GQL Mutation.cloneEnvGroup`, `MCP clone_env_group`, and `REST POST /v1/env-groups/{id}/clone` as `core.OpClassWrite`.
    - `scope_matrix_ops.go:464-465` classifies `GQL Query.workspaceCreationAttempt` and `GQL Query.workspaceCreationPolicy` as `core.OpClassRead`, and `scope_matrix_ops.go:37,62,76,120,137,505` classifies the remaining 6 `AuthorizeMintClass` workspace-creation operations as `core.OpClassWrite`.
- **Wire evidence:**
  - `POST https://api.bex.co/mcp` (`tools/list` on deployed `45b1e8ec4f09`): verified `clone_env_group` and `create_organization_workspace` live on `/mcp`.
  - Live controls (all-permissions API key, revoked after run):
    - `POST https://api.bex.co/graphql` `workspaceCreationPolicy` (`rndr-id: 97030e73-f624-e096`) → `200`, `errors[0].extensions.code: "FORBIDDEN"` (reaches `AuthorizeMintClass`).
    - `POST https://api.bex.co/mcp` `create_organization_workspace` (`rndr-id: 141b6577-27cb-a76d`) → `200`, `isError: true`, `"FORBIDDEN: forbidden"` (reaches `AuthorizeMintClass`).
  - Programmatic cross-audit of all 1,158 operations in `scope_matrix_ops.go`, 102 entries in `scope_matrix_overrides.go`, and every `AuthorizeMintClass` / `RelCanViewSensitive` call site confirmed these 11 omissions.
- **Attribution:** server (`lego/backend/internal/api`)
- **Root cause:**
  - `lego/backend/internal/api/scope_matrix_overrides.go` was never updated when `CloneEnvGroup` (`lego/backend/internal/envgroups/clone.go:36-48`), `CreateOrganizationWorkspace` (`lego/backend/internal/workspaces/organizations.go:235-243`), and the `WorkspaceCreation*` verbs (`lego/backend/internal/workspaces/service.go:464-476,504-516,567-728,1184-1199`) were added, so `defaultScopeClass` assigned `OpClassWrite` to the mutations/POST/MCP tools and `OpClassRead` to the two `GQL Query.workspaceCreation*` operations (`scope_matrix_ops.go:37,42,62,76,120,137,464,465,491,505,1077`).
- **Fix:**
  - Add all 11 entries to `scopeClassOverrides` in `lego/backend/internal/api/scope_matrix_overrides.go` and regenerate/update `classifiedOps` in `lego/backend/internal/api/scope_matrix_ops.go`:
    - `core.OpClassSensitive`: `"MCP clone_env_group"`, `"REST POST /v1/env-groups/{id}/clone"`, `"GQL Mutation.cloneEnvGroup"`.
    - `core.OpClassMint`: `"MCP create_organization_workspace"`, `"GQL Mutation.createOrganizationWorkspace"`, `"GQL Mutation.createWorkspace"`, `"GQL Mutation.prepareWorkspaceCreation"`, `"GQL Mutation.finalizeWorkspaceCreation"`, `"GQL Mutation.cancelWorkspaceCreation"`, `"GQL Query.workspaceCreationPolicy"`, `"GQL Query.workspaceCreationAttempt"`.
  - Add a guard test in `lego/backend/internal/api/scope_matrix_enforcement_test.go` (or `scope_matrix_guard_test.go`) asserting:
    1. A `bex.write`-only OAuth token is refused at `requireScopeClass` (`insufficient_scope`, `bex.sensitive`) on MCP `clone_env_group`, REST `POST /v1/env-groups/{id}/clone`, and GraphQL `Mutation.cloneEnvGroup`.
    2. A `bex.read`-only OAuth token is refused at `requireScopeClass` (`insufficient_scope`, `bex.write`) on GraphQL `Query.workspaceCreationPolicy` and `Query.workspaceCreationAttempt`.
  - Surface impact: aligns OAuth scope-gate classification across MCP, REST, and GraphQL without changing API-key `keyPermissionOps` (`KeyNoGrant` / `KeyEnvGroupsManage`) or human browser sessions.
- **Blast radius:** `lego/backend/internal/api/scope_matrix_overrides.go`, `lego/backend/internal/api/scope_matrix_ops.go`, and `lego/backend/internal/api/scope_matrix_*_test.go`.
- **Regression checks:**
  - `cd lego/backend && go test ./internal/api/... ./internal/envgroups/... ./internal/workspaces/...` passes.
- **Unverified:** Live delegated OAuth token replay (`bex.write`-only and `bex.read`-only) was not executed because `qa-mcp.py` uses API keys and Hydra DCR is currently broken (`w34-routine/543`); the exact `classifiedOps` entries, `requireScopeClass` dispatch (`scope_matrix.go:107-116`), and verb `AuthorizeMintClass` / `RelCanViewSensitive` calls are verified directly in source.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `clone_env_group`, `cloneEnvGroup`, `create_organization_workspace`, `workspaceCreationPolicy`, `workspaceCreationAttempt`, and `OpClassSensitive` / `OpClassMint` — `w34-routine/056` covers API-key `KeyEnvGroupsValues` on `clone_env_group`, `w34-routine/552` covers `clone_env_group`'s dead `ownerId` arg, `w34-routine/177` covers `OpClassSensitive` on `executeDatabaseQuery` and build-source env-group linking, and `w34-routine/198` covers write-audit deferral on `authorizeWorkspaceCreation`; zero items cover missing `OpClassSensitive` on `clone_env_group` or missing `OpClassMint` on the 8 workspace-creation operations in `scope_matrix_overrides.go`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag.
- **Estimate:** ~25m
