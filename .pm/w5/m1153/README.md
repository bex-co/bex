# w5 · m1153 — Log search and live logs stay smooth on busy services

**Worker:** worker5 **Goal:** searching and following logs on a phone does not blank the list or redraw every row. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A log row redraws only when its own line or the theme changes](t001.md) | 1h | w42-routine/m2/t001, w42-routine/m2/t003, w42-routine/001 |
| t002 | [Typing in log search sends one request and keeps the lines in view](t002.md) | 1h | t001 |
| t003 | [Pausing holds the lines still](t003.md) | 1h | t001 |
| t004 | [Limit list updates during a burst](t004.md) | 45m | t001, t003 |
| t005 | [Simplify](t005.md) | 30m | t001, t002, t003, t004 |
| t006 | [Test coverage](t006.md) | 45m | t005 |
| t007 | [Closeout](t007.md) | 15m | t006 |

## Definition of done

- Fast typing sends 1 history request, and the list does not go blank.
- One new line renders one row.
- Paused lines stay where they are.
- A 1,000-line burst ends with the newest 500 lines in order.

## Source + Goal linkage

- **Source:** `/pm-brainstorm performance improvement for mobile` (2026-12-21), then an adversarial check by independent agents the same day, which corrected the proposal; the text here is the corrected version. Filed to w5 at the user's request.
- **Goal linkage:** ADR048: the live log tail.
- **Expected outcome:** logs stay usable on a phone while a service is failing loudly.
- **Why now:** w42-routine/m2/t001 and t003 and w42-routine/001 change the same files, so this follows them.
- **Render parity:** omitted. Only the app changes; REST, GraphQL, MCP and the dashboard stay as they are.

## Findings from the check

- Request, render and pause numbers come from driving the real log session, viewer and React Native list in Node, not from a phone.
- The original claim that memoized rows would freeze the list holds only once every list prop is stable.
