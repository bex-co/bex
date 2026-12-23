# w42-routine · m3 — Live logs show the newest line, and a text-size change leaves the app readable

**Worker:** worker42 **Goal:** the phone shows what a service is printing now, and stays readable when the reader changes the phone's text size. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Live logs and search results open at the newest line](done/t001.md) — **DONE** | 2h | — |
| t002 | [Scrolling up in live logs stops the jump back to the end](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [A text-size change while the app is open does not clip the text](done/t003.md) — **DONE** | 2h | — |
| t004 | [A long status line leaves the Pause button on the screen](done/t004.md) — **DONE** | 20m | — |
| t005 | [Simplify](done/t005.md) — **DONE** | 30m | t001, t002, t003, t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 1h | t005 |
| t007 | [Closeout](done/t007.md) — **DONE** | 1h | t006 |

## Definition of done

Checked on an iOS simulator with a Release build against production:

- Live logs of a service that prints 250-character lines open at the newest line 10 times out of 10, and keep up with it.
- A search or a type filter ends at the newest matching line, and so does **Follow**.
- Scrolling up while lines arrive keeps the reader's place until they follow again.
- After a text-size change with the app open, Status, a service page and the logs have no clipped text, also after the next refresh and after leaving and returning.
- The Pause button is whole on the screen in all 8 languages.

## Source + Goal linkage

- **Source:** `/qa-find-bugs-mobile w42-routine` run of 2026-12-23 (routine `mobile-qa`), the first full pass while signed in since w42-routine/m1 and w42-routine/m2 shipped.
- **Goal linkage:** ADR048 (supervise workloads from the phone).
- **Expected outcome:** during an incident the log screen can be trusted, and a reader who needs larger text can turn it on without restarting the app.
- **Why now:** t001 and t003 are major. "Live" stands above lines that are minutes old, and a text-size change makes the app unreadable until it is force-quit. Neither is new: the released 0.3.1 has the same list code and React Native version. A fix reaches customers only with the next mobile release (`/release mobile`).
- **Render parity:** omitted. Only the app changes; REST, GraphQL, MCP and the dashboard stay as they are.

## How it was found

Release build of `41a9adff4d` (app 0.3.1) on an iPhone 17e simulator, iOS 26.5, light, English, workspace `bex-canary` as Admin, production pin `93e023a28f2b`. The fixture was a free web service printing a numbered line every 2 s (disposable; deleted, then answered 404). Android runs the same app code and was not checked. 0.3.1 was compared by code, not run.

## Result (2026-12-23)

A Release build of this change ran on the iPhone 17e simulator (iOS 26.5, light) against production, in `bex-canary` as Admin. The fixture was a free web service that prints a numbered JSON line of about 250 characters every 2 s and a marker on every 60th, `srv-dcls4g7ojpmc73difbf0` (disposable; deleted, then answered 404). **Customers get these fixes only with the next mobile release (`/release mobile`)**; 0.3.1 has none of them. Android runs the same app code and was not checked.

| Definition of done | Result |
| --- | --- |
| Live logs open at the newest line 10 times out of 10 and keep up | Yes: 10 of 10 (4 cold starts, 6 links), and all 10 were at the newest line again 10 s later. The build from before the change opened at the oldest loaded lines. |
| A search or a type filter ends at the newest matching line, and so does **Follow** | Yes: a search, then **All** and **App** with it, a cleared search and **Follow** each ended at the newest line the API returned. |
| Scrolling up keeps the reader's place until they follow again | Yes: over 20 s the same three lines stayed in view while the count went from 2 to 12. **Follow**, and scrolling back to the end, both followed again. |
| No clipped text after a text-size change: Status, a service page, the logs | Yes: at once, after a refresh, after leaving and returning, and with the size set back (Status and the service page set back on an earlier build of this change, the logs on the last one). A pause and the text in the search field survived. A control build without the shared `Text` clipped the service page and the logs, so that is what fixes it. |
| The Pause button is whole in all 8 languages | Yes, beside the "History only" message, at the default and at the largest text size. |

An earlier run of ten openings, one every 12 s or so with force-quits between them, also showed the newest line each time. From the sixth on the API refused the live stream with 429, because an account may hold 5 live tails, so those did not keep up. Three more runs of seven openings, each with one way of leaving the screen (back, force-quit, another link), stayed live every time. Why the slots stayed taken in the first run was not found.

**t001, t002.** The list now scrolls the native view to its own end, whenever its size or its content changes, and each result set starts a fresh list. Only a finger's scroll stops following.

**t003.** 0.86.3 is the newest React Native 0.86, so there was no patch to take. The app now has its own `Text` (`mobile/src/components/text/index.tsx`), which draws itself again when the text size changes; lint refuses React Native's. React Native 0.89.1 rewrote the code at fault, and an upgrade might make this unnecessary, but that was not tried. The upstream issues were not searched. The React Native flag stays off.

| Behavior | Test in `mobile/scripts/log-list-tests.js` |
| --- | --- |
| Tall and uneven rows open at the newest line, which stays in view | "lines … open at the newest, which stays in view" |
| A shorter result set ends at its newest match | "a search, a type and a cleared search end at the newest match" |
| A scroll up keeps the place, one to the end follows | "a … up keeps the reader's place, and one to the end follows" |
| A resting finger, a bounce or the app's own scroll changes nothing | "lines that arrive under a resting finger…", "a bounce at the end…", "a scroll that no finger made…" |
| Another text size replaces the texts and keeps the screen | "another text size replaces the texts and keeps the screen" (the app's part only: the clipping itself is native) |

Eighteen parts of the fixes were taken out one at a time, and a test failed for each. t004 is layout only and has no test. The test for the number of rows drawn still passes (w5/m1153).

`/simplify` moved the list and its follow state into `log-list.tsx`, and found that a search after a scroll ended a pause made with the button; that is fixed and tested.
