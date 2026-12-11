# w33 · m976 — Blueprint values stay with the callers who may read them

**Worker:** worker33 **Goal:** a caller who may not read env values learns nothing about one from validate or plan and gets no manifest from a Blueprint write, and apply wires an existing datastore's credentials only for a caller who may read them. **Status:** blocked (t001–t005 done in `d78ccf58f0`; t006 waits for production to carry it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Blueprint create, update and sync return the manifest only to callers who may read it — **DONE** | 30m | — |
| [t002](done/t002.md) | Validate and plan never compare a guessed env literal with a stored one for a caller who cannot read it — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | A protected environment's env-group values plan as withheld for a non-Admin — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Apply wires an existing database's or Key Value's connection only for a caller who may read it — **DONE** | 2h | — |
| [t005](done/t005.md) | ADR024 and the operation map say what apply needs — **DONE** | 20m | t004 |
| [t006](t006.md) | Live check on production | 30m | t003, t005 |
| [t007](t007.md) | Render parity | 30m | t006 |
| [t008](t008.md) | Simplify | 20m | t007 |
| [t009](t009.md) | Test coverage | 40m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

10 tasks, 420m (7h00m).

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
