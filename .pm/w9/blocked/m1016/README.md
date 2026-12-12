# w9 · m1016 — Members are addressed by their `usr-` id on every surface: mutations take it, compliance lists answer it, and REST and MCP member reads stop returning the raw identity subject

**Worker:** worker9 **Goal:** a workspace's and an organization's members are read and changed by the `usr-` id Render's Team Members use, on bex's own REST, GraphQL and MCP and in the dashboard, and the members list stops handing out the raw Kratos subject ADR020 keeps on the server. **Status:** blocked

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Login-requirement compliance lists answer `usr-` ids — **DONE** | 30m | — |
| [t002](done/t002.md) | Member mutations take the `usr-` id on bex's own REST, GraphQL and MCP; legacy subjects still resolve — **DONE** | 75m | — |
| [t003](done/t003.md) | REST and MCP member reads stop returning the raw subject; GraphQL `subject` is deprecated — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Dashboard: the Team and Organization members pages read and change members by `userId` — **DONE** | 60m | t002 |
| [t005](done/t005.md) | ADR020, ADR024 and the ADR018 members row say members are addressed by `usr-` — **DONE** | 20m | t003, t004 |
| [t006](t006.md) | Live check on dev-9 | 30m | t001, t005 |
| [t007](t007.md) | Render parity | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 40m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

## Definition of done

- On dev-9, REST `GET /v1/workspaces/{workspaceId}/members` and MCP `list_workspace_members` carry no `subject`. GraphQL `workspaceNonCompliantMembers`, `workspaceLoginRequirementImpact` and `organizationLoginRequirementImpact` answer `usr-` ids equal to the members list's. None of these responses carries a 36-character UUID or an `own-` id.
- A role change and a removal succeed with a `usr-` id on REST `PATCH`/`DELETE /v1/workspaces/{workspaceId}/members/{userId}`, GraphQL `changeWorkspaceMemberRole`, `removeWorkspaceMember`, `changeOrganizationMemberRole` and `removeOrganizationMember`, and MCP `change_workspace_member_role` and `remove_workspace_member`. A caller that still sends a legacy subject or `own-` id gets the same result.
- The dashboard's Team and Organization members pages read members by `userId` and change roles and remove members with it.
- GraphQL `WorkspaceMember.subject` and `OrganizationMember.subject` stay, marked deprecated, until [m1019](../../m1019/README.md) retires them once every person field reads `usr-`.
- `go test ./...` passes in `lego/backend`, and `yarn lint && yarn test` in `dashboard/`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9` (2026-12-10; aspect: one `usr-` id per person on every surface, as Render's), item 2, verified against `origin/main@2e21afd198` (the cited files are unchanged at `75dde77075`) and filed by `/pm them to w9` 2026-12-10. The members finding is new at filing; absorbs [w34-routine/244](../../../w34-routine/244.md), which carries a 2026-12-10 scope note.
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
- Gates: the real-DB backend suite and the dashboard checks passed in `scripts/ship-gates.sh`. Live check (t006) waits for the production pin to carry the code; Render parity (t007) and Closeout (t010) follow it.
