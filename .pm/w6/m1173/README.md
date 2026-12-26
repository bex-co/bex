# w6 · m1173 — The last unread list filters and windows answer as Render's do, and a test holds every REST read's parameters to a recorded answer

**Worker:** worker6 **Goal:** a script written for Render gets Render's status from every bex list when a variable is empty, a type is unknown or a window is reversed, and a parameter Render adds later fails a test until its answer is recorded. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Read the remaining cells on Render | 45m | — |
| [t002](t002.md) | The list filters bex refuses and Render takes | 1h | t001 |
| [t003](t003.md) | Inverted and equal windows, list by list | 1h | t001 |
| [t004](t004.md) | The sandbox lists answer a workspace the caller cannot see with 404 | 30m | t001 |
| [t005](t005.md) | The log reads' times that do not parse answer Render's sentence | 45m | t001 |
| [t006](t006.md) | A test that no served REST read falls back to the document's words | 45m | t002, t005 |
| [t007](t007.md) | Render parity | 30m | t001, t002, t003, t004, t005, t006 |
| [t008](t008.md) | Simplify | 15m | t007 |
| [t009](t009.md) | Test coverage | 20m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

Total: **10 tasks, ~6h** of a worker's time, tests included, waits for a deploy left out.

## Definition of done

1. No served Render GET refuses a query value in the pinned document's own words, outside a list of exceptions that each carry a reason and fail when stale.
2. Every list that declares a window has a recorded and tested answer to an inverted and to an equal one, or the reason it cannot be read.
3. The sandbox lists answer a workspace the caller cannot see as Render does.
4. ADR018 holds the reads, and what w6/427, w6/433, w6/434 and w6/435 ask for is met.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-26, item 4, checked and reshaped by an independent agent at `1e0283472c`, and filed at the user's request (`/pm to w6`). It absorbs [w6/427](../done/427.md), [w6/433](../done/433.md), [w6/434](../done/434.md) and [w6/435](../done/435.md).
- **What was dropped:** a matrix of every parameter and bad value. ADR018 § API contract already holds nine dated reads by kind of parameter, and most cells are pinned. A probe of the request gate, five bad values to each of 467 served pairs, left 19 that nothing records.
- **Kept apart:** [w6/429](../429.md) and [w6/431](../431.md) (the metrics service), and [w6/430](../430.md) (the query string itself). Take w6/430 early: a pair bex drops can answer rows the caller asked to leave out.
- **Size of the gain:** real but small. An unknown registry type, a reversed window, a lone disks `serviceId`, a sandbox list's 403 and probably the blank values change a status; w6/427 is mostly wording. No client is known to send them.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)), and one core whose REST, GraphQL and MCP answers agree ([ADR006](../../../docs/ADR006-bex-api.md)).
- **Expected outcome:** an empty variable, an unknown type or a reversed window reads on bex what it reads on Render, and the next re-pin cannot add an unread parameter unseen.
- **Why now:** this class is down to its last cells, one session with Render covers them, and one test ends the notes that each fix has been filing.
- **Render parity:** included, because the answers of REST, GraphQL and MCP change.
