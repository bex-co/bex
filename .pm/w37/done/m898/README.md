# w37 · m898 — Filter Total Requests from the chart

**Worker:** worker37 **Goal:** Users can select a host or status from a legend item or bar segment, see hover emphasis, and apply the existing filter. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Add per-series activation to bars and legend](done/t001.md) — **DONE** | 65m | — |
| t002 | [Connect grouped Total Requests to existing filters](done/t002.md) — **DONE** | 55m | t001 |
| t003 | [Render parity](done/t003.md) — **DONE** | 30m | t001, t002 |
| t004 | [Simplify](done/t004.md) — **DONE** | 20m | t003 |
| t005 | [Test coverage](done/t005.md) — **DONE** | 30m | t003 |
| t006 | [Closeout](done/t006.md) — **DONE** | 15m | t005 |

## Definition of done

Users can select a host or status from a legend item or bar segment, see hover emphasis, and apply the existing filter. The [original finding](source.md) lists the acceptance cases.

## Source + Goal linkage

- **Source:** [Transferred finding w2/105](source.md), verified at `8da1d24a08`.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and the [ADR018 Metrics rows](../../../../docs/ADR018/metrics.md#metrics). Render parity applies to dashboard.
- **Expected outcome:** Users can select a host or status from a legend item or bar segment, see hover emphasis, and apply the existing filter.
- **Why now:** The behavior still differs after adjacent Metrics work, and the reference contract is already captured.

## Outcome

Grouped Total Requests applies a selected status code or host through the existing filters. Pointer and keyboard activation, legend emphasis, tooltip copy in all supported locales, and deduplication are covered by the dashboard suite.
