# w4 · m883 — Label discovery answers from the logs matching the filters, as Render's `/logs/values` does

**Worker:** worker4 **Goal:** REST `GET /v1/logs/values`, MCP `list_log_label_values` and GraphQL `logLabelValues` answer only the values found in log lines matching every filter the call carries (`text`, `path` and `host` included), and `host` comes from request lines, so an agent, a CLI user or the dashboard is never offered a value its own filters exclude. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Line filters narrow the label values — **DONE** | 1h30m | — |
| [t002](done/t002.md) | `host` values come from the matching request lines — **DONE** | 1h | t001 |
| [t003](done/t003.md) | A value is offered exactly when `/logs` returns a line carrying it — **DONE** | 1h30m | t001 |
| [t004](done/t004.md) | The MCP description, the dashboard pickers and the docs say what ships — **DONE** | 1h | t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t005, t006 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, about 6h15m**.

## Definition of done

- On REST, MCP and GraphQL alike: `label=statusCode&text=<a term only 500 lines carry>` answers `["500"]`; `label=host&host=nope.invalid` answers `[]`; `label=host&type=app` answers `[]`; a call with no line filter answers as before.
- A property test shows a value is offered exactly when `/logs` with the same filters returns a line carrying it, and it fails when either matcher changes alone.
- The MCP description, the dashboard pickers, ADR010 and the CLI checklist describe the shipped behavior; no document calls `text` literal-only.
- w34-routine/476 is closed as superseded by t002, or t002 records that it shipped first.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w4`, 2026-12-08 (the aspect: logs, as `render.com/docs/logging`, Render's logs API and MCP tools, and its dashboard bundle show). Three parallel read-only research agents, each claim re-checked by hand; verified non-duplicate against `origin/main` `06153aaa61` before filing with `/pm`. Item 1 of 5.
- **Evidence:** Render's OpenAPI `#/paths/~1logs~1values/get/description` and MCP `list_log_label_values` ("in the logs matching the provided filters"); bex `loki.go` label reader (selector only, its own comment) and `service.go` `labelValues` (`host` from `app.Status.URLs`); a 2026-12-07 fake-Loki run returning values the call's filters exclude. ADR010 records the behavior as a limitation without an ADR018 sign-off.
- **Goal linkage:** ADR008 Render parity first, and the MCP contract (Render-named tools keep Render's meaning, ADR018 § What the MCP column scores).
- **Expected outcome:** label discovery on every surface offers only values the same filters can return, so agents stop building queries from values that match nothing.
- **Why now:** the MCP tool tells agents a contract different from Render's today, and w34-routine/476 is about to change the same `host` short-circuit; doing both in one place avoids changing it twice.
- **Render parity:** included (REST, GraphQL, MCP and dashboard surfaces).

## Outcome (2026-12-09)

- **Done.** REST `GET /v1/logs/values`, GraphQL `logLabelValues` and MCP `list_log_label_values` answer from the logs matching every filter. A call with a `text`, `path` or `host` filter reads the lines a `/logs` read of the same query returns, through the same history source (`lokiLineValues` in `lego/backend/internal/logs/loki.go`): the newest 1,000 matching lines, the 100 values seen most often. A call with no line filter still sends Loki's label-values API the stream selector alone. `host` comes from the matching request lines (`lokiRequestFieldValues`), after the plan, static-site, build-source and `type` gates, so it answers `[]` where no request line can match, and needs the store like every label. A build read's platform lines are matched by the text too (`progressInstanceValues`).
- **DoD evidence:** `TestLabelValuesNarrowByTheLineFilters` (REST, GraphQL and MCP: `statusCode` with `text=BOOM` is `["500"]`, `host` with `host=nope.invalid`, `type=app` or `type=build` is `[]`, unfiltered `host` is the hosts requests used, unfiltered `statusCode` and `level` as before), `TestLabelValuesReadLinesOnlyForALineFilter` (the unfiltered Loki request is unchanged), `TestHostValuesFollowTheRequestGates`, and the property test `TestLabelValuesOfferExactlyWhatLogsReturns` (every text form in raw and display mode, every path and host filter, then 150 generated stores and queries). The property test fails when the values side skips the line pipeline, matches text with its own compare or ignores display mode, and when the `/logs` side alone ignores display mode or drops the prefilter's case folding. The pinned Loki 3.6.7 runs the new queries in `TestPathValuesOnThePinnedLoki`.
- **The scan, not a metric query:** chosen for correctness, recorded in ADR010 § REST surface. Loki cannot apply `/logs`' text matcher (Go's case folding over a request line's rendered message, and `/…/` terms with no prefilter), so a metric query would offer values of lines `/logs` does not return. Deviation: the cost was not measured on dev-4; the scan costs what a `/logs` search with a 1,000-line page costs, under the same 18 s budget.
- **Surfaces and docs:** the MCP description now says every filter narrows the values. The dashboard's Level, Method, Status code and Instance pickers send the committed search, path and host (display text), are read once per search rather than polled, and keep a picked value the narrowed list lacks. ADR010, ADR018's Request / HTTP logs row, the CLI checklist (`--text` row; the literal-only divergence bullet is gone) and the metrics page artifact say what shipped.
- **Follow-up:** [w4/817](../../817.md), the Request host hint should list the service's verified domains as Render's `ServerVerifiedDomains` does; it now lists the hosts request lines used. w34-routine/476 closed as superseded by t002.
