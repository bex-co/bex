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
- [x] [031](done/031.md) — Mobile QA tooling: `type` says "typed" while the Simulator shows no window
- [x] [032](done/032.md) — Loop tooling: a worker whose cleanup needs a person's approval waits for hours
- [x] [033](done/033.md) — Mobile: at the largest text size, the account row cuts the name, the email and the initials
- [x] [034](done/034.md) — API: a shell refused after a failed deploy says to wait for a deploy that is not running
- [x] [035](done/035.md) — Mobile QA: a signed-in look at what 028, 029, 030 and 033 changed
- [x] [036](done/036.md) — Dashboard: look at the new grey Restart sentence on production
- [x] [037](done/037.md) — Mobile QA tooling: `tap` and `drag` can fail every time, with no reason, until the simulator's test daemon restarts
- [x] [038](done/038.md) — Mobile: every release build says "Push is not configured for this build", so nobody can turn alerts on (~45m, major) ← from the 2026-12-25 `mobile-qa` run
- [ ] [039](blocked/039.md) — **BLOCKED (needs the user: put the Expo access token in `.env` and run `scripts/push-secret.sh`, or say that phone push stays off)** — Production sends no phone alerts: the Secret `bex-push` is missing since the 2026-12-18 rebuild (~1h, major; steps 1–3 done 2026-12-25: a gauge and a daily warning for each push transport, all 52 optional settings compared with production and no other one lost, the runbook corrected) ← from the 2026-12-25 `mobile-qa` run
- [x] [040](done/040.md) — Mobile: a service's timeline does not say how a cron run ended, and a failed run looks like a successful one (~30m, minor) ← from the 2026-12-25 `mobile-qa` run
- [x] [041](done/041.md) — Dashboard and mobile: log text on a colored background cannot be read (~45m, minor) ← from the 2026-12-25 `mobile-qa` run
- [x] [042](done/042.md) — Mobile: a log view with no lines says that request logs were left out, and to search a time range the app does not have (~30m, minor) ← from the 2026-12-25 `mobile-qa` run
- [x] [043](done/043.md) — Test flake: `TestBrokerLookupClientJoinsConcurrentMisses` fails on a loaded machine, because a late lookup can send a second request (~20m, minor) ← from w42-routine/039's gate run — **promoted 2026-12-26 to [w6/m1172](../w6/done/m1172/README.md)**; the fix shipped with 044
- [x] [044](done/044.md) — Ship gate: on a busy machine `internal/api` needs more than its 30 minutes, so no push that reaches it can land (~1h, major) ← from w42-routine/043's five gate runs
- [x] [045](done/045.md) — Mobile: at large text, full-screen messages break their words, and "This screen does not exist" touches the screen's edge (~40m, minor) ← from the 2026-12-26 `mobile-qa` run
- [ ] [046](blocked/046.md) — **BLOCKED (date gate: 2027-01-26 — then read [expo/expo#55145](https://github.com/expo/expo/issues/55145) again and turn scenes on with the fix, or with a scene delegate of our own; App Store Connect is said to require Xcode 27 from April 2027)** — Mobile: the iOS app still starts the old way, and a build made with Xcode 27 does not launch correctly on iOS 27 (~2h, minor until then; done 2026-12-26: every iOS build names its image, with Xcode 26.6. Expo's option was built and taken out again: with it, an app that iOS brings back after ending its scene stays on the launch screen) ← from the 2026-12-26 `mobile-qa` run
- [x] [047](done/047.md) — Mobile: look at the fixes of 040, 041 and 042 and at five more changes in the signed-in app (~1h; done 2026-12-26: seen, except what needs phone push, now in 039; nothing holds the release) ← from the 2026-12-26 `mobile-qa` run
- [x] [048](done/048.md) — Mobile: a log search for a request's path or status finds nothing, although the lines show it (~45m, minor) ← from the 2026-12-26 `mobile-qa` run
- [x] [049](done/049.md) — Mobile: two names that do not fit: "Recent (15)" on Alerts at the largest text, and a two-line resource name cut on iOS (~40m, minor) ← from the 2026-12-26 `mobile-qa` run
- [x] [050](done/050.md) — Mobile test: "a start that finds no session stops the phone" failed on a busy machine (~40m, minor; done 2026-12-26: the test was at fault, not the app) ← from w42-routine/048's gate run
- [x] [051](done/051.md) — Mobile: a long text far down a page can lose its last line on iOS, and two states do not fit at the largest text (~1h, minor; done 2026-12-26) ← from w42-routine/049
- [x] [052](done/052.md) — Loop guard: when `main` moved during the gate, the push check asks for a new commit message (~20m, minor; done 2026-12-26: it now says to pull) ← seen twice on 2026-12-26 by `/loopx w42-routine`
- [x] [053](done/053.md) — Test flake: `TestBexWithinStopsTheCommandsTreeAtItsLimit` fails when the stopped command's shell goes on before its own stop arrives; a clone that runs out of time had the same gap (~30m, minor; done 2026-12-26: the clone's time limit now stops everything it started) ← from the red `main` that w42-routine/052's worker met
- [x] [054](done/054.md) — Mobile: once a tab is scrolled, its menu button and "+ New" ignore the finger (~1h, major; done 2026-12-27: the header stands beside the page that scrolls; customers get it with the next mobile release) ← from the 2026-12-27 `mobile-qa` run
- [x] [055](done/055.md) — Mobile: with the keyboard open, the menu hides its account row, and a phone on its side hides the search field (~30m, minor; done 2026-12-27: both, and the account row, which ignored taps from the menu's second opening on, answers again; customers get it with the next mobile release) ← from the 2026-12-27 `mobile-qa` run
- [x] [056](done/056.md) — Mobile: a service's page shows instances that do not run, old numbers as current ones, and rows a static site does not have (~1h, minor; done 2026-12-27: the page follows the dashboard's, and a value that is old no longer keeps the processor busy; customers get it with the next mobile release) ← from the 2026-12-27 `mobile-qa` run
- [x] [057](done/057.md) — Mobile: "Some service evidence could not refresh" blinks, and the page jumps, at every poll while a read fails (~20m, minor; done 2026-12-27: the notice stands until a read answers, on every page and list; customers get it with the next mobile release) ← from the 2026-12-27 `mobile-qa` run
- [x] [058](done/058.md) — Mobile QA: remove what the run of 2026-12-26 left behind in `bex-canary`: four resources, an API key and a session (~20m, minor; done 2026-12-27: all of it is gone, so that run no longer holds the free Postgres slot) ← from the 2026-12-27 `mobile-qa` run
- [x] [059](done/059.md) — Mobile: on an iPad, the "New agent session" form can lose its close button, and only a force quit gets out of it (~1h, minor; closed 2026-12-27: w42-routine/055 had fixed its cause, seen on the iPad and the iPhone beside a build without that line; no release has the fault) ← from w42-routine/054
- [x] [060](done/060.md) — Mobile: after a text-size change with a service's page open, a metric's chart leaves its card (~40m, minor; done 2026-12-27: the charts of a service and of a Key Value store stay where they were, and so do a cron job's run states; customers get it with the next mobile release) ← from w42-routine/056
- [x] [061](done/061.md) — Mobile, Android: a new font size or display size leaves the app at "Workspace unavailable" until **Try again** (~45m, minor; done 2026-12-27: the app comes back to a loaded page, seen on an emulator beside a build without the fix; customers get it with the next mobile release) ← from the 2026-12-27 `mobile-qa` run (evening)
- [x] [062](done/062.md) — Mobile, iPhone: an app started by an invitation link offers "Accept invitation" and no way to leave (~30m, minor; done 2026-12-27: a second button leaves the invitation waiting, seen signed in and signed out; customers get it with the next mobile release) ← from the 2026-12-27 `mobile-qa` run (evening)
- [x] [063](done/063.md) — Mobile: when a read fails, the "New agent session" form says to connect GitHub, or that no repositories match (~50m, minor; done 2026-12-27: it says which read failed and reads it again in place, opens on the repository used most, and its wheels turn to a tapped name; customers get it with the next mobile release) ← from the 2026-12-27 `mobile-qa` run (evening)
- [x] [064](done/064.md) — Mobile: three things a Postgres or Key Value page says wrongly: old connections of a suspended database, an empty storage row, "Config restart" (~45m, minor; done 2026-12-27: all three say what the dashboard says or how old the number is; customers get it with the next mobile release) ← from the 2026-12-27 `mobile-qa` run (evening)
- [x] [065](done/065.md) — Mobile, Android: the keyboard hides the "New agent session" form's choices, the repository list, and the newest log lines (~45m, major; done 2026-12-28: all three stand above it, on the iPhone too, and on Android the form and the list open with the keyboard every time; customers get it with the next mobile release) ← from the 2026-12-28 `mobile-qa` run
- [x] [066](done/066.md) — Mobile: the Alerts tab gets nothing unless push is on, and phones cannot turn push on (~1h, major; done 2026-12-28: every member gets the alerts, with or without push, seen on production: one row within 4 seconds of a failed deploy, and one row and one push with a browser registered) ← from the 2026-12-28 `mobile-qa` run
- [x] [067](done/067.md) — Mobile, Android: signing in from an invitation ends on Status, not on the invitation (~40m, minor; done 2026-12-28: a sign-in ends on the screen that asked, and the first Back after one leaves the app; customers get it with the next mobile release) ← from the 2026-12-28 `mobile-qa` run
- [x] [068](done/068.md) — Mobile: the Sessions list does not say what each session is about, and ends at 50 (~1h, minor; done 2026-12-28: a row has its title and its pull request's state, Load more reaches every session, and one without a repository can be canceled; customers get it with the next mobile release) ← from the 2026-12-28 `mobile-qa` run
- [x] [069](done/069.md) — Mobile, Android: with the phone on its side, the tab bar runs under the notch and the navigation buttons (~20m, minor; done 2026-12-28: the bar keeps clear of both, and the strip behind the buttons has the page's color; customers get it with the next mobile release) ← from the 2026-12-28 `mobile-qa` run
- [x] [070](done/070.md) — Mobile, Android: Live logs says "Live" and gets no new lines (~1h, major; done 2026-12-28: the lines came, but the list stood still; the fix is w7/m1101's, checked here on the emulator; customers get it with the next mobile release) ← from w42-routine/065
- [x] [071](done/071.md) — Mobile, Android: a sign-in does not finish when Android ends the app behind the browser, and a link opened while signed out costs one more Back (~45m, minor; done 2026-12-28: both work, seen on the emulator beside builds without the change; customers get it with the next mobile release) ← from w42-routine/067
- [x] [072](done/072.md) — Mobile: a burst of new log lines can leave the list flipping by the height of one row (~45m, minor; done 2026-12-28: nearly every full log with lines of different length did it, by up to thousands of points, and now comes to rest, seen on both platforms beside the old list; customers get it with the next mobile release) ← from w7/m1101
- [x] [073](done/073.md) — Mobile: in a full log, a paused reader's lines can jump once when the next line arrives (~40m, minor; done 2026-12-28: they jumped in the scroll itself too, by up to 2227 points, and now stay, seen on both platforms beside the old list; customers get it with the next mobile release) ← from w42-routine/072
- [x] [074](done/074.md) — Mobile, Android: an alert's card goes blank as soon as it is read, and **Mark all read** empties the whole list (~30m, major; done 2026-12-28: a read alert keeps its text, seen on the emulator beside a build without the fix; customers get it with the next mobile release) ← from the 2026-12-28 `mobile-qa` run (second of the day)
- [x] [075](done/075.md) — Mobile: a screen reader says the same words for every alert, and three smaller things on Alerts and Status (~1h, minor; done 2026-12-28: an alert is named by its title, text and time, a count is heard with its word, no icon is a stop, and a pull reads the inbox, seen with TalkBack on the emulator beside a build without the change; customers get it with the next mobile release) ← from the 2026-12-28 `mobile-qa` run (second of the day)
- [x] [076](done/076.md) — Mobile QA tooling: sign in on an Android emulator while the Mac is locked (~45m, minor; done 2026-12-28: seen on production with the Mac locked, and a new `read` keeps the password out of what a run prints) ← from the 2026-12-28 `mobile-qa` run (second of the day)
- [x] [077](done/077.md) — Mobile: an alert's title and text, and a push, are English in every language (~2h, minor; done 2026-12-28: the server writes both in the language the reader chose, in all eight, seen on Alerts on the emulator; no push was seen, as phones get none until w42-routine/039; customers get Alerts with the next mobile release) ← from w42-routine/075
