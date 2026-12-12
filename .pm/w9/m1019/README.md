# w9 · m1019 — One `core` helper names every person, and a guard fails any surface that emits a raw identity or client UUID, or an `own-` id, where a person goes

**Worker:** worker9 **Goal:** naming a person is one function, a new field that names a person without it fails `go test ./...`, and no REST, GraphQL or MCP response carries a raw identity subject, so the class w34-routine reported eleven times cannot return unnoticed. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Inventory every field that names a person, on every surface | 45m | — |
| [t002](t002.md) | One `core` function names a person; the per-module projections call it | 90m | t001 |
| [t003](t003.md) | Retire GraphQL `subject` on members and the dashboard's raw-subject matches | 45m | t002, w9/m1015/t002, w9/m1016/t004, w9/m1017/t003, w9/m1018/t005 |
| [t004](t004.md) | A static guard: a person field must be the public type | 60m | t002, t003 |
| [t005](t005.md) | A runtime sentinel sweep over REST, GraphQL and MCP | 60m | t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 40m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

## Definition of done

- Every view or wire field that names a person (`createdBy`, `updatedBy`, `owner`, `userId`, `author`, `actor`, `acknowledgedBy`, `triggeredBy`, `canceledBy`, `invitedBy`, …) is listed in ADR020 and resolved by one `core` function: an API key resolves to its creator, a person to their `usr-` id, anything else to empty. The per-module projections it replaces are gone.
- A new person field that bypasses that function fails `go test ./...` and names the field. Each exception sits in the guard's list with a reason, such as an audit row an API key caused keeping the client id, as Render's log names the key.
- A sentinel sweep over the REST, GraphQL and MCP contract suite, whose fixture person and API key carry known UUIDs, fails if either string or an `own-` id appears in any response body; it passes on `main`.
- GraphQL `WorkspaceMember.subject` and `OrganizationMember.subject` are gone, and the dashboard matches people only by `usr-` id. On dev-9 the audit log, API keys, webhooks, deploys, agent sessions and automations still name each person.
- `go test ./...` passes in `lego/backend`, and `yarn lint && yarn test` in `dashboard/`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9` (2026-12-10; aspect: one `usr-` id per person on every surface, as Render's), item 5, verified against `origin/main@2e21afd198` (the cited files are unchanged at `75dde77075`) and filed by `/pm them to w9` 2026-12-10. New at filing: a structural check for the class, in the spirit of ADR020 § Enforcement.
- **Evidence:** w34-routine reported raw identity UUIDs or `own-` ids on a surface eleven times between 2026-11-26 and 2026-12-04 (108, 140, 141, 142, 143, 144, 149, 244, 266, 368, 456); 456 was a regression a week after w9/130's fix (`ccdb3a46ff`), and 165 was closed by w37/m947 with its `createdBy` half still open. The projections are written six times: `core.PublicUserIDs`, `core.ResolveUserRefs` (`core/userids.go`), `agentsessions.publicActors` (`caller.go:141`), the sandbox credentials' (`sandbox/credentials.go:203-244`), `events.namePeople` and `audit.resolveActors` (w37/m948). Only per-module tests guard them (`TestEventUsersCarryTheirUsrID`, `TestEveryKeyReadsPeopleByTheirUsrID`, `TestAgentSkillAttributionAndPublicUserIDsAcrossSurfaces`).
- **Goal linkage:** [ADR020](../../../docs/ADR020-identifiers.md) (enforcement by checks, not prose, as the repository's AGENTS.md asks); [Render parity first](../../../docs/ADR008-vision.md#render-parity-first) for the `usr-` spelling.
- **Expected outcome:** the next field that would leak a raw subject fails in CI instead of reaching production and a QA report.
- **Why now:** after m1015–m1018 every known field is fixed, so the guard can start green; without it the class keeps reopening.
- **Render parity task:** included, because t005's sweep may find and fix a field the inventory missed, which changes a surface.
- **Order:** t003 waits for m1015–m1018's projections and m1016's dashboard pages; [w37/m948](../../w37/done/m948/README.md) (the audit log and events, already on `main`, waiting for production) is not a dependency.
