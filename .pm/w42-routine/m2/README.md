# w42-routine · m2 — What the mobile app shows is complete, readable and stays put

**Worker:** worker42 **Goal:** a person checking on their workloads from the phone sees every log line and event, understands the numbers, and does not lose their place. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Opening live logs keeps the lines around the handoff](t001.md) | 1h | — |
| t002 | [The service activity timeline has no missing events](t002.md) | 2h | — |
| t003 | [Returning to the app keeps the screen as it was](t003.md) | 2h | — |
| t004 | [Month-to-date usage names every meter and shows real units](t004.md) | 1h | — |
| t005 | [Statuses and types follow the chosen language](t005.md) | 1h | — |
| t006 | [Simplify](t006.md) | 30m | t001, t002, t003, t004, t005 |
| t007 | [Test coverage](t007.md) | 1h | t006 |
| t008 | [Closeout](t008.md) | 30m | t007 |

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
