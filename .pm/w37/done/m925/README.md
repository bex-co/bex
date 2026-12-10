# w37 · m925 — Zoom a Metrics chart to an event cluster or a dragged span, as Render's does

**Worker:** worker37 **Goal:** A Metrics chart zooms the page to an event cluster's window when its count badge is clicked, and to a span dragged across it, as Render's charts do. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Read Render's chart zoom](done/t001.md) — **DONE** | 30m | — |
| t002 | [Zoom to an event cluster from its count badge](done/t002.md) — **DONE** | 45m | t001 |
| t003 | [Drag across a chart to zoom to that span](done/t003.md) — **DONE** | 60m | t001 |
| t004 | [Render parity](done/t004.md) — **DONE** | 30m | t001, t002, t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 30m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 15m | t006 |

## Definition of done

- On service, Postgres, Key Value and project Metrics pages, clicking an event cluster's count badge zooms to the cluster's window and dragging across a chart zooms to that span, as t001 records Render doing.
- The zoom lands in the URL as a custom range, and Back undoes it.

**Amended 2026-12-10 from t001's bundle read** ([metrics-page.md, Chart zoom](../../../../docs/render-artifacts/metrics-page.md#chart-zoom-w37m925-2026-12-10)), under [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first):

- Render's project Metrics passes its charts neither `onSelectRange` nor events, and its cron job Metrics no `onSelectRange`: neither zooms. So the zoom is on a service's (not a cron job's), a static site's, a Postgres's and a Key Value's Metrics, and the project's does not zoom, as Render's. A cluster's badge zooms where bex draws event markers, a service's Metrics; a Postgres's has none yet ([w37/004](../../004.md)).
- Render writes the zoom, as every filter change, with `history.replaceState`, so Back leaves the page rather than undoing the zoom, and every bex Metrics page already writes its range with `replace: true`. The zoom lands in the URL as a custom range and adds no history entry; a preset leaves it, as on Render.

## Source + Goal linkage

- **Source:** /pm-brainstorm for w37 (one aspect of Render parity: Metrics), 2026-12-09, item 5. [w5/m43](../../../w5/done/m43/README.md) (its t001 live capture and "Not done here") and [w6/m870](../../../w6/done/m870/README.md) ("Drag-to-zoom … left for a later round").
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../../docs/ADR006-bex-api.md) (one Core, three adapters) and the [ADR018 Metrics rows](../../../../docs/ADR018/metrics.md#metrics).
- **Expected outcome:** Investigating a spike on a Metrics chart works as on Render: click the event cluster or drag across the spike.
- **Why now:** Custom ranges shipped (w4/m884, w37/002), which removes the reason w5/m43 gave for leaving zoom out.
- **Render parity:** Included (dashboard UI; no API change).

**Verified 2026-12-10 (t007):** the amended definition of done holds in `dashboard/` tests: a drag on a service's chart writes `range=custom&rangeStart&rangeEnd` without a history entry and a cluster's badge its padded window (`metrics-url-sync.test.tsx`), a cron job's chart and a service's disk chart do not zoom while a Postgres's and a Key Value's do (`datastore-metrics-panel.test.tsx`), and both chart kinds, plain clicks, touches and the badge by keyboard are pinned in `chart-zoom.test.tsx`. Follow-ups: [w37/004](../../004.md), [w37/005](../../005.md), [w37/006](../../006.md).
