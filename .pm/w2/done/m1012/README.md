# w2 · m1012 — A census proves every Render list filter answers the same on REST, GraphQL and MCP

**Worker:** worker2 **Goal:** `TestListFiltersMeanTheSameOnEverySurface` drives each served Render list operation, its GraphQL field and its MCP tool with the same invalid and valid filters, and fails on any surface that answers differently, so what w2/m1008–m1011 fixed cannot come back one adapter at a time. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A twin table: each served Render list operation's GraphQL field and MCP tool, or why it has none — **DONE** | 45m | w2/m1008/t005, w2/m1009/t004, w2/m1010/t004, w2/m1011/t004 |
| [t002](done/t002.md) | Invalid filters answer the same refusal class on every surface — **DONE** | 75m | t001 |
| [t003](done/t003.md) | Valid filters return the same ids on every surface — **DONE** | 45m | t001 |
| [t004](done/t004.md) | Fix what the census finds, or file it with an owner — **DONE** | 45m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~5h10m**.

## Definition of done

1. `TestListFiltersMeanTheSameOnEverySurface` covers every served Render list in the twin table and fails when a served list has no entry.
2. For each twin the census can reach, a malformed bound, `""`, an inverted window, an unknown enum value, `limit` 0 and 101 and a malformed cursor get the same class on every surface it has. A refusal reads REST's message on REST and GraphQL and Render's handler sentence on an MCP tool that shares Render's name. _Amended 2026-12-12:_ ten lists the in-memory server cannot reach (`censusUnwired`) and the cursor of another workspace are owned by [w2/111](../../111.md); the census fails when an unwired list becomes reachable.
3. Comma and repeated list filters and a filtered page return the same ids on every surface, for the lists that hold rows on the in-memory server (services, build sources, events); [w2/111](../../111.md) owns the rest.
4. Reverting w2/m1008's `events.FilterOf` check or w2/m1009's sandbox cursor check makes the census fail.
5. Each difference found is fixed or filed with an owner: `gqlutil.Page`'s limit and the enum and direction sentences are fixed; [109](../../109.md) and [110](../../110.md) own the rest (`censusDrift`). `go test ./...` in `lego/backend` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-10), item 5, filed by `/pm them to w2`.
- **Evidence:** after w5/m580 (2026-11-23) proved REST reads every admitted parameter, `/qa-find-bugs-mcp` still found this class 13 times by hand (w34-routine/104, 118, 155, 159, 167, 170, 173, 207, 458, 526, 527, 549, 551), all from adapters parsing the same filter separately. `TestListOperationsConsumeAdmittedQueries` checks REST only.
- **ADR018:** [List-query census](../../../docs/ADR018/account-deletion.md).
- **Goal linkage:** [ADR006](../../../docs/ADR006-bex-api.md), one Core and three adapters; [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first); AGENTS.md: conventions are carried by checks, not prose.
- **Expected outcome:** a new list, filter or adapter that answers differently fails CI instead of waiting for a QA run.
- **Why now:** w2/m1008–m1011 fix the known cases; without a census the next adapter change brings them back.
- **Render parity task:** included (t005): the census's expected answers are Render's, and t004 may change surfaces.
