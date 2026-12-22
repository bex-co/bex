# w22 · m1214 — An error names the field and what it accepts, and does not repeat what the caller sent

**Worker:** worker22 **Goal:** a secret pasted into the wrong field does not come back in a response, a client log or an agent transcript. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Write the rule, and add an error helper for one entry of a list | 30m | — |
| [t002](t002.md) | Keep repository URLs, push settings and workspace ids out of errors | 40m | t001 |
| [t003](t003.md) | Value-free errors in core and workspaces | 30m | t001 |
| [t004](t004.md) | Value-free errors in logs and saved searches | 45m | t001 |
| [t005](t005.md) | Value-free errors in metrics | 35m | t001 |
| [t006](t006.md) | Value-free errors in services and custom domains | 45m | t001 |
| [t007](t007.md) | Value-free errors in deploys, Postgres and Key Value | 40m | t001 |
| [t008](t008.md) | Value-free errors in sandboxes | 55m | t001 |
| [t009](t009.md) | Value-free errors in agent sessions | 45m | t001 |
| [t010](t010.md) | Value-free errors in registry credentials, webhooks, env groups and object storage | 45m | t001 |
| [t011](t011.md) | Look for a marker in every error the censuses reach, and close the notes | 55m | t002, t003, t004, t005, t006, t007, t008, t009, t010 |
| [t012](t012.md) | Render parity | 25m | t011 |
| [t013](t013.md) | Simplify | 15m | t012 |
| [t014](t014.md) | Test coverage | 30m | t012 |
| [t015](t015.md) | Closeout | 10m | t013, t014 |

Total: **15 tasks, ~9h05m**.

## Definition of done

1. The write, list and dead-id censuses send a marker one argument at a time and find it in no error message, `params` or `extensions`, outside a list of exceptions that each carry a reason.
2. A stale exception fails, and so does an argument the census never reached and does not list.
3. A repository URL with credentials in it never appears in an error.
4. Render's pinned MCP sentences are unchanged, and a list error says which entry failed.

## What verification found (2026-12-21)

- Of 204 same-line `%q` sites in 400 and 404 errors, roughly a third of a 120-line sample repeat raw input; most of the `apps` ones are Blueprint resource names, which stay. Values also leak through `params` maps and wrapped parser errors, which that search misses.
- **Stay as they are:** Render's own MCP sentences that repeat input, pinned by tests (`metrics/mcp.go:263`, `apps/mcp.go:500`, `519`, `mcputil.go:131`, `api/mcp_argument_refusal.go:74-138`, `core/pagination.go:241`), truncated unknown query names, and identifier-shaped unknown fields.
- Render's REST 400 text is not captured (ADR006 says so), so no evidence was found that value-free text diverges.
- A scrubber at the response boundary was considered and dropped: it would also remove enum lists, stored names and Render's sentences.
- Open at `3e176b613e`: w34-routine/427, 430, 432, 433, 436, 437, 438, 441, 442, 446, 450, 452, 459, 464 to 471, 538, and parts of 424, 429, 443 and 514; also 483, 484, and the echoes left in 224, 226 and 278. w34-routine/435 is fixed (`logs/service.go:1784`).
- Most notes were filed minor. 484 is the most realistic leak, so it goes early.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement and simplification for ./lego` 2026-12-21, item 3, checked at `3e176b613e` by an independent agent told to refute it, reshaped by what it found, and filed at the user's request.
- **Goal linkage:** secret handling, and one error shape on every surface ([ADR006](../../../docs/ADR006-bex-api.md)).
- **Expected outcome:** about 30 notes close with one rule and one census.
- **Why now:** each QA round files another "missed sibling" of the same problem. It is last because most of these are minor, and it edits files w22/m1212 also edits.
- **Render parity:** included: error text changes on REST, GraphQL and MCP, and Render's pinned sentences must not.
