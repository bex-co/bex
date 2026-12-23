# w22 · m1218 — A logs or metrics read resolves its scope, authorizes, judges its arguments and reads in one place for REST, GraphQL and MCP

**Worker:** worker22 **Goal:** changing which refusal a logs or metrics read answers first is one edit, not one per surface. **Status:** done 2026-12-23

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Pin what each surface refuses today, and in which order — **DONE** | 60m | w22/125, w6/342, w6/346, w6/348, w6/350 |
| [t002](done/t002.md) | One read flow in `metrics`, used by REST — **DONE** | 90m | t001 |
| [t003](done/t003.md) | `metrics` GraphQL and MCP use the flow — **DONE** | 75m | t002 |
| [t004](done/t004.md) | One read flow in `logs`, used by REST — **DONE** | 90m | t001 |
| [t005](done/t005.md) | `logs` GraphQL and MCP use the flow — **DONE** | 60m | t004 |
| [t006](done/t006.md) | Keep the adapters out of scope resolution, and delete the order tests the table replaces — **DONE** | 40m | t003, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 25m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, ~8h15m**.

## Definition of done

1. Each package has one flow, and a check fails when an adapter resolves a scope itself.
2. The table of t001 passes unchanged after every task: same status, code and message on every surface.
3. Swapping two steps in either flow fails the table on every surface that read exists on.

## What the measurement found (2026-12-22)

- Over 60 days more than ten fixes changed whether these reads authorize or judge arguments first, on one surface at a time (PRs #308, #395, #418, #436, #457 and #469, and w6/329 among them).
- About 20 call sites assemble the sequence themselves; the GraphQL metrics resolver rewrites by hand what REST gets from `resolveMetricScope`.
- Render words some refusals differently per surface. Those differences are kept, never unified.
- It waits for w6/342, w6/346, w6/348 and w6/350, which are open and change the same functions; `depends_on` holds it until they are done. Line numbers are from `1507067955`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement and simplification for ./lego` 2026-12-22, item 2, measured at `55909f43db` and re-measured at `1507067955`, filed at the user's request (`/pm them to w22`). It was proposed for w6; the user placed it here
- **Goal linkage:** observability reads that answer as Render's ([ADR018](../../../../docs/ADR018-render-parity.md), [ADR006](../../../../docs/ADR006-bex-api.md)).
- **Expected outcome:** the next change to a logs or metrics refusal is made once.
- **Why now:** the four w6 notes show these rules are still changing, and w22/125 adds the sweep that protects the move.
- **Render parity:** included: it moves the code that decides refusals on REST, GraphQL and MCP, though no answer should change.
