# w33 · m959 — A Blueprint follows its Postgres and Key Value through a rename outside the file

**Worker:** worker33 **Goal:** a Blueprint-managed Postgres or Key Value renamed outside the file stays the Blueprint's: the Blueprint keeps listing it, and the next sync renames it back instead of creating a second, empty, billed copy. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Claims and the plan's resolver find a managed Postgres or Key Value by its id, not its display name — **DONE** | 75m | — |
| [t002](done/t002.md) | A renamed datastore plans an update of its name alone, and the sync renames it back — **DONE** | 60m | t001 |
| [t003](done/t003.md) | While renamed, the Blueprint still lists the datastore under its live name — **DONE** | 30m | t001 |
| [t004](done/t004.md) | Detaching a dropped datastore and the kept-plan estimate use the same lookup — **DONE** | 30m | t001 |
| [t005](done/t005.md) | Replay the definition of done on production — **DONE** | 30m | t002, t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Nine tasks, 315m (5h15m).

## Definition of done

A Blueprint creates a Postgres `db` and a Key Value `cache`; both are then renamed outside the file (REST, GraphQL, MCP or the dashboard):

- The Blueprint's resources still list both, by their `dpg-`/`red-` ids and live names, on REST, GraphQL, MCP and the dashboard.
- The next plan reads an `update` of `name` alone on each existing id, never a `create`; approving it renames both back, and the workspace still has exactly one database and one Key Value.
- With free plans, the plan no longer fails on the one-free-database rule.
- A datastore dropped from the file while renamed is detached by its id.
- Replayed on production in `bex-canary` with disposable free datastores, which are deleted afterwards.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w33` (what a Blueprint manages), item 1, 2026-12-10, re-verified on `origin/main` `d3d1bc4c3e` with a throwaway test on the onboarding harness (`newOnboardingService`): with a `basic-256mb` Postgres and a `starter` Key Value renamed outside the file, the Blueprint's resources read `[]`, the plan reads `create postgres db` and `create key_value cache` with no resource id, and approving it leaves two databases and two Key Values. With free plans the plan fails instead: "this workspace already has a free Postgres database (db-renamed)".
  - Cause: a datastore's ownership claim and the resolver key it by `Spec.Name`, its display name, which the rename verbs change (`blueprint_ownership.go` `claimAndLabel(…, databases.Items[i].Spec.Name, …)`; `resolveBlueprintResourcesFromIR`'s `dbByName`/`keyValueByName`). Services keep a stable resource name, env groups follow their claim by id since w8/382 (`TestASyncRenamesItsEnvGroupBackInsteadOfMintingACopy`), and build sources and env groups report their live names since w36/m950. Datastores have neither.
  - No board item owns it: w36/m950 (done) made adopted resources managed and listed, and w36/m922 covers env-group renames.
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first). Render ([infrastructure-as-code](https://render.com/docs/infrastructure-as-code), read 2026-12-10): changes made outside the file to a Blueprint-managed resource are allowed, but "if any such changes conflict with Blueprint-defined configuration, the next Blueprint sync overwrites them"; and "Do not manage a resource with more than one Blueprint". The [ADR018 row](../../../docs/ADR018/deployment-sources-iac.md) "Blueprint / `render.yaml` IaC".
- **Expected outcome:** renaming a database in the dashboard and syncing later leaves one database with its data, under the declared name.
- **Why now:** today the routine sync after a rename creates an empty, billed database and Key Value beside the real ones, and the app keeps pointing at the old ones; it is the costliest failure in the Blueprint ownership area.
- **Render parity:** included, because the Blueprint's resource list and the plan are read on REST, GraphQL, MCP and the dashboard.

## Unblock record, 2026-12-11

- **Affected:** w33/m959/t005, then t009.
- **Source:** verified evidence. The newest pin on `origin/main` is `chore(deploy): pin platform images to 6cd8f5d7e37c` (`643fd902c8`), and `git merge-base --is-ancestor a7fe075b98 6cd8f5d7e37c` succeeds. Production's `bex-api` (2/2) and `bex-controller-manager` pods run that pin's operator digest `sha256:bfe2c98ae684ca5b82076d65e56a9770bc530b2981fab11fa2787bae2ebef0fe`, and the dashboard runs `sha256:e48730a52ce5c5f766cf343fc40dc787ffcfbe338cdedfba8219b4aa1c8745de`.
- **Remaining gates:** none. The `pin must carry` gate has cleared.
- **Next:** t005 replays the definition of done in `bex-canary` as the QA user. t009 closes the milestone if every surface answers as the definition of done says.

## Production replay (t005, 2026-12-11)

The replay ran on pin `6cd8f5d7e37c` from 01:13Z to 01:18Z, as the QA user in `bex-canary`. REST and GraphQL used a key minted for the run, MCP used `https://api.bex.co/mcp` with the same key, and the dashboard ran in headless Chrome with the QA session (whose locale is Chinese). The Blueprint read its file from `qa/20261211-m959-9e4886` (disposable), a branch of `bex-co/bex` holding one orphan commit (`236aae29f1`) with two files. `render.yaml` declares a free Postgres `qa-20261211-9e4886-db` and a free Key Value `qa-20261211-9e4886-cache`, and `cache-only.yaml` declares the Key Value alone. Before the run the workspace held no Postgres and no Blueprint, and one Starter Key Value from an earlier hunt, which was left alone.

1. **Create.** REST `POST /v1/blueprints` (auto-sync off) created `qa-20261211-9e4886-m959` (`exs-dcdksadurgus73e3jhq0`, disposable) and planned two `create` actions on `free`. Approving it created `dpg-dcdksbea754s73a6ldig` and `red-dcdksbea754s73a6ldjg` (both disposable), which reached `available`. The next plan read `no_changes`.
2. **Rename outside the file.** GraphQL `renameDatabase` renamed the database to `…-db-renamed`, and MCP `update_key_value` renamed the Key Value to `…-cache-renamed`.
3. **Listed while renamed (holds).** REST `GET /v1/blueprints/{id}`, GraphQL `blueprint` and MCP `get_blueprint` listed both by their `dpg-`/`red-` ids under their live names. The dashboard's Resources page listed both live names, linked to `/databases/dpg-…` and `/keyvalue/red-…`.
4. **Plan and approve (holds).** REST `POST /v1/blueprints/{id}/syncs`, GraphQL `planBlueprintSync` and MCP `plan_blueprint` each answered `planned` with no notices. Each plan held two `update` actions on the existing ids, each changing one field, `name`, from the live name to the declared one, and no `create`. With both datastores on `free`, no plan failed on the one-free rule. The dashboard's page for the newest plan named both renames (database `…-db-renamed` → `…-db`, Key Value `…-cache-renamed` → `…-cache`), and its Approve answered `success`. Both datastores then carried their declared names on their original ids. The workspace held one Postgres, and two Key Values: the fixture and the earlier hunt's store. The next plan read `no_changes`.
5. **Dropped while renamed (holds).** REST `PATCH /v1/postgres/{id}` renamed the database to `…-db-kept`, and the dashboard's Key Value name field renamed the Key Value to `…-cache-dash`. The Blueprint listed both under those names. MCP `update_blueprint` moved the Blueprint to `cache-only.yaml` and planned two actions: an `update` of `name` alone on the Key Value, and a `detach` of `dpg-dcdksbea754s73a6ldig` under its live name `…-db-kept`. GraphQL `blueprintSync` and the dashboard's sync page read the same two actions. REST approve answered `success`. The database kept its id and live name and lost its `blueprintId`, and the Key Value was back on its declared name. REST, GraphQL, MCP and the dashboard then listed the Key Value alone, and the next plan read `no_changes`.

**Cleanup.** The Blueprint was disconnected and both datastores were deleted (`204` each). By-id `GET` answered `404` for all three at 01:18Z. The workspace then listed no Blueprint, no Postgres and only the earlier hunt's Key Value, and the cluster held no CR for either fixture. The fixture branch was deleted, the key revoked and the session logged out (the API then answered `401`).
