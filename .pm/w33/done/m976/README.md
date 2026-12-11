# w33 · m976 — Blueprint values stay with the callers who may read them

**Worker:** worker33 **Goal:** a caller who may not read env values learns nothing about one from validate or plan and gets no manifest from a Blueprint write, and apply wires an existing datastore's credentials only for a caller who may read them. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Blueprint create, update and sync return the manifest only to callers who may read it — **DONE** | 30m | — |
| [t002](done/t002.md) | Validate and plan never compare a guessed env literal with a stored one for a caller who cannot read it — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | A protected environment's env-group values plan as withheld for a non-Admin — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Apply wires an existing database's or Key Value's connection only for a caller who may read it — **DONE** | 2h | — |
| [t005](done/t005.md) | ADR024 and the operation map say what apply needs — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Live check on production — **DONE** | 30m | t003, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 40m | t007 |
| [t011](done/t011.md) | Live check that a refused sync keeps the stored file — **DONE** | 20m | t009 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009, t011 |

11 tasks, 440m (7h20m).

## Definition of done

1. For a caller who may not read env values, REST `POST /v1/blueprints/validate`, GraphQL `validateBlueprint` and MCP `validate_bex_yml` (and the sync plan views) give the same answer whether a file's `value:` matches the stored one or not; a caller who may read sees the exact diff as today.
2. A non-Admin's plan shows a protected environment's env-group values as withheld.
3. Blueprint create, update and sync answer `manifest: ""` to every caller `canReadManifest` refuses, on every surface.
4. An interactive apply referencing a database or Key Value the Blueprint does not own refuses, before its first write, a caller without the credentials permission, and a non-Admin for one in a protected environment; owned datastores and Git-triggered auto-sync are unchanged.
5. ADR024 records what apply needs, and t006's production check is recorded.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w33`, item 3, 2026-12-10, re-verified by an independent read of origin/main `ce86b8fc05` and against Render's role table, API-key tables and pinned OpenAPI before filing. Absorbs w34-routine/219, 255 and 346 (`/qa-find-bugs-mcp w31`, 2026-11-28 to 12-02): [source-219.md](source-219.md), [source-255.md](source-255.md), [source-346.md](source-346.md).
- **Severity, as verified:** not blockers. 219 is the one human roles reach (one bit per exact guess); 255 and 346 matter for scoped keys and `bex.write`-only tokens. 346's `fromGroup` and `envVarKey` halves were fixed by `c08ea40ade` and `178f4e2e2a`; 219's protected-service case is moot because a Developer can already read that manifest (t002's out of scope).
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): Render's Contributor, Viewer and Billing roles cannot view env vars, a Developer cannot view a protected environment's connection strings, and Render's key tables put datastore credentials in rows of their own; bex's Blueprint planner and apply have to keep those lines. Roadmap V0 item 7.
- **Expected outcome:** a Viewer or a narrowly scoped key learns nothing about a secret from validate, gets no manifest from a write, and cannot wire a database's credentials into a service it can read.
- **Why now:** w36/m950–m953 just reworked the planner (validate refuses what apply refuses, `075228218f`; the plan lists every env write, `9531f00507`), and Blueprints are w33's own area (m804, m960): fix the read gates while that code is fresh.
- **Render parity:** included (t007): validate, plan, apply and the Blueprint views change on REST, GraphQL and MCP.

## Parked 2026-12-11

t001–t005 shipped in `d78ccf58f0` (gates and real-DB backend suite green). Production does not carry it yet, so t006 (the `bex-canary` check) waits on the pin; `/loopx` resumes the item once the newest platform pin contains `d78ccf58f0`. One deviation from t004's steps: validate does not run the datastore credentials check, as it does not run `fromGroup`'s (validate is a `can_view` verb, and the file a push auto-syncs applies without the check); [ADR024](../../../../docs/ADR024-members.md) records it, and t007 weighs it against Render.

## Unblocked 2026-12-11

- **Affected:** t006–t010. **Source:** verified evidence. The newest `chore(deploy): pin platform images to d78ccf58f0d6` (`f9e7562b1b`) is the commit the gate names (`git merge-base --is-ancestor d78ccf58f0 d78ccf58f0d6` holds), and both `bex-api` pods run that pin's `bex-operator` digest (`sha256:adc568b5…`, as `deploy/gitops/base/bex.yaml` at the pin names it). The gate cleared by itself; no decision was needed.
- **Next:** t006's production check, then t007–t010.

## Production check 2026-12-11 (t006)

Pin `d78ccf58f0d6`, workspace `bex-canary`, the QA user (`scripts/qa-login.sh`). Two run-minted keys: an All-permissions control (`qa-20261211-m976-all`) and `qa-20261211-m976-apply`, holding the eight Blueprint apply writes (`blueprints: read_write` and the rest, `services_env: write`) and no read of a value or a credential. Fixtures, each deleted afterwards: Blueprints `qa-20261211-m976-bp` (REST create) and `qa-20261211-m976-bp2` (GraphQL create), both from `examples/retained-env/render.yaml` of this repository with `existingResources: create_new`, each making one free image service (`retained-env-<suffix>`, holding the file's literal `MESSAGE`); a `basic_256mb` Postgres `qa-20261211-m976-pg` (the workspace's free slot was taken by another run's database); and the control key's service `qa-20261211-m976-reader`.

1. **Validate (DoD 1).** With the apply key, a file naming the service with `MESSAGE: hello from the manifest` (right) and with `MESSAGE: wrong guess` gave byte-identical plans on REST `POST /v1/blueprints/validate`, GraphQL `validateBlueprint` and MCP `validate_bex_yml`: `update`, `changedFields: [envVars]`, "may change environment variables CLICKME, EXTRA, KEEPME, MESSAGE, WHOAMI_PORT_NUMBER (this plan cannot read their values)". The All key got `noop` for the right guess and `update` on `envVars` for the wrong one, on all three.
2. **Manifest (DoD 3).** The apply key got `manifest: ""` from REST `POST /v1/blueprints` and GraphQL `createBlueprint`, REST `PATCH /v1/blueprints/{id}` and GraphQL `updateBlueprint`, and REST, GraphQL and MCP sync; MCP `update_blueprint` answered Render's object, which has no manifest. `GET` gave the All key the stored file (1006 bytes) and the apply key `""`.
3. **Apply (DoD 4).** A file whose new service wires `fromDatabase: qa-20261211-m976-pg` was refused for the apply key on REST `POST /v1/blueprints/deploy` (403 `forbidden`, `params.required: ["postgres.credentials.view"]`), MCP `deploy` (`api_key_permission_denied: … View connection strings and credentials`), REST `POST /v1/blueprints/{id}/sync` with it as `bexYaml` (403, the same body), GraphQL `syncBlueprint` (`api_key_permission_denied`, `required: ["postgres.credentials.view"]`) and MCP `sync_blueprint` (the MCP refusal). No service of that name existed afterwards. REST validate of the same file answered `valid: true` (validate does not ask, ADR024). The All key's REST deploy of it answered 200, and the service's `DB_URL` held a `postgresql` URL.
4. **Found: a refused sync staged its file.** After the three refused syncs, the Blueprint's stored manifest was the refused file and it listed no resources (its service was untouched), with three `error` syncs. The check ran in the apply, after `prepareSyncManifest` had staged the file, where a one-step create asks before admission. Fixed in `1d960fadfe`: the sync's preflight now asks before it stages, so a refused sync keeps the stored file and is listed as an error naming the permission, as a refused billing check is. t011 re-checks it on production.
5. **Cleanup.** Both Blueprints disconnected (204), the three services and the database deleted (204; each `GET` then 404), both keys revoked (204; the All key then answered 401) and the session logged out.

## Render parity 2026-12-11 (t007)

- **Surfaces answer alike.** Each check above gave the same answer on REST, GraphQL and MCP, in each surface's usual shape for a key-grant refusal (REST 403 `forbidden` with `params.required`, GraphQL `api_key_permission_denied` with `extensions.required`, MCP `isError` with `api_key_permission_denied: …`). GraphQL's `changedFields` carries its empty `from`/`to`, as it does for every plan.
- **Validate.** Render's `POST /blueprints/validate` (pinned `validate-blueprint`) answers `valid`, `errors` and the names of the resources it would create, and checks "the syntax and structure of the Blueprint". bex's per-action plan is its own, so masking a literal's comparison costs no parity (bex ahead), and validate not asking for credentials matches Render's, whose validate checks only the file.
- **Protected-environment manifest (t002's question).** Render has no manifest field, but its sync and Resources pages fetch and show the Blueprint file with its errors (`blueprintContents`, [blueprint-pages.md](../../../../docs/render-artifacts/blueprint-pages.md)), and its protected-environment rule keeps to Admins the secrets set on resources, not the file. So a Developer reading a protected environment's Blueprint manifest matches Render; nothing to file.
- **ADR018.** The Blueprint row of [deployment-sources-iac.md](../../../../docs/ADR018/deployment-sources-iac.md) records the masked plan as bex ahead, the manifest gate, the apply's credential reads and this check.

## Simplify and test coverage 2026-12-11 (t008, t009)

- `/simplify` over `d78ccf58f0` and the fix: `GroupWritesOwed` returns `requireGroupAdmin`'s refusal as it is (it unwraps to `core.ErrForbidden`, which the plan checks with `errors.Is`). The service and build-source masking blocks stay apart: a shared helper would take five parameters for two six-line call sites.
- Each DoD item is pinned by a test that fails without its change: 1 `TestBlueprintPlanOfAGuessedLiteralTellsANonReaderNothing` and `TestBlueprintValidateTellsANonReaderNothingAboutAGuessAcrossSurfaces`; 2 `TestGroupWritesOwedWithholdsAProtectedGroupFromANonAdmin`; 3 `TestBlueprintWritesAnswerTheManifestOnlyToItsReaders` and `TestBlueprintWritesWithholdTheManifestAcrossSurfaces`; 4 `TestBlueprintApplyWiresAnUnmanagedDatastoreOnlyForItsReaders`, `TestBlueprintSyncKeepsWiringTheDatabaseItManages`, `TestBlueprintApplyWiresAnUnmanagedDatastoreOnlyWithItsCredentialGrant` (now also checking the stored file after the refused syncs) and the new `TestARefusedDatastoreWiringLeavesTheStoredManifest`. Mutation spot-checks: dropping the protected-group check fails the second, dropping the service masking fails the first two, and dropping the new preflight call fails both stored-file checks.

## Parked again 2026-12-11

t001–t009 are done; `1d960fadfe` makes a refused sync keep the Blueprint's stored file, which production does not carry yet. `/loopx` resumes the item once the newest platform pin contains it: run t011 (its file has the steps), record it here, then t010.

## Unblocked again 2026-12-11

- **Affected:** t011, t010. **Source:** verified evidence. The newest `chore(deploy): pin platform images to e1dcd4c3be0e` (`609df743a8`) carries the commit the gate names (`git merge-base --is-ancestor 1d960fadfe e1dcd4c3be0e` holds), and both `bex-api` pods run that pin's `bex-operator` digest (`sha256:e5ded6e4…`, as `deploy/gitops/base/bex.yaml` at the pin names it). The gate cleared by itself; no decision was needed.
- **Next:** t011's production check in `bex-canary`, then t010.

## Production check 2026-12-11 (t011)

Pin `e1dcd4c3be0e`, workspace `bex-canary`, the QA user (`scripts/qa-login.sh`). Two run-minted keys: an All-permissions control (`qa-20261211-m976b-all`) and `qa-20261211-m976b-apply`, holding the eight Blueprint apply writes (`blueprints`, `services`, `postgres`, `key_value`, `env_groups` and `projects` at `read_write`, `services_env` and `env_group_values` at `write`) and no credential or value read. Fixtures, each deleted afterwards: a free Postgres `qa-20261211-m976b-pg` (disposable) and the Blueprint `qa-20261211-m976b-bp` (disposable), created with the All key from `examples/retained-env/render.yaml` of this repository with `existingResources: create_new` and approved, which made one free image service `retained-env-<suffix>` (disposable). Before the syncs, the Blueprint's stored manifest was the repository file (1006 bytes), its resources listed that service and its syncs held the one `success`.

1. **Refused (DoD 4).** The apply key sent the retained-env file plus a new service whose `DB_URL` is `fromDatabase: qa-20261211-m976b-pg` as the sync's `bexYaml`: REST `POST /v1/blueprints/{id}/sync` answered 403 `api_key_permission_denied` with `params.required: ["postgres.credentials.view"]`, GraphQL `syncBlueprint` `api_key_permission_denied` with `extensions.required: ["postgres.credentials.view"]`, and MCP `sync_blueprint` `isError` with `api_key_permission_denied: … View connection strings and credentials`.
2. **Kept.** The All key's `GET /v1/blueprints/{id}` then answered the same manifest, byte for byte the repository file, and the same `resources` (the one service); `GET …/syncs` listed the three refusals as `error` syncs whose `errorMessage` names "View connection strings and credentials", above the first `success`; and no service of the refused file's new name existed. The finding of t006 item 4 is fixed on production.
3. **Cleanup.** The Blueprint disconnected, the service and the database deleted (each 204, then 404 on `GET`), both keys revoked (204; the All key then answered 401) and the session logged out.

