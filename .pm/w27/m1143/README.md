# w27 · m1143 — An action reads as available only where it works, and a new action without that check fails a test

**Worker:** worker27 **Goal:** what a client is told about an action is what the action then does. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Five actions stop reading as available where the verb refuses them | 45m | — |
| [t002](t002.md) | Apps and deploys check each action's row against its verb in one table each | 30m | t001 |
| [t003](t003.md) | Key Value and Postgres do the same | 20m | t001 |
| [t004](t004.md) | An action nobody has compared with its verb fails a test | 25m | t002, t003 |
| [t005](t005.md) | Render parity | 15m | t004 |
| [t006](t006.md) | Simplify | 10m | t005 |
| [t007](t007.md) | Test coverage | 10m | t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

Total: **8 tasks, ~2h45m**.

## Definition of done

1. Each of the five disagreements in t001, and the cron job's wrong reason, has a case that failed before its fix.
2. Every action id has a case that calls its real verb, or a test fails and names the id.
3. No case stubs a verb, and the reason is compared as well as ready or not.
4. Every intended difference carries its reason beside it.
5. The dashboard and mobile have a sentence for every reason a row can carry.

## What verification found (2026-12-26, at `a69e610f1d`)

- Ten pull requests since 2026-12-20 fixed a row that disagreed with its verb: #551 #562 #578 #580 #628 #635 #640 #655 #656 #666. Three landed on the last day.
- 51 `TestActionCapabilities_*` tests in 17 files compare parts of this. None asks for a case when an action is added.
- Rows and verbs were compared across plan, billing, suspension, role, protection, failed, upgrading, recovering and expired states. The five in t001 were the only unintended differences.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-26, item 5, checked by an independent agent told to refute it, reshaped to what held up, and filed at the user's request (`/pmx`, 2026-12-27).
- **Goal linkage:** the API and the dashboard tell the truth about what a click will do ([ADR008](../../../docs/ADR008-vision.md), [ADR006](../../../docs/ADR006-bex-api.md)).
- **Expected outcome:** five controls stop failing after the click, and the next disagreement fails a test.
- **Why now:** it is the class the bug-hunt routine fixed most often in the last two weeks, one row at a time.
- **Render parity:** included; the rows reach the dashboard and mobile through GraphQL.
