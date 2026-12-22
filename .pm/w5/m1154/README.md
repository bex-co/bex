# w5 · m1154 — Screens nobody can see stop asking the server for data

**Worker:** worker5 **Goal:** the app requests what the visible screen shows, and nothing for the screens under it. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Poll only while the screen has focus, and catch up on return](t001.md) | 1h15m | w42-routine/m2/t002, w42-routine/m2/t003, w42-routine/m2/t004, w42-routine/m2/t005 |
| t002 | [Move every screen's poll to the focus rule](t002.md) | 1h15m | t001 |
| t003 | [Returning to the app refreshes the visible screen only](t003.md) | 1h | t002 |
| t004 | [An unchanged access check redraws nothing](t004.md) | 1h30m | t002 |
| t005 | [The usage card asks for totals every five minutes](t005.md) | 45m | w5/m1155, t002 |
| t006 | [A test refuses polls that skip the focus rule](t006.md) | 30m | t002 |
| t007 | [Simplify](t007.md) | 30m | t001, t002, t003, t004, t005, t006 |
| t008 | [Test coverage](t008.md) | 45m | t007 |
| t009 | [Closeout](t009.md) | 15m | t008 |

## Definition of done

- With logs open, covered screens send 0 requests over 2 minutes, and reopening the app adds none for them.
- Returning to a screen shows its old content at once, then fresh data, with no spinner flash.
- The unread badge, running cron actions and the 30 s access expiry work as before.
- An unchanged access check renders no consumer.
- The usage card reads one total per meter.

## Source + Goal linkage

- **Source:** `/pm-brainstorm performance improvement for mobile` (2026-12-21), then an adversarial check by independent agents the same day, which corrected the proposal; the text here is the corrected version. Filed to w5 at the user's request.
- **Goal linkage:** ADR048: an app that is cheap to keep open, and less load on bex-api.
- **Expected outcome:** about 20 fewer requests a minute while someone reads logs, and less battery and data use.
- **Why now:** the action polls added by `daaae4add1` raised the hidden total to 20 a minute. It follows w42-routine/m2, which changes the same screens.
- **Render parity:** omitted. Only the app changes; REST, GraphQL, MCP and the dashboard stay as they are.

## Findings from the check

- Request counts come from mounting the real screens with a mock clock. Native iOS tabs were read from source, not run.
- The proposal's plan for reopening the app was wrong and is replaced by t003.
- Nothing in react-native-screens suspends covered screens here: freezing is off by default and the app does not enable it.
