# w37 · m889 — Publish Free limits and link them from service settings

**Worker:** worker37 **Goal:** Free service owners can find usage and limits in Settings, and see the Free notice above the applicable create plan rows. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Publish the Free limits guide](t001.md) | 75m | — |
| t002 | [Link Free settings to the guide and place create notices above plan rows](t002.md) | 45m | t001 |
| t003 | [Render parity](t003.md) | 30m | t002 |
| t004 | [Simplify](t004.md) | 20m | t003 |
| t005 | [Test coverage](t005.md) | 30m | t003 |
| t006 | [Closeout](t006.md) | 15m | t005 |

## Definition of done

Free service owners can find usage and limits in Settings, and see the Free notice above the applicable create plan rows.

## Source + Goal linkage

- **Source:** /pm-brainstorm for w37, [ADR018 — Free instance notices](../../../docs/ADR018/services-lifecycle.md#services--lifecycle).
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first). Includes a Render parity task for dashboard.
- **Expected outcome:** Free service owners can find usage and limits in Settings, and see the Free notice above the applicable create plan rows.
- **Why now:** w4/m727 shipped notices and the Billing link. A missing guide and picker placement keep this journey partial.
