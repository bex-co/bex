# w7 · m1092 — GraphQL mutations answer a blank argument as their MCP twin does, and a census holds every new one to it

**Worker:** worker7 **Goal:** a client or agent that sends `""` to a GraphQL mutation gets the answer the same argument gets on MCP: refused where it names something, picks a moment or guards the write, and never run as the default. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A GraphQL census beside `blankArguments`: every optional Mutation String argument, classified | 1h30 | — |
| [t002](t002.md) | The MCP census reads the schema the SDK checks, so the 10 forwarded-enum arguments are classified | 30m | — |
| [t003](t003.md) | Each `refused` row answers a 400 naming the argument, or is listed as unreachable | 1h | t001, t002 |
| [t004](t004.md) | Fix what t001 finds: `createKeyValue`, `createDatabase` and `createBlueprint` first | 1h30 | t001 |
| [t005](t005.md) | The authorize-first sweep sends `""` for each optional string | 45m | t004 |
| [t006](t006.md) | ADR006's blank-argument rule names the GraphQL census | 15m | t004 |
| [t007](t007.md) | Render parity | 30m | t003, t004, t005, t006 |
| [t008](t008.md) | Simplify | 15m | t007 |
| [t009](t009.md) | Test coverage | 30m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

Total: **10 tasks, ~6h55m**.

## Definition of done

1. A GraphQL census beside `blankArguments` lists every optional String argument and input field of every Mutation in the served schema by what a blank does. An unlisted argument, a stale row, or a row whose answer differs from its MCP twin's without a written reason fails it.
2. The MCP census reads the input schema the SDK checks against, so the 10 `mcpForwardedEnums` arguments are classified too.
3. Every `refused` row on both censuses answers a 400 naming the argument on a reachable fixture resource, or is listed as unreachable with its reason.
4. `createKeyValue` (`plan`, `region`, `maxmemoryPolicy`, `persistenceMode`), `createDatabase` (`plan`, `region`) and `createBlueprint` (`branch`, `name`, `path`) answer a blank as their MCP twins do, after authorization, and the dashboard's create forms still save.
5. The authorize-first sweep's every-argument variant sends `""` for each optional string and stays green.
6. No new REST refusal on a field Render's schema defines.
7. `docs/ADR006-bex-api.md`'s blank-argument rule names the GraphQL census.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvment and simplification` 2026-12-27, item 1, reshaped by an independent verifier at `a71a8edc5f` and filed by `/pmx` to w7 at the user's request. The proposal asked for a census of MCP and GraphQL comparing a blank call with a left-out call. The verifier found the MCP half already exists (`blankArguments`), and that the comparison gives identical answers for unrelated reasons on most writes, so this milestone classifies GraphQL the way the MCP census does.
- **Evidence:** 13 "sent blank … refused, not read as left out" fixes in 45 days (w34-routine/572, 581, 605, 618, 619, 622, w6/426 and others; `6ea326732a`, for w34-routine/619, touched 46 files). About 52 GraphQL arguments are read with `gqlutil.Str`, which turns `""` into left out, and three create mutations disagree with their MCP and REST twins today.
- **Goal linkage:** bex-api answers alike on every surface ([ADR006](../../../docs/ADR006-bex-api.md)); Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** the blank-argument class stops arriving one argument family at a time, and a new mutation is classified before it ships.
- **Why now:** the MCP QA routine filed four of these in the last four days, and GraphQL has no census at all.
- **Rule this rests on:** `docs/ADR006-bex-api.md:187` records it: GraphQL and MCP refuse a blank that names something, REST follows Render's schema, MCP's `branch` keeps Render's "If left empty" meaning. A GraphQL argument gives its MCP or REST twin's answer; an argument Render's tools share relays Render's sentence. REST blank deploy fields stay an unsigned divergence in [ADR018 deploys](../../../docs/ADR018/deploys.md), waiting on [w34-routine/583](../../w34-routine/blocked/583.md); this milestone adds no REST refusal.
- **Boundary:** classification and the fixes it finds. It does not drive [w2/126](../../w2/blocked/126.md)'s parked `writeTwinPending` tail, which waits for the user. Adjacent open notes [w6/437](../../w6/437.md), [w6/438](../../w6/438.md) and [w6/439](../../w6/439.md) stay with w6.
- **Render parity:** included: GraphQL answers change and must agree with MCP and REST.
