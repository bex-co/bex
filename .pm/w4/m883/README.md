# w4 · m883 — Label discovery answers from the logs matching the filters, as Render's `/logs/values` does

**Worker:** worker4 **Goal:** REST `GET /v1/logs/values`, MCP `list_log_label_values` and GraphQL `logLabelValues` answer only the values found in log lines matching every filter the call carries (`text`, `path` and `host` included), and `host` comes from request lines, so an agent, a CLI user or the dashboard is never offered a value its own filters exclude. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Line filters narrow the label values | 1h30m | — |
| [t002](t002.md) | `host` values come from the matching request lines | 1h | t001 |
| [t003](t003.md) | A value is offered exactly when `/logs` returns a line carrying it | 1h30m | t001 |
| [t004](t004.md) | The MCP description, the dashboard pickers and the docs say what ships | 1h | t002, t003 |
| [t005](t005.md) | Render parity | 20m | t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 30m | t005, t006 |
| [t008](t008.md) | Closeout | 10m | t007 |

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
