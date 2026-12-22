# w5 · m1153 — Log search and live logs stay smooth on busy services

**Worker:** worker5 **Goal:** searching and following logs on a phone does not blank the list or redraw every row. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A log row redraws only when its own line or the theme changes](done/t001.md) — **DONE** | 1h | w42-routine/m2/t001, w42-routine/m2/t003, w42-routine/001 |
| t002 | [Typing in log search sends one request and keeps the lines in view](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [Pausing holds the lines still](done/t003.md) — **DONE** | 1h | t001 |
| t004 | [Limit list updates during a burst](done/t004.md) — **DONE** | 45m | t001, t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 30m | t001, t002, t003, t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 45m | t005 |
| t007 | [Closeout](done/t007.md) — **DONE** | 15m | t006 |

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

## Result (2026-12-22)

w42-routine/m2 and w42-routine/001 had already made the buffer return a new array and stay silent on repeated lines (t001 steps 2 and 3). The rest of the premise held on their code: one line drew 101 rows, a search sent a request per letter, and the first line in view moved from L0 to L400 while paused. A user meets this only after the next mobile release.

| Definition of done | Evidence (test) |
| --- | --- |
| Fast typing sends 1 request, no blank list | `access-recovery-tests.js`: "log search waits for a pause in typing and keeps the lines until the results are in" |
| One new line renders one row | `log-list-tests.js`, on React Native's own `FlatList`: "one new line draws one row" below and at the limit, "a theme change restyles the mounted rows" |
| Paused lines stay where they are | `log-list-tests.js`: "a paused list keeps its rows, and following again shows the newest"; the held-line tests in `log-buffer.test.ts` |
| A 1,000-line burst ends with the newest 500 in order | `log-session.test.ts`: "shows the first line at once and a burst at most 10 times a second" |

16 single changes to the new code were tried, each in a copy. 14 made a test fail. One was an extra guard on a workspace reset that changed nothing, because lost access already stops the search, so it was removed. The other, the update timer left running at a stop, got a test.

- After a pause that more than 500 lines outran, a note under the status row says that only the newest are shown. It stays until the next pause or other results.
- Lines missed while the app was away are now counted, not shown, when the log was paused.
- Nothing was measured on a phone.
