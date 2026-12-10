# w4 · m886 — A log view reads up to 100 resources, as Render's does

**Worker:** worker4 **Goal:** A project log view, a sandbox log read and REST `GET /v1/logs` accept up to 100 resources, as Render's dashboard says ("Logs can show up to 100 resources at a time"), and a larger view shows Render's "Too many resources" state. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Read Render's REST cap on `resource`, read-only — **DONE** | 30m | — |
| [t002](done/t002.md) | A 100-resource view stays inside the fan-out budget — **DONE** | 1h | — |
| [t003](done/t003.md) | One cap of 100 for REST, project views and sandbox logs, with Render's refusal — **DONE** | 1h | t001, t002 |
| [t004](done/t004.md) | Resource colors cover 100 resources — **DONE** | 30m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, about 4h15m**.

## Definition of done

- A project view of 60 services reads its logs, tail and filter values within ADR010's budget.
- 101 resources answer `too_many_resources` on REST and GraphQL, and the project page shows Render's "Too many resources" state.
- ADR010 and ADR018 state the cap with its source, and Render's REST cap is recorded or marked unverified.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w4`, 2026-12-08 (the aspect: logs, as `render.com/docs/logging`, Render's logs API and MCP tools, and its dashboard bundle show). Three parallel read-only research agents, each claim re-checked by hand; verified non-duplicate against `origin/main` `06153aaa61` before filing with `/pm`. Item 4 of 5.
- **Evidence:** Render's `Logs-*.js` "Logs can show up to 100 resources at a time"; its OpenAPI's `resource` has no `maxItems`; bex's cap of 20 (w3-routine/m505, ADR010 `:303`), with no sign-off.
- **Goal linkage:** ADR008 Render parity first.
- **Expected outcome:** projects of 21–100 resources get logs instead of an error.
- **Why now:** signup is open and projects grow; the 20 cap turns into a broken page as soon as one passes it.
- **Render parity:** included (REST, GraphQL and dashboard). Out of scope: the project Metrics view's own 20-resource cap (ADR010 `:464`), whose Render value is unverified.
