# w37 · m926 — GraphQL and MCP refuse what REST refuses, and read the percentile asked for

**Worker:** worker37 **Goal:** A metrics read on REST, GraphQL or MCP never answers 200 with data the caller did not ask for: an argument its metric does not take is refused (on MCP, scoped as Render's server scopes it), and an explicit percentile is read as given. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Refuse percentage on reads other than CPU and memory; scope it to CPU and memory on MCP](t001.md) | 40m | — |
| t002 | [Refuse unknown aggregateBy values and groupings the metric lacks](t002.md) | 30m | — |
| t003 | [Read an explicit percentile 0 or 1 as asked](t003.md) | 40m | — |
| t004 | [Render parity](t004.md) | 30m | t001, t002, t003 |
| t005 | [Simplify](t005.md) | 20m | t004 |
| t006 | [Test coverage](t006.md) | 30m | t004 |
| t007 | [Closeout](t007.md) | 15m | t006 |

## Definition of done

- GraphQL `metrics` and REST with `percentage: true` on a metric other than CPU or memory answer 400; MCP answers each type in a mixed call, with `percentage` applied to CPU and memory only.
- GraphQL `aggregateBy: ["BOGUS"]` answers 400, and no REST read groups a non-request metric by status code or method.
- MCP `httpLatencyQuantile: 0` returns REST `quantile=0`'s values on the same bucket, and percentile lists keep 0 and 1.
- Each repro in the three source notes gets the new answer on every surface it names, pinned by a test.

## Source + Goal linkage

- **Source:** /pm-brainstorm for w37 (one aspect of Render parity: Metrics), 2026-12-09, item 1. Absorbs [w34-routine/154](../../w34-routine/done/154.md), [w34-routine/280](../../w34-routine/done/280.md) and [w34-routine/547](../../w34-routine/done/547.md), re-checked against the code at `76ace742ea`. `252216a598` (2026-12-08) had already fixed 280's main case and all of [w34-routine/342](../../w34-routine/done/342.md), which was closed as fixed.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../docs/ADR006-bex-api.md) (one Core, three adapters) and the [ADR018 Metrics rows](../../../docs/ADR018/metrics.md#metrics).
- **Expected outcome:** Agents and the dashboard never get plausible wrong data with a 200: no raw units for a percentage, no ungrouped series for an unknown grouping, no p95 for p0.
- **Why now:** These are open "major" findings in the functions w37/m897 just changed (`metrics/{service,graphql,mcp}.go`). One worker can fix them in sequence; separate w34-routine runs would collide in the same files.
- **Render parity:** Included (REST, GraphQL, MCP). Render's MCP server forwards an explicit `httpLatencyQuantile: 0` and sends a type-specific argument only to the reads that take it; MCP keeps that rule.
