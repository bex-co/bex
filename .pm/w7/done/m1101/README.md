# w7 · m1101 — CI launches the Android app and walks its main screens every night

**Worker:** worker7 **Goal:** a mobile build that cannot sign in, load a page or show logs is found by a run, not by a person. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Spike: an emulator on a hosted runner starts the app — **DONE** | 1h30m | — |
| [t002](done/t002.md) | A fixture API and sign-in issuer — **DONE** | 2h30m | t001 |
| [t003](done/t003.md) | Journeys through the main screens — **DONE** | 2h | t002 |
| [t004](done/t004.md) | Font size and rotation with the app open — **DONE** | 45m | t003 |
| [t005](done/t005.md) | The nightly workflow — **DONE** | 1h15m | t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t001, t002, t003, t004, t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 15m | t001, t002, t003, t004, t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~8h40m**, estimated.

## Definition of done

1. The spike met its bar, or the milestone is closed with the evidence that it did not. **Held by** [t001](done/t001.md): ten of ten runs.
2. A nightly run signs in and walks the ten screens on Android with no secret. **Held by** `.github/workflows/mobile-android.yml`, three passes in a row in [t005](done/t005.md).
3. The logs journey fails with `e70501c9e7` or `3848e82985` reverted. **Held by** one run for each in [t003](done/t003.md).
4. No shipped code has a test sign-in or a relaxed transport rule. **Held by** the diff: under `mobile/src/` this milestone changes `features/logs/log-list.tsx` alone, a fix for customers.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-27, item 5 of the revised proposal, checked and reshaped by an independent agent at `fda4fb7bb6`, filed by `/pmx` to w7 2026-12-27.
- **Evidence:** CI runs jest and bundles the JavaScript, and never launches the app. Of 35 mobile fixes read, a walk would clearly have caught 3 (`e70501c9e7`, `3848e82985`, `6d4d9bd8cc`), possibly 6, and not 26. So this is a small smoke run, not a layout suite.
- **Goal linkage:** the mobile app, a surface bex ships to stores.
- **Expected outcome:** a build whose main screens do not load is named within a day.
- **Why now:** `e70501c9e7` broke every log read on a device while jest passed. It is last in this filing because it catches the fewest bugs per hour.
- **Not covered:** iOS (the `mobile-qa` routine), push delivery, and faults that only a release build has, such as `8e5bacf8a4`.
- **Render parity:** omitted: tests and CI, with no change to an API or a screen.
