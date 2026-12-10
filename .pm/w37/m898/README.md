# w37 · m898 — Filter Total Requests from the chart

**Worker:** worker37 **Goal:** Users can select a host or status from a legend item or bar segment, see hover emphasis, and apply the existing filter. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Add per-series activation to bars and legend](t001.md) | 65m | — |
| t002 | [Connect grouped Total Requests to existing filters](t002.md) | 55m | t001 |
| t003 | [Render parity](t003.md) | 30m | t001, t002 |
| t004 | [Simplify](t004.md) | 20m | t003 |
| t005 | [Test coverage](t005.md) | 30m | t003 |
| t006 | [Closeout](t006.md) | 15m | t005 |

## Definition of done

Users can select a host or status from a legend item or bar segment, see hover emphasis, and apply the existing filter. The [original finding](source.md) lists the acceptance cases.

## Source + Goal linkage

- **Source:** [Transferred finding w2/105](source.md), verified at `8da1d24a08`.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and the [ADR018 Metrics rows](../../../docs/ADR018/metrics.md#metrics). Render parity applies to dashboard.
- **Expected outcome:** Users can select a host or status from a legend item or bar segment, see hover emphasis, and apply the existing filter.
- **Why now:** The behavior still differs after adjacent Metrics work, and the reference contract is already captured.
