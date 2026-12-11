# 272 — `workspaces.Service.Delete` (`GQL Mutation.deleteWorkspace`) omits `AuthorizeMintClass` and `OpClassMint`, allowing `All`-permissions API keys and delegated third-party OAuth 2.1 clients (`bex.write`) to permanently destroy an entire workspace

Why: Every workspace-creation verb (`workspaces.Service.Create` at `lego/backend/internal/workspaces/service.go:1190`, `CreateOrganizationWorkspace` at `workspaces/organizations.go:237`, `WorkspaceCreationPolicy` at `service.go:465`, and `authorizeWorkspaceCreation` at `service.go:505`) enforces `s.AuthorizeMintClass(ctx)`, `accounts.Service.Request` enforces `directSession(ctx)` (`accounts/service.go:215`), and `key_permission_ops.go:151` explicitly marks `"GQL Mutation.deleteWorkspace": {core.KeyNoGrant}` — yet `workspaces.Service.Delete` (`lego/backend/internal/workspaces/service.go:1854-1883`, *"destroying a workspace is the most destructive verb the API has"*) omits `s.AuthorizeMintClass(ctx)` and `lego/backend/internal/api/scope_matrix_overrides.go` omits `"GQL Mutation.deleteWorkspace"` (leaving it at `core.OpClassWrite` in `scope_matrix_ops.go:110`), allowing both an `All`-permissions workspace API key (which bypasses `keyPermissionOps`) and a delegated third-party OAuth 2.1 app holding only `bex.write` to permanently purge a workspace's services, databases, Key Value stores, secrets, sandboxes, Stripe subscription, members, and tenant row.

### `workspaces.Service.Delete` (`GQL Mutation.deleteWorkspace`) admits `All`-permissions API keys and delegated third-party OAuth 2.1 (`bex.write`) clients

- **Severity:** blocker
- **Versions:** deployed pin `d708149620` (`9444905dee6d`, active on production during run; zero diff in `lego/backend/internal/workspaces/service.go`, `lego/backend/internal/api/scope_matrix_overrides.go`, and `lego/backend/internal/api/scope_matrix_ops.go` vs `origin/main` `594e519afb`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-29, endpoint `/graphql` (`https://api.bex.co/graphql`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted `All`-permissions API key and scoped `services:read` + `key_value:read` API key (both revoked after run). Safe non-mutating repro using an intentionally wrong confirmation string; zero baseline resources mutated.
- **Repro:**
  ```sh
  # 1. Safe live repro with an All-permissions workspace API key (wrong confirmation prevents deletion):
  python3 scripts/qa-mcp.py --key-file <all-key.json> graphql \
    'mutation($id: String!, $c: String!) { deleteWorkspace(id: $id, confirmation: $c) }' \
    '{"id":"tea-daif693dqjvc73e7as3g","c":"not-the-confirmation-phrase"}'
  # -> 200: errors[0].message = "bad request: confirmation must be \"sudo delete workspace bex-canary\""
  #    (passed authorization and read the workspace row; passing the printed confirmation destroys the workspace)

  # 2. Control with a scoped API key (proving key_permission_ops.go marks deleteWorkspace KeyNoGrant):
  python3 scripts/qa-mcp.py --key-file <scoped-key.json> graphql \
    'mutation($id: String!, $c: String!) { deleteWorkspace(id: $id, confirmation: $c) }' \
    '{"id":"tea-daif693dqjvc73e7as3g","c":"not-the-confirmation-phrase"}'
  # -> 200: api_key_permission_denied ("a permission no scoped API key can hold (create a key with All)")

  # 3. Code-level proof of asymmetry vs sibling workspace creation verbs:
  grep -n "AuthorizeMintClass" lego/backend/internal/workspaces/service.go lego/backend/internal/workspaces/organizations.go
  # -> lines 465, 505, 1190, 237; absent from Delete (service.go:1854)
  grep -n "deleteWorkspace" lego/backend/internal/api/scope_matrix_overrides.go lego/backend/internal/api/scope_matrix_ops.go lego/backend/internal/api/key_permission_ops.go
  # -> absent from scope_matrix_overrides.go; OpClassWrite in scope_matrix_ops.go:110; KeyNoGrant in key_permission_ops.go:151
  ```
- **Expected / actual:**
  - **Expected:** Matching `workspaces.Service.Create` (`service.go:1190`), `CreateOrganizationWorkspace` (`organizations.go:237`), `authorizeWorkspaceCreation` (`service.go:505`), `accounts.Service.Request` (`accounts/service.go:215`), and `key_permission_ops.go:151` (`core.KeyNoGrant`), irreversible workspace destruction (`workspaces.Service.Delete` / `GQL Mutation.deleteWorkspace`) must enforce `s.AuthorizeMintClass(ctx)` before `s.AuthorizeWorkspaceOrRecorded` and be classified `core.OpClassMint` in `scope_matrix_overrides.go` — admitting only a direct human browser session or a first-party platform OAuth client, and refusing every API key (including `All`-permissions keys) and every delegated third-party OAuth 2.1 token (`bex.write`) with `403 FORBIDDEN` before touching the store or revealing the confirmation phrase.
  - **Actual:** `workspaces.Service.Delete` omits `s.AuthorizeMintClass(ctx)` and defaults to `core.OpClassWrite` in `scope_matrix_ops.go:110`. An `All`-permissions workspace API key (which passes `requireKeyGrant` when `grant.All == true`) or a delegated third-party OAuth 2.1 client holding only `bex.write` passes `AuthorizeWorkspaceOrRecorded`, reads the workspace row, learns the exact confirmation phrase (`sudo delete workspace <name>`), and can permanently destroy the entire workspace (including retrying teardown via `deletingAdmin` after tuples are revoked).
- **Wire evidence:**
  - `POST https://api.bex.co/graphql` `deleteWorkspace` with `All` API key (`rndr-id: 0bada548-0ede-3a21`) → `200`, `errors[0].message`: `"bad request: confirmation must be \"sudo delete workspace bex-canary\""`.
  - Control: `POST https://api.bex.co/graphql` `deleteWorkspace` with scoped `services:read` + `key_value:read` API key (`rndr-id: c01c2c9d-b550-ac12`) → `200`, `errors[0].extensions.code`: `"api_key_permission_denied"`.
- **Attribution:** server (`lego/backend/internal/workspaces`, `lego/backend/internal/api`)
- **Root cause:**
  - `lego/backend/internal/workspaces/service.go:1854-1863`: `Delete` calls `s.AuthorizeWorkspaceOrRecorded(ctx, core.RelCanManage, id, s.deletingAdmin)` directly without calling `s.AuthorizeMintClass(ctx)` first (unlike `Create` at `:1190`, `WorkspaceCreationPolicy` at `:465`, `authorizeWorkspaceCreation` at `:505`, and `CreateOrganizationWorkspace` at `organizations.go:237`). Note that `AccountTeardown.Delete` (`:1901`) calls internal `s.deleteWorkspace` directly, so adding `AuthorizeMintClass` to public `Service.Delete` does not affect background account-deletion teardown.
  - `lego/backend/internal/api/scope_matrix_overrides.go` omits `"GQL Mutation.deleteWorkspace"`, leaving it at `core.OpClassWrite` in `lego/backend/internal/api/scope_matrix_ops.go:110`.
- **Fix:**
  - Call `if err := s.AuthorizeMintClass(ctx); err != nil { return err }` at the entry of `workspaces.Service.Delete` (`lego/backend/internal/workspaces/service.go:1854`), before `s.AuthorizeWorkspaceOrRecorded` (coordinate with `w34-routine/198` on deferred write auditing).
  - Add `"GQL Mutation.deleteWorkspace": core.OpClassMint` to `scopeClassOverrides` in `lego/backend/internal/api/scope_matrix_overrides.go`, regenerate `lego/backend/internal/api/scope_matrix_ops.go`, and pin it in `lego/backend/internal/api/scope_matrix_guard_test.go`.
  - Surface impact: `deleteWorkspace` is GraphQL-only (dashboard danger zone; Render has no REST or MCP workspace-delete verb); browser sessions and first-party platform OAuth clients continue to work, background `AccountTeardown.Delete` is unaffected, and API keys (including `All`) plus delegated third-party OAuth `bex.write` tokens are refused `403 FORBIDDEN`.
- **Blast radius:** `lego/backend/internal/workspaces/service.go`, `lego/backend/internal/api/scope_matrix_overrides.go`, `lego/backend/internal/api/scope_matrix_ops.go`, `lego/backend/internal/api/scope_matrix_guard_test.go`, and tests in `lego/backend/internal/workspaces/` and `lego/backend/internal/api/`.
- **Regression checks:**
  - Unit tests in `lego/backend/internal/workspaces/` asserting `Service.Delete`:
    1. Refuses an `All`-permissions workspace API key and a delegated third-party OAuth 2.1 `bex.write` token with `core.ErrForbidden` even when given the exact `sudo delete workspace <name>` confirmation (and never reads the workspace or reveals the confirmation phrase on a wrong confirmation).
    2. Continues to admit a direct human session and a first-party platform OAuth client, and leaves `AccountTeardown.Delete` unaffected.
  - Scope-matrix guard test asserting `"GQL Mutation.deleteWorkspace"` is `core.OpClassMint`.
  - `cd lego/backend && go test ./internal/workspaces/... ./internal/api/...` and `cd lego/operator && make lint` pass.
- **Unverified:** Did not pass the matching confirmation string `"sudo delete workspace bex-canary"` on production (never mutate or destroy `bex-canary`); reaching `DeleteConfirmation(t.Label())` after `AuthorizeWorkspaceOrRecorded` with an `All` API key is proved live (`rndr-id: 0bada548-0ede-3a21`), and third-party OAuth `bex.write` admission is proved directly from `scope_matrix_ops.go:110` and `workspaces/service.go:1854-1873`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `deleteWorkspace`, `DeleteWorkspace`, `AuthorizeMintClass`, and `OpClassMint` — `w34-routine/198` covers missing `WithDeferredAllowedWriteAudit` on `workspaces.Service.Delete`, and `w34-routine/210` covers missing `OpClassMint` on the 8 workspace-creation operations; zero open or closed items cover missing `AuthorizeMintClass` / `OpClassMint` on `workspaces.Service.Delete`. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff between deployed pin `9444905dee6d` and `origin/main` `594e519afb`).
- **Estimate:** ~25m
