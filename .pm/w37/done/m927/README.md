# w37 · m927 — A metrics query is fully validated before an empty answer

**Worker:** worker37 **Goal:** Invalid metrics input gets the same 400 whether the scope or window holds data or not: an empty project, a window before the service existed or past retention, or a service with no disk. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Validate filters before the empty-scope answer on REST and GraphQL](done/t001.md) — **DONE** | 50m | — |
| t002 | [Validate the metric, percentage and window before the creation, retention and no-disk answers](done/t002.md) — **DONE** | 45m | — |
| t003 | [Check bandwidth-sources' 2025-03-09 floor on the normalized window](done/t003.md) — **DONE** | 20m | — |
| t004 | [Render parity](done/t004.md) — **DONE** | 30m | t001, t002, t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 30m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 15m | t006 |

## Definition of done

- Every repro in w34-routine/479, 153 and 478 answers the same 400 it would on a scope or window with data, on each surface it names.
- Valid queries on empty projects, pre-creation and past-retention windows and diskless services still answer 200 with no series.
- w34-routine/033's two entry points are either covered by its own landed fix or named in this README as still parked.

## Source + Goal linkage

- **Source:** /pm-brainstorm for w37 (one aspect of Render parity: Metrics), 2026-12-09, item 2. Absorbs [w34-routine/479](../../../w34-routine/done/479.md), [w34-routine/153](../../../w34-routine/done/153.md) and [w34-routine/478](../../../w34-routine/done/478.md), re-checked against the code at `76ace742ea`. Related: [w34-routine/033](../../../w34-routine/blocked/033.md), whose finished fix waits in w34-routine.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../../docs/ADR006-bex-api.md) (one Core, three adapters) and the [ADR018 Metrics rows](../../../../docs/ADR018/metrics.md#metrics).
- **Expected outcome:** Render's REST contract answers bad input with 400; bex stops answering 200 whenever the scope or window happens to be empty.
- **Why now:** Each of the early-return branches needs its own patch in `metrics/{rest,graphql,project,service,datastore}.go`. One worker can do them in sequence; separate w34-routine runs would collide. Landing w34-routine/033 first (`/unblock w34-routine`) avoids redoing its part.
- **Render parity:** Included (REST, GraphQL, MCP).

## Outcome

Closed 2026-12-10. Every metrics read judges its query in full before it answers empty, on the code at `a731cfefa5`:

- **Empty scope (t001):** REST `filters/http`, `filters/path`, every `/metrics/*` read and the datastore reads, GraphQL `metricsFilters` and `metrics`, and MCP `get_metrics` on a project or environment run the checks a read of one resource runs (`metrics/empty_scope.go`, sharing `checkMetricFilters`, `checkOutputFilters` and `pathSuggestionFilters` with the per-resource verbs). `TestEmptyScopeRefusesWhatAResourceRefuses` replays w34-routine/479's repros, 27 probes across the three surfaces. Each probe gets the same 400 message for the service named alone, a project holding it, and an empty project. `TestEmptyScopeStillAnswersAValidRead` keeps the valid reads at 200 with no series.
- **Empty windows (t002):** `metricsInWindow` refuses an unknown metric and a bad instance selection before the creation and retention answers. `DatastoreMetrics` checks the metric, the percentage, the window and the point budget before the no-disk and retention answers (`TestEmptyWindowsAnswerOnlyAValidQuery`, w34-routine/153's repros).
- **Bandwidth sources (t003):** the 2025-03-09 floor is checked on the window with its omitted start filled in, before the cap. Cases cover an end alone before the floor, one across it, one on an empty project, and one on it (`TestBandwidthSourcesRefusals`).
- Each new test fails with its fix reverted. Render parity is recorded in [ADR018 Metrics](../../../../docs/ADR018/metrics.md#bad-input-on-an-empty-scope-or-window).

**Still parked in [w34-routine/033](../../../w34-routine/blocked/033.md) (not landed on `origin/main` at `a731cfefa5`; its stash is `loopx/w34-routine/033` in the w34 checkout):** MCP `get_metrics`' window, latency-plan and percentile checks on an empty scope, and GraphQL `metrics`' percentile check on one. m927 did not reimplement them. It added only w34-routine/479's argument checks to `get_metrics`, in a block above 033's insertion point.
