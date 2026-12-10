# w33 · m894 — Verify CLI compatibility at Render v2.42.0

**Worker:** worker33 **Goal:** Keep the supported Render CLI usable against bex and keep the compatibility checklist current. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Align the upstream CLI pin](t001.md) | 30m | — |
| t002 | [Exercise documented flags and new commands against bex](t002.md) | 2h | t001 |
| t003 | [Record CLI compatibility verdicts](t003.md) | 30m | t002 |
| t004 | [Simplify the changed work](t004.md) | 15m | t003 |
| t005 | [Verify regression coverage](t005.md) | 20m | t003 |
| t006 | [Close the milestone](t006.md) | 5m | t004, t005 |

## Definition of done

The CLI version drift check passes and every scoped flag, alias and new command has an evidence-backed verdict with an owner for each gap.

## Source + Goal linkage

- **Source:** [w6/249](../../w6/done/249.md), [w6/252](../../w6/done/252.md)
- **Goal linkage:** Keep the supported Render CLI usable against bex and keep the compatibility checklist current.
- **Expected outcome:** The CLI version drift check passes and every scoped flag, alias and new command has an evidence-backed verdict with an owner for each gap.
- **Why now:** The upstream release tripped the version drift check, and the current checklist omits documented flags and aliases. This milestone qualifies the upstream CLI and updates its checklist. API fixes discovered during qualification are tracked separately.
