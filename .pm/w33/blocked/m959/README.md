# w33 · m959 — A Blueprint follows its Postgres and Key Value through a rename outside the file

**Worker:** worker33 **Goal:** a Blueprint-managed Postgres or Key Value renamed outside the file stays the Blueprint's: the Blueprint keeps listing it, and the next sync renames it back instead of creating a second, empty, billed copy. **Status:** blocked (t001–t004, t006–t008 done in `a7fe075b98`; t005 replays the definition of done on production once its pin carries that commit)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Claims and the plan's resolver find a managed Postgres or Key Value by its id, not its display name — **DONE** | 75m | — |
| [t002](done/t002.md) | A renamed datastore plans an update of its name alone, and the sync renames it back — **DONE** | 60m | t001 |
| [t003](done/t003.md) | While renamed, the Blueprint still lists the datastore under its live name — **DONE** | 30m | t001 |
| [t004](done/t004.md) | Detaching a dropped datastore and the kept-plan estimate use the same lookup — **DONE** | 30m | t001 |
| [t005](t005.md) | Replay the definition of done on production | 30m | t002, t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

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
