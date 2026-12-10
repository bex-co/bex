# w33 · m894 — Verify CLI compatibility at Render v2.42.0

**Worker:** worker33 **Goal:** Keep the supported Render CLI usable against bex and keep the compatibility checklist current. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Align the upstream CLI pin](done/t001.md) — **DONE** | 30m | — |
| t002 | [Exercise documented flags and new commands against bex](done/t002.md) — **DONE** | 2h | t001 |
| t003 | [Record CLI compatibility verdicts](done/t003.md) — **DONE** | 30m | t002 |
| t004 | [Simplify the changed work](done/t004.md) — **DONE** | 15m | t003 |
| t005 | [Verify regression coverage](done/t005.md) — **DONE** | 20m | t003 |
| t006 | [Close the milestone](done/t006.md) — **DONE** | 5m | t004, t005 |

## Definition of done

The CLI version drift check passes and every scoped flag, alias and new command has an evidence-backed verdict with an owner for each gap.

## Source + Goal linkage

- **Source:** [w6/249](../../../w6/done/249.md), [w6/252](../../../w6/done/252.md)
- **Goal linkage:** Keep the supported Render CLI usable against bex and keep the compatibility checklist current.
- **Expected outcome:** The CLI version drift check passes and every scoped flag, alias and new command has an evidence-backed verdict with an owner for each gap.
- **Why now:** The upstream release tripped the version drift check, and the current checklist omits documented flags and aliases. This milestone qualifies the upstream CLI and updates its checklist. API fixes discovered during qualification are tracked separately.

## Outcome

See the [compatibility checklist](../../../../docs/cli-compatibility-checklist.md#scoped-v2420-flags-and-aliases-w33m894). The release pin originally requested was overtaken by v2.43.0 while the milestone was open. The new pin includes the v2.42.0 Blueprint and non-TTY changes.
