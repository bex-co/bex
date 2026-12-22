# w2 · m1040 — A census proves every write field answers omitted, `""`, `null` and an unknown value the same on REST, GraphQL and MCP

**Worker:** worker2 **Goal:** `TestWriteFieldsMeanTheSameOnEverySurface` drives each write verb's REST route, GraphQL mutation and MCP tool with the same omitted, empty, null, unknown-enum and unknown-sibling inputs, and fails on any surface that answers differently or changes state it was not asked to, so what w2/m1036–m1039 fixed cannot come back one adapter at a time. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A twin table: every write verb's REST route, GraphQL mutation and MCP tool, or why it has none — **DONE** | 60m | w2/m1036/t005, w2/m1037/t003, w2/m1037/t004, w2/m1037/t005, w2/m1038/t002, w2/m1038/t003, w2/m1038/t004, w2/m1038/t005, w2/m1039/t006 |
| [t002](done/t002.md) | Omitted, empty, null and unknown inputs get the same class on every surface and change nothing — **DONE** | 75m | t001 |
| [t003](done/t003.md) | A valid value written on one surface reads back the same on the others — **DONE** | 45m | t001 |
| [t004](done/t004.md) | Fix what the census finds, or file it with an owner — **DONE** | 45m | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~5h25m**.

## Definition of done

1. The census covers every write verb in its twin table and fails when a REST write route, GraphQL mutation or MCP tool that writes has no entry.
2. For each twin field, omitted, `""`, `null`, an unknown enum value and an unknown sibling field get the same class on every surface it has; a refusal leaves stored state unchanged, and omission never changes a stored value.
3. A valid value written on one surface reads back the same on the others.
4. Reverting w2/m1036's content check, w2/m1037's non-null default or w2/m1038's plan check makes the census fail.
5. Each difference found is fixed or filed with an owner. `go test ./...` in `lego/backend` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-12), item 5, filed by `/pm them to w2`.
- **Evidence:** w33/m803 fixed env-var writes and missed five secret-file writes ([w34-routine/533](../../../w34-routine/done/533.md)) and MCP's nullable content ([529](../../../w34-routine/done/529.md)); w9-routine/m797 added `NonNullProps` and w9-routine/m798–m799 brought the class back in the next two commits ([536](../../../w34-routine/done/536.md)); `cacheProfile` landed on REST and GraphQL only while the field-for-field test checked a hard-coded list ([287](../../../w34-routine/done/287.md)). Each was found by hand through `/qa-find-bugs-mcp`.
- **ADR018:** [API contract](../../../../docs/ADR018/api-contract.md).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR006](../../../../docs/ADR006-bex-api.md), one Core and three adapters. AGENTS.md: conventions are carried by checks, not prose.
- **Expected outcome:** a new write field or adapter that answers differently fails CI instead of waiting for a QA run.
- **Why now:** w2/m1036–m1039 fix the known cases; w2/m1012 guards list filters only, and without a write census the next adapter change brings these back.
- **Render parity task:** included (t005): the census's expected answers are Render's where its schema decides, and t004 may change surfaces.
