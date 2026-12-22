# w42-routine · m2 — What the mobile app shows is complete, readable and stays put

**Worker:** worker42 **Goal:** a person checking on their workloads from the phone sees every log line and event, understands the numbers, and does not lose their place. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Opening live logs keeps the lines around the handoff](done/t001.md) — **DONE** | 1h | — |
| t002 | [The service activity timeline has no missing events](done/t002.md) — **DONE** | 2h | — |
| t003 | [Returning to the app keeps the screen as it was](done/t003.md) — **DONE** | 2h | — |
| t004 | [Month-to-date usage names every meter and shows real units](done/t004.md) — **DONE** | 1h | — |
| t005 | [Statuses and types follow the chosen language](done/t005.md) — **DONE** | 1h | — |
| t006 | [Simplify](done/t006.md) — **DONE** | 30m | t001, t002, t003, t004, t005 |
| t007 | [Test coverage](done/t007.md) — **DONE** | 1h | t006 |
| t008 | [Closeout](done/t008.md) — **DONE** | 30m | t007 |

## Definition of done

- Live logs of a service printing numbered lines open 10 times without a missing number.
- The activity timeline matches the API over the time range it shows, also after new events arrive.
- Switching away and back keeps the logs filter and pause and the composer's text, and lost access still closes the screen.
- The usage card shows a name and a readable unit for every meter.
- Statuses, types and units are translated in all 8 languages.

## Source + Goal linkage

- **Source:** `/qa-find-bugs-mobile w42-routine` run of 2026-12-21 (routine `mobile-qa`).
- **Goal linkage:** ADR048 (supervise workloads from the phone).
- **Expected outcome:** what the phone shows can be trusted during an incident.
- **Why now:** t001 and t002 drop data without any sign of it. All five are in the shipped 0.3.1 and can go out in the same release as w42-routine/m1.
- **Render parity:** omitted. Only the app changes; REST, GraphQL, MCP and the dashboard stay as they are.

## Result (2026-12-21)

A Release build of this change ran on the iPhone 17e simulator (iOS 26.5) against production, in `bex-canary` as Admin. The fixture was a web service that prints a numbered line every 2 s, `srv-dcl1hoa7i63s73c2ejp0` (disposable, free plan, $0 list price; deleted, then answered 404). A user meets these fixes only after the next mobile release (`/release mobile`); 0.3.1 has none of them.

| Definition of done | Result |
| --- | --- |
| Live logs open 10 times without a missing number | Yes: 10 of 10. After 35 s away the missed lines were there too, with no gap. |
| The timeline matches the API, also after new events | Yes: earlier activity was loaded, then two deploys ran. The list matched the API's 43 rows in order, and the button was gone at the end. |
| Switching away and back keeps the logs filter, pause and scroll | Yes. |
| The composer keeps its text | The composer stays open on the simulator. `bex-canary` has no GitHub connection, so its text field never shows there: the text itself is proven by a rendered test. |
| Lost access closes the screen, with nothing fetched before the check | Rendered test only: no role was changed on production. |
| A system prompt shows no Restricted page | Yes, under "Open in bex?". The first build still added a "couldn't check your access" line above the action buttons; it is gone. |
| The usage card names every meter with a readable unit | Yes: all 16 meters the workspace has, equal to the API's totals. The units divide as the server's price list does. |
| Statuses, types and units in all 8 languages | Yes: service list or page, usage card and CPU in each. |

Each fix was reverted once and a test failed. Behavior and its test (`mobile/`):

| Behavior | Test |
| --- | --- |
| The tail overlaps history, sorts late lines, catches up after a return, keeps backing off | `logs/__tests__/log-session.test.ts`, `log-buffer.test.ts` |
| Rows are kept by id, holes are read, the list ends where one side is unloaded | `events/__tests__/paged-feed.test.ts`, `scripts/access-recovery-tests.js` |
| A deploy is placed at its creation | `events/__tests__/timeline.test.ts` |
| A screen survives the re-check, is covered when it fails, goes when access or the workspace changes | `scripts/access-recovery-tests.js` |
| Every Go meter, status and type has a label and a unit in each language | `backend-vocabulary.test.ts`, `usage-glance.test.ts`, `translations.test.ts`, `series.test.ts` |

`/simplify` reviewed the diff for reuse, quality and efficiency. Applied: repeated log lines no longer re-render or reset the reconnect delay, the log buffer parses each time once, and four duplicated helpers are gone. Left: cron history could use the new paged list, and a fast log stream still renders per line, as before.
