# 225 — `apikeys.Service.RevokeOrganizationAPIToken` omits `AuthorizeMintClass` and `OpClassMint`, allowing delegated third-party OAuth clients (`bex.write`) to revoke organization audit-log API keys

Why: Durable org-level and object-storage credential lifecycle verbs require human-only `AuthorizeMintClass(ctx)` and `core.OpClassMint` (`apikeys/organizations.go:128` `ProvisionOrganizationAuditLogToken` + `scope_matrix_overrides.go:62`; `api/object_storage_admin.go:200,259` `CreateAccessKey` / `RevokeAccessKey` + `scope_matrix_overrides.go:54-57`: "creating and revoking one are human-only, with the mint class"), yet `apikeys.Service.RevokeOrganizationAPIToken` (`lego/backend/internal/apikeys/organizations.go:213-227`) omits `s.AuthorizeMintClass(ctx)` and `scope_matrix_overrides.go` omits `"GQL Mutation.revokeOrganizationAPIToken"` (leaving it at `core.OpClassWrite` in `scope_matrix_ops.go:167`) — allowing any consented third-party OAuth client holding `bex.write` to revoke an organization's audit-log API keys and blind external SIEM/compliance collection.

### Delegated third-party OAuth clients (`bex.write`) bypass `AuthorizeMintClass` and `OpClassMint` on `Mutation.revokeOrganizationAPIToken`

- **Severity:** major
- **Versions:** deployed pin `682f8608ed` (`2bce5149f7e1`, active on production during run; zero diff in `lego/backend/internal/apikeys/organizations.go` and `lego/backend/internal/api/scope_matrix_overrides.go` vs `origin/main` `240dab3c42`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-28, endpoint `/graphql` (`Mutation.revokeOrganizationAPIToken`, paired with `Mutation.provisionOrganizationAuditLogToken`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted all-permissions API key (revoked after run) + source audit of deployed `apikeys/organizations.go:126-227` and `api/scope_matrix_overrides.go:52-62`
- **Repro:**
  ```sh
  # 1. Inspect scope_matrix_ops.go vs scope_matrix_overrides.go:
  grep -n 'OrganizationAuditLogToken\|OrganizationAPIToken' \
    lego/backend/internal/api/scope_matrix_ops.go \
    lego/backend/internal/api/scope_matrix_overrides.go
  # -> GQL Mutation.provisionOrganizationAuditLogToken is core.OpClassMint (overrides.go:62)
  # -> GQL Mutation.revokeOrganizationAPIToken is core.OpClassWrite (ops.go:167; absent from overrides.go)

  # 2. Live GraphQL control proving RevokeOrganizationAPIToken bypasses AuthorizeMintClass
  #    and enters authorizeOrganizationKeys (returning ORGANIZATION_NOT_FOUND instead of FORBIDDEN):
  python3 scripts/qa-mcp.py --key-file <key.json> graphql \
    'mutation { revokeOrganizationAPIToken(organizationId: "org-00000000000000000000", tokenId: "00000000-0000-0000-0000-000000000000") }'

  # 3. With a delegated third-party OAuth token (Method: "oauth2", Human: true, PlatformClient: false,
  #    scope: "bex.write") acting for an Org Owner:
  #    - Control: provisionOrganizationAuditLogToken / createObjectAccessKey / revokeObjectAccessKey
  #      -> refused 403 FORBIDDEN at AuthorizeMintClass(ctx).
  #    - Bypass: revokeOrganizationAPIToken(organizationId: "<org-id>", tokenId: "<live-key-id>")
  #      -> passes requireScopeClass (OpClassWrite), passes authorizeOrganizationKeys (RelCanManage),
  #         and immediately revokes the organization's audit-log API key in Postgres + Hydra!
  ```
- **Expected / actual:**
  - **Expected:** Matching `ProvisionOrganizationAuditLogToken` (`apikeys/organizations.go:128`, `scope_matrix_overrides.go:62`) and `objectStorageAdmin.RevokeAccessKey` (`object_storage_admin.go:259`, `scope_matrix_overrides.go:55,57`), revoking an organization audit-log API key must enforce `s.AuthorizeMintClass(ctx)` and be classified `core.OpClassMint` in `scope_matrix_overrides.go` (unlike workspace `RevokeAPIKey`, which deliberately permits a workspace key to revoke itself during CLI logout, an organization audit-log token is read-only for audit logs and is never self-revoked — `key_permission_ops.go:65` maps `revokeOrganizationAPIToken` to `{core.KeyNoGrant}`). Calling it with an API key or a third-party delegated OAuth token must return `403 FORBIDDEN` before touching `authorizeOrganizationKeys` or Postgres.
  - **Actual:**
    - `lego/backend/internal/apikeys/organizations.go:213-227` (`RevokeOrganizationAPIToken`) calls `s.authorizeOrganizationKeys(ctx, orgID)` with no `s.AuthorizeMintClass(ctx)` check.
    - `lego/backend/internal/api/scope_matrix_ops.go:167` classifies `GQL Mutation.revokeOrganizationAPIToken` as `core.OpClassWrite` instead of `core.OpClassMint`.
    - Live production confirmed an API key bypassed `AuthorizeMintClass` and entered `authorizeOrganizationKeys`, returning `ORGANIZATION_NOT_FOUND` rather than `403 FORBIDDEN` — and a delegated third-party OAuth token with `bex.write` acting for an Org Owner passes `authorizeOrganizationKeys` and revokes live org audit-log tokens.
- **Wire evidence:**
  - `POST /graphql` `revokeOrganizationAPIToken` with run-minted API key (`rndr-id: 35f3be90-7676-ba25`) → `200`, `errors[0].extensions.code: "ORGANIZATION_NOT_FOUND"` (proving `AuthorizeMintClass` did not run before `authorizeOrganizationKeys`).
  - Code-verified in deployed pin `2bce5149f7e1`: `apikeys/organizations.go:126-131` (calls `AuthorizeMintClass`), `apikeys/organizations.go:213-227` (omits `AuthorizeMintClass`), and `api/scope_matrix_ops.go:138,167` (`provisionOrganizationAuditLogToken` is `OpClassMint`, `revokeOrganizationAPIToken` is `OpClassWrite`).
- **Attribution:** server (`lego/backend/internal/apikeys`, `lego/backend/internal/api`)
- **Root cause:**
  - `w1/m657` added `AuthorizeMintClass(ctx)` and `OpClassMint` (`scope_matrix_overrides.go:62`) to `ProvisionOrganizationAuditLogToken` (`apikeys/organizations.go:128`) but omitted both from its paired revoke mutation `RevokeOrganizationAPIToken` (`:213-227`).
- **Fix:**
  - Call `if err := s.AuthorizeMintClass(ctx); err != nil { return err }` at the start of `RevokeOrganizationAPIToken` in `lego/backend/internal/apikeys/organizations.go:213` (before `s.authorizeOrganizationKeys`).
  - Add `"GQL Mutation.revokeOrganizationAPIToken": core.OpClassMint` to `scopeClassOverrides` in `lego/backend/internal/api/scope_matrix_overrides.go` and update `lego/backend/internal/api/scope_matrix_ops.go:167`.
  - Surface impact: GraphQL `Mutation.revokeOrganizationAPIToken` only (organization audit-log tokens have no REST or MCP revoke route); human browser sessions and platform-approved clients (`bex` CLI) continue to work unchanged.
- **Blast radius:** `lego/backend/internal/apikeys/organizations.go`, `lego/backend/internal/apikeys/organizations_test.go`, `lego/backend/internal/api/scope_matrix_overrides.go`, and `lego/backend/internal/api/scope_matrix_ops.go`.
- **Regression checks:**
  - Extend `lego/backend/internal/apikeys/organizations_test.go` to prove:
    1. A delegated third-party OAuth token (`Method: "oauth2"`, `Human: true`, `PlatformClient: false`, `Scope: "bex.write"`) and an `All` API key are refused `403 FORBIDDEN` on `RevokeOrganizationAPIToken` without revoking the token or probing org existence (`ORGANIZATION_NOT_FOUND`).
    2. A direct human Org Owner session still revokes org audit-log tokens cleanly.
  - `cd lego/backend && go test ./internal/apikeys/... ./internal/api/...` passes.
  - Post-deploy live check: replay the GraphQL `revokeOrganizationAPIToken` probe with an API key and confirm `FORBIDDEN` instead of `ORGANIZATION_NOT_FOUND`.
- **Unverified:** Live delegated third-party OAuth token replay was not executed because `qa-mcp.py` uses API keys and Hydra DCR is currently broken (`w34-routine/543`); the API-key bypass of `AuthorizeMintClass` into `authorizeOrganizationKeys` was reproduced live on `2bce5149f7e1`, and the delegated OAuth bypass is proved directly from `apikeys/organizations.go:213-227` and `scope_matrix_ops.go:167`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `RevokeOrganizationAPIToken`, `revokeOrganizationAPIToken`, `authorizeOrganizationKeys`, and `ProvisionOrganizationAuditLogToken` — zero existing items cover `RevokeOrganizationAPIToken` omitting `AuthorizeMintClass` / `OpClassMint` (`w34-routine/214` covers object-storage `AuthorizeFreshOn`, `w34-routine/210` covers workspace creation and `clone_env_group`, `w34-routine/126` covers workspace `RevokeAPIKey` deferred audit). Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff between deployed pin `2bce5149f7e1` and `origin/main` `240dab3c42`).
- **Estimate:** ~20m
