# w42-routine · m3 — Live logs show the newest line, and a text-size change leaves the app readable

**Worker:** worker42 **Goal:** the phone shows what a service is printing now, and stays readable when the reader changes the phone's text size. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Live logs and search results open at the newest line](t001.md) | 2h | — |
| t002 | [Scrolling up in live logs stops the jump back to the end](t002.md) | 1h | t001 |
| t003 | [A text-size change while the app is open does not clip the text](t003.md) | 2h | — |
| t004 | [A long status line leaves the Pause button on the screen](t004.md) | 20m | — |
| t005 | [Simplify](t005.md) | 30m | t001, t002, t003, t004 |
| t006 | [Test coverage](t006.md) | 1h | t005 |
| t007 | [Closeout](t007.md) | 1h | t006 |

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
