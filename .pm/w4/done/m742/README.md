# w4 · m742 — A Blueprint's `fromService` reads an existing service outside the file for `port`, `hostport` and `envVarKey`, as Render's does

**Worker:** worker4 **Goal:** a `render.yaml` that references a workspace service it does not declare, for any `fromService` property or `envVarKey`, validates, plans and syncs with the live service's value, and an in-file `envVarKey` copy of a sibling's derived value resolves. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record Render's rule and correct the CLI checklist | 20m | — — **DONE** |
| [t002](done/t002.md) | `port` and `hostport` resolve against an existing service | 1h15m | t001 — **DONE** |
| [t003](done/t003.md) | `envVarKey` copies from an existing service, with credential checks | 1h30m | t001 — **DONE** |
| [t004](done/t004.md) | An in-file `envVarKey` copies a sibling's derived value | 1h | t003 — **DONE** |
| [t005](done/t005.md) | Validate and plan probes; amend ADR049 and ADR018 | 30m | t002, t004 — **DONE** |
| [t006](done/t006.md) | Render parity | 20m | t005 — **DONE** |
| [t007](done/t007.md) | Simplify | 15m | t006 — **DONE** |
| [t008](done/t008.md) | Test coverage | 30m | t006, t007 — **DONE** |
| [t009](done/t009.md) | Closeout | 10m | t008 — **DONE** |

Total: **9 tasks, about 5h50m**.

## Definition of done

A Blueprint with `fromService: {type: pserv, name: <an existing service not in the file>, property: hostport}`, the same with `property: port`, and `fromService: {type: web, name: <existing>, envVarKey: SOME_KEY}` passes validate, plan and sync on REST, GraphQL and MCP and with the unmodified Render CLI's `blueprints validate`; the resolved values equal the live service's port, `host:port` and variable. A caller who cannot read that service's values is refused. An in-file `envVarKey` copy of a sibling variable that comes from `fromDatabase`, `fromService` or a linked group resolves instead of answering "no such plainly-defined variable".

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4`, 2026-12-01 (the aspect: environment variables, secret files and environment groups, as Render's docs and its dashboard bundle `index-cUtRrPdm.js` read on 2026-12-01 describe). Three parallel research agents compared each claim with the code; every quote, bundle snippet and `file:line` below was re-checked by hand at `origin/main` `79274c81dc` before filing, and the board (with `done/` and `blocked/`) was searched for an owner. Filed by `/pm` on the user's request.
- **Evidence (re-checked 2026-12-01):** `https://render.com/docs/blueprint-spec.md` § Referencing service properties: "You _can_ reference a service that is not defined in your Blueprint file, but that service _must_ exist in your workspace. Otherwise, your Blueprint fails to sync." bex lets only `property: host` reach an undeclared service (`allowExistingServiceHost`, `lego/backend/internal/apps/deploy.go:3181-3186`); `port`, `hostport` and every `envVarKey` answer "fromService references unknown service … (declare it under services: in the same file)". `resolveRef` (`deploy.go:4194-4204`) and `knownServiceEnv` (`deploy.go:3415`) only copy literal values the file declares, and an undeclared linked group empties the set, so an in-file `envVarKey` copy of a derived value fails with "no such plainly-defined variable". `docs/cli-compatibility-checklist.md:381` says "Render has no documented out-of-file service reference"; w8-routine/m74 kept `port`/`hostport` same-file only on that reading, with no user decision.
- **Goal linkage:** ADR008 Render parity first; Render projects split across several Blueprints that share a service move to bex unchanged.
- **Expected outcome:** Blueprints that reference shared services sync on bex.
- **Why now:** the checklist's wrong statement steers later compatibility work, and the new copy path must carry the credential checks that the open w34-routine/346 asks for existing-source copies, so the two are best designed together.
- **Render parity:** included (validate, plan, sync and deploy on REST, GraphQL, MCP, the CLI and the dashboard's Blueprint pages).

## Closed 2026-12-02 (`/loopx w4`)

Every `fromService` form now reaches an existing workspace service, as Render's spec says, and an `envVarKey` copy takes the value its source runs with. Live on dev-4 (t005): the DoD file validated with the unmodified Render CLI, GraphQL and MCP, and REST and MCP syncs gave the live service's `host:port`, port and variables, re-copied after the source changed; a missing variable and a scoped key without `services.env.view` were refused before any write. Production carries it once a pin includes the change.
