# w1 · m805 — A deploy started with an API key names the key's creator and the client, as Render's "Deployed via \<client>" does

**Worker:** worker1 **Goal:** a deploy, rollback, environment change or cancel made with an API key names the member who created the key wherever bex names a person for a deploy, and the deploy page says which client sent it ("Deployed via \<client>", "Rolled back via API"), as Render's deploy page and Deploys list do. **Status:** done (2026-12-07; shipped in `15691075f7`, DoD 7 checked on production pin `3709f51a9c45`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Backend: a deploy or a cancel made with an API key stamps the key's creator, not the key's client — **DONE** | 1h | — |
| [t002](done/t002.md) | Backend: a deploy records whether it was opened with an API key, and the client's User-Agent — **DONE** | 1h15m | — |
| [t003](done/t003.md) | GraphQL: `triggerDetails { type userAgent }` under Render's names — **DONE** | 1h | t002 |
| [t004](done/t004.md) | Dashboard: "Deployed via \<client>", "Rolled back via API", and the client in the Deploys list's Trigger column — **DONE** | 1h30m | t001, t003 |
| [t005](done/t005.md) | Verify locally in a real browser, and record ADR018 and the Render artifacts — **DONE** | 1h | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, about 7h25m**.

## Definition of done

1. A deploy opened with a bex API key that has a recorded creator stores the creator's subject in `deploys.triggered_by`. That covers REST, MCP and GraphQL, and a trigger, a rollback, an environment change that deploys, a restart and a build-source fan-out. A cancel asked with one stores the creator in `deploys.canceled_by`, with `canceled_with_api_key` as today. GraphQL `Deploy.triggerDetails.user` and `canceledBy` then answer that member (`usr-` id, email, `avatarDownload`) under w1/m756's rule: null for a scoped key without View workspace members, for a creator who is not a person, and for a key with no recorded creator. Backend tests cover each surface's path, a key with no recorded creator, and a failed creator lookup, where the deploy still opens and names nobody.
2. A deploy opened with an OAuth token (an API key or a personal token) records `triggered_with_api_key` and the request's User-Agent, cleaned as `core.AuditUserAgent` cleans an audit row's. A dashboard session, a deploy hook, a git push and a row no caller opened record neither. Tests against the real database cover each of the four insert paths (`insertDeploy`, `CreateDeferredDeploy`, `CreateRollbackDeploy`, `CreateAwaitingBuildDeploy`), and a deferred deploy keeps both when it is promoted.
3. GraphQL `Deploy.triggerDetails` answers Render's `type` and `userAgent`. `type` is `api` for a deploy, a manual trigger or a rollback opened with an API key, and otherwise the trigger's Render type (the table in t003). `userAgent` is the recorded client for type `api`, else null. Resolver tests cover every stored trigger. REST and MCP deploys are unchanged.
4. The deploy page's Trigger fact reads, for someone else, the avatar and email with the tooltip "Deployed via \<client>" or "Deployed via API", "Rolled back via \<client>" or "Rolled back via API" for an API rollback, and "Manually deployed via Dashboard" or "Rolled back via Dashboard" for a dashboard one. For the viewer it reads "Deployed by you via \<client>", and so on. With nobody named, an API deploy's label is its client when one was recorded. The Deploys list's Trigger column shows the same label, and its byline (w1/220) names the key's creator. Every string is in all eight locales, with a component test for each case.
5. Locally, with no API key created anywhere shared: each changed page's loading frame matches its ready state at 1440 and 390 px in all eight locales, with the pointer on the trigger, on a held read and on a direct load. A long user agent truncates without sideways scroll, and nothing moves when it renders.
6. ADR018 § Avatars and § Deploys, [avatars.md](../../../../docs/render-artifacts/avatars.md) and [deploy-detail-page.md](../../../../docs/render-artifacts/deploy-detail-page.md) say what ships and no longer say "until bex names a key's creator". `cd lego/backend && go test ./...`, `make lint` (from `lego/operator/`), `yarn lint` and `yarn test` pass.
7. Production serves the commits, and the QA user's existing deploys in `bex-canary` read as before. This check is read-only: no API key is created on the QA account or in any shared workspace. An API-key deploy is proven by the tests and the local walk; a production walk that needs a key is a user gate, not part of this milestone.

## What Render does

Read 2026-12-06 from Render's public dashboard bundle (an untrusted copy, fetched with `scripts/lib/render_dashboard_ops.py`'s crawler into a scratchpad, grepped, never executed). Chunk hashes change with every deploy, so find the code by these strings.

- **Its trigger kinds** (`artifact-image-ref-*.js`): `triggerDetails.type` `api` becomes `{kind: "api", userAgent, targetDeployId: rollbackTargetDeployID, user}`; `manual`, `rollback` and `env_updated` carry `user` too. The type's values (`git-*.js`) are `api`, `deploy_key`, `env_updated`, `first_build`, `iac`, `manual`, `new_commit`, `other`, `resumed`, `rollback`, `system` and `updated_property`.
- **The deploy page's Trigger fact** (`DeployDetailsHeader-*.js`):
  - The action is "rolled back" when the kind has a `targetDeployId` (an `api` rollback included), "manually deployed" for `manual`, "environment updated" for `env-update`, else "deployed".
  - The channel is "via Dashboard" for `manual` and `rollback`, `` `via ${userAgent ?? "API"}` `` for `api`, and none otherwise.
  - Someone else's trigger is the avatar and email with a tooltip of "\<Action> \<channel>" (capitalized); the viewer's reads "\<Action> by you \<channel>"; with no user it shows the trigger label.
- **The trigger label** (`helpers-*.js`): `api` reads `userAgent ?? "API"`, `manual` "Manual", `rollback` "Rollback" and so on. The Deploys list row (`index-*.js`) shows it in its Trigger column and names the user in its byline (helper `r`: `manual`, `api`, `rollback`, `env-update`). The list's search reads it (`__search__triggerLabel`, `LiveDuration-*.js`).
- **The reads:** the deploy page's query (`useDeployDetails-*.js`) and the Deploys list's (`LiveDuration-*.js`) both ask `triggerDetails { type … rollbackTargetDeployID … userAgent … user { id email avatarDownload { url } } }`.
- **A cancel** (`CancelReasonText-*.js`, kind `api`): "Canceled by", the user, then "via API" (w1/m762 built it; bex's key cancel names nobody yet).
- **The events feed** (`events-loaded-tracking-*.js`, `FailureReasonFragment-*.js`): a `BuildDeployTrigger` with `withApiKey` reads "Triggered via \<userAgent | API>". This is out of scope here; t006 files it.
- **Not visible from the bundle:** what Render's server stores in `userAgent`. Render's API keys belong to a user, so every API trigger names one.

## bex today

Verified 2026-12-06 on main `09f6ddd409`.

- **Who is stamped.** Each deploy-opening path stamps `core.SubjectFrom(ctx)`, which for an API key is the key's OAuth client id: `lego/backend/internal/deploys/service.go:1097` (trigger), `:1629` (deferred rollback), `rollback_config.go:240,242` (rollback, restart), `restart_wait.go:188`, `build_sources.go:250`, `lego/backend/internal/secrets/batch.go:589` (environment change) and `lego/backend/internal/rollout/rollout.go:433` (settings and environment rollouts). `cancelerFrom` (`deploys/service.go:1471`) stamps the same for a cancel. `withPeople` (`deploys/trigger_user.go:52`) resolves only a person's subject, so an API key's deploy and cancel name nobody.
- **How bex finds a key's creator.** `core.Base.KeyCreator` (`lego/backend/internal/core/keyrole.go:132`) reads the cached creator lookup (`twofactor.Gate`), which the key ceiling already reads on every API key request. `core.RateLimitUser` (`core/ratelimit.go:303`) and `workspaces.planCallerSubject` (`workspaces/service.go:1582`) already act as the creator. `coretest.KeyCreators` fakes it in tests.
- **What a deploy records.** `deploys` has no user agent and no API-key flag (`deployColumns`, `lego/backend/internal/store/store.go:3930`); the latest migration is `0373`. The request's User-Agent reaches every handler through `core.RequestOrigin` (`api/httpmetrics.go:604-612`), and `core.AuditUserAgent` (`core/audit.go:231-252`) is how an audit row bounds it (valid UTF-8, no control characters, at most 512 bytes). The store already reads per-deploy facts from the context (`BuildDeployScopeFrom`, `FreePlanTransition`, `BlueprintSyncOf`) and `CreateApp` reads `core.SubjectFrom(ctx)` (`store.go:1557`).
- **GraphQL.** `DeployTriggerDetails` has only `user` (`deploys/trigger_user.go:92-98`). Its `trigger` and `rollbackOf` are flat on `Deploy`, and the schema snapshot is `lego/backend/internal/api/testdata/schema.graphql:1629`.
- **The dashboard.**
  - `deployTriggerActions` (`dashboard/src/features/deploys/lib/deploy-status.ts:253-281`) words the Trigger fact by bex's trigger. A rollback always reads "via Dashboard", and an `api` trigger always "via API".
  - `deployTriggerLabel` (`:284-292`) is the label in the Deploys list's Trigger column (`deploys-list-page.tsx:274`) and the deploy page's fallback (`deploy-trigger.tsx:33-44`).
  - The reads are `deploy.graphql:43-55` and `deploys.graphql:51-62`, mapped by `use-deploy.ts:236` and `use-deploys.ts:96`.
  - The fact's value wraps (`DEPLOY_FACT_VALUE_CLASS`, `deploy-page-layout.ts:45`); the list's Trigger cell truncates with a `title`.
- **What a key's creator would change elsewhere.** The events feed reads the same `triggered_by` (`store/events.go:381,436,868`) as `deploy_started`'s `trigger.user` and `triggeredByUser`, and account offboarding anonymizes it (`store/accounts.go:452`). Both follow the creator once it is stamped.

## Decisions (2026-12-06, `/loopx w1` triage)

The note asked to decide first whether naming a key's creator is right. The user had not answered, and the choice is not needed to reach Render's behavior, so the parity-sufficient choice is taken here ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)). D1 is recorded in ADR018 § Avatars as of this filing; t005 records what ships.

- **D1. Name the key's creator.** Render's API keys belong to a user, and its deploy page, Deploys list and Notices name that user for an API trigger. A bex key is minted by a member, carries that member's created-by stamp and is capped at that member's role (w9-routine/m481), so the member is the person behind it. The existing rule still applies: a scoped key reads the person only with View workspace members (`withPeople`), and only a subject with an email is named. A key with no recorded creator, or one a key minted, names nobody.
- **D2. Stamp at write time.** The creator's subject goes in `triggered_by` and `canceled_by` when the deploy opens or is canceled, through one `core` helper beside `KeyCreator` (the subject of a session or delegated token, an attributed key's creator, else the caller's own subject; a failed lookup never fails the deploy). The deploy then keeps its person after the key is revoked, as Render's history does, and offboarding's anonymization covers it. The alternative was resolving at read time, which would name older deploys too but forget the person once the key is deleted. So deploys made with a key before this ships keep naming nobody, with no backfill.
- **D3. "Via API" follows the credential, not the transport.** A deploy opened with an OAuth token (an API key or a personal token, `Method == core.MethodOAuth2`, the rule `cancelerFrom` uses for `canceledWithApiKey`) is an API deploy; a dashboard session is not. GraphQL serves it as Render's `triggerDetails.type` `api`, including a rollback or a GraphQL `triggerDeploy` made with a key. REST's `trigger` is unchanged.
- **D4. The client is the User-Agent as sent.** It is cleaned and bounded by `core.AuditUserAgent`, and recorded only for an API deploy, never for a dashboard session's browser.
- **D5. The label.** With nobody named, and in the Deploys list's Trigger column, an API deploy with a recorded client shows the client, as Render's `userAgent ?? "API"` label does. Without one, it keeps bex's label for its trigger ("API Deploy", or "Rollback to \<deploy>").

## Identity and privacy

- A deploy names a key's creator only where the viewer may already read members' emails (w1/m756's rule), and never someone outside the workspace.
- The user agent is shown to everyone who can read the deploy, as Render's is. It names a client, not a person, so it stays under View deploys. t003 records this beside the person fields' rule in `lego/backend/internal/api/key_permission_ops.go`.

## Safety

Never create a bex API key on the QA account or in any shared workspace, and never create a Render API key. Prove API deploys with backend tests (the real-database suite) and a local stack. The workstream's `dev-1` may belong to another session; when it does, walk the dashboard from `vite dev` against a scratchpad stub of the GraphQL reads, as w1/220 did, and say so. A production check that needs a key is a user gate.

## Source + Goal linkage

- **Source:** inbox note [w1/221](../../done/221.md), found by w1/m756 t008 (2026-12-03), promoted 2026-12-06 by `/loopx w1`.
- **Goal linkage:** Render parity, the top product principle ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first)); ADR018 § Avatars and § Deploys.
- **Expected outcome:** an API key's deploys, rollbacks and cancels say who is behind them and which client sent them, on the deploy page, its Notices, the Deploys list and the events feed.
- **Why now:** w1/m756, w1/m762 and w1/220 built every site that names a person for a deploy. An API key is the one trigger they all leave blank, and ADR018, avatars.md and deploy-detail-page.md each point here for it.
- **Render parity task included:** the milestone changes GraphQL and the dashboard. t006 checks REST and MCP stay as Render's, and files the events feed's "Triggered via \<client>".

## Parked (2026-12-06)

- **Shipped:** t001–t008 in `15691075f7`. DoD 1–6 hold there: the backend and dashboard tests, the mutation spot checks (t008), the local walk on the offline stub in eight languages at 1440 and 390 px (t005) and the four docs. `cd lego/backend && go test ./...` against real dependencies, `make lint`, `yarn lint` and `yarn test` passed in the gate.
- **Left:** DoD 7 and t009. Once production's pin carries `15691075f7`, sign in as the QA user (`bash scripts/qa-login.sh`), open the deploy pages and the Deploys list of the QA user's existing services in `bex-canary`, and confirm their Trigger facts, bylines and Trigger column read as before (a dashboard deploy still reads "Manually deployed via Dashboard", a push its label). This is read-only: create no API key anywhere shared. A production deploy made with a key is a user gate, not part of this milestone. Log out and confirm a 401, then run t009.

## Unblocked (2026-12-07, `/loopx w1`)

- **Finding (verified evidence):** production's pin `3709f51a9c45` (`f8756baf95`, the newest `chore(deploy): pin platform images to …` on `origin/main`) carries `15691075f7` (`git merge-base --is-ancestor 15691075f7 3709f51a9c45` holds). The deploy run for `3709f51a9c45` (Actions run 47732959538) succeeded, its "roll bex onto the freshly-pushed image" and "roll dashboard onto the freshly-pushed image" steps included.
- **The served dashboard is the pinned image.** The pinned dashboard image (`bex-dashboard@sha256:a427e93b…`, whose build provenance names `3709f51a9c45`) holds every asset `dashboard.bex.co`'s sign-in page names, and the entry chunk and two locale chunks served from `/_assets/` are byte for byte the image's (SHA-256). The served entry chunk carries "Deployed by you via {client}".
- **Gate left:** none. Next: DoD 7's read-only check, then t009.

## Closed (2026-12-07)

DoD 7, read-only, as the QA user in `bex-canary` at 1440 px in English (the Deploys list at 390 px too), on production pin `3709f51a9c45`:

- GraphQL answered `triggerDetails.type` for all 12 existing deploys of the workspace's 3 services, and `userAgent` was null for each: 1 `api` with nobody named, 4 `api` by the QA user, 1 `manual` by the QA user, 2 `config_change`, 1 `restart` and 3 `create`. The old rules (before `15691075f7`) and the new ones give the same words for every one of them.
- **The deploy page.** 11 deploy pages, every kind above (the fourth `api` deploy by the QA user was read in its list only), read their Trigger fact as before: "Manually deployed by you via Dashboard" (`dep-dbth5tp31crs73ajgof0`), "Deployed by you via API" (`dep-dbs1qn7nl79c73bm6erg` and two more), "API Deploy" (`dep-dc64378leehs73a0jk50`), "Config Change", "Restart" and "First Deploy", each with no avatar and no cut line, and no sideways scroll.
- **The Deploys list.** Each service's list (8, 3 and 1 rows) showed the old Trigger label in the Trigger column at 1440 px and on the folded line at 390 px, "by you" as the byline of each row the QA user triggered and no byline where nobody did, with no sideways scroll.
- **Nothing written.** The walk aborted every mutation and every non-GET request to bex-api and auth, and none was attempted. `bex-canary` held 3 API keys before and after, and no API key was created anywhere. The QA session was logged out, and the old cookie then got 401 from Kratos and bex-api.
- A production deploy made with an API key stays a user gate, outside this milestone (DoD 7); the tests and t005's local walk prove it.
