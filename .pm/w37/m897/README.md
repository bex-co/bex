# w37 · m897 — Keep valid results in mixed MCP metrics requests

**Worker:** worker37 **Goal:** Agents retain valid series when a mixed request contains a metric that does not apply. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Keep inapplicable metrics as empty series](t001.md) | 50m | — |
| t002 | [Use default bandwidth resolution in MCP](t002.md) | 40m | — |
| t003 | [Render parity](t003.md) | 30m | t001, t002 |
| t004 | [Simplify](t004.md) | 20m | t003 |
| t005 | [Test coverage](t005.md) | 30m | t003 |
| t006 | [Closeout](t006.md) | 15m | t005 |

## Definition of done

Agents retain valid series when a mixed request contains a metric that does not apply. The [original finding](source.md) lists the acceptance cases.

## Source + Goal linkage

- **Source:** [Transferred finding w6/250](source.md), verified at `8da1d24a08`.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and the [ADR018 Metrics rows](../../../docs/ADR018/metrics.md#metrics). Render parity applies to MCP.
- **Expected outcome:** Agents retain valid series when a mixed request contains a metric that does not apply.
- **Why now:** The behavior still differs after adjacent Metrics work, and the reference contract is already captured.
