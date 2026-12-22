# w9-routine · m1018 — Agent sessions, automations, queued messages and data-use acknowledgements name people by `usr-` id, and `createdBy` filters take it

**Worker:** worker9 **Goal:** every person a cloud-agent surface names, on `/mcp`, `/mcp/cloud-agents`, REST, GraphQL and the dashboard, is the `usr-` id the members list gives, and a caller can filter sessions by that id. **Status:** done (2026-12-12: live check on production in `bex-canary`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Reads name people: sessions, automations, queued messages and acknowledgements answer `usr-` — **DONE** | 60m | — |
| [t002](done/t002.md) | An acknowledgement made with an API key records the key's creator — **DONE** | 30m | — |
| [t003](done/t003.md) | `createdBy` filters take a `usr-` id on every surface — **DONE** | 45m | t001 |
| [t004](done/t004.md) | Account deletion anonymizes data-use acknowledgements — **DONE** | 30m | t002 |
| [t005](done/t005.md) | Dashboard: session and automation creators read `usr-` — **DONE** | 45m | t001, t003 |
| [t006](done/t006.md) | Live check on production (`bex-canary`; dev-9 has no StorageClass) — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 40m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

## Definition of done

- On a live bex-api (production `bex-canary`; dev-9 has no StorageClass), `createdBy` on sessions and automations, `author` on queued messages and `acknowledgedBy` on an agent environment's data-use rows read the person's `usr-` id on `/mcp`, `/mcp/cloud-agents`, REST and GraphQL, including for what that person did with an API key. No response carries a 36-character UUID.
- `list_agent_sessions`, GraphQL `agentSessions` and the REST session list filtered by a `usr-` id return that person's sessions, key-made ones included; a filter by raw subject still works.
- Deleting an account anonymizes its rows in `agent_environments.agent_data_use_acks`.
- The dashboard's session list, session header and automation settings name each creator.
- `go test ./...` passes in `lego/backend`, and `yarn lint && yarn test` in `dashboard/`.

## Outcome (2026-12-11)

- t001-t005, t008 and t009 shipped in `eb9ed0c91a`: `createdBy` on sessions (REST, GraphQL, MCP, including lists and lineage trees) and automations, `author` on queued messages and `acknowledgedBy` on an environment's data-use rows are projected at the read boundary through `core.PersonUserIDs` (a live API key reads as its creator; a subject that names no one reads empty). A `createdBy` filter resolves a `usr-` id to the stored subject (`SubjectForOwnerID`) before SQL; a raw subject still works and an unknown `usr-` id lists nothing. `UpdateEnvironment` records the key's creator as the acknowledger, and `CleanupAccountSubject` rewrites the deleted person's `agent_data_use_acks` entries to the deletion marker (a real-Postgres test, shown to fail without the statement). The stored subjects still drive the scheduler, spawn and queue dispatch. A Service with no user-id table (unit tests) leaves subjects as stored. ADR020 names the agent fields. The dashboard needed no code change: its creator labels already match a member's `userId`; the fixtures now use `usr-` ids.
- Deviation: a filter by a person's `usr-` id matches the rows stored as that person's subject, which includes everything a key made since w34-routine/040 stored the creator. A row from before that, which holds a key's own client id, is not matched (the `mine` filter has never matched them either); it still reads as the creator. File a follow-up if production holds such rows.
- Gates: `bash scripts/ship-gates.sh` (real-dependency backend suite, dashboard lint and tests) and `make lint` passed. `TestComposedMCPQueryKeepsExactNumbers` in `internal/api` fails against a bare local Postgres ("could not connect to the database", a read-only role the local setup lacks) and does not touch this code. Live check (t006) waits for the production pin to carry the code; Render parity (t007) and Closeout (t010) follow it. Absorbed notes w34-routine/144, 108 and 149 close with t010.

## Live check (2026-12-12, t006 and t007)

`/loopx w9-routine`, `/pm unblock w9-routine/m1018`: production pin `09b9f37289bc` carries `eb9ed0c91a` (`git merge-base --is-ancestor` exits 0). Run on production in `bex-canary`, as the QA user (an Admin; its `usr-` id is the one the members list gives, and every `createdBy`, `author` and `acknowledgedBy` below equals it). dev-9 could not run it (no default StorageClass). Disposable: two sessions, two disabled automations and one API key, all deleted or revoked afterwards; the QA Kratos session was logged out.

| Check | Result |
| --- | --- |
| Session made by the session and by the run's API key: REST create, `GET /v1/agent-sessions`, GraphQL `agentSessions`, MCP `list_agent_sessions` (both endpoints) | all read `createdBy` = that `usr-` id; the key-made one names its creator, not the key |
| Queued message sent with the session and with the key (`POST .../steer` while the turn ran): REST create and list, GraphQL `agentSession.queuedMessages`, MCP `list_agent_session_queued_messages` | `author` = that `usr-` id for both |
| Automation made by the session and by the key: REST, GraphQL `agentAutomations`, MCP `list_agent_automations` | `createdBy` = that `usr-` id for both |
| `createdBy` filter: REST `?createdBy=usr-…`, GraphQL `createdBy: ["usr-…"]`, MCP `list_agent_sessions` `createdBy` | returns both sessions, key-made one included; an unknown `usr-` id returns none; `mine=true` still returns both |
| Data-use acknowledgement read: `agentDataUse[].acknowledgedBy` on REST and GraphQL in `bex-canary` and in the QA user's main workspace | `usr-` id on rows recorded before this change |
| Dashboard: Agents list (Everyone view), session header, automation settings | each names the creator by the member's email; none shows a `usr-` id or a UUID |
| Whole-workspace scan, QA user's main workspace (971 sessions) | 872 read `usr-`, 99 read empty, none a UUID; the `usr-` filter returns exactly the 872. The 99 are rows from before w34-routine/040 or with no creator: they read empty and the filter does not match them (the recorded deviation above) |

Not run live: (1) an acknowledgement made with an API key, and (2) deleting a disposable member's account. Every workspace the QA user can write already has the muse acknowledgement recorded or is its own personal workspace (acknowledging there is one-way), and creating a disposable workspace needs a payment method, which this run may not add. Both are covered by the real-Postgres tests of `eb9ed0c91a` (the key's creator recorded as acknowledger; the deletion marker rewrite, shown to fail without its statement). No live deviation was found.

### Render parity against Devin (t007)

Checked against Devin's public docs (docs.devin.ai) on 2026-12-12. Devin's v1 `GET /v1/sessions` names a session's creator only by `requesting_user_email` and filters by `user_email`; its v3 API addresses people by opaque user ids from its members endpoints (`create_as_user_id`), and its docs show no creator id field on the session response. bex names a creator by the one `usr-` id its members list gives (the v3 shape: one id per person, usable as a filter) and the dashboard shows the member's email (the v1 and web-app shape). Drift: bex has no `userEmail` filter spelling; a caller finds a person's `usr-` id from the members list, as Devin's v3 does from its list-users endpoint. That is a variant, not a divergence from Render (Render has no agent surface), so no ADR018 sign-off is needed; an email-keyed filter is not filed because `createdBy` by `usr-` id already answers the same question. The ADR018 identity row names the agent fields.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w9-routine` (2026-12-10; aspect: one `usr-` id per person on every surface, as Render's), item 4, verified against `origin/main@2e21afd198` (the cited files are unchanged at `75dde77075`) and filed by `/pm them to w9-routine` 2026-12-10. Absorbs [w34-routine/144](../../../w34-routine/144.md), [w34-routine/108](../../../w34-routine/108.md), and what [w34-routine/149](../../../w34-routine/149.md) leaves open after its 2026-12-08 scope note (`queuedMessageOf`). Each carries a 2026-12-10 scope note.
- **Verified in code:** `publicActors` (`lego/backend/internal/agentsessions/caller.go:141`) is used only by skills (`skills.go:189`, `skills_versions.go:108`). `viewOf` (`service.go:2530`, `CreatedBy` at `:2547`), `automationView` (`automations.go:320`), `queuedMessageOf` (`queue.go:148-150`) and the environment view's acknowledgement (`environment.go:885-886`) emit stored subjects as they are. GraphQL describes `createdBy` as "a member's identity id, or an API key's client id" (`graphql.go:478`). `UpdateEnvironment` records `core.SubjectFrom(ctx)` as the acknowledger (`environment.go:295`). `PGStore.CleanupAccountSubject` (`store/accounts.go:386`) never touches `agent_environments`.
- **Reference product:** Devin ([ADR047](../../../../docs/ADR047-cloud-coding-agent-sessions.md)). How Devin's public API names a session's creator was **not verified at filing**: this milestone rests on ADR020, and t007 compares with Devin's observable behavior.
- **Goal linkage:** [ADR020](../../../../docs/ADR020-identifiers.md) § User public aliases (one public id per person across every surface); [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) for the `usr-` spelling the hosting surfaces use.
- **Expected outcome:** one person has one id on the agent surfaces and the hosting surfaces, and the session list can be filtered by it.
- **Why now:** the absorbed notes have waited since 2026-11-26 and 2026-11-27; m1019's guard and its retirement of the raw-subject match in the dashboard need these fields moved first.
- **Render parity task:** included, against Devin for these cloud-agent surfaces.
