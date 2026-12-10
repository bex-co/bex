# w37 · m925 — Zoom a Metrics chart to an event cluster or a dragged span, as Render's does

**Worker:** worker37 **Goal:** A Metrics chart zooms the page to an event cluster's window when its count badge is clicked, and to a span dragged across it, as Render's charts do. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Read Render's chart zoom](t001.md) | 30m | — |
| t002 | [Zoom to an event cluster from its count badge](t002.md) | 45m | t001 |
| t003 | [Drag across a chart to zoom to that span](t003.md) | 60m | t001 |
| t004 | [Render parity](t004.md) | 30m | t001, t002, t003 |
| t005 | [Simplify](t005.md) | 20m | t004 |
| t006 | [Test coverage](t006.md) | 30m | t004 |
| t007 | [Closeout](t007.md) | 15m | t006 |

## Definition of done

- On service, Postgres, Key Value and project Metrics pages, clicking an event cluster's count badge zooms to the cluster's window and dragging across a chart zooms to that span, as t001 records Render doing.
- The zoom lands in the URL as a custom range, and Back undoes it.

## Source + Goal linkage

- **Source:** /pm-brainstorm for w37 (one aspect of Render parity: Metrics), 2026-12-09, item 5. [w5/m43](../../w5/done/m43/README.md) (its t001 live capture and "Not done here") and [w6/m870](../../w6/done/m870/README.md) ("Drag-to-zoom … left for a later round").
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../docs/ADR006-bex-api.md) (one Core, three adapters) and the [ADR018 Metrics rows](../../../docs/ADR018/metrics.md#metrics).
- **Expected outcome:** Investigating a spike on a Metrics chart works as on Render: click the event cluster or drag across the spike.
- **Why now:** Custom ranges shipped (w4/m884, w37/002), which removes the reason w5/m43 gave for leaving zoom out.
- **Render parity:** Included (dashboard UI; no API change).
