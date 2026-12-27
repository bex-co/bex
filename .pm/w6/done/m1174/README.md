# w6 · m1174 — A page of the mobile app that crashes offers a retry, and the crash reaches a log bex reads

**Worker:** worker6 **Goal:** an error while a screen draws costs one tap instead of closing the app, and leaves one line that says what broke and where, with nothing that was on the page. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A screen that fails to draw shows Try again and Back to Status — **DONE** | 25m | — |
| [t002](done/t002.md) | The dashboard's crash endpoint takes the app's reports — **DONE** | 15m | — |
| [t003](done/t003.md) | The app reports a crashed page and an uncaught error — **DONE** | 30m | t001, t002 |
| [t004](done/t004.md) | The crash sweep reads the `client_error` lines — **DONE** | 10m | t002 |
| [t005](done/t005.md) | Check a release build on both platforms — **DONE** | 40m | t001, t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t001, t002, t003, t004, t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 15m | t001, t002, t003, t004, t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~2h40m** of a worker's time, tests included, waits for a deploy left out.

## Definition of done

1. In release builds of `main` on an iOS simulator and an Android emulator, a screen that throws while it draws shows the error screen in the app's language, and the tabs still work.
2. Try again recovers once the cause is gone, and Back to Status leaves the screen.
3. A throw in a provider shows the root screen.
4. Each of those, and a throw in a press handler, leaves exactly one `client_error` line with the class, function, place, route template, platform and version, and no message, id, email or path of the device.
5. The crash sweep names that log.

## Evidence (2026-12-27)

**What ran.** Release builds of `mobile/` at `5205eb1209`, version 0.3.1, on an iPhone 17e simulator with iOS 26.5 (Xcode 26.5) and an Android 16 emulator (arm64, Pixel 8). A throwaway copy added three red buttons that break the Activity page and the service page (`QaBrokenCard`), a provider inside the app's own (`QaBrokenProvider`) and a press handler (`qaPressHandler`). Every error's message held an email, a service id and a token, all made up. The Mac was locked, so nobody could type a password: the copy also stood in for the session and answered the workspace list and its access itself. So no real sign-in is part of this check, and the pages held no resources. The layouts, tabs, providers and error handling were the app's own.

**Before** (`009dbb5578`, the same three buttons): each throw closed the app, on both platforms.

**After:**

| throw | iOS and Android |
| --- | --- |
| the Activity page | the error screen inside the tabs; the app stays open |
| a provider | the root screen, with only Try again and a status bar one can read |
| a press handler | the app closes, as before, after the report left |

- **In German** (iOS by the launch language, Android by the app's own language setting), on the same code pointed at a local copy of the endpoint: Try again before the cause was gone showed the error screen again, the Alerts tab worked meanwhile, and Try again drew the page once the cause was gone. Back to Status left the Activity tab, and a service page opened by a link. On Android, Try again on the root screen brought the app back too.
- **Once per launch:** the Activity page broke two or three times in one launch and left one line.
- **When the endpoint never answers**, Android closed 2.05 s after the tap, and iOS closed too. With no network, Android showed both error screens and closed on the press handler.

**In production,** whose pin `5205eb1209d2` carries the endpoint's change, one launch for each throw left exactly these lines in the `dashboard` namespace, and no other `client_error`:

```
client_error route TypeError in QaBrokenCard at index.android.bundle:1:1655187 on android 0.3.1            /activity
client_error route InvariantViolation in QaBrokenProvider at index.android.bundle:1:1655305 on android 0.3.1  /activity
client_error script RangeError in qaPressHandler at index.android.bundle:1:2289503 on android 0.3.1        /activity
client_error route TypeError in QaBrokenCard at main.jsbundle:198498:53 on ios 0.3.1                       /activity
client_error route InvariantViolation in QaBrokenProvider at main.jsbundle:198505:28 on ios 0.3.1          /activity
client_error script RangeError in qaPressHandler at main.jsbundle:198539:31 on ios 0.3.1                   /activity
```

A crash sweep of that day can pass these six over: no release holds those functions.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-26, item 5, checked and reshaped by an independent agent at `1e0283472c`, and filed at the user's request (`/pm to w6`).
- **What was corrected:** the proposal said a crash leaves no record. The app closes on one, so TestFlight and Play should already keep it (not checked). An error screen takes that record away, which is why the report ships with it.
- **Release:** 0.3.1 is on TestFlight and Play's internal track only (`mobile/eas.json`). Testers get this with the next release, which w2/m879 waits for too; the README's sign-in check on a real device still comes first.
- **Privacy forms:** a note in the README, not a gate of this milestone. `w11/001` already holds the privacy disclosures.
- **Goal linkage:** the supervision client of [ADR048](../../../../docs/ADR048-mobile.md), which people open during an incident, when an app that closes by itself costs most.
- **Expected outcome:** a broken screen costs one tap, and its cause is in a log bex reads.
- **Why now:** the app is still on testers' tracks, its next release has yet to be cut, and the endpoint the reports need landed on 2026-12-24 (`457002b366`).
- **Render parity:** omitted: Render has no mobile app (ADR048), and no REST, GraphQL, MCP or dashboard page changes.
