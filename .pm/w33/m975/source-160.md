# 160 — `members.Service.ChangeOrganizationRole` omits `WorkspaceRoles` (breaking NonNull GraphQL `[OrganizationMemberWorkspace!]!` and returning `null` on MCP), and `RevokeOrganizationInvite` omits `AuthorizeMintClass`, `AuthorizeFreshOn`, and `WithDeferredAllowedWriteAudit`

Why: Two sibling gaps in `lego/backend/internal/members/organizations.go` break organization membership contracts across MCP and GraphQL: (1) `ChangeOrganizationRole` (`organizations.go:533-551`) never populates `OrganizationMemberView.WorkspaceRoles`, leaving it `nil` — which causes GraphQL `Mutation.changeOrganizationMemberRole` to fail NonNull serialization whenever a client selects `workspaceRoles` (`[OrganizationMemberWorkspace!]!`, `organizations_api.go:46-47`) and causes MCP `change_organization_member_role` to return `"workspaceRoles": null` even when `workspaces` is non-empty; and (2) `RevokeOrganizationInvite` (`organizations.go:469-481`) is the only organization-membership write in `organizations.go` that omits `core.WithDeferredAllowedWriteAudit(ctx)`, `s.AuthorizeMintClass(ctx)`, and `s.AuthorizeFreshOn(ctx, core.RelCanManage, object)` (and `scope_matrix_ops.go:168,707` classifies `revokeOrganizationInvite`/`revoke_organization_invite`, plus `createOrganizationWorkspace`/`create_organization_workspace` at `:62,504`, as `OpClassWrite` instead of `OpClassMint`).

### `ChangeOrganizationRole` leaves NonNull `workspaceRoles` nil, and `RevokeOrganizationInvite` lacks mint-class, fresh-authz, and deferred-audit guards

- **Severity:** major
- **Versions:** deployed pin `a6f9307d74` (`486e3f4afbf6`) and `origin/main` `445c2fa740` (zero diff in `lego/backend/internal/members/organizations*.go` and `lego/backend/internal/api/scope_matrix_ops.go`); `serverInfo`: `bex 0.1.0`; negotiated MCP protocol: `2025-06-18`; Render MCP pin: `render-oss/render-mcp-server@a18ef3ee866716933710fa5054323fd5c1ed0eb1`
- **Context:** 2026-11-27, endpoints `/mcp` (`https://api.bex.co/mcp`) and `/graphql` (`https://api.bex.co/graphql`), workspace `bex-canary` (`tea-daif693dqjvc73e7as3g`, not in an organization); API-key refusal on `revoke_organization_invite` and `create_organization_workspace` was checked live, while org-member mutations were verified by code inspection
- **Repro:**
  ```graphql
  # 1. In any organization with >=2 members, as an Org Owner, run:
  mutation($org: String!, $sub: String!) {
    changeOrganizationMemberRole(organizationId: $org, subject: $sub, role: "member") {
      subject
      workspaces
      workspaceRoles { workspaceId role }
    }
  }
  # GraphQL fails NonNull serialization on OrganizationMember.workspaceRoles because
  # ChangeOrganizationRole returns WorkspaceRoles: nil.
  # MCP change_organization_member_role returns "workspaceRoles": null.

  # 2. As a recently demoted Org Owner (within OpenFGA PositiveTTL) or with a
  #    non-mint third-party OAuth token carrying bex.write, call
  #    revokeOrganizationInvite / MCP revoke_organization_invite, or call it with
  #    a nonexistent inviteId and inspect the org audit trail for a false "success" row.
  ```
- **Expected / actual:**
  - **Expected:**
    1. `ChangeOrganizationRole` returns the same complete `OrganizationMemberView` shape as `ListOrganizationMembers` (`members/organizations.go:227-239`), including a non-nil `WorkspaceRoles` slice (`[]OrganizationMemberWorkspaceView{}` when empty, or the member's `{workspaceId, role}` entries matching `Workspaces`).
    2. `RevokeOrganizationInvite` matches its three siblings in the same file (`InviteToOrganization` at `:249-262`, `ChangeOrganizationRole` at `:486-497`, `RemoveFromOrganization` at `:573-585`): it defers the allowed-write audit (`core.WithDeferredAllowedWriteAudit(ctx)` + emit only after `DeleteOrganizationInvite` succeeds), enforces `s.AuthorizeMintClass(ctx)` (or matches `OpClassMint` in `scope_matrix_ops.go` along with `createOrganizationWorkspace`/`create_organization_workspace` which already calls `AuthorizeMintClass` at `workspaces/organizations.go:237`), and reasserts `s.AuthorizeFreshOn(ctx, core.RelCanManage, object)`.
  - **Actual:**
    1. `ChangeOrganizationRole` (`members/organizations.go:533,548-551`) queries only `orgs.SubjectOrganizationWorkspaces(ctx, orgID, subject)` (IDs without roles) and omits `WorkspaceRoles` from the returned struct literal, leaving it `nil` (`"workspaceRoles": null` on MCP; NonNull error on GraphQL `OrganizationMember.workspaceRoles`).
    2. `RevokeOrganizationInvite` (`members/organizations.go:469-481`) calls only `s.AuthorizeOn(ctx, core.RelCanManage, core.OrganizationObject(orgID))`: cached positive authz decisions are not rechecked via `AuthorizeFreshOn`, non-mint `bex.write` OAuth tokens are not blocked by `AuthorizeMintClass` or `scope_matrix_ops.go:168,707`, and `403`/`404` refusals from `requireOrgOwner` or `DeleteOrganizationInvite` record `"status": "success"` audit rows.
- **Wire evidence:**
  - Live probe (non-org API-key control): `POST /mcp` `revoke_organization_invite` (`rndr-id: ff2a24c2-4837-f6d9`) → `200`, `isError: true` (`"FORBIDDEN: forbidden"`, rejected by `key_permission_ops.go:742` `{core.KeyNoGrant}` before reaching `RevokeOrganizationInvite`); `POST /mcp` `create_organization_workspace` (`rndr-id: 043f1d1a-927d-d4f5`) → `200`, `isError: true` (`"FORBIDDEN: forbidden"`).
- **Attribution:** server (`lego/backend/internal/members` + `lego/backend/internal/api`)
- **Root cause:**
  - `lego/backend/internal/members/organizations.go:533-551`: `ChangeOrganizationRole` was not updated when `w1/m657` added `WorkspaceRoles` (`organizations.go:78`, `organizations_api.go:46-47` `NewNonNull(NewList(NewNonNull(...)))`, populated in `ListOrganizationMembers` at `:221-238`).
  - `lego/backend/internal/members/organizations.go:469-481`: `RevokeOrganizationInvite` omits `core.WithDeferredAllowedWriteAudit(ctx)`, `s.AuthorizeMintClass(ctx)`, and `s.AuthorizeFreshOn(ctx, core.RelCanManage, object)` (compare `InviteToOrganization` `:250-262`, `ChangeOrganizationRole` `:487-497`, `RemoveFromOrganization` `:574-585`).
  - `lego/backend/internal/api/scope_matrix_ops.go:62,168,504,707`: `GQL Mutation.createOrganizationWorkspace`, `MCP create_organization_workspace`, `GQL Mutation.revokeOrganizationInvite`, and `MCP revoke_organization_invite` are classified as `core.OpClassWrite` even though `workspaces.Service.CreateOrganizationWorkspace` (`workspaces/organizations.go:237`) calls `AuthorizeMintClass` and `RevokeOrganizationInvite` mutates organization membership credentials.
- **Fix:**
  - In `members.Service.ChangeOrganizationRole` (`lego/backend/internal/members/organizations.go:533-551`): populate `WorkspaceRoles` (initialized to `[]OrganizationMemberWorkspaceView{}`) from `orgs.OrganizationMemberWorkspaces(ctx, orgID)` (or a single-subject variant) alongside `Workspaces`, matching `ListOrganizationMembers` (`:228-238`).
  - In `members.Service.RevokeOrganizationInvite` (`lego/backend/internal/members/organizations.go:469-481`): wrap `ctx = core.WithDeferredAllowedWriteAudit(ctx)`, call `s.AuthorizeMintClass(ctx)` and `s.AuthorizeFreshOn(ctx, core.RelCanManage, object)`, and emit the allowed-write audit only after `DeleteOrganizationInvite` succeeds.
  - Update `lego/backend/internal/api/scope_matrix_ops.go` (and `scope_matrix_overrides.go` / tests) so `createOrganizationWorkspace`/`create_organization_workspace` (and `revokeOrganizationInvite`/`revoke_organization_invite`) align with `core.OpClassMint`.
- **Blast radius:** `lego/backend/internal/members/organizations.go`, `lego/backend/internal/api/scope_matrix_ops.go`, and their unit/E2E tests.
- **Regression checks:**
  - Unit/E2E tests in `lego/backend/internal/members/` and `lego/backend/internal/api/` asserting:
    1. GraphQL `changeOrganizationMemberRole { workspaces workspaceRoles { workspaceId role } }` and MCP `change_organization_member_role` return non-nil `workspaceRoles` matching the member's org workspaces (and `[]` when in none).
    2. `RevokeOrganizationInvite` enforces `AuthorizeMintClass` and `AuthorizeFreshOn`, and writes no `"success"` audit row when `DeleteOrganizationInvite` returns `ErrNotFound` or `requireOrgOwner` returns `ErrForbidden`.
    3. `scope_matrix` test passes with `OpClassMint` alignment.
  - `cd lego/backend && go test ./internal/members/... ./internal/api/...`.
- **Unverified:** Live org-owner execution of `changeOrganizationMemberRole` and `revokeOrganizationInvite` was not run because the QA workspace `bex-canary` is not in an organization; both defects were verified directly from the production-identical source (`486e3f4afbf6` == `445c2fa740` for all cited files).
- **Dedupe / non-goals / deploy lag:** Searched `.pm/` (open, blocked, done) for `ChangeOrganizationRole`, `RevokeOrganizationInvite`, `WorkspaceRoles`, and `createOrganizationWorkspace` — `w34-routine/122` covers workspace `RevokeInvite`/`ResendInvite` only, and `w34-routine/044` covers `AcceptInvite`/`AcceptOrganizationInvite`; zero items cover `ChangeOrganizationRole` missing `WorkspaceRoles` or `RevokeOrganizationInvite`'s missing guards. Not in `.pm/DO_NOT_DO.md`. Not deploy lag (zero diff between `486e3f4afbf6` and `origin/main` `445c2fa740`).
- **Estimate:** ~25m

## Scope note (2026-12-10)

The audit-log slice of this note (an allowed-write row recorded as `"status": "success"` before a guard that can still refuse the write, or recorded twice or for a read) is now owned by [`w37/m947`](../../w37/blocked/m947/README.md). That milestone holds every allowed-write row until its write lands, on every surface, by construction (`lego/backend/internal/core/base.go:1073`), with a guard test over every affected verb. Remaining open here: `ChangeOrganizationRole`'s missing `WorkspaceRoles`, and `RevokeOrganizationInvite`'s missing `AuthorizeMintClass` and `AuthorizeFreshOn`.

**Audit-log slice shipped 2026-12-10 in `70f21bdb8f` ([`w37/m947`](../../w37/blocked/m947/README.md)):** this note's refused writes leave no `success` row on any surface (`core.HeldWrites`). The rest stays open here, as the 2026-12-10 scope note says.
