# w5 · m1154 — Screens nobody can see stop asking the server for data

**Worker:** worker5 **Goal:** the app requests what the visible screen shows, and nothing for the screens under it. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Poll only while the screen has focus, and catch up on return](done/t001.md) — **DONE** | 1h15m | w42-routine/m2/t002, w42-routine/m2/t003, w42-routine/m2/t004, w42-routine/m2/t005 |
| t002 | [Move every screen's poll to the focus rule](done/t002.md) — **DONE** | 1h15m | t001 |
| t003 | [Returning to the app refreshes the visible screen only](done/t003.md) — **DONE** | 1h | t002 |
| t004 | [An unchanged access check redraws nothing](done/t004.md) — **DONE** | 1h30m | t002 |
| t005 | [The usage card asks for totals every five minutes](done/t005.md) — **DONE** | 45m | w5/m1155, t002 |
| t006 | [A test refuses polls that skip the focus rule](done/t006.md) — **DONE** | 30m | t002 |
| t007 | [Simplify](done/t007.md) — **DONE** | 30m | t001, t002, t003, t004, t005, t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 45m | t007 |
| t009 | [Closeout](done/t009.md) — **DONE** | 15m | t008 |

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

## Result (2026-12-22)

The premise held on the code after w42-routine/m2, w5/m1152 and w5/m1153: polls checked only online and foreground, and every mounted screen recovered on a reopen. People get this only with the next mobile release, which must wait until production carries `d09f6e4cca` (`mobile/README.md`, Release).

| Definition of done | Evidence (`mobile/scripts/access-recovery-tests.js` unless named) |
| --- | --- |
| With logs open, covered screens send 0 requests over 2 minutes, and a reopen adds none | "with logs open, covered screens and other tabs ask for nothing, also when the app is reopened"; "a database and a Key Value store stop under another screen and catch up on return". The real screens in the app's own navigation code, on a mocked clock |
| A return shows the old content, then fresh data, no spinner flash | "a screen in view again keeps its content, reads once when it is older than one interval, and runs nothing before the answer"; "earlier cron runs and activity stay on return, and no gap opens in either list" |
| Unread badge, running cron actions and the 30 s expiry work as before | "an unchanged access check renders no consumer; the badge updates and access still expires"; "a cron run started before leaving still settles and shows its result" |
| An unchanged access check renders no consumer | the same access test: 0 renders over 60 s |
| The usage card reads one total per meter | "the usage card reads every five minutes, retries a failure each minute, and keeps its totals"; `usage-document.test.ts` |
| Hidden polling cannot come back (t006) | `poll-focus-invariant.test.ts` |

20 single changes to the new code were tried, and each made a test fail.

- `c301da6a5b` landed during this work: action decisions now expire after 30 s. A covered screen's decisions stay visible but blocked once expired, and a return renews them on their own time, so the buttons neither vanish nor run on an old answer.
- The Status tab's "updated" time now follows its own read. Another screen's read of one service used to make the whole list look new.
- The log stream is not a poll and keeps its own rule. Nothing was measured on a phone.
