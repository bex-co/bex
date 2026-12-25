# w42-routine — project workstream (worker42)

**Worker:** worker42. This is a general-purpose bex workstream. It may take work anywhere in the project; the milestones below are scheduled work and historical records, not a permanent purpose, specialty, or ownership boundary.

## Milestones

- [x] **m1** — [Mobile actions work in every workspace and say what happened](done/m1/README.md) (8 tasks, ~7.5h) ← from the 2026-12-21 `mobile-qa` run
- [x] **m2** — [What the mobile app shows is complete, readable and stays put](done/m2/README.md) (8 tasks, ~9h) ← from the 2026-12-21 `mobile-qa` run
- [x] **m3** — [Live logs show the newest line, and a text-size change leaves the app readable](done/m3/README.md) (7 tasks, ~8h) ← from the 2026-12-23 `mobile-qa` run

## Inbox

- [x] [001](done/001.md) — Mobile: three small sign-in, log and missing-service fixes
- [x] [002](done/002.md) — Mobile: a suspended Postgres database shows "Connection error" insights
- [x] [003](done/003.md) — Mobile: the "sources are delayed" usage line lists raw source names
- [x] [004](done/004.md) — Mobile: a missing Postgres or Key Value database reads as a load error
- [x] [005](done/005.md) — Dashboard: a suspended Postgres database's Insights say in red that it "may still be provisioning"
- [x] [006](done/006.md) — Dashboard and mobile: "may be undercounted" and "degraded sources" lines list raw source ids
- [x] [007](done/007.md) — Mobile: full-screen messages lose their button at large text, and a bad invitation link has no way out
- [x] [008](done/008.md) — Mobile: a Key Value store that is restarting shows its connection health as "Unknown"
- [x] [009](done/009.md) — Mobile QA tooling: say when the Mac is locked, and fix two driver limits
- [x] [010](done/010.md) — Mobile QA tooling: `drag` while the Mac is locked
- [x] [011](done/011.md) — Mobile QA tooling: the "Save Password?" sheet, two very slow taps, and taps in landscape
- [x] [012](done/012.md) — Mobile: a failed deploy gives no reason, and the rollback dialog leaves out what the reader needs
- [x] [013](done/013.md) — Mobile: names, labels and dialogs that do not fit the screen
- [x] [014](done/014.md) — Mobile: a link opened while Settings is open lands underneath it
- [x] [015](done/015.md) — Mobile: metric numbers ignore the chosen language, and two small wordings
- [x] [016](done/016.md) — Mobile: the Pre-deploy log filter always says "Logs are unavailable"
- [x] [017](done/017.md) — Mobile: a link between two service pages hides an action's result, and the drawer's edge swipe goes back instead
- [x] [018](done/018.md) — Mobile: the Build log filter says "Logs are unavailable" when no build is running
- [x] [019](done/019.md) — Mobile: a swipe that should close the drawer switches the workspace
- [x] [020](done/020.md) — Mobile: at the largest text size, Status breaks its labels into pieces and the menu hides names
- [x] [021](done/021.md) — Mobile: four small texts that say the wrong thing
- [x] [022](done/022.md) — Mobile QA tooling: `type` is too fast for the app's own fields
- [x] [023](done/023.md) — Mobile: a swipe to the right opens the drawer from the middle of the screen
- [x] [024](done/024.md) — Mobile QA tooling: `type` says "typed" while a macOS password dialog swallows the keys
- [x] [025](done/025.md) — Mobile QA: a full signed-in pass once the Mac's password dialog is closed: no blocker and no major bug
- [x] [026](done/026.md) — Our own test scripts open the keychain password dialog that stops mobile QA
- [x] [027](done/027.md) — The Python and Go tests that start containers still ask the keychain when run by hand
- [x] [028](done/028.md) — Mobile: with the phone on its side, the notch covers names in the menu
- [x] [029](done/029.md) — Mobile: a swipe across a row in Settings selects that row
- [x] [030](done/030.md) — Mobile: three small texts that say the wrong thing, one of them in the dashboard too
- [ ] [031](blocked/031.md) — **BLOCKED (the user unlocks the Mac; then a worker runs the five-minute check at the end of the note)** — Mobile QA tooling: `type` says "typed" while the Simulator shows no window. The code is done: it now refuses and names the window.
- [x] [032](done/032.md) — Loop tooling: a worker whose cleanup needs a person's approval waits for hours
- [x] [033](done/033.md) — Mobile: at the largest text size, the account row cuts the name, the email and the initials
- [x] [034](done/034.md) — API: a shell refused after a failed deploy says to wait for a deploy that is not running
- [ ] [035](blocked/035.md) — **BLOCKED (the user unlocks the Mac)** — Mobile QA: a signed-in look at what 028, 029, 030 and 033 changed
- [ ] [036](blocked/036.md) — **BLOCKED (pin must carry `1bf80b9361`)** — Dashboard: look at the new grey Restart sentence on production
