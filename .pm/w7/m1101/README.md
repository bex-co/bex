# w7 · m1101 — CI launches the Android app and walks its main screens every night

**Worker:** worker7 **Goal:** a mobile build that cannot sign in, load a page or show logs is found by a run, not by a person. **Status:** todo (t001 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Spike: an emulator on a hosted runner starts the app — **DONE** | 1h30m | — |
| [t002](t002.md) | A fixture API and sign-in issuer | 2h30m | t001 |
| [t003](t003.md) | Journeys through the main screens | 2h | t002 |
| [t004](t004.md) | Font size and rotation with the app open | 45m | t003 |
| [t005](t005.md) | The nightly workflow | 1h15m | t003, t004 |
| [t006](t006.md) | Simplify | 15m | t001, t002, t003, t004, t005 |
| [t007](t007.md) | Test coverage | 15m | t001, t002, t003, t004, t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, ~8h40m**, estimated.

## Definition of done

1. The spike met its bar, or the milestone is closed with the evidence that it did not.
2. A nightly run signs in and walks the ten screens on Android with no secret.
3. The logs journey fails with `e70501c9e7` or `3848e82985` reverted.
4. No shipped code has a test sign-in or a relaxed transport rule.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-27, item 5 of the revised proposal, checked and reshaped by an independent agent at `fda4fb7bb6`, filed by `/pmx` to w7 2026-12-27.
- **Evidence:** CI runs jest and bundles the JavaScript, and never launches the app. Of 35 mobile fixes read, a walk would clearly have caught 3 (`e70501c9e7`, `3848e82985`, `6d4d9bd8cc`), possibly 6, and not 26. So this is a small smoke run, not a layout suite.
- **Goal linkage:** the mobile app, a surface bex ships to stores.
- **Expected outcome:** a build whose main screens do not load is named within a day.
- **Why now:** `e70501c9e7` broke every log read on a device while jest passed. It is last in this filing because it catches the fewest bugs per hour.
- **Not covered:** iOS (the `mobile-qa` routine), push delivery, and faults that only a release build has, such as `8e5bacf8a4`.
- **Render parity:** omitted: tests and CI, with no change to an API or a screen.
