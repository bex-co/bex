# w22 · m1215 — The refusals w22/m1214 left name the field and the entry's index, not the value

**Worker:** worker22 **Goal:** a secret pasted into an egress host, a registry credential id, an image reference, an output schema, a Blueprint branch or a replication role does not come back in a refusal, as w22/m1214 made true for every argument its censuses reach. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Egress refusals name the entry by its index, not its value — **DONE** | 45m | — |
| [t002](done/t002.md) | The dashboard names a refused host from the list it sent — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Registry credential lookups and image references repeat neither — **DONE** | 45m | — |
| [t004](done/t004.md) | A sandbox image import names `sourceImage`, not the reference, in the registry's refusals — **DONE** | 40m | — |
| [t005](done/t005.md) | Output schemas, Blueprint fetches, `clearCache` and logical replication name the field — **DONE** | 45m | — |
| [t006](done/t006.md) | Render parity — **DONE** | 20m | t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 25m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, ~4h35m**.

## Definition of done

1. Each refusal the tasks name carries the caller's value in no part a caller reads: the message, REST `params`, GraphQL `extensions` and MCP text. It names the field, the rule, and the index of a list's entry (`core.BadEntry`'s `field[i] rule` or `params.index`).
2. A marker test beside the code, or a row of `internal/api/error_marker_census_test.go`, holds each one, and fails with the value put back (checked by mutation, as w22/m1214 t011 did).
3. Codes and `reason`s are unchanged, and Render's MCP sentences ADR006 lists stay word for word.
4. The agent environment page still names the refused custom host, and the new-session and automation forms still name a refused egress entry, read from the list the save sent at the refusal's index.

## Source + Goal linkage

- **Source:** promoted from [w22/115](../115.md), 2026-12-22. w22/m1214's workers found these refusals outside the 32 notes it closed; its stored-push-clock follow-up was already handled and dropped from the note. Each site was checked at `5f5ebce7be`.
- **Goal linkage:** secret handling, and one error shape on every surface: [ADR006 § A refusal names the field and what it accepts](../../../../docs/ADR006-bex-api.md).
- **Expected outcome:** no refusal outside ADR006's listed exceptions repeats an egress host, a credential id, an image reference, a schema value, a Blueprint branch or path, a `clearCache` value, or a replication role or schema.
- **Why now:** w22/m1214's census holds the rule only for what it reaches. These are the known gaps, and the egress one feeds a value back into the dashboard, where a later change could display a pasted token.
- **Render parity:** included. The refusals change on REST, GraphQL and MCP, and the dashboard's agent environment page and session forms read the new `params`. Render's own MCP sentences must not change.
