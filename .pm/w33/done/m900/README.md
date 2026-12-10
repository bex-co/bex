# w33 · m900 — Filter Total Requests from the chart

**Worker:** worker33 **Goal:** Let operators investigate an HTTP status code or host directly from its chart series. **Status:** done (closed as a duplicate during the workstream transfer)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Make grouped bar segments and legend entries selectable](done/t001.md) — **DONE** | 60m | — |
| t002 | [Wire Total Requests selection to status and host filters](done/t002.md) — **DONE** | 60m | t001 |
| t003 | [Check Render parity](done/t003.md) — **DONE** | 30m | t002 |
| t004 | [Simplify](done/t004.md) — **DONE** | 15m | t003 |
| t005 | [Verify test coverage](done/t005.md) — **DONE** | 20m | t003 |
| t006 | [Close the milestone](done/t006.md) — **DONE** | 5m | t004, t005 |

## Definition of done

Click or press Enter on a grouped segment or its legend to add its filter. The tooltip names the active segment, offers the filter action and the legend fades other entries. Ungrouped and unrelated charts keep their current interactions.

## Source + Goal linkage

- **Source:** [w2/105](../../../w37/done/m898/source.md) and the [ADR018 Core metrics row](../../../../docs/ADR018/metrics.md#metrics).
- **Goal linkage:** Let operators investigate an HTTP status code or host directly from its chart series.
- **Expected outcome:** Click or press Enter on a grouped segment or its legend to add its filter. The tooltip names the active segment, offers the filter action and the legend fades other entries. Ungrouped and unrelated charts keep their current interactions.
- **Why now:** The legend behavior shipped in w2/103 and the existing Status Code and Host filters can now be driven from the grouped chart. Render parity applies to the customer-facing result.

## Disposition

This w33 draft described the same chart, source note, and interaction as [w37/m898](../../../w37/done/m898/README.md), transferred in `81ebcd7d2b`. It was archived as m900 to retain the draft and keep the canonical milestone number in w37. Implementation and acceptance are tracked there.
