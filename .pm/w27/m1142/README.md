# w27 · m1142 — Text Postgres cannot store is refused in a Blueprint and cannot fail a write

**Worker:** worker27 **Goal:** a Blueprint that holds a NUL is refused by field and line, and no store write fails because text holds one. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A Blueprint refuses a NUL in any value or key, by field and line | 25m | — |
| [t002](t002.md) | The writes that fail today on a NUL store their row | 25m | — |
| [t003](t003.md) | A test reads every text and jsonb column, and fails on one nobody has classified | 45m | — |
| [t004](t004.md) | Every writer of free text is driven with a NUL on Postgres | 60m | t002, t003 |
| [t005](t005.md) | Render parity | 15m | t001, t004 |
| [t006](t006.md) | Simplify | 10m | t005 |
| [t007](t007.md) | Test coverage | 15m | t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

Total: **8 tasks, ~3h25m**.

## Definition of done

1. Validate answers `valid: false` and names the field for `"\0"` in `buildCommand`, `startCommand`, `dockerCommand`, `preDeployCommand`, `staticPublishPath` and an `ipAllowList` description, on REST, GraphQL and MCP. A deploy and a sync refuse the same file and write nothing.
2. A deploy of an App that already holds such a command gets its rollout and its pre-deploy record.
3. On Postgres, every free-text column has a case in which its writer stores text with a NUL and an invalid byte.
4. A migration that adds a text or `jsonb` column nobody has classified fails a test that names it.

## What verification found (2026-12-26, at `a69e610f1d`)

- Postgres refuses a NUL and invalid UTF-8 in `text` (22021) and `\u0000` in `jsonb` (22P05). Twelve pull requests fixed this one site at a time: #584 #598 #604 #616 #617 #618 #619 #620 #622 #623 #630 #641. The commits show an audit finding them, not a customer, and #641's column is `text`, which would have stored the escape it removed.
- No guard covers the store as a whole: none on the connection, in a type or in a test.
- The Blueprint path is open on every surface, and two deploy writes fail because of it. The deploy itself still closes; its rollout or pre-deploy record is missing.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-26, item 1, checked by an independent agent told to refute it, reshaped to what held up, and filed at the user's request (`/pmx`, 2026-12-27).
- **Goal linkage:** reliable deploys ([ADR008](../../../docs/ADR008-vision.md), [ADR004](../../../docs/ADR004-app-deployment.md)): a file bex cannot run is refused before anything is written, and a deploy's page keeps its record.
- **Expected outcome:** this class of failed write is found by a test when a column is added, not by the next audit.
- **Why now:** seven of the twelve fixes landed on one day, and each closed one site.
- **Recommendation, not a user decision:** refuse the file, as bex's REST, GraphQL and MCP already refuse a NUL. Render's answer is unread for want of a credential; t005 records that.
- **Render parity:** included; the refusal is on REST, GraphQL, MCP and the dashboard.
