# w37 · m948 — Every audit-log actor is a person's `usr-` id, whichever key reads it

**Worker:** worker37 **Goal:** A row a person caused names them by their `usr-` id on the REST and GraphQL audit logs and in the events built from audit rows, whatever the reading key may see. Only the email depends on the key's member permission. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The REST and GraphQL audit logs resolve a person's OAuth rows to `usr-` whether or not the key may read emails](done/t001.md) — **DONE** | 45m | — |
| t002 | [GraphQL `AuditLog.actor` answers the public id](done/t002.md) — **DONE** | 30m | — |
| t003 | [Events built from audit rows name an API key's creator, as deploys do](done/t003.md) — **DONE** | 60m | — |
| t004 | [Live check on dev-37](done/t004.md) — **DONE** | 30m | t001, t002, t003 |
| t005 | [Render parity](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Simplify](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 40m | t005 |
| t008 | [Closeout](done/t008.md) — **DONE** | 15m | t007 |

## Definition of done

1. On `dev-37`, an API key with only `audit_logs: read` reads every row a person caused through their own OAuth token with `actor.id` (REST) and `actorId` (GraphQL) set to that person's `usr-` id, and no email. An all-permissions key reads the same ids, with emails. Neither key gets a raw identity UUID or a `deleted:own-` marker anywhere in REST `actor` or GraphQL `actor`/`actorId`.
2. For a service suspended and restarted with an API key, `GET /v1/services/{id}/events`, GraphQL `serviceEvents` and MCP `list_events` name the key's creator as the `user`, as a deploy that key triggered already does (w1/m805). Rows recorded before w1/m805 resolve the same way.
3. ADR020 states the rule for events built from audit rows; `go test ./...` passes in `lego/backend` and `yarn lint && yarn test` in `dashboard/`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w37` (the workspace audit log), 2026-12-10, item 2, verified against `origin/main@933fe620c7` the same day. Absorbs [w34-routine/456](../../../w34-routine/done/456.md) and [w34-routine/266](../../../w34-routine/done/266.md), and what is left of [w34-routine/142](../../../w34-routine/done/142.md) after its 2026-12-08 scope note. Each carries a 2026-12-10 scope note.
- **Verified in code:** `audit.Service.resolveActors` decides that an OAuth row is a person's from the email lookup (`lego/backend/internal/audit/rest.go:324-334`). That lookup runs only when the reading key may view workspace members (`:326`, since `ccdb3a46ff`), so for an `audit_logs: read` key `actorID()` falls back to the raw subject (`:270`). GraphQL `actor` returns `e.Caller` (`audit/graphql.go:63`). `events.Service.resolveUsers` (`events/service.go:1299-1326`) resolves no API key to its creator, while `core.Base.KeyCreator` (`core/keyrole.go:132`) and `ActingSubject` (`:154`) do this for deploys.
- **Production evidence:** w34-routine/456: with an `audit_logs: read`-only key, 53 of a first-party workspace's first 100 rows read a raw identity UUID as `actor.id`, while an all-permissions key read `usr-` ids for the same rows.
- **Render:** The pinned OpenAPI's `auditLogActor.id` is a user id (example `usr-123456789`), and Render's event details carry `user {id, email}`, "User who triggered the action". A Render API key belongs to a person. [render.com/docs/audit-logs](https://render.com/docs/audit-logs) (read 2026-12-10) names an actor by "the email address of the existing Render user" or a deleted user's id.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR020](../../../../docs/ADR020-identifiers.md) (one public `usr-` id per person across whoami, members, audit logs and events); the Audit logs row of [ADR018](../../../../docs/ADR018/identity-workspaces-account.md) (w9-routine/130).
- **Expected outcome:** A compliance export run with the narrowest key that can read the log names every person by the same id the members list uses. A key-made suspend or restart in the events feed names the person who made the key.
- **Why now:** `ccdb3a46ff` (#351, 2026-12-03) withheld emails from keys without member permission, and with them the check that a token's subject is a person. The regression is a week old and live on production.
- **Render parity:** Included: the REST and GraphQL audit logs, the dashboard's Audit Log table and CSV export, and events on REST, GraphQL and MCP.

## Outcome

- **2026-12-10, `7ae4909851`:** `audit.Service.resolveActors` reads the identities whatever the reading key may see and fills emails only under View workspace members, so REST `actor.id` and GraphQL `actorId` name a person's OAuth rows by their `usr-` id for an `audit_logs: read` key. GraphQL `actor` answers what `actorId` does. `events.Service.namePeople` names an API key's creator through `core.KeyCreatorSubjects` for events built from audit rows and for deploys recorded before w1/m805, on REST, GraphQL and MCP, and names nobody for a subject that is no person. The tests are `TestEveryKeyReadsPeopleByTheirUsrID`, `TestKeyMadeEventsNameTheKeyCreator`, `TestKeyMadeEventsKeepTheirSubjectsWhenUserIDsFail`, `TestKeyCreatorSubjectsNamesEachAttributedKeyOnce` and the updated `TestAuditSurfaceParity`. Definition of done item 3 holds: ADR020 states the rule for events built from audit rows, and `go test ./...` passes in `lego/backend`, including the real-Postgres suite in the ship gates. The dashboard is unchanged: it already reads `actorId` first. The deploy page's pre-w1/m805 drift is [w37/011](../011.md).
- **Left:** t004's live check (definition of done items 1 and 2). `dev-37` cannot exist: `scripts/dev-env.sh` takes 1 to 10, and the shipping host has no kind, kubectl or helm. The check therefore runs on production as the QA user once its pin carries `7ae4909851` (t004). Then t008 closes out and closes w34-routine/456, 266 and 142.

## Unblock (2026-12-11, verified finding)

- **Affected:** t004, t008. **Source:** verified evidence, `/loopx w37` worker.
- **Finding:** the gate cleared by itself. The newest pin on `origin/main`, `74e0dd66cd07` (`0e35b5e5bf`), carries `7ae4909851` (`git merge-base --is-ancestor 7ae4909851 74e0dd66cd07` succeeds), and both of production's `bex-api` pods run that pin's image digest (`sha256:ba3c1c47…`).
- **Next:** t004's live check on production as the QA user, then t008 closes out and closes w34-routine/456, 266 and 142. Nothing is needed from the user.

## Live check (t004, 2026-12-11, production pin `74e0dd66cd07`)

On `https://api.bex.co` as the QA user (`usr-d9a5qasbt3bc73fiphn0`) in `bex-canary` (`tea-daif693dqjvc73e7as3g`), through three API keys minted for the run and revoked after it (disposable): `qa-20261211-m948-audit` with only `audit_logs: read`, `qa-20261211-m948-all` with all permissions, and `qa-20261211-m948-ops` (all permissions) for the service actions. Rows other sessions wrote in the same windows are counted, not listed.

- **REST audit log (definition of done 1):** both keys paged `GET /v1/owners/{ownerId}/audit-logs` back through the same 6,000 rows (2026-12-04T01:05Z to 2026-12-11T10:21Z; first pages `rndr-id ad389f8d-90b8-7513` and `a41e0e8b-c734-5421`). The 1,257 rows with `metadata.oauthClientId` (the QA user's own OAuth tokens: CLI logins and curl, 2026-12-04 to 2026-12-11) and the 48 `LogoutEvent` rows of those tokens read `actor.id: usr-d9a5qasbt3bc73fiphn0` with both keys. The `audit_logs: read` key read no email on any row, and the all-permissions key read the QA user's email on every one of them. All 1,383 session rows read the same `usr-` id. The 3,312 rows an API key wrote read the key's client id with both keys, as ADR020 says Render's log names the key. Every row's `actor.id` and `actor.type` matched between the keys, and no row carried the QA user's Kratos identity UUID or a `deleted:` marker anywhere.
- **GraphQL `auditLogs` (definition of done 1):** both keys paged the same 7,000 rows with bex events included (first pages `de79d291-6bf5-5566` and `7d57af47-d307-c34c`). `actor` equalled `actorId` on every row. The 1,075 `oauth2` rows of the QA user's own tokens (634 of them in the REST window above) read `usr-d9a5qasbt3bc73fiphn0` on both, with `actorEmail` null for the first key and set for the second. The 1,256 session and 20 `ssh` rows read the same id, the 4,647 API-key rows read the key's client id, and no row carried the identity UUID or a `deleted:` marker.
- **Events of a key-made suspend, resume and restart (definition of done 2):** the ops key created `qa-20261211-m948-svc` (`srv-dcdsuibigkoc73cbdv0g`, image `traefik/whoami`, free plan, (disposable); `45510cae-68e7-606c`), then suspended (`14be09b3-02e6-0128`), resumed (`7ed9bc48-1299-96ed`) and restarted it (`d345d887-faf3-fe42`). The audit log names the key's client id on the `SuspendServiceEvent`, `ResumeServiceEvent` and `deploys.Restart` rows, so the events name its creator at read time. REST `GET /v1/services/{id}/events` (`eabde417-f98c-bf41`) and MCP `list_events` (`73b9d5f6-0990-e8ee`) read `suspendedByUser` and `resumedByUser` as `{id: usr-d9a5qasbt3bc73fiphn0, email}` and `server_restarted` `triggeredByUser: usr-d9a5qasbt3bc73fiphn0`. GraphQL `serviceEvents` (`9d5b8d6b-ad23-1868`) read the same ids, with `user {id}` on the restart too. Both `deploy_started` events name the same id in `trigger.user` (REST, MCP) and `triggeredByUser`.
- **Older rows:** none that the check could read exists. No live API key in `bex-canary`, `bex` or `tian-personal` suspended, resumed or restarted a service before 2026-12-09, or opened a deploy (read-only queries of `audit_events` and `deploys` on `bex-db`). No key-made suspend, resume or restart in `bex-canary` before 2026-12-09 touched a service that still exists. `hello-go`'s two API deploys from before w1/m805 read as ADR020 says: `dep-dbs1qn7nl79c73bm6erg` (2026-11-14), which the QA user opened themselves, names their `usr-` id. `dep-dc64378leehs73a0jk50` (2026-11-29) was opened by a key since revoked and names nobody. `TestKeyMadeEventsNameTheKeyCreator` covers a live key's pre-w1/m805 deploy row, and it passes on `main` at `2f06c59e41` with `TestEveryKeyReadsPeopleByTheirUsrID`, `TestKeyMadeEventsKeepTheirSubjectsWhenUserIDsFail`, `TestKeyCreatorSubjectsNamesEachAttributedKeyOnce` and `TestAuditSurfaceParity`.
- **Cleanup:** the service is deleted (`f53f524a-9d80-4ff9`; REST `404` afterwards, no App CR left in `bex-canary`'s namespace), the three keys are revoked, and the QA session is logged out and its jar removed.
