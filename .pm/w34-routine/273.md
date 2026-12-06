# 273 — Organization and workspace security-policy mutations (`SetOrganizationRequireTwoFactor`, `SetOrganizationRequireGoogleLogin`, `RenameOrganization`, `SetRequireTwoFactor`, `SetRequireGoogleLogin`, `SetIPAllowList`, `SetWorkspacePrivacy`) omit credential-class gates (`AuthorizeMintClass` / `AuthorizeExportClass`) and `OpClassMint`, letting delegated third-party OAuth 2.1 clients (`bex.write`) weaken 2FA, Google-login, IP-allowlist, and privacy enforcement

Why: Every durable membership and credential boundary verb in `workspaces/` and `members/` refuses delegated third-party OAuth 2.1 clients (`bex.write`) via `AuthorizeMintClass` / `AuthorizeExportClass` and `core.OpClassMint` (`lego/backend/internal/api/scope_matrix_overrides.go:44-76,152-169`, `workspaces/organizations.go:237`, `members/organizations.go:253,488`, `members/service.go:686,791,975`), yet all seven organization and workspace security-policy mutations — `SetOrganizationRequireTwoFactor` (`workspaces/organizations.go:397`), `SetOrganizationRequireGoogleLogin` (`:405`), `RenameOrganization` (`:358`), `SetRequireTwoFactor` (`workspaces/service.go:1323`), `SetRequireGoogleLogin` (`:1343`), `SetIPAllowList` (`workspaces/ip_rules.go:63`), and `SetWorkspacePrivacy` (`workspaces/organizations.go:309`) — omit any credential-class gate and remain `core.OpClassWrite` in `scope_matrix_ops.go:215-216,239,241-243,725`. A delegated third-party OAuth 2.1 app holding only `bex.write` can therefore disable organization-wide or workspace-wide 2FA and Google-login enforcement, replace a workspace's inbound IP allowlist with `0.0.0.0/0`, or flip an `invite_only` organization workspace to `public`.

### Delegated third-party OAuth 2.1 (`bex.write`) clients can disable 2FA/Google-login enforcement, open workspace inbound IP rules, and flip org workspace privacy to `public`

- **Severity:** major
- **Versions:** deployed pin `d708149620` (`9444905dee6d`, active on production during run; zero diff in `lego/backend/internal/workspaces/{service,organizations,ip_rules}.go`, `lego/backend/internal/api/scope_matrix_overrides.go`, and `lego/backend/internal/api/scope_matrix_ops.go` vs `origin/main` `594e519afb`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-29, endpoints `/graphql` (`https://api.bex.co/graphql`) and `/mcp` (`https://api.bex.co/mcp`, `set_workspace_privacy`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`), run-minted `All`-permissions API key (revoked after run). Safe idempotent no-op probes (reading current `requireTwoFactor: false`, `requireGoogleLogin: false`, `privacy: "invite_only"`); zero workspace settings mutated.
- **Repro:**
  ```sh
  # 1. Safe live no-op probes showing workspace security-policy setters admit non-MintClass callers
  #    (and have no AuthorizeExportClass / AuthorizeMintClass gate blocking delegated OAuth bex.write):
  python3 scripts/qa-mcp.py --key-file <all-key.json> graphql \
    'mutation($w: String!) { setWorkspaceRequireTwoFactor(workspaceId: $w, enabled: false) { id requireTwoFactor } }' \
    '{"w":"tea-daif693dqjvc73e7as3g"}'
  python3 scripts/qa-mcp.py --key-file <all-key.json> graphql \
    'mutation($w: String!) { setWorkspaceRequireGoogleLogin(workspaceId: $w, enabled: false) { id requireGoogleLogin } }' \
    '{"w":"tea-daif693dqjvc73e7as3g"}'
  python3 scripts/qa-mcp.py --key-file <all-key.json> graphql \
    'mutation($w: String!) { setWorkspacePrivacy(workspaceId: $w, privacy: "invite_only") { id privacy } }' \
    '{"w":"tea-daif693dqjvc73e7as3g"}'
  # -> all three return 200 OK

  # 2. Code-level proof of missing AuthorizeMintClass / AuthorizeExportClass and OpClassMint:
  grep -n "AuthorizeMintClass\|AuthorizeExportClass" \
    lego/backend/internal/workspaces/service.go \
    lego/backend/internal/workspaces/organizations.go \
    lego/backend/internal/workspaces/ip_rules.go
  # -> present on CreateWorkspace/CreateOrganizationWorkspace; absent from SetRequireTwoFactor,
  #    SetRequireGoogleLogin, SetOrganizationRequireTwoFactor, SetOrganizationRequireGoogleLogin,
  #    RenameOrganization, SetIPAllowList, and SetWorkspacePrivacy
  grep -n "setWorkspaceRequire\|setOrganizationRequire\|setWorkspaceIPAllowList\|setWorkspacePrivacy\|set_workspace_privacy\|renameOrganization" \
    lego/backend/internal/api/scope_matrix_ops.go lego/backend/internal/api/key_permission_ops.go
  # -> all 8 ops are OpClassWrite; org ops are KeyNoGrant while workspace ops are KeyWorkspaceSettingsManage
  ```
- **Expected / actual:**
  - **Expected:** Under `docs/ADR012-auth.md` § 7 / § 9 (`mint` credential class blocks third-party delegated OAuth 2.1 `bex.write` tokens from weakening persistent security boundaries):
    1. Organization-level mutations (`SetOrganizationRequireTwoFactor`, `SetOrganizationRequireGoogleLogin`, `RenameOrganization`, all mapped to `core.KeyNoGrant` in `key_permission_ops.go:252-253` like `CreateOrganizationWorkspace`, `InviteOrganizationMember`, and `ChangeOrganizationMemberRole`) must enforce `s.AuthorizeMintClass(ctx)` and be classified `core.OpClassMint` in `scope_matrix_overrides.go`.
    2. Workspace-level security-policy mutations (`SetRequireTwoFactor`, `SetRequireGoogleLogin`, `SetIPAllowList`, `SetWorkspacePrivacy`, whose `actorEnrolled` at `service.go:1466` and `key_permission_ops.go:276,278-280,761` admit attributed Admin API keys with `KeyWorkspaceSettingsManage`) must enforce `s.AuthorizeExportClass(ctx)` and be classified `core.OpClassMint` in `scope_matrix_overrides.go` — preserving human sessions, first-party platform OAuth clients, and attributed Admin workspace API keys while refusing third-party delegated OAuth 2.1 tokens (`bex.write`) and unattributed machine clients with `403 FORBIDDEN`.
  - **Actual:** None of the seven methods call `AuthorizeMintClass` or `AuthorizeExportClass`, and all eight operations (`GQL Mutation.{setOrganizationRequireTwoFactor,setOrganizationRequireGoogleLogin,renameOrganization,setWorkspaceRequireTwoFactor,setWorkspaceRequireGoogleLogin,setWorkspaceIPAllowList,setWorkspacePrivacy}` and `MCP set_workspace_privacy`) default to `core.OpClassWrite` in `scope_matrix_ops.go`. A delegated third-party OAuth 2.1 app granted only `bex.write` by an Org Owner or Workspace Admin can disable 2FA or Google-login enforcement across an organization or workspace, clear inbound IP allowlist restrictions, or expose an `invite_only` organization workspace as `public`.
- **Wire evidence:**
  - `POST https://api.bex.co/graphql` `setWorkspaceRequireTwoFactor(enabled: false)` (`rndr-id: 9b2ff763-3066-2223`) → `200`: `{"data":{"setWorkspaceRequireTwoFactor":{"id":"tea-daif693dqjvc73e7as3g","requireTwoFactor":false}}}`.
  - `POST https://api.bex.co/graphql` `setWorkspaceRequireGoogleLogin(enabled: false)` (`rndr-id: 1d2d59ed-41b9-c34d`) → `200`: `{"data":{"setWorkspaceRequireGoogleLogin":{"id":"tea-daif693dqjvc73e7as3g","requireGoogleLogin":false}}}`.
  - `POST https://api.bex.co/graphql` `setWorkspacePrivacy(privacy: "invite_only")` (`rndr-id: cfd43a35-17e8-b51b`) → `200`: `{"data":{"setWorkspacePrivacy":{"id":"tea-daif693dqjvc73e7as3g","privacy":"invite_only"}}}`.
  - `POST https://api.bex.co/graphql` `setOrganizationRequireTwoFactor` on synthetic `org-00000000000000000000` (`rndr-id: 955eedaa-1093-818b`) → `200`, `FORBIDDEN` (reached `AuthorizeOn`, not `AuthorizeMintClass`, because an API key has no org tuple while a delegated OAuth `bex.write` Owner token passes `AuthorizeOn`).
- **Attribution:** server (`lego/backend/internal/workspaces`, `lego/backend/internal/api`)
- **Root cause:**
  - `lego/backend/internal/workspaces/organizations.go:358-362` (`RenameOrganization`) and `:413-418` (`setOrganizationLoginRequirement`, shared by `SetOrganizationRequireTwoFactor` and `SetOrganizationRequireGoogleLogin`) omit `s.AuthorizeMintClass(ctx)` (unlike sibling `CreateOrganizationWorkspace` at `:237`).
  - `lego/backend/internal/workspaces/service.go:1323-1330` (`SetRequireTwoFactor`) and `:1343-1348` (`SetRequireGoogleLogin`), `lego/backend/internal/workspaces/ip_rules.go:63-70` (`SetIPAllowList`), and `lego/backend/internal/workspaces/organizations.go:309-314` (`SetWorkspacePrivacy`) omit `s.AuthorizeExportClass(ctx)`.
  - `lego/backend/internal/api/scope_matrix_overrides.go` omits all eight operations, leaving them at `core.OpClassWrite` in `lego/backend/internal/api/scope_matrix_ops.go:154,215,216,239,241,242,243,725`.
- **Fix:**
  - Call `s.AuthorizeMintClass(ctx)` at the entry of `RenameOrganization` (`organizations.go:358`) and `setOrganizationLoginRequirement` (`organizations.go:413`).
  - Call `s.AuthorizeExportClass(ctx)` at the entry of `SetRequireTwoFactor` (`service.go:1323`), `SetRequireGoogleLogin` (`service.go:1343`), `SetIPAllowList` (`ip_rules.go:63`), and `SetWorkspacePrivacy` (`organizations.go:309`) — keeping attributed Admin API keys working (consistent with `actorEnrolled` at `service.go:1466` and `KeyWorkspaceSettingsManage` in `key_permission_ops.go`) while blocking delegated third-party OAuth 2.1 `bex.write` tokens.
  - Add all eight operations (`GQL Mutation.setOrganizationRequireTwoFactor`, `GQL Mutation.setOrganizationRequireGoogleLogin`, `GQL Mutation.renameOrganization`, `GQL Mutation.setWorkspaceRequireTwoFactor`, `GQL Mutation.setWorkspaceRequireGoogleLogin`, `GQL Mutation.setWorkspaceIPAllowList`, `GQL Mutation.setWorkspacePrivacy`, `MCP set_workspace_privacy`) to `scopeClassOverrides` as `core.OpClassMint`, regenerate `scope_matrix_ops.go`, and pin them in `scope_matrix_guard_test.go`.
  - Surface impact: protects GraphQL and MCP (`set_workspace_privacy`) without breaking dashboard browser sessions, first-party CLI/platform OAuth clients, or attributed Admin workspace API keys on workspace settings.
- **Blast radius:** `lego/backend/internal/workspaces/{service,organizations,ip_rules}.go`, `lego/backend/internal/api/scope_matrix_overrides.go`, `lego/backend/internal/api/scope_matrix_ops.go`, `lego/backend/internal/api/scope_matrix_guard_test.go`, and workspace/API tests.
- **Regression checks:**
  - Unit tests in `lego/backend/internal/workspaces/` proving:
    1. A delegated third-party OAuth 2.1 token (`Method: "oauth2", Human: true, PlatformClient: false, CanonicalScopes: "bex.write"`) is refused `core.ErrForbidden` on all seven verbs with zero state/tuple changes.
    2. Direct sessions and first-party platform OAuth clients succeed on all seven verbs; attributed Admin API keys succeed on the four workspace verbs (`SetRequireTwoFactor`, `SetRequireGoogleLogin`, `SetIPAllowList`, `SetWorkspacePrivacy`) and are refused on the three organization verbs.
  - Scope-matrix guard tests verifying all eight ops are `core.OpClassMint`.
  - `cd lego/backend && go test ./internal/workspaces/... ./internal/api/...` and `cd lego/operator && make lint` pass.
- **Unverified:** Live third-party delegated OAuth 2.1 `bex.write` replay was not executed because `qa-mcp.py` authenticates with workspace API keys (and Hydra DCR is currently broken, `w34-routine/543`); the missing `AuthorizeMintClass` / `AuthorizeExportClass` and `OpClassMint` gates are proved directly in deployed source `9444905dee6d` alongside live `200 OK` no-op proofs on `setWorkspaceRequireTwoFactor`, `setWorkspaceRequireGoogleLogin`, and `setWorkspacePrivacy`.
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `SetOrganizationRequireTwoFactor`, `SetOrganizationRequireGoogleLogin`, `SetRequireTwoFactor`, `SetRequireGoogleLogin`, `SetIPAllowList`, `SetWorkspacePrivacy`, `RenameOrganization`, `AuthorizeMintClass`, and `AuthorizeExportClass` — `w34-routine/234` covers missing uncached `AuthorizeFreshOn` on these verbs (not credential-class refusal for third-party OAuth `bex.write` or `OpClassMint`), `w34-routine/020` covers `mcpBindCallWorkspace` stripping `workspaceId` from `set_workspace_privacy`, and `w34-routine/269`/`270`/`271` cover `members`/`billing`/`postgres`; zero items cover missing `AuthorizeMintClass` / `AuthorizeExportClass` / `OpClassMint` on workspace and organization security-policy mutations. Not in `.pm/DO_NOT_DO.md` or `docs/ADR018/`. Not deploy lag (zero diff between deployed pin `9444905dee6d` and `origin/main` `594e519afb`).
- **Estimate:** ~35m
