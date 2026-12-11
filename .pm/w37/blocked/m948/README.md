# w37 · m948 — Every audit-log actor is a person's `usr-` id, whichever key reads it

**Worker:** worker37 **Goal:** A row a person caused names them by their `usr-` id on the REST and GraphQL audit logs and in the events built from audit rows, whatever the reading key may see. Only the email depends on the key's member permission. **Status:** blocked (t001–t003 and t005–t007 done; t004 waits for production)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The REST and GraphQL audit logs resolve a person's OAuth rows to `usr-` whether or not the key may read emails](done/t001.md) — **DONE** | 45m | — |
| t002 | [GraphQL `AuditLog.actor` answers the public id](done/t002.md) — **DONE** | 30m | — |
| t003 | [Events built from audit rows name an API key's creator, as deploys do](done/t003.md) — **DONE** | 60m | — |
| t004 | [Live check on dev-37](t004.md) | 30m | t001, t002, t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 40m | t005 |
| t008 | [Closeout](t008.md) | 15m | t007 |

## Definition of done

1. On `dev-37`, an API key with only `audit_logs: read` reads every row a person caused through their own OAuth token with `actor.id` (REST) and `actorId` (GraphQL) set to that person's `usr-` id, and no email. An all-permissions key reads the same ids, with emails. Neither key gets a raw identity UUID or a `deleted:own-` marker anywhere in REST `actor` or GraphQL `actor`/`actorId`.
2. For a service suspended and restarted with an API key, `GET /v1/services/{id}/events`, GraphQL `serviceEvents` and MCP `list_events` name the key's creator as the `user`, as a deploy that key triggered already does (w1/m805). Rows recorded before w1/m805 resolve the same way.
3. ADR020 states the rule for events built from audit rows; `go test ./...` passes in `lego/backend` and `yarn lint && yarn test` in `dashboard/`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w37` (the workspace audit log), 2026-12-10, item 2, verified against `origin/main@933fe620c7` the same day. Absorbs [w34-routine/456](../../../w34-routine/456.md) and [w34-routine/266](../../../w34-routine/266.md), and what is left of [w34-routine/142](../../../w34-routine/142.md) after its 2026-12-08 scope note. Each carries a 2026-12-10 scope note.
- **Verified in code:** `audit.Service.resolveActors` decides that an OAuth row is a person's from the email lookup (`lego/backend/internal/audit/rest.go:324-334`). That lookup runs only when the reading key may view workspace members (`:326`, since `ccdb3a46ff`), so for an `audit_logs: read` key `actorID()` falls back to the raw subject (`:270`). GraphQL `actor` returns `e.Caller` (`audit/graphql.go:63`). `events.Service.resolveUsers` (`events/service.go:1299-1326`) resolves no API key to its creator, while `core.Base.KeyCreator` (`core/keyrole.go:132`) and `ActingSubject` (`:154`) do this for deploys.
- **Production evidence:** w34-routine/456: with an `audit_logs: read`-only key, 53 of a first-party workspace's first 100 rows read a raw identity UUID as `actor.id`, while an all-permissions key read `usr-` ids for the same rows.
- **Render:** The pinned OpenAPI's `auditLogActor.id` is a user id (example `usr-123456789`), and Render's event details carry `user {id, email}`, "User who triggered the action". A Render API key belongs to a person. [render.com/docs/audit-logs](https://render.com/docs/audit-logs) (read 2026-12-10) names an actor by "the email address of the existing Render user" or a deleted user's id.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR020](../../../../docs/ADR020-identifiers.md) (one public `usr-` id per person across whoami, members, audit logs and events); the Audit logs row of [ADR018](../../../../docs/ADR018/identity-workspaces-account.md) (w9/130).
- **Expected outcome:** A compliance export run with the narrowest key that can read the log names every person by the same id the members list uses. A key-made suspend or restart in the events feed names the person who made the key.
- **Why now:** `ccdb3a46ff` (#351, 2026-12-03) withheld emails from keys without member permission, and with them the check that a token's subject is a person. The regression is a week old and live on production.
- **Render parity:** Included: the REST and GraphQL audit logs, the dashboard's Audit Log table and CSV export, and events on REST, GraphQL and MCP.

## Outcome

- **2026-12-10, `7ae4909851`:** `audit.Service.resolveActors` reads the identities whatever the reading key may see and fills emails only under View workspace members, so REST `actor.id` and GraphQL `actorId` name a person's OAuth rows by their `usr-` id for an `audit_logs: read` key. GraphQL `actor` answers what `actorId` does. `events.Service.namePeople` names an API key's creator through `core.KeyCreatorSubjects` for events built from audit rows and for deploys recorded before w1/m805, on REST, GraphQL and MCP, and names nobody for a subject that is no person. The tests are `TestEveryKeyReadsPeopleByTheirUsrID`, `TestKeyMadeEventsNameTheKeyCreator`, `TestKeyMadeEventsKeepTheirSubjectsWhenUserIDsFail`, `TestKeyCreatorSubjectsNamesEachAttributedKeyOnce` and the updated `TestAuditSurfaceParity`. Definition of done item 3 holds: ADR020 states the rule for events built from audit rows, and `go test ./...` passes in `lego/backend`, including the real-Postgres suite in the ship gates. The dashboard is unchanged: it already reads `actorId` first. The deploy page's pre-w1/m805 drift is [w37/011](../../011.md).
- **Left:** t004's live check (definition of done items 1 and 2). `dev-37` cannot exist: `scripts/dev-env.sh` takes 1 to 10, and the shipping host has no kind, kubectl or helm. The check therefore runs on production as the QA user once its pin carries `7ae4909851` (t004). Then t008 closes out and closes w34-routine/456, 266 and 142.
