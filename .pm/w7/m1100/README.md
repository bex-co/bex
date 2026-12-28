# w7 · m1100 — The service create answers a bad repo, env var key and disk in Render's words and order

**Worker:** worker7 **Goal:** a create that Render refuses is refused by bex for the same reason, in the same sentence and place. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A repo sent empty, or one that is no URL | 1h | — |
| [t002](t002.md) | An env var key Render refuses, or one left out | 1h | — |
| [t003](t003.md) | A bad disk, and a disk beside many instances | 1h | — |
| [t004](t004.md) | Each row of the refusal tests says where it was read | 20m | t001, t002, t003 |
| [t005](t005.md) | ADR018 and ADR006 record the reads | 15m | t004 |
| [t006](t006.md) | Render parity | 30m | t001, t002, t003, t004, t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 15m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Total: **9 tasks, ~4h45m**, estimated.

## Definition of done

1. bex answers each recorded refusal of w6/462, w6/463 and w6/464 in Render's sentence and place on REST, and on MCP where Render's tools take the argument.
2. Every row of the refusal tests names its source and date.
3. Nothing unread was implemented: it is in w7/116.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-27, item 4 of the revised proposal, checked and reshaped by an independent agent at `fda4fb7bb6`, filed by `/pmx` to w7 2026-12-27.
- **Absorbs** [w6/462](../../w6/done/462.md), [w6/463](../../w6/done/463.md) and [w6/464](../../w6/done/464.md), whose reads and steps still hold.
- **Evidence:** the mismatches in the tasks were measured with a scratch test through the composed server on 2026-12-27.
- **Goal linkage:** Render parity first (ADR008), on the API contract.
- **Expected outcome:** a client written for Render reads the same reason for the same mistake.
- **Why now:** the three notes touch the same few functions, and [w6/436](../../w6/done/436.md) and [w6/437](../../w6/done/437.md) just set the order they fit into.
- **Decision state:** using Render's sentence for a bad repo URL is the proposal's recommendation under Render parity first, not a user decision. New live reads wait for the user's leave in [w7/116](../blocked/116.md) and hold nothing here.
- **Not covered:** GraphQL, `POST /disks`, [w1/317](../../w1/blocked/317.md)'s writes and names of spaces (w6/465).
- **Render parity:** included: REST and MCP answers change.
