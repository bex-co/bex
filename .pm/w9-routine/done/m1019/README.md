# w9-routine · m1019 — One `core` helper names every person, and a guard fails any surface that emits a raw identity or client UUID, or an `own-` id, where a person goes

**Worker:** worker9 **Goal:** naming a person is one function, a new field that names a person without it fails `go test ./...`, and no REST, GraphQL or MCP response carries a raw identity subject, so the class w34-routine reported eleven times cannot return unnoticed. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Inventory every field that names a person, on every surface — **DONE** | 45m | — |
| [t002](done/t002.md) | One `core` function names a person; the per-module projections call it — **DONE** | 90m | t001 |
| [t003](done/t003.md) | Retire GraphQL `subject` on members and the dashboard's raw-subject matches — **DONE** | 45m | t002, w9-routine/m1015/t002, w9-routine/m1016/t004, w9-routine/m1017/t003, w9-routine/m1018/t005 |
| [t004](done/t004.md) | A static guard: a person field must be the public type — **DONE** | 60m | t002, t003 |
| [t005](done/t005.md) | A runtime sentinel sweep over REST, GraphQL and MCP — **DONE** | 60m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 40m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

## Outcome (2026-12-12)

- t001-t005, t007 and t008 shipped in `1ab189cb31`. `core.ActorIDs` joins `core.PersonUserIDs` as the one projection: `agentsessions.publicActors` and the sandbox credential-version view called two copies of the same key-creator walk and now call it; `store.PersonSubject` is the one input resolver that members' `resolveMember`, the organization member lookup and agent sessions' `resolveCreatedBy` share. `audit.resolveActors` and the events `namePeople` stay on `core.PublicUserIDs`/`ResolveUserRefs`, which carry the audit log's documented exception and the email lookup. GraphQL `WorkspaceMember.subject`, `OrganizationMember.subject`, the `subject` argument of the four member mutations and the MCP `subject` parameter are gone, and the dashboard's person hooks match `usr-` ids only (codegen regenerated).
- The guard is `internal/core/person_fields_guard_test.go`: an AST walk, not a new Go type, because the person fields are plain strings on about thirty view types and a named type would touch each of them and every test that builds one. It fails, naming the field, when a string field with a person-shaped JSON name, or a GraphQL field of that name, is missing from its list; each entry that is not resolved carries a reason, and a stale entry fails too. The sentinel sweep is `coretest.AssertNoIdentityLeak`, applied to every REST, GraphQL and MCP reply of the agent-skills attribution test and the audit log test (reverting `core.ActorIDs`'s person case fails the first); [w9-routine/158](../158.md) extends it to the other contract tests.
- Gates: `go test -p 1 ./...` in `lego/backend`, `make lint`, and the dashboard's `yarn lint` and `yarn test` (1083 files) passed. Still open: t006's comparison on a real bex-api (dev-9 or bex-canary) of every person field across REST, GraphQL, MCP and the dashboard, and t009. It waits for production to carry this code and the two parked pins' (m1017 `293b838ee4`, m1018 `eb9ed0c91a`), since the live check reads their fields too.

## Live check (2026-12-12, production pin `09b9f37289bc`, `bex-canary`, QA user)

Pin carries `1ab189cb31`, `293b838ee4` and `eb9ed0c91a`. With a run-minted key and a QA session (both revoked and logged out), plus a disposable webhook endpoint and a paused automation (both deleted):

- One person, one id: the members list on REST, GraphQL and MCP, the dashboard's Members table, `GET /v1/users`, the audit log's user rows (REST `actor.id`, GraphQL `actorId` and `actor`), API key `createdBy` (REST and GraphQL), webhook `createdBy` (GraphQL) and automation `createdBy` (REST, GraphQL and MCP create, list; the dashboard's Mine filter lists it) all read the same `usr-` id.
- No response of the sweep carried an `own-` id. The only UUIDs are an API key's own `id`, and audit rows whose actor is an API key (REST `type: rest_api`, method `oauth2`) or a sandbox (method `sandbox`), which keep the client id as the documented exception, as Render's log names the key; the dashboard's audit table shows the same.
- Retired fields: introspection lists no `subject` on `WorkspaceMember` or `OrganizationMember` and no `subject` argument on the four member mutations (a query naming either fails validation); MCP `change_workspace_member_role` rejects a `subject` property. A `userId` carrying the raw identity subject or the person's `own-` spelling still resolves to the same person (REST, GraphQL and MCP answer `CANNOT_CHANGE_OWN_ROLE` for the caller's own id, where an unknown `usr-` id answers not found).
- Not exercised: agent sessions (none exist in the workspace and a spawn costs money; they share `core.ActorIDs` with automations) and a person-triggered deploy or event row (none on the canary services). A key-bearer read of API keys answers an empty list on REST, GraphQL and MCP, so key `createdBy` was compared through the session. No drift found.

## Definition of done

- Every view or wire field that names a person (`createdBy`, `updatedBy`, `owner`, `userId`, `author`, `actor`, `acknowledgedBy`, `triggeredBy`, `canceledBy`, `invitedBy`, …) is listed in ADR020 and resolved by one `core` function: an API key resolves to its creator, a person to their `usr-` id, anything else to empty. The per-module projections it replaces are gone.
- A new person field that bypasses that function fails `go test ./...` and names the field. Each exception sits in the guard's list with a reason, such as an audit row an API key caused keeping the client id, as Render's log names the key.
- A sentinel sweep over the REST, GraphQL and MCP contract suite, whose fixture person and API key carry known UUIDs, fails if either string or an `own-` id appears in any response body; it passes on `main`.
- GraphQL `WorkspaceMember.subject` and `OrganizationMember.subject` are gone, and the dashboard matches people only by `usr-` id. On dev-9 the audit log, API keys, webhooks, deploys, agent sessions and automations still name each person.
- `go test ./...` passes in `lego/backend`, and `yarn lint && yarn test` in `dashboard/`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9-routine` (2026-12-10; aspect: one `usr-` id per person on every surface, as Render's), item 5, verified against `origin/main@2e21afd198` (the cited files are unchanged at `75dde77075`) and filed by `/pm them to w9-routine` 2026-12-10. New at filing: a structural check for the class, in the spirit of ADR020 § Enforcement.
- **Evidence:** w34-routine reported raw identity UUIDs or `own-` ids on a surface eleven times between 2026-11-26 and 2026-12-04 (108, 140, 141, 142, 143, 144, 149, 244, 266, 368, 456); 456 was a regression a week after w9-routine/130's fix (`ccdb3a46ff`), and 165 was closed by w37/m947 with its `createdBy` half still open. The projections are written six times: `core.PublicUserIDs`, `core.ResolveUserRefs` (`core/userids.go`), `agentsessions.publicActors` (`caller.go:141`), the sandbox credentials' (`sandbox/credentials.go:203-244`), `events.namePeople` and `audit.resolveActors` (w37/m948). Only per-module tests guard them (`TestEventUsersCarryTheirUsrID`, `TestEveryKeyReadsPeopleByTheirUsrID`, `TestAgentSkillAttributionAndPublicUserIDsAcrossSurfaces`).
- **Goal linkage:** [ADR020](../../../docs/ADR020-identifiers.md) (enforcement by checks, not prose, as the repository's AGENTS.md asks); [Render parity first](../../../docs/ADR008-vision.md#render-parity-first) for the `usr-` spelling.
- **Expected outcome:** the next field that would leak a raw subject fails in CI instead of reaching production and a QA report.
- **Why now:** after m1015–m1018 every known field is fixed, so the guard can start green; without it the class keeps reopening.
- **Render parity task:** included, because t005's sweep may find and fix a field the inventory missed, which changes a surface.
- **Follow-up:** [w9-routine/158](../158.md) (the sweep over the remaining contract tests).
- **Order:** t003 waits for m1015–m1018's projections and m1016's dashboard pages; [w37/m948](../../w37/done/m948/README.md) (the audit log and events, already on `main`, waiting for production) is not a dependency.
