# w9-routine · m1016 — Members are addressed by their `usr-` id on every surface: mutations take it, compliance lists answer it, and REST and MCP member reads stop returning the raw identity subject

**Worker:** worker9 **Goal:** a workspace's and an organization's members are read and changed by the `usr-` id Render's Team Members use, on bex's own REST, GraphQL and MCP and in the dashboard, and the members list stops handing out the raw Kratos subject ADR020 keeps on the server. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Login-requirement compliance lists answer `usr-` ids — **DONE** | 30m | — |
| [t002](done/t002.md) | Member mutations take the `usr-` id on bex's own REST, GraphQL and MCP; legacy subjects still resolve — **DONE** | 75m | — |
| [t003](done/t003.md) | REST and MCP member reads stop returning the raw subject; GraphQL `subject` is deprecated — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Dashboard: the Team and Organization members pages read and change members by `userId` — **DONE** | 60m | t002 |
| [t005](done/t005.md) | ADR020, ADR024 and the ADR018 members row say members are addressed by `usr-` — **DONE** | 20m | t003, t004 |
| [t006](done/t006.md) | Live check on production (bex-canary) — **DONE** | 30m | t001, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 40m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

## Definition of done

- On production (`bex-canary`; dev-9 has no default StorageClass), REST `GET /v1/workspaces/{workspaceId}/members` and MCP `list_workspace_members` carry no `subject`. GraphQL `workspaceNonCompliantMembers`, `workspaceLoginRequirementImpact` and `organizationLoginRequirementImpact` answer `usr-` ids equal to the members list's. None of these responses carries a 36-character UUID or an `own-` id.
- A role change and a removal succeed with a `usr-` id on REST `PATCH`/`DELETE /v1/workspaces/{workspaceId}/members/{userId}`, GraphQL `changeWorkspaceMemberRole`, `removeWorkspaceMember`, `changeOrganizationMemberRole` and `removeOrganizationMember`, and MCP `change_workspace_member_role` and `remove_workspace_member`. A caller that still sends a legacy subject or `own-` id gets the same result.
- The dashboard's Team and Organization members pages read members by `userId` and change roles and remove members with it.
- GraphQL `WorkspaceMember.subject` and `OrganizationMember.subject` stay, marked deprecated, until [m1019](../../m1019/README.md) retires them once every person field reads `usr-`.
- `go test ./...` passes in `lego/backend`, and `yarn lint && yarn test` in `dashboard/`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9-routine` (2026-12-10; aspect: one `usr-` id per person on every surface, as Render's), item 2, verified against `origin/main@2e21afd198` (the cited files are unchanged at `75dde77075`) and filed by `/pm them to w9-routine` 2026-12-10. The members finding is new at filing; absorbs [w34-routine/244](../../../w34-routine/244.md), which carries a 2026-12-10 scope note.
- **Verified in code:** `MemberView.Subject` is `json:"subject"` (`lego/backend/internal/members/service.go:302`, set at `:404`); GraphQL exposes it (`members/graphql.go:38`, `members/organizations_api.go:37`); bex's own REST routes are `PATCH`/`DELETE /v1/workspaces/{workspaceId}/members/{subject}` (`members/rest.go:72,87`); GraphQL `changeWorkspaceMemberRole`/`removeWorkspaceMember` (`graphql.go:232-252`) and the organization pair (`organizations_api.go:193-211`) take `subject`; MCP takes `subject`, "the member's subject (identity id)" (`members/mcp.go:42,47`). The compliance lists emit `own-` ids (`workspaces/login_requirement_reminders.go:261`, `workspaces/login_requirement_impact.go:362`). The Render-shaped route already resolves either spelling (`workspaces/rest.go:76,91` through `workspaces.Service.memberSubject`, `workspaces/service.go:1124`).
- **Render:** REST `PATCH`/`DELETE /owners/{ownerId}/members/{userId}` with `userId` `^usr-[0-9a-v]{20}$`; the dashboard's Team Members query reads `members { user { id } }` ([capture](../../../../docs/render-artifacts/team-members.graphql)).
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR020](../../../../docs/ADR020-identifiers.md) § User public aliases says the raw Kratos subject never leaves the server; [ADR024](../../../../docs/ADR024-members.md); the Workspace members & roles row of [ADR018](../../../../docs/ADR018/identity-workspaces-account.md).
- **Expected outcome:** the members list, the anchor every other person field is matched against, hands out only `usr-` ids, and agents and scripts change members by the id the rest of the API uses.
- **Why now:** the dashboard's person labels key on the raw subject today; m1017 and m1018 move their fields to `usr-`, and m1019 can retire the subject only after this milestone moves the members pages off it.
- **Render parity task:** included: the milestone changes REST, GraphQL, MCP and the dashboard.
- **Mobile and CLI:** neither reads a member's `subject` (checked at filing: `mobile/src`, `lego/cli`).

## Decision at filing (2026-12-10)

- **GraphQL `subject` is deprecated here and removed in m1019, not now.** The dashboard's person labels (`dashboard/src/common/hooks/use-workspace-subject-label.ts:45`) and own-row checks (`use-self-subjects.ts`) still match stored `createdBy` values that are raw subjects until m1015, m1017 and m1018 ship; removing the field first would turn those labels into raw UUIDs. This is the proposal's recommendation, not a user decision.
- **Legacy inputs keep working.** A mutation given a raw subject or an `own-` id resolves it as the Render route does; inputs reveal nothing, so accepting them is no leak.

## Outcome (2026-12-11)

- t001-t005, t008 and t009 shipped in `61484e406f` and its test fixes up to `52f0d9337a`: member mutations take the `usr-` id on REST (`{userId}` path), GraphQL (`userId`, with `subject` still accepted) and MCP (`userId`, `subject` still accepted); an `own-` id or raw subject resolves to the same person, and an id that resolves to nobody is an unknown member. REST and MCP member reads carry no `subject`; GraphQL `subject` is deprecated. The three login-requirement lists answer `usr-` ids. The Team and Organization members pages key rows and mutations on `userId`. ADR020, ADR024 and the ADR018 members row are updated. The person-label hooks keep the `subject` field of the `WorkspaceMembers` query until m1019.
- Gates: the real-DB backend suite and the dashboard checks passed in `scripts/ship-gates.sh`. The live check, Render parity and Closeout followed on 2026-12-12 (below).

## Decision record (2026-12-12, `/loopx w9-routine`, `/pm unblock w9-routine/m1016`)

- **Affected:** t006, t007, t010.
- **Source:** verified evidence. Production pin `a4603109f310` carries `52f0d9337a` (`git merge-base --is-ancestor` exits 0), so the gate cleared with nobody touching the board. No user decision was needed.
- **Chosen:** run the live check on production in `bex-canary` as the QA user, because dev-9 cannot run it (no default StorageClass), then close the milestone.

## Live check (2026-12-12, t006)

Production `bex-canary`, as the QA user (an Admin), with two throwaway accounts: an Admin and a Developer, each a Kratos identity with a verified email, created through the Kratos admin API and invited by the QA user (they redeem the invite on their first request, the route of [w9-routine/m449](../m449/README.md) § Production replay). A run-minted all-permissions API key drove REST, GraphQL and MCP. The members list showed each person's `usr-` id, and `own-` is the same suffix with the other prefix.

| Check | Result |
| --- | --- |
| REST `GET /v1/workspaces/{id}/members` and `GET /v1/owners/{id}/members`, MCP `list_workspace_members` | rows carry `userId` `usr-…` and no `subject`; no 36-character UUID and no `own-` id in the REST body |
| GraphQL `workspaceMembers` | still returns the deprecated `subject` (until m1019) beside `userId` |
| GraphQL `workspaceNonCompliantMembers(TWO_FACTOR)` and `workspaceLoginRequirementImpact(TWO_FACTOR)` | `usr-` ids equal to the members list's, all three members; the 2FA requirement itself was not turned on (the QA user has no second factor, so the guard would refuse it, and the lists read without it) |
| Role change by `usr-` id: REST `PATCH …/members/{userId}`, GraphQL `changeWorkspaceMemberRole(userId)`, MCP `change_workspace_member_role(userId)` | 200 on each, the role changed |
| The same by the `own-` id | 200 on REST, GraphQL and MCP |
| The same by the raw identity subject (REST path, GraphQL and MCP `subject`) | 200 on each: the same person |
| An id that resolves to nobody (`usr-` of zeros, a zero UUID, an `own-` of zeros), PATCH and DELETE, on REST, GraphQL and MCP | 404 `not found: tenant_member`, the same message as for any non-member: nothing revealed |
| Removal: REST `DELETE` by `usr-` (204), GraphQL `removeWorkspaceMember` by `own-` and by raw `subject`, MCP `remove_workspace_member` by `usr-` (`{"ok":true}`) | each removed the named person; the members list read the QA user alone afterwards. Re-inviting the same two accounts gave them the same `usr-` ids |
| Dashboard Team page (Workspace Settings), signed in as the QA user | rows for all three people show their `usr-` id under the email, with their role |
| Organization surfaces (`organizationLoginRequirementImpact`, the organization member mutations) | not observed live: the QA user is in no organization (`organizations` is empty). The unit tests cover them |

Found live and fixed in this closeout: a role change answered with `userId: ""` and an empty email on REST, GraphQL and MCP (the removed `subject` had been the only identifier the response carried). `members.Service.mutatedMemberView` now fills the `usr-` id, email and two-factor state, as the list does, with a REST assertion that fails without it. Production shows it once a pin carries the fix.

Cleanup: the key revoked, both throwaway accounts deleted through `DELETE /v1/users` (their Kratos identities answer 404), `bex-canary`'s members list is the QA user alone, every QA session this run opened logged out.

## Render parity (2026-12-12, t007)

- **Compared:** Render's `PATCH`/`DELETE /owners/{ownerId}/members/{userId}` (`userId` `^usr-[0-9a-v]{20}$`, answers the member with `userId`) and its Team Members query (`members { user { id } }`) with bex's Render-shaped `/v1/owners/{ownerId}/members` (list answers `usr-`, checked live), bex's own `/v1/workspaces/{id}/members/{userId}`, GraphQL, MCP and the Team page. Every member read and mutation names a person by one `usr-` id, as Render's do, and the legacy spellings resolve to the same person without revealing whether an unknown id exists.
- **Fixed here:** the blank `userId` in a role-change answer (above).
- **Drift, kept deliberately:** GraphQL `WorkspaceMember.subject` and `OrganizationMember.subject` stay, marked deprecated, until [m1019](../../m1019/README.md); bex's own `/v1/workspaces/{id}/members` routes and the MCP member tools have no Render counterpart (Render manages members through its dashboard GraphQL), and ADR018's Workspace members row says so.
- **Observed and not owned here:** the dashboard's Audit Log page shows a member's target as `member:<raw identity id>` on role-change and removal rows. [w9-routine/157](../../157.md) files it.
