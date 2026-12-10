# w37 · m923 — A resource named twice is read once

**Worker:** worker37 **Goal:** Logs and metrics read each resource once however the caller names it (its id, its name, or either with stray spaces), so `limit` holds and no series is counted twice. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Deduplicate resources by canonical id](t001.md) | 60m | — |
| t002 | [Open one live tail per canonical resource](t002.md) | 30m | t001 |
| t003 | [Trim scope strings before resolving them](t003.md) | 30m | — |
| t004 | [Render parity](t004.md) | 30m | t001, t002, t003 |
| t005 | [Simplify](t005.md) | 20m | t004 |
| t006 | [Test coverage](t006.md) | 30m | t004 |
| t007 | [Closeout](t007.md) | 15m | t006 |

## Definition of done

- A service named by id and name, on MCP `list_logs`, REST `/v1/logs`, `/v1/logs/subscribe`, `/v1/metrics/*` and `/v1/metrics/bandwidth-sources`, is read once: `limit` holds, series are not doubled, and every label carries the canonical id.
- Padded and blank-mixed scope values resolve as w34-routine/541's acceptance says.

## Source + Goal linkage

- **Source:** /pm-brainstorm for w37 (one aspect of Render parity: Metrics), 2026-12-09, item 3. Absorbs [w34-routine/414](../../w34-routine/done/414.md) and [w34-routine/541](../../w34-routine/done/541.md), re-checked against the code at `76ace742ea`.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../docs/ADR006-bex-api.md) (one Core, three adapters) and the [ADR018 Metrics rows](../../../docs/ADR018/metrics.md#metrics).
- **Expected outcome:** Agents get one copy of each log line and series, and `limit` means what Render's contract says.
- **Why now:** Both findings are about one shared scope path (`savedsearch` and the logs/metrics adapters); fixing it once covers logs and metrics, next to w37/m897's metrics work.
- **Render parity:** Included (REST and MCP logs and metrics reads; GraphQL shares the scope path).
