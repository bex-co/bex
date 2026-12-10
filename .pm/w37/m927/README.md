# w37 · m927 — A metrics query is fully validated before an empty answer

**Worker:** worker37 **Goal:** Invalid metrics input gets the same 400 whether the scope or window holds data or not: an empty project, a window before the service existed or past retention, or a service with no disk. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Validate filters before the empty-scope answer on REST and GraphQL](t001.md) | 50m | — |
| t002 | [Validate the metric, percentage and window before the creation, retention and no-disk answers](t002.md) | 45m | — |
| t003 | [Check bandwidth-sources' 2025-03-09 floor on the normalized window](t003.md) | 20m | — |
| t004 | [Render parity](t004.md) | 30m | t001, t002, t003 |
| t005 | [Simplify](t005.md) | 20m | t004 |
| t006 | [Test coverage](t006.md) | 30m | t004 |
| t007 | [Closeout](t007.md) | 15m | t006 |

## Definition of done

- Every repro in w34-routine/479, 153 and 478 answers the same 400 it would on a scope or window with data, on each surface it names.
- Valid queries on empty projects, pre-creation and past-retention windows and diskless services still answer 200 with no series.
- w34-routine/033's two entry points are either covered by its own landed fix or named in this README as still parked.

## Source + Goal linkage

- **Source:** /pm-brainstorm for w37 (one aspect of Render parity: Metrics), 2026-12-09, item 2. Absorbs [w34-routine/479](../../w34-routine/done/479.md), [w34-routine/153](../../w34-routine/done/153.md) and [w34-routine/478](../../w34-routine/done/478.md), re-checked against the code at `76ace742ea`. Related: [w34-routine/033](../../w34-routine/blocked/033.md), whose finished fix waits in w34-routine.
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../docs/ADR006-bex-api.md) (one Core, three adapters) and the [ADR018 Metrics rows](../../../docs/ADR018/metrics.md#metrics).
- **Expected outcome:** Render's REST contract answers bad input with 400; bex stops answering 200 whenever the scope or window happens to be empty.
- **Why now:** Each of the early-return branches needs its own patch in `metrics/{rest,graphql,project,service,datastore}.go`. One worker can do them in sequence; separate w34-routine runs would collide. Landing w34-routine/033 first (`/unblock w34-routine`) avoids redoing its part.
- **Render parity:** Included (REST, GraphQL, MCP).
