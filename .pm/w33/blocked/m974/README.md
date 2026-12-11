# w33 · m974 — A scoped API key reaches only what its permissions name

**Worker:** worker33 **Goal:** a key with `services: read_write` and no `services_env: read` opens no shell, agent-session sandboxes answer only to keys with the agents permissions, Admin-only verbs and previews need an Admin-level permission, and two guards keep the class from coming back. **Status:** blocked (t001–t009 done; t010 waits for production to carry `2ba37b33d0`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A shell ticket needs `services_env: read` as well as `services: read_write` — **DONE** | 1h | — |
| [t002](done/t002.md) | Web Shell and native SSH hold an open session to both permissions — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Agent skills and repository environments need `workspace.settings.manage` from a key — **DONE** | 1h15m | — |
| [t004](done/t004.md) | Making a bucket public needs `workspace.settings.manage` from a key — **DONE** | 40m | — |
| [t005](done/t005.md) | Agent-session sandboxes answer only to keys with the agents permissions — **DONE** | 1h30m | — |
| [t006](done/t006.md) | An ended agent-session sandbox stays hidden from such keys — **DONE** | 1h | t005 |
| [t007](done/t007.md) | A preview read needs the permission of the write it previews — **DONE** | 45m | — |
| [t008](done/t008.md) | The sensitive-read guard names its exceptions instead of passing every write — **DONE** | 40m | t001 |
| [t009](done/t009.md) | Every Admin-only operation needs an Admin-level key permission — **DONE** | 2h | t003, t004, t007 |
| [t010](t010.md) | Live check on production | 40m | t002, t006, t008, t009 |
| [t011](t011.md) | Render parity | 30m | t010 |
| [t012](t012.md) | Simplify | 20m | t011 |
| [t013](t013.md) | Test coverage | 40m | t011 |
| [t014](t014.md) | Closeout | 10m | t012, t013 |

14 tasks, 760m (12h40m).

## Definition of done

1. A key with `services: read_write` and no `services_env: read` gets `403` naming `services_env` for a shell ticket on REST and GraphQL, and an open Web Shell or native SSH session ends at its next re-check once `services_env` is revoked. With both permissions it still opens a shell.
2. A key without `agents: read` lists and reads no agent-session sandbox, live or ended, and a key without `agents: read_write` cannot suspend, resume or terminate one, on REST, GraphQL and MCP.
3. Agent skills and repository environments, and making a bucket public, need `workspace.settings.manage` from a key; the catalog copy and ADR024 say so.
4. `workspaceLoginRequirementImpact`, `workspacePlanChangeBlockers` and `workspacePlanChangeEffects` need the permission of the write they preview.
5. The sensitive-read guard and the Admin-only table test pass, and each fails on the mapping this milestone replaced.
6. t010's production check is recorded and its keys are revoked.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w33`, item 1, 2026-12-10, re-verified by an independent read of origin/main `ce86b8fc05` and against Render's API-key permission tables before filing. Absorbs w34-routine/148, 150, 174, 179, 221, 252 and 322 (`/qa-find-bugs-mcp w31`, 2026-11-27 to 12-01): [source-148.md](source-148.md), [source-150.md](source-150.md), [source-174.md](source-174.md), [source-179.md](source-179.md), [source-221.md](source-221.md), [source-252.md](source-252.md), [source-322.md](source-322.md).
- **Severity, as verified:** no finding lets a key exceed its creator. A key's OpenFGA checks run on a tuple copying its creator's role (`core/keyrole.go`), so each one gives a key more of its creator's power than its permission label says. The notes' "blocker" overstates it; 174 is the one that reveals secret values (every env var and secret file through a shell), 179 lets a key end other members' agent sessions, and the rest expose names and settings.
- **Closed in w34-routine instead of transferred:** [151](../../../w34-routine/done/151.md) (superseded by `823b45bf56`, w36/m921), [216](../../../w34-routine/done/216.md) (the fix would make bex stricter than Render's tables, which have no registry permission), [251](../../../w34-routine/done/251.md) (metadata only, and refusing a non-null field breaks scoped-key clients).
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). bex's key catalog is Render's API-key permission tables ([ADR024](../../../../docs/ADR024-members.md#an-api-key-carries-a-chosen-set-of-permissions-w9m496), `TestKeyPermissionCatalogMatchesRendersTables`), so a line Render draws (env var values apart from service config) has to hold on bex's own surfaces, and bex's own areas (agents, previews, bucket publishing) have to need what their verbs need. Roadmap V0 item 7 (security review).
- **Expected outcome:** a deploy key a customer scoped to `services: read_write` can no longer read their secrets through a shell, an `objects` key cannot publish a bucket, and agent sessions answer only to keys given the agents permissions. Two guards keep the class from coming back.
- **Why now:** the shell is the only way a key runs a command (one-off jobs answer 410), and the guard meant to catch it exempts it by design. The w34-routine queue (at about note 104) reaches 148–179 next, one note at a time; one milestone fixes the class and adds the guards.
- **Render parity:** included (t011): the operation map, the gateway and the sandbox verbs change on REST, GraphQL and MCP. Agent sessions follow Devin (ADR047).

## Parked 2026-12-11

t001–t009 shipped in `2ba37b33d0`. t010 checks the definition of done on production, so it waits for a `chore(deploy): pin platform images` that carries that commit; t011–t014 follow it. On resume: mint the four scoped keys t010 names in `bex-canary` as the QA user (`scripts/qa-login.sh`), record each surface's answer and the pin here, revoke the keys, then walk t011. Simplify ran over the change before it shipped, and the tests t013 asks for shipped with each task (each task file names them), so t012 and t013 are a review of that.
