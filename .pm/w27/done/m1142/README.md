# w27 · m1142 — Text Postgres cannot store is refused in a Blueprint and cannot fail a write

**Worker:** worker27 **Goal:** a Blueprint that holds a NUL is refused by field and line, and no store write fails because text holds one. **Status:** done (2026-12-27)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A Blueprint refuses a NUL in any value or key, by field and line — **DONE** | 25m | — |
| [t002](done/t002.md) | The writes that fail today on a NUL store their row — **DONE** | 25m | — |
| [t003](done/t003.md) | A test reads every text and jsonb column, and fails on one nobody has classified — **DONE** | 45m | — |
| [t004](done/t004.md) | Every writer of free text is driven with a NUL on Postgres — **DONE** | 60m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 15m | t001, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 10m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~3h25m**.

## Definition of done

1. Validate answers `valid: false` and names the field for `"\0"` in `buildCommand`, `startCommand`, `dockerCommand`, `preDeployCommand`, `staticPublishPath` and an `ipAllowList` description, on REST, GraphQL and MCP. A deploy and a sync refuse the same file and write nothing.
2. A deploy of an App that already holds such a command gets its rollout and its pre-deploy record.
3. On Postgres, every free-text column has a case in which its writer stores text with a NUL and an invalid byte.
4. A migration that adds a text or `jsonb` column nobody has classified fails a test that names it.

## Evidence (2026-12-27)

1. `TestBlueprintWithANULIsRefusedAlikeOnEverySurface` sends each of the six fields and a mapping key through the composed server: REST (multipart and JSON), GraphQL, MCP and deploy answer one sentence with the field and the line, and no App is stored. `TestSyncRefusesANULInTheFileFromGit` does the same for a manual and a pushed sync, and the stored Blueprint does not change. With either check taken out, its cases fail. The dashboard's error list prints the API's field, line and sentence as they come.
2. `TestDeployOfAnAppHoldingUnstorableCommandsKeepsItsRecords` drives the reconciler over such an App on Postgres 17.
3. `TestFreeTextWritersStoreUnstorableText` calls every writer of the 74 free-text columns and reads each row back. Each of the 112 places that clean or bound a string was switched off in turn: 96 made a case fail. The other 16 write no free-text column of their own (Git delivery ids cut to length, a value only returned, a match on the stored reason), or clean on a path that another test drives.
4. `TestFreeTextColumnsAreClassified` failed on a scratch migration that added a `text` and a `jsonb` column, and named both.

- **More writers failed than the two found.** Commit messages, agent prompts and results, sync errors, IP allow list notes, Slack names and others bound text as it came; the store now cleans all of them (`storable` and `storableJSON`, `internal/store/free_text.go`).
- **`core.ValidText` only answers whether text can be stored,** so the cleaning is `core.BoundText` at full length, not the call t002 names.
- **YAML cannot carry invalid UTF-8:** the parser refuses the file first, so a NUL is the one case a Blueprint can reach.
- **Tests that changed:** the table replaces two older ones that repeated it (cancel reasons, a job's reason), and a transcript test that used a NUL to make a batch fail now uses a tool output with no call id.

## What verification found (2026-12-26, at `a69e610f1d`)

- Postgres refuses a NUL and invalid UTF-8 in `text` (22021) and `\u0000` in `jsonb` (22P05). Twelve pull requests fixed this one site at a time: #584 #598 #604 #616 #617 #618 #619 #620 #622 #623 #630 #641. The commits show an audit finding them, not a customer, and #641's column is `text`, which would have stored the escape it removed.
- No guard covers the store as a whole: none on the connection, in a type or in a test.
- The Blueprint path is open on every surface, and two deploy writes fail because of it. The deploy itself still closes; its rollout or pre-deploy record is missing.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-26, item 1, checked by an independent agent told to refute it, reshaped to what held up, and filed at the user's request (`/pmx`, 2026-12-27).
- **Goal linkage:** reliable deploys ([ADR008](../../../../docs/ADR008-vision.md), [ADR004](../../../../docs/ADR004-app-deployment.md)): a file bex cannot run is refused before anything is written, and a deploy's page keeps its record.
- **Expected outcome:** this class of failed write is found by a test when a column is added, not by the next audit.
- **Why now:** seven of the twelve fixes landed on one day, and each closed one site.
- **Recommendation, not a user decision:** refuse the file, as bex's REST, GraphQL and MCP already refuse a NUL. Render's answer is unread for want of a credential; t005 records that.
- **Render parity:** included; the refusal is on REST, GraphQL, MCP and the dashboard.
